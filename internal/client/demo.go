package client

import (
	"context"
	"sync/atomic"
	"time"

	ateapipb "go.ate.dev/substrate/api/ateapi/v1"
	atev1 "go.ate.dev/substrate/api/infra/k8s/ate/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// DemoDataSource serves realistic synthetic Substrate resources so the TUI can
// be explored without a live cluster.
type DemoDataSource struct {
	tick atomic.Int64
}

func NewDemoDataSource() *DemoDataSource {
	return &DemoDataSource{}
}

func (d *DemoDataSource) Info() ClusterInfo {
	return ClusterInfo{
		Context:  "kind-substrate-demo",
		Endpoint: "demo://in-memory",
		Demo:     true,
	}
}

func (d *DemoDataSource) Close() {}

func (d *DemoDataSource) WatchWorkerPools(ctx context.Context) <-chan struct{} {
	ch := make(chan struct{})
	go func() {
		<-ctx.Done()
		close(ch)
	}()
	return ch
}

func (d *DemoDataSource) FetchSnapshot(_ context.Context, atespace string) Snapshot {
	n := d.tick.Add(1)
	now := time.Now()

	// Animate one actor toggling between RESUMING and RUNNING to showcase live updates.
	liveState := ateapipb.ActorState_ACTOR_STATE_RUNNING
	if n%3 == 0 {
		liveState = ateapipb.ActorState_ACTOR_STATE_RESUMING
	}

	allActors := []*ateapipb.Actor{
		{
			Metadata: &ateapipb.ResourceMetadata{
				Atespace:   "prod",
				Name:       "coding-agent-01",
				Version:    42 + n,
				CreateTime: timestamppb.New(now.Add(-4 * time.Hour)),
			},
			ActorTemplate: &ateapipb.ObjectRef{Atespace: "prod", Name: "claude-sandbox"},
			Status: &ateapipb.ActorStatus{
				State: liveState,
				WorkerAssignment: &ateapipb.WorkerAssignment{
					WorkerNamespace: "ate-workers",
					WorkerPod:       "gvisor-pool-7d9f8c-abc12",
					WorkerPodIps:    []string{"10.244.1.18"},
				},
			},
		},
		{
			Metadata: &ateapipb.ResourceMetadata{
				Atespace:   "prod",
				Name:       "coding-agent-02",
				Version:    17,
				CreateTime: timestamppb.New(now.Add(-90 * time.Minute)),
			},
			ActorTemplate: &ateapipb.ObjectRef{Atespace: "prod", Name: "claude-sandbox"},
			Status: &ateapipb.ActorStatus{
				State: ateapipb.ActorState_ACTOR_STATE_SUSPENDED,
			},
		},
		{
			Metadata: &ateapipb.ResourceMetadata{
				Atespace:   "prod",
				Name:       "research-bot-07",
				Version:    9,
				CreateTime: timestamppb.New(now.Add(-22 * time.Minute)),
			},
			ActorTemplate: &ateapipb.ObjectRef{Atespace: "prod", Name: "python-microvm"},
			Status: &ateapipb.ActorStatus{
				State: ateapipb.ActorState_ACTOR_STATE_RUNNING,
				WorkerAssignment: &ateapipb.WorkerAssignment{
					WorkerNamespace: "ate-workers",
					WorkerPod:       "microvm-pool-5c4b2d-xyz90",
					WorkerPodIps:    []string{"10.244.2.41"},
				},
			},
		},
		{
			Metadata: &ateapipb.ResourceMetadata{
				Atespace:   "staging",
				Name:       "eval-runner-04",
				Version:    3,
				CreateTime: timestamppb.New(now.Add(-6 * time.Minute)),
			},
			ActorTemplate: &ateapipb.ObjectRef{Atespace: "staging", Name: "node-runner"},
			Status: &ateapipb.ActorStatus{
				State: ateapipb.ActorState_ACTOR_STATE_CRASHED,
			},
		},
	}

	allTemplates := []*ateapipb.ActorTemplate{
		{
			Metadata: &ateapipb.ResourceMetadata{
				Atespace:   "prod",
				Name:       "claude-sandbox",
				CreateTime: timestamppb.New(now.Add(-48 * time.Hour)),
			},
			Status: &ateapipb.ActorTemplateStatus{
				GoldenSnapshotStatus: &ateapipb.GoldenSnapshotStatus{
					GoldenTag: &ateapipb.ObjectRef{Atespace: "prod", Name: "golden-claude-v4"},
				},
			},
		},
		{
			Metadata: &ateapipb.ResourceMetadata{
				Atespace:   "prod",
				Name:       "python-microvm",
				CreateTime: timestamppb.New(now.Add(-12 * time.Hour)),
			},
			Status: &ateapipb.ActorTemplateStatus{
				GoldenSnapshotStatus: &ateapipb.GoldenSnapshotStatus{
					GoldenTag: &ateapipb.ObjectRef{Atespace: "prod", Name: "golden-py312-v2"},
				},
			},
		},
		{
			Metadata: &ateapipb.ResourceMetadata{
				Atespace:   "staging",
				Name:       "node-runner",
				CreateTime: timestamppb.New(now.Add(-3 * time.Hour)),
			},
			SnapshotConfig: &ateapipb.SnapshotConfig{
				GoldenSnapshotConfig: &ateapipb.GoldenSnapshotConfig{
					Mode: ateapipb.GoldenSnapshotMode_GOLDEN_SNAPSHOT_MODE_DISABLED,
				},
			},
			Status: &ateapipb.ActorTemplateStatus{
				GoldenSnapshotStatus: &ateapipb.GoldenSnapshotStatus{
					ErrorMessage: "golden snapshot disabled by config",
				},
			},
		},
	}

	workers := []*ateapipb.Worker{
		{
			Metadata:        &ateapipb.ResourceMetadata{Name: "wkr-gvisor-01", CreateTime: timestamppb.New(now.Add(-24 * time.Hour))},
			WorkerNamespace: "ate-workers",
			WorkerPool:      "gvisor-pool",
			WorkerPod:       "gvisor-pool-7d9f8c-abc12",
			Status: &ateapipb.WorkerStatus{
				State: ateapipb.WorkerState_WORKER_STATE_ACTIVE,
				SandboxClasses: []*ateapipb.WorkerSandboxClass{
					{SandboxClass: "gvisor"},
				},
				Allocated: &ateapipb.WorkerResources{
					Actors:        3,
					CpuMillicores: 1500,
					MemoryBytes:   3 << 30,
				},
				Capacity: &ateapipb.WorkerResources{
					Actors:        10,
					CpuMillicores: 4000,
					MemoryBytes:   16 << 30,
				},
			},
		},
		{
			Metadata:        &ateapipb.ResourceMetadata{Name: "wkr-microvm-01", CreateTime: timestamppb.New(now.Add(-10 * time.Hour))},
			WorkerNamespace: "ate-workers",
			WorkerPool:      "microvm-pool",
			WorkerPod:       "microvm-pool-5c4b2d-xyz90",
			Status: &ateapipb.WorkerStatus{
				State: ateapipb.WorkerState_WORKER_STATE_ACTIVE,
				SandboxClasses: []*ateapipb.WorkerSandboxClass{
					{SandboxClass: "microvm"},
				},
				Allocated: &ateapipb.WorkerResources{
					Actors:        1,
					CpuMillicores: 2000,
					MemoryBytes:   4 << 30,
				},
				Capacity: &ateapipb.WorkerResources{
					Actors:        4,
					CpuMillicores: 8000,
					MemoryBytes:   32 << 30,
				},
			},
		},
	}

	pools := []*atev1.WorkerPool{
		{
			TypeMeta: metav1.TypeMeta{APIVersion: "ate.dev/v1", Kind: "WorkerPool"},
			ObjectMeta: metav1.ObjectMeta{
				Namespace:         "ate-workers",
				Name:              "gvisor-pool",
				CreationTimestamp: metav1.NewTime(now.Add(-72 * time.Hour)),
			},
			Spec: atev1.WorkerPoolSpec{
				Replicas:    5,
				WorkerImage: "gcr.io/substrate/ateworker-gvisor:latest",
				SandboxClasses: []atev1.WorkerPoolSandboxClass{
					{Name: atev1.SandboxClass("gvisor")},
				},
			},
			Status: atev1.WorkerPoolStatus{
				Replicas:      5,
				ReadyReplicas: 5,
				SandboxClasses: []atev1.WorkerPoolSandboxClassStatus{
					{
						Name:      atev1.SandboxClass("gvisor"),
						ConfigRef: &atev1.SandboxConfigReference{Name: "gvisor-default-v1"},
						Conditions: []metav1.Condition{
							{Type: atev1.WorkerPoolSandboxClassConditionResolved, Status: metav1.ConditionTrue, Reason: atev1.WorkerPoolReasonResolved},
						},
					},
				},
			},
		},
		{
			TypeMeta: metav1.TypeMeta{APIVersion: "ate.dev/v1", Kind: "WorkerPool"},
			ObjectMeta: metav1.ObjectMeta{
				Namespace:         "ate-workers",
				Name:              "microvm-pool",
				CreationTimestamp: metav1.NewTime(now.Add(-18 * time.Hour)),
			},
			Spec: atev1.WorkerPoolSpec{
				Replicas:    3,
				WorkerImage: "gcr.io/substrate/ateworker-microvm:latest",
				SandboxClasses: []atev1.WorkerPoolSandboxClass{
					{Name: atev1.SandboxClass("microvm")},
				},
			},
			Status: atev1.WorkerPoolStatus{
				Replicas:      3,
				ReadyReplicas: 2,
				SandboxClasses: []atev1.WorkerPoolSandboxClassStatus{
					{
						Name:      atev1.SandboxClass("microvm"),
						ConfigRef: &atev1.SandboxConfigReference{Name: "microvm-kvm-v1"},
						Conditions: []metav1.Condition{
							{Type: atev1.WorkerPoolSandboxClassConditionResolved, Status: metav1.ConditionTrue, Reason: atev1.WorkerPoolReasonResolved},
						},
					},
				},
			},
		},
	}

	var actors []*ateapipb.Actor
	for _, a := range allActors {
		if atespace == "" || a.GetMetadata().GetAtespace() == atespace {
			actors = append(actors, a)
		}
	}
	var templates []*ateapipb.ActorTemplate
	for _, t := range allTemplates {
		if atespace == "" || t.GetMetadata().GetAtespace() == atespace {
			templates = append(templates, t)
		}
	}

	return Snapshot{
		Actors:         actors,
		ActorTemplates: templates,
		Workers:        workers,
		WorkerPools:    pools,
		Atespaces:      []string{"prod", "staging"},
		FetchedAt:      now,
	}
}
