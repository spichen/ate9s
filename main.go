package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spichen/ate9s/internal/client"
	"github.com/spichen/ate9s/internal/tui"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/go-logr/logr"
	"k8s.io/klog/v2"
)

var version = "dev"

func main() {
	var (
		kubeconfig  = flag.String("kubeconfig", "", "Path to kubeconfig file (defaults to standard KUBECONFIG / ~/.kube/config)")
		k8sContext  = flag.String("context", "", "Kubeconfig context to use")
		endpoint    = flag.String("endpoint", "", "Direct ate-api-server gRPC endpoint (if empty, auto port-forwards)")
		tokenFile   = flag.String("token-file", "", "Path to bearer token for ate-api-server (defaults to minting an ate-client ServiceAccount token)")
		namespace   = flag.String("namespace", "", "Substrate system namespace (defaults to ATE_NAMESPACE or ate-system)")
		atespace    = flag.String("atespace", "", "Initial atespace filter (empty = all atespaces)")
		viewFlag    = flag.String("view", "actors", "Initial view: actors, templates, pools, workers")
		refresh     = flag.Duration("refresh", 2*time.Second, "Refresh interval for control-plane resources")
		demo        = flag.Bool("demo", false, "Run with built-in synthetic Substrate data (no cluster required)")
		showVersion = flag.Bool("version", false, "Print version and exit")
	)
	flag.Parse()

	if *showVersion {
		fmt.Printf("ate9s %s\n", version)
		return
	}

	// Suppress client-go klog output so reflector/watch errors never corrupt the TUI.
	klog.SetLogger(logr.Discard())
	klog.SetOutput(io.Discard)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var ds client.DataSource
	if *demo {
		ds = client.NewDemoDataSource()
	} else {
		var err error
		ds, err = client.NewLiveDataSource(ctx, client.Config{
			Kubeconfig: *kubeconfig,
			Context:    *k8sContext,
			Endpoint:   *endpoint,
			TokenFile:  *tokenFile,
			Namespace:  *namespace,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "ate9s: %v\n", err)
			fmt.Fprintf(os.Stderr, "Tip: run `ate9s --demo` to preview the TUI without a cluster.\n")
			os.Exit(1)
		}
	}
	defer ds.Close()

	m := tui.NewModel(ctx, ds, tui.Options{
		InitialView:     parseInitialView(*viewFlag),
		InitialAtespace: *atespace,
		RefreshInterval: *refresh,
	})

	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "ate9s: %v\n", err)
		os.Exit(1)
	}
}

func parseInitialView(v string) tui.ViewKind {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "templates", "template", "actortemplates", "at":
		return tui.ViewActorTemplates
	case "pools", "pool", "workerpools", "wp":
		return tui.ViewWorkerPools
	case "workers", "worker", "wk":
		return tui.ViewWorkers
	default:
		return tui.ViewActors
	}
}
