package tui

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/table"
	ateapipb "go.ate.dev/substrate/api/ateapi/v1"
	atev1 "go.ate.dev/substrate/api/infra/k8s/ate/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/duration"
	"sigs.k8s.io/yaml"
)

func formatProtoAge(ts *timestamppb.Timestamp, now time.Time) string {
	if ts == nil || !ts.IsValid() {
		return "-"
	}
	d := now.Sub(ts.AsTime())
	if d < 0 {
		d = 0
	}
	return duration.HumanDuration(d)
}

func formatKubeAge(t metav1.Time, now time.Time) string {
	if t.IsZero() {
		return "-"
	}
	d := now.Sub(t.Time)
	if d < 0 {
		d = 0
	}
	return duration.HumanDuration(d)
}

func shortActorState(s ateapipb.ActorState) string {
	name := strings.TrimPrefix(s.String(), "ACTOR_STATE_")
	if name == "" || name == "UNSPECIFIED" {
		return "UNKNOWN"
	}
	return name
}

func shortWorkerState(s ateapipb.WorkerState) string {
	name := strings.TrimPrefix(s.String(), "WORKER_STATE_")
	if name == "" || name == "UNSPECIFIED" {
		return "UNKNOWN"
	}
	return name
}

func formatCPU(millicores int64) string {
	if millicores <= 0 {
		return "0"
	}
	if millicores%1000 == 0 {
		return fmt.Sprintf("%d", millicores/1000)
	}
	return fmt.Sprintf("%dm", millicores)
}

func formatMemory(bytes int64) string {
	if bytes <= 0 {
		return "0"
	}
	const (
		ki = 1 << 10
		mi = 1 << 20
		gi = 1 << 30
	)
	switch {
	case bytes >= gi && bytes%gi == 0:
		return fmt.Sprintf("%dGi", bytes/gi)
	case bytes >= gi:
		return fmt.Sprintf("%.1fGi", float64(bytes)/float64(gi))
	case bytes >= mi:
		return fmt.Sprintf("%dMi", bytes/mi)
	case bytes >= ki:
		return fmt.Sprintf("%dKi", bytes/ki)
	default:
		return fmt.Sprintf("%dB", bytes)
	}
}

func workerCPUColumn(w *ateapipb.Worker) string {
	capVal := w.GetStatus().GetCapacity().GetCpuMillicores()
	if capVal <= 0 {
		return "-"
	}
	allocVal := w.GetStatus().GetAllocated().GetCpuMillicores()
	return formatCPU(allocVal) + "/" + formatCPU(capVal)
}

func workerMemoryColumn(w *ateapipb.Worker) string {
	capVal := w.GetStatus().GetCapacity().GetMemoryBytes()
	if capVal <= 0 {
		return "-"
	}
	allocVal := w.GetStatus().GetAllocated().GetMemoryBytes()
	return formatMemory(allocVal) + "/" + formatMemory(capVal)
}

func workerSandboxClasses(w *ateapipb.Worker) string {
	classes := w.GetStatus().GetSandboxClasses()
	if len(classes) == 0 {
		return "-"
	}
	names := make([]string, 0, len(classes))
	for _, sc := range classes {
		if n := sc.GetSandboxClass(); n != "" {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return "-"
	}
	return strings.Join(names, ",")
}

func sortedActors(in []*ateapipb.Actor) []*ateapipb.Actor {
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b *ateapipb.Actor) int {
		if c := cmp.Compare(a.GetMetadata().GetAtespace(), b.GetMetadata().GetAtespace()); c != 0 {
			return c
		}
		if c := cmp.Compare(a.GetMetadata().GetName(), b.GetMetadata().GetName()); c != 0 {
			return c
		}
		return cmp.Compare(a.GetActorTemplate().GetName(), b.GetActorTemplate().GetName())
	})
	return out
}

func sortedActorTemplates(in []*ateapipb.ActorTemplate) []*ateapipb.ActorTemplate {
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b *ateapipb.ActorTemplate) int {
		if c := cmp.Compare(a.GetMetadata().GetAtespace(), b.GetMetadata().GetAtespace()); c != 0 {
			return c
		}
		return cmp.Compare(a.GetMetadata().GetName(), b.GetMetadata().GetName())
	})
	return out
}

func sortedWorkerPools(in []*atev1.WorkerPool) []*atev1.WorkerPool {
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b *atev1.WorkerPool) int {
		if c := cmp.Compare(a.Namespace, b.Namespace); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
	return out
}

func sortedWorkers(in []*ateapipb.Worker) []*ateapipb.Worker {
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b *ateapipb.Worker) int {
		if c := cmp.Compare(a.GetWorkerNamespace(), b.GetWorkerNamespace()); c != 0 {
			return c
		}
		if c := cmp.Compare(a.GetWorkerPool(), b.GetWorkerPool()); c != 0 {
			return c
		}
		return cmp.Compare(a.GetMetadata().GetName(), b.GetMetadata().GetName())
	})
	return out
}

func actorRow(a *ateapipb.Actor, now time.Time) table.Row {
	tmpl := a.GetActorTemplate().GetAtespace() + "/" + a.GetActorTemplate().GetName()
	if tmpl == "/" {
		tmpl = "-"
	}
	pod := "<none>"
	ips := "-"
	if wa := a.GetStatus().GetWorkerAssignment(); wa != nil {
		if wa.GetWorkerPod() != "" {
			pod = wa.GetWorkerNamespace() + "/" + wa.GetWorkerPod()
		}
		if len(wa.GetWorkerPodIps()) > 0 {
			ips = strings.Join(wa.GetWorkerPodIps(), ",")
		}
	}
	return table.Row{
		a.GetMetadata().GetAtespace(),
		a.GetMetadata().GetName(),
		tmpl,
		shortActorState(a.GetStatus().GetState()),
		pod,
		ips,
		fmt.Sprintf("%d", a.GetMetadata().GetVersion()),
		formatProtoAge(a.GetMetadata().GetCreateTime(), now),
	}
}

func actorTemplateRow(t *ateapipb.ActorTemplate, now time.Time) table.Row {
	gss := t.GetStatus().GetGoldenSnapshotStatus()
	goldenTag := gss.GetGoldenTag().GetName()
	if t.GetSnapshotConfig().GetGoldenSnapshotConfig().GetMode() == ateapipb.GoldenSnapshotMode_GOLDEN_SNAPSHOT_MODE_DISABLED {
		goldenTag = "DISABLED"
	} else if goldenTag == "" {
		goldenTag = "PENDING"
	}
	status := "READY"
	if gss.GetErrorMessage() != "" {
		status = "ERROR"
	} else if goldenTag == "PENDING" {
		status = "BUILDING"
	} else if goldenTag == "DISABLED" {
		status = "DISABLED"
	}
	return table.Row{
		t.GetMetadata().GetAtespace(),
		t.GetMetadata().GetName(),
		goldenTag,
		status,
		formatProtoAge(t.GetMetadata().GetCreateTime(), now),
	}
}

func workerPoolRow(p *atev1.WorkerPool, now time.Time) table.Row {
	class := string(p.Spec.DefaultSandboxClass())
	if class == "" {
		class = "-"
	}
	cfgName := p.ResolvedSandboxConfig()
	if cfgName == "" {
		cfgName = "-"
	}
	resolved := "Unknown"
	for _, sc := range p.Status.SandboxClasses {
		for _, cond := range sc.Conditions {
			if cond.Type == atev1.WorkerPoolSandboxClassConditionResolved {
				resolved = string(cond.Status)
				if cond.Status != metav1.ConditionTrue && cond.Reason != "" {
					resolved += " (" + cond.Reason + ")"
				}
			}
		}
	}
	ready := fmt.Sprintf("%d/%d (spec %d)", p.Status.ReadyReplicas, p.Status.Replicas, p.Spec.Replicas)
	return table.Row{
		p.Namespace,
		p.Name,
		class,
		ready,
		cfgName,
		resolved,
		p.Spec.WorkerImage,
		formatKubeAge(p.CreationTimestamp, now),
	}
}

func workerRow(w *ateapipb.Worker, now time.Time) table.Row {
	actors := fmt.Sprintf("%d/%d", w.GetStatus().GetAllocated().GetActors(), w.GetStatus().GetCapacity().GetActors())
	pod := w.GetWorkerNamespace() + "/" + w.GetWorkerPod()
	if pod == "/" {
		pod = "-"
	}
	class := workerSandboxClasses(w)
	return table.Row{
		w.GetMetadata().GetName(),
		w.GetWorkerPool(),
		class,
		shortWorkerState(w.GetStatus().GetState()),
		actors,
		workerCPUColumn(w),
		workerMemoryColumn(w),
		pod,
		formatProtoAge(w.GetMetadata().GetCreateTime(), now),
	}
}

func rowMatchesFilter(row table.Row, filter string) bool {
	if filter == "" {
		return true
	}
	needle := strings.ToLower(filter)
	for _, cell := range row {
		if strings.Contains(strings.ToLower(cell), needle) {
			return true
		}
	}
	return false
}

func protoToYAML(msg proto.Message) (string, error) {
	b, err := (protojson.MarshalOptions{
		EmitUnpopulated: false,
		UseProtoNames:   false,
	}).Marshal(msg)
	if err != nil {
		return "", err
	}
	yb, err := yaml.JSONToYAML(b)
	if err != nil {
		return "", err
	}
	return string(yb), nil
}

func objectToYAML(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	yb, err := yaml.JSONToYAML(b)
	if err != nil {
		return "", err
	}
	return string(yb), nil
}
