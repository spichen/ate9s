# ate9s

A `k9s`-style real-time Terminal User Interface (TUI) for **Agent Substrate**, built with Go and [Bubble Tea](https://github.com/charmbracelet/bubbletea).

## Features

- **4 live resource views**:
  - `[1]` **Actors** (from `ate-api-server` gRPC)
  - `[2]` **ActorTemplates** (from `ate-api-server` gRPC)
  - `[3]` **WorkerPools** (from Kubernetes CRDs with a live `SharedInformer` watch)
  - `[4]` **Workers** (from `ate-api-server` gRPC)
- **`k9s`-style navigation**:
  - `:` command bar (`:actors`, `:templates`/`:at`, `:pools`/`:wp`, `:workers`/`:wk`, `:atespace <name>`/`:as all`, `:q`)
  - `/` live substring filter across all visible columns
  - `a` cycle atespace filter
  - `Enter` / `y` inspect full resource YAML in a scrollable viewport
  - `r` force immediate refresh, `?` help overlay, `q` / `Ctrl+C` quit
- **Zero-config cluster connection**:
  - Automatically loads your kubeconfig, discovers Substrate's `ClusterTrustBundle`, mints & auto-refreshes an `ate-client` ServiceAccount bearer token, and port-forwards to `ate-system/api:443` when `--endpoint` is omitted.
- **Built-in `--demo` mode** to preview the TUI without a live cluster.

## Quick Start

```bash
# Preview with synthetic real-time data (no cluster required)
go run . --demo

# Connect to your current kubeconfig context
go run .

# Start directly on WorkerPools or ActorTemplates
go run . --view pools
go run . --view templates --atespace prod

# Build standalone binary
go build -o bin/ate9s .
```

## Flags

| Flag | Default | Description |
|---|---|---|
| `--kubeconfig` | `~/.kube/config` | Path to kubeconfig file |
| `--context` | current context | Kubeconfig context to use |
| `--endpoint` | *(auto port-forward)* | Direct `ate-api-server` gRPC endpoint |
| `--token-file` | *(mint SA token)* | Path to bearer token file |
| `--namespace` | `ate-system` | Substrate system namespace (or `ATE_NAMESPACE`) |
| `--atespace` | *(all)* | Initial atespace filter |
| `--view` | `actors` | Initial view (`actors`, `templates`, `pools`, `workers`) |
| `--refresh` | `2s` | Control-plane refresh interval |
| `--demo` | `false` | Run with synthetic in-memory data |

## Local Substrate Dependency

`go.mod` uses a local `replace go.ate.dev/substrate => ...` pointing to your local Substrate checkout. Update that path if you move the Substrate repository.
