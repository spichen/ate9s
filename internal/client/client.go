package client

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"go.ate.dev/substrate/pkg/api/v1alpha1"
	ateclientset "go.ate.dev/substrate/pkg/client/clientset/versioned"
	ateinformers "go.ate.dev/substrate/pkg/client/informers/externalversions"
	"go.ate.dev/substrate/pkg/proto/ateapipb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	authv1 "k8s.io/api/authentication/v1"
	certsv1 "k8s.io/api/certificates/v1"
	certsv1beta1 "k8s.io/api/certificates/v1beta1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/tools/portforward"
)

const (
	defaultSystemNamespace      = "ate-system"
	defaultAPIServiceName       = "api"
	defaultClientServiceAccount = "ate-client"
	serviceDNSSignerName        = "servicedns.podcert.ate.dev/identity"
	liveBundleSelector          = "podcert.ate.dev/canarying=live"
)

// Config controls how ate9s connects to Kubernetes and ate-api-server.
type Config struct {
	Kubeconfig string
	Context    string
	Endpoint   string
	TokenFile  string
	Namespace  string
}

// ClusterInfo describes the active connection shown in the TUI header.
type ClusterInfo struct {
	Context  string
	Endpoint string
	Demo     bool
}

// Snapshot holds a point-in-time view of all Substrate resources.
type Snapshot struct {
	Actors          []*ateapipb.Actor
	ActorTemplates  []*ateapipb.ActorTemplate
	Workers         []*ateapipb.Worker
	WorkerPools     []*v1alpha1.WorkerPool
	Atespaces       []string
	FetchedAt       time.Time
	ControlPlaneErr error
	KubeErr         error
}

// DataSource abstracts live cluster access and demo/test implementations.
type DataSource interface {
	Info() ClusterInfo
	FetchSnapshot(ctx context.Context, atespace string) Snapshot
	WatchWorkerPools(ctx context.Context) <-chan struct{}
	Close()
}

// LiveDataSource connects to Kubernetes (for WorkerPool CRDs) and
// ate-api-server (for Actors, ActorTemplates, Workers, and Atespaces).
type LiveDataSource struct {
	info        ClusterInfo
	ateKube     ateclientset.Interface
	control     ateapipb.ControlClient
	controlErr  error
	grpcConn    *grpc.ClientConn
	stopForward func()
}

// NewLiveDataSource initializes Kubernetes and ate-api-server clients.
// If ate-api-server cannot be reached immediately, the returned LiveDataSource
// still serves Kubernetes WorkerPools and surfaces ControlPlaneErr in snapshots.
func NewLiveDataSource(ctx context.Context, cfg Config) (*LiveDataSource, error) {
	restCfg, ctxName, err := loadKubeConfig(cfg.Kubeconfig, cfg.Context)
	if err != nil {
		return nil, fmt.Errorf("load kubeconfig: %w", err)
	}
	restCfg.WarningHandlerWithContext = &rest.NoWarnings{}

	kubeClient, err := kubernetes.NewForConfig(restCfg)
	if err != nil {
		return nil, fmt.Errorf("create kubernetes client: %w", err)
	}
	ateKube, err := ateclientset.NewForConfig(restCfg)
	if err != nil {
		return nil, fmt.Errorf("create substrate CRD client: %w", err)
	}

	ds := &LiveDataSource{
		info: ClusterInfo{
			Context:  ctxName,
			Endpoint: cfg.Endpoint,
		},
		ateKube: ateKube,
	}

	conn, stopPF, ep, err := dialControlPlane(ctx, restCfg, kubeClient, cfg)
	if err != nil {
		ds.controlErr = err
		if ds.info.Endpoint == "" {
			ds.info.Endpoint = "unavailable"
		}
		return ds, nil
	}
	ds.grpcConn = conn
	ds.stopForward = stopPF
	ds.control = ateapipb.NewControlClient(conn)
	ds.info.Endpoint = ep
	return ds, nil
}

func (d *LiveDataSource) Info() ClusterInfo {
	return d.info
}

func (d *LiveDataSource) Close() {
	if d.grpcConn != nil {
		_ = d.grpcConn.Close()
	}
	if d.stopForward != nil {
		d.stopForward()
	}
}

func (d *LiveDataSource) FetchSnapshot(ctx context.Context, atespace string) Snapshot {
	snap := Snapshot{
		FetchedAt:       time.Now(),
		ControlPlaneErr: d.controlErr,
	}

	var wg sync.WaitGroup
	var mu sync.Mutex

	// Fetch WorkerPools from Kubernetes.
	wg.Add(1)
	go func() {
		defer wg.Done()
		list, err := d.ateKube.ApiV1alpha1().WorkerPools(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			snap.KubeErr = err
			return
		}
		pools := make([]*v1alpha1.WorkerPool, len(list.Items))
		for i := range list.Items {
			pools[i] = list.Items[i].DeepCopy()
		}
		snap.WorkerPools = pools
	}()

	if d.control != nil {
		var cpErrs []string
		addErr := func(prefix string, err error) {
			if err == nil {
				return
			}
			mu.Lock()
			cpErrs = append(cpErrs, fmt.Sprintf("%s: %v", prefix, err))
			mu.Unlock()
		}

		wg.Add(4)
		go func() {
			defer wg.Done()
			actors, err := listAllActors(ctx, d.control, atespace)
			if err != nil {
				addErr("actors", err)
				return
			}
			mu.Lock()
			snap.Actors = actors
			mu.Unlock()
		}()

		go func() {
			defer wg.Done()
			templates, err := listAllActorTemplates(ctx, d.control, atespace)
			if err != nil {
				addErr("templates", err)
				return
			}
			mu.Lock()
			snap.ActorTemplates = templates
			mu.Unlock()
		}()

		go func() {
			defer wg.Done()
			workers, err := listAllWorkers(ctx, d.control)
			if err != nil {
				addErr("workers", err)
				return
			}
			mu.Lock()
			snap.Workers = workers
			mu.Unlock()
		}()

		go func() {
			defer wg.Done()
			atespaces, err := listAllAtespaces(ctx, d.control)
			if err != nil {
				addErr("atespaces", err)
				return
			}
			mu.Lock()
			snap.Atespaces = atespaces
			mu.Unlock()
		}()

		wg.Wait()
		if len(cpErrs) > 0 {
			snap.ControlPlaneErr = fmt.Errorf("%s", strings.Join(cpErrs, "; "))
		}
		return snap
	}

	wg.Wait()
	return snap
}

// WatchWorkerPools runs a Kubernetes SharedInformer for WorkerPools and emits
// a signal on the returned channel whenever any WorkerPool changes.
func (d *LiveDataSource) WatchWorkerPools(ctx context.Context) <-chan struct{} {
	ch := make(chan struct{}, 1)
	if d.ateKube == nil {
		close(ch)
		return ch
	}

	factory := ateinformers.NewSharedInformerFactory(d.ateKube, 30*time.Second)
	informer := factory.Api().V1alpha1().WorkerPools().Informer()
	notify := func() {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	_, _ = informer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc:    func(any) { notify() },
		UpdateFunc: func(any, any) { notify() },
		DeleteFunc: func(any) { notify() },
	})

	go func() {
		factory.Start(ctx.Done())
		<-ctx.Done()
		close(ch)
	}()

	return ch
}

func listAllActors(ctx context.Context, c ateapipb.ControlClient, atespace string) ([]*ateapipb.Actor, error) {
	var all []*ateapipb.Actor
	pageToken := ""
	for {
		resp, err := c.ListActors(ctx, &ateapipb.ListActorsRequest{
			Options:  &ateapipb.ListOptions{PageSize: 500, PageToken: pageToken},
			Atespace: atespace,
		})
		if err != nil {
			return nil, err
		}
		all = append(all, resp.GetActors()...)
		pageToken = resp.GetNextPageToken()
		if pageToken == "" {
			return all, nil
		}
	}
}

func listAllActorTemplates(ctx context.Context, c ateapipb.ControlClient, atespace string) ([]*ateapipb.ActorTemplate, error) {
	var all []*ateapipb.ActorTemplate
	pageToken := ""
	for {
		resp, err := c.ListActorTemplates(ctx, &ateapipb.ListActorTemplatesRequest{
			Options:  &ateapipb.ListOptions{PageSize: 500, PageToken: pageToken},
			Atespace: atespace,
		})
		if err != nil {
			return nil, err
		}
		all = append(all, resp.GetActorTemplates()...)
		pageToken = resp.GetNextPageToken()
		if pageToken == "" {
			return all, nil
		}
	}
}

func listAllWorkers(ctx context.Context, c ateapipb.ControlClient) ([]*ateapipb.Worker, error) {
	var all []*ateapipb.Worker
	pageToken := ""
	for {
		resp, err := c.ListWorkers(ctx, &ateapipb.ListWorkersRequest{
			Options: &ateapipb.ListOptions{PageSize: 500, PageToken: pageToken},
		})
		if err != nil {
			return nil, err
		}
		all = append(all, resp.GetWorkers()...)
		pageToken = resp.GetNextPageToken()
		if pageToken == "" {
			return all, nil
		}
	}
}

func listAllAtespaces(ctx context.Context, c ateapipb.ControlClient) ([]string, error) {
	var all []string
	pageToken := ""
	for {
		resp, err := c.ListAtespaces(ctx, &ateapipb.ListAtespacesRequest{
			Options: &ateapipb.ListOptions{PageSize: 500, PageToken: pageToken},
		})
		if err != nil {
			return nil, err
		}
		for _, as := range resp.GetAtespaces() {
			if name := as.GetMetadata().GetName(); name != "" {
				all = append(all, name)
			}
		}
		pageToken = resp.GetNextPageToken()
		if pageToken == "" {
			return all, nil
		}
	}
}

func loadKubeConfig(kubeconfigPath, k8sContext string) (*rest.Config, string, error) {
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	loadingRules.ExplicitPath = kubeconfigPath
	overrides := &clientcmd.ConfigOverrides{CurrentContext: k8sContext}
	cc := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, overrides)
	restCfg, err := cc.ClientConfig()
	if err != nil {
		return nil, "", err
	}
	rawCfg, err := cc.RawConfig()
	ctxName := k8sContext
	if err == nil && ctxName == "" {
		ctxName = rawCfg.CurrentContext
	}
	if ctxName == "" {
		ctxName = "default"
	}
	return restCfg, ctxName, nil
}

func systemNamespace(override string) string {
	if override != "" {
		return override
	}
	if ns := os.Getenv("ATE_NAMESPACE"); ns != "" {
		return ns
	}
	return defaultSystemNamespace
}

func apiServiceName() string {
	if n := os.Getenv("ATE_API_SERVICE_NAME"); n != "" {
		return n
	}
	return defaultAPIServiceName
}

func clientServiceAccount() string {
	if n := os.Getenv("ATE_CLIENT_SERVICE_ACCOUNT"); n != "" {
		return n
	}
	return defaultClientServiceAccount
}

func dialControlPlane(ctx context.Context, restCfg *rest.Config, kubeClient *kubernetes.Clientset, cfg Config) (*grpc.ClientConn, func(), string, error) {
	ns := systemNamespace(cfg.Namespace)
	svcName := apiServiceName()
	serverName := fmt.Sprintf("%s.%s.svc", svcName, ns)

	tlsCfg, err := serverTLSConfig(ctx, kubeClient, serverName)
	if err != nil {
		return nil, nil, "", err
	}

	tokenOpt, err := bearerTokenDialOption(ctx, kubeClient, ns, serverName, cfg.TokenFile)
	if err != nil {
		return nil, nil, "", err
	}

	target := cfg.Endpoint
	displayEndpoint := cfg.Endpoint
	stopForward := func() {}
	if target == "" {
		localPort, stop, err := servicePortForward(ctx, restCfg, kubeClient, ns, svcName, 443)
		if err != nil {
			return nil, nil, "", fmt.Errorf("port-forward %s/%s: %w", ns, svcName, err)
		}
		target = fmt.Sprintf("127.0.0.1:%d", localPort)
		displayEndpoint = fmt.Sprintf("pf://%s/%s (%s)", ns, svcName, target)
		stopForward = stop
	}

	conn, err := grpc.NewClient(
		target,
		grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)),
		tokenOpt,
	)
	if err != nil {
		stopForward()
		return nil, nil, "", fmt.Errorf("dial ate-api-server: %w", err)
	}
	return conn, stopForward, displayEndpoint, nil
}

func serverTLSConfig(ctx context.Context, clientset kubernetes.Interface, serverName string) (*tls.Config, error) {
	bundles, err := listClusterTrustBundles(ctx, clientset)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	found := false
	for _, b := range bundles {
		if b.Spec.SignerName != serviceDNSSignerName {
			continue
		}
		if !pool.AppendCertsFromPEM([]byte(b.Spec.TrustBundle)) {
			return nil, fmt.Errorf("ClusterTrustBundle %q has invalid PEM", b.Name)
		}
		found = true
	}
	if !found {
		return nil, fmt.Errorf("no live ClusterTrustBundle found for signer %q", serviceDNSSignerName)
	}
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		RootCAs:    pool,
		ServerName: serverName,
	}, nil
}

func listClusterTrustBundles(ctx context.Context, clientset kubernetes.Interface) ([]certsv1.ClusterTrustBundle, error) {
	d := clientset.Discovery()
	opts := metav1.ListOptions{LabelSelector: liveBundleSelector}
	for _, gv := range []schema.GroupVersion{certsv1.SchemeGroupVersion, certsv1beta1.SchemeGroupVersion} {
		res, err := d.ServerResourcesForGroupVersion(gv.String())
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("discover ClusterTrustBundle %s: %w", gv.Version, err)
		}
		hasCTB := false
		for _, r := range res.APIResources {
			if r.Name == "clustertrustbundles" {
				hasCTB = true
				break
			}
		}
		if !hasCTB {
			continue
		}
		if gv == certsv1.SchemeGroupVersion {
			list, err := clientset.CertificatesV1().ClusterTrustBundles().List(ctx, opts)
			if err != nil {
				return nil, fmt.Errorf("list ClusterTrustBundles: %w", err)
			}
			return list.Items, nil
		}
		list, err := clientset.CertificatesV1beta1().ClusterTrustBundles().List(ctx, opts)
		if err != nil {
			return nil, fmt.Errorf("list ClusterTrustBundles (v1beta1): %w", err)
		}
		out := make([]certsv1.ClusterTrustBundle, len(list.Items))
		for i := range list.Items {
			out[i] = certsv1.ClusterTrustBundle{
				ObjectMeta: list.Items[i].ObjectMeta,
				Spec:       certsv1.ClusterTrustBundleSpec(list.Items[i].Spec),
			}
		}
		return out, nil
	}
	return nil, fmt.Errorf("ClusterTrustBundle API not served by cluster")
}

func bearerTokenDialOption(ctx context.Context, clientset *kubernetes.Clientset, namespace, audience, tokenFile string) (grpc.DialOption, error) {
	if tokenFile != "" {
		return grpc.WithPerRPCCredentials(fileTokenCreds(tokenFile)), nil
	}
	creds := &saTokenCreds{
		clientset: clientset,
		namespace: namespace,
		saName:    clientServiceAccount(),
		audience:  audience,
	}
	if _, err := creds.refresh(ctx); err != nil {
		return nil, err
	}
	return grpc.WithPerRPCCredentials(creds), nil
}

type fileTokenCreds string

func (f fileTokenCreds) GetRequestMetadata(_ context.Context, _ ...string) (map[string]string, error) {
	b, err := os.ReadFile(string(f))
	if err != nil {
		return nil, fmt.Errorf("read token file %q: %w", f, err)
	}
	token := strings.TrimSpace(string(b))
	if token == "" {
		return nil, fmt.Errorf("token file %q is empty", f)
	}
	return map[string]string{"authorization": "Bearer " + token}, nil
}

func (f fileTokenCreds) RequireTransportSecurity() bool { return true }

type saTokenCreds struct {
	clientset *kubernetes.Clientset
	namespace string
	saName    string
	audience  string

	mu        sync.Mutex
	token     string
	expiresAt time.Time
}

func (s *saTokenCreds) GetRequestMetadata(ctx context.Context, _ ...string) (map[string]string, error) {
	s.mu.Lock()
	if s.token != "" && time.Now().Add(5*time.Minute).Before(s.expiresAt) {
		tok := s.token
		s.mu.Unlock()
		return map[string]string{"authorization": "Bearer " + tok}, nil
	}
	s.mu.Unlock()

	tok, err := s.refresh(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]string{"authorization": "Bearer " + tok}, nil
}

func (s *saTokenCreds) refresh(ctx context.Context) (string, error) {
	exp := int64(3600)
	req := &authv1.TokenRequest{
		Spec: authv1.TokenRequestSpec{
			Audiences:         []string{s.audience},
			ExpirationSeconds: &exp,
		},
	}
	resp, err := s.clientset.CoreV1().ServiceAccounts(s.namespace).CreateToken(ctx, s.saName, req, metav1.CreateOptions{})
	if err != nil {
		return "", fmt.Errorf("mint bearer token for %s/%s: %w", s.namespace, s.saName, err)
	}
	if resp.Status.Token == "" {
		return "", fmt.Errorf("empty bearer token response for %s/%s", s.namespace, s.saName)
	}
	expAt := time.Now().Add(time.Duration(exp) * time.Second)
	if !resp.Status.ExpirationTimestamp.IsZero() {
		expAt = resp.Status.ExpirationTimestamp.Time
	}
	s.mu.Lock()
	s.token = resp.Status.Token
	s.expiresAt = expAt
	s.mu.Unlock()
	return resp.Status.Token, nil
}

func (s *saTokenCreds) RequireTransportSecurity() bool { return true }

func servicePortForward(ctx context.Context, cfg *rest.Config, clientset kubernetes.Interface, namespace, service string, servicePort int32) (int, func(), error) {
	svc, err := clientset.CoreV1().Services(namespace).Get(ctx, service, metav1.GetOptions{})
	if err != nil {
		return 0, nil, fmt.Errorf("get service %s/%s: %w", namespace, service, err)
	}
	if len(svc.Spec.Selector) == 0 {
		return 0, nil, fmt.Errorf("service %s/%s has no selector", namespace, service)
	}
	pods, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{
		LabelSelector: labels.SelectorFromSet(svc.Spec.Selector).String(),
	})
	if err != nil {
		return 0, nil, fmt.Errorf("list pods for %s/%s: %w", namespace, service, err)
	}
	var pod *corev1.Pod
	for i := range pods.Items {
		if isPodReady(&pods.Items[i]) {
			pod = &pods.Items[i]
			break
		}
	}
	if pod == nil {
		return 0, nil, fmt.Errorf("no ready pods for service %s/%s", namespace, service)
	}

	targetPort, err := resolveTargetPort(svc, pod, servicePort)
	if err != nil {
		return 0, nil, err
	}

	req := clientset.CoreV1().RESTClient().Post().
		Resource("pods").
		Namespace(namespace).
		Name(pod.Name).
		SubResource("portforward")

	dialer, err := portforward.NewSPDYOverWebsocketDialer(req.URL(), cfg)
	if err != nil {
		return 0, nil, fmt.Errorf("create websocket dialer: %w", err)
	}

	stopCh := make(chan struct{})
	readyCh := make(chan struct{})
	fw, err := portforward.New(dialer, []string{fmt.Sprintf("0:%d", targetPort)}, stopCh, readyCh, io.Discard, io.Discard)
	if err != nil {
		return 0, nil, fmt.Errorf("create portforwarder: %w", err)
	}

	errCh := make(chan error, 1)
	go func() {
		if err := fw.ForwardPorts(); err != nil {
			errCh <- err
		}
	}()

	select {
	case <-readyCh:
	case err := <-errCh:
		return 0, nil, err
	case <-ctx.Done():
		close(stopCh)
		return 0, nil, ctx.Err()
	}

	ports, err := fw.GetPorts()
	if err != nil || len(ports) == 0 {
		close(stopCh)
		return 0, nil, fmt.Errorf("read forwarded ports: %w", err)
	}
	return int(ports[0].Local), func() { close(stopCh) }, nil
}

func resolveTargetPort(svc *corev1.Service, pod *corev1.Pod, servicePort int32) (int32, error) {
	for _, sp := range svc.Spec.Ports {
		if sp.Port != servicePort {
			continue
		}
		switch sp.TargetPort.Type {
		case intstr.Int:
			if sp.TargetPort.IntVal == 0 {
				return sp.Port, nil
			}
			return sp.TargetPort.IntVal, nil
		case intstr.String:
			for _, c := range pod.Spec.Containers {
				for _, cp := range c.Ports {
					if cp.Name == sp.TargetPort.StrVal {
						return cp.ContainerPort, nil
					}
				}
			}
			return 0, fmt.Errorf("named targetPort %q not found on pod %s", sp.TargetPort.StrVal, pod.Name)
		}
	}
	return 0, fmt.Errorf("service %s has no port %d", svc.Name, servicePort)
}

func isPodReady(pod *corev1.Pod) bool {
	if pod.Status.Phase != corev1.PodRunning || pod.DeletionTimestamp != nil {
		return false
	}
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodReady {
			return c.Status == corev1.ConditionTrue
		}
	}
	return false
}
