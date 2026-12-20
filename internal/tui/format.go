package tui

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/table"
	"go.ate.dev/substrate/pkg/api/v1alpha1"
	"go.ate.dev/substrate/pkg/proto/ateapipb"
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

func resourceLimit(res *ateapipb.Resources, name string) string {
	for _, limit := range res.GetLimits() {
		if limit.GetName() == name {
			return limit.GetQuantity()
		}
	}
	return ""
}

func workerResourceColumn(w *ateapipb.Worker, name string) string {
	capVal := resourceLimit(w.GetStatus().GetCapacity().GetResources(), name)
	if capVal == "" {
		return "-"
	}
	allocVal := resourceLimit(w.GetStatus().GetAllocated().GetResources(), name)
	if allocVal == "" {
		allocVal = "0"
	}
	return allocVal + "/" + capVal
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

func sortedWorkerPools(in []*v1alpha1.WorkerPool) []*v1alpha1.WorkerPool {
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b *v1alpha1.WorkerPool) int {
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

func workerPoolRow(p *v1alpha1.WorkerPool, now time.Time) table.Row {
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
			if cond.Type == v1alpha1.WorkerPoolSandboxClassConditionResolved {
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
	class := w.GetSandboxClass()
	if class == "" {
		class = "-"
	}
	return table.Row{
		w.GetMetadata().GetName(),
		w.GetWorkerPool(),
		class,
		shortWorkerState(w.GetStatus().GetState()),
		actors,
		workerResourceColumn(w, "cpu"),
		workerResourceColumn(w, "memory"),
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
