# ate9s

A `k9s`-style real-time Terminal User Interface (TUI) for [Agent Substrate](https://github.com/agent-substrate/substrate).

Inspect **Actors**, **ActorTemplates**, **WorkerPools**, and **Workers** live from your terminal with instant Kubernetes `WorkerPool` watch updates, `:` command navigation, `/` filtering, and a built-in YAML viewer.

---

## Installation

### Option 1: Download a pre-built binary (Recommended)

Grab the latest release archive for your OS/architecture from [GitHub Releases](https://github.com/spichen/ate9s/releases/latest):

#### macOS (Apple Silicon)
```bash
VERSION=$(curl -s https://api.github.com/repos/spichen/ate9s/releases/latest | grep '"tag_name"' | cut -d '"' -f 4)
curl -sSL "https://github.com/spichen/ate9s/releases/download/${VERSION}/ate9s_${VERSION#v}_darwin_arm64.tar.gz" | tar -xz
sudo mv ate9s /usr/local/bin/
```

#### macOS (Intel)
```bash
VERSION=$(curl -s https://api.github.com/repos/spichen/ate9s/releases/latest | grep '"tag_name"' | cut -d '"' -f 4)
curl -sSL "https://github.com/spichen/ate9s/releases/download/${VERSION}/ate9s_${VERSION#v}_darwin_amd64.tar.gz" | tar -xz
sudo mv ate9s /usr/local/bin/
```

#### Linux (amd64 / arm64)
```bash
ARCH=amd64 # or arm64
VERSION=$(curl -s https://api.github.com/repos/spichen/ate9s/releases/latest | grep '"tag_name"' | cut -d '"' -f 4)
curl -sSL "https://github.com/spichen/ate9s/releases/download/${VERSION}/ate9s_${VERSION#v}_linux_${ARCH}.tar.gz" | tar -xz
sudo mv ate9s /usr/local/bin/
```

### Option 2: Install with Go

Requires Go 1.27+:

```bash
go install github.com/spichen/ate9s@latest
```

### Option 3: Build from source

```bash
git clone https://github.com/spichen/ate9s.git
cd ate9s
go build -o bin/ate9s .
```

---

## Usage

### Connect to your cluster

By default, `ate9s` reads your active kubeconfig (`~/.kube/config` or `$KUBECONFIG`), watches `WorkerPool` CRDs directly via Kubernetes, discovers Substrate's `ClusterTrustBundle`, mints an `ate-client` ServiceAccount bearer token, and automatically port-forwards to `ate-system/api:443`:

```bash
ate9s
```

### Common examples

```bash
# Preview the TUI without a cluster using synthetic real-time data
ate9s --demo

# Start directly on WorkerPools or ActorTemplates
ate9s --view pools
ate9s --view templates

# Scope to a specific atespace
ate9s --atespace prod

# Use a specific kubeconfig context or direct gRPC endpoint
ate9s --context gke_my-project_us-central1_substrate
ate9s --endpoint localhost:8443 --token-file ./token.txt

# Change control-plane refresh interval (default 2s)
ate9s --refresh 1s
```

### Flags

| Flag | Default | Description |
|---|---|---|
| `--kubeconfig` | `~/.kube/config` | Path to kubeconfig file |
| `--context` | current context | Kubeconfig context to use |
| `--endpoint` | *(auto port-forward)* | Direct `ate-api-server` gRPC endpoint |
| `--token-file` | *(mint SA token)* | Path to bearer token file |
| `--namespace` | `ate-system` | Substrate system namespace (or `ATE_NAMESPACE`) |
| `--atespace` | *(all)* | Initial atespace filter |
| `--view` | `actors` | Initial view: `actors`, `templates`, `pools`, `workers` |
| `--refresh` | `2s` | Control-plane polling interval |
| `--demo` | `false` | Run with built-in synthetic data |
| `--version` | `false` | Print version and exit |

---

## Keybindings & Commands

| Key | Action |
|---|---|
| `1` / `2` / `3` / `4` | Switch between **Actors**, **ActorTemplates**, **WorkerPools**, and **Workers** |
| `Tab` / `Shift+Tab` | Cycle resource views |
| `↑` / `↓` or `j` / `k` | Navigate table rows |
| `Enter` or `y` | Inspect selected resource as YAML (`Esc` / `q` to close) |
| `/` | Live substring filter across all columns (`Esc` to clear) |
| `:` | Open `k9s`-style command bar |
| `a` | Cycle active atespace filter |
| `r` | Force immediate refresh |
| `?` | Toggle help overlay |
| `q` / `Ctrl+C` | Quit |

### Command bar (`:`)

- `:actors` / `:ac` — Actors view
- `:templates` / `:at` — ActorTemplates view
- `:pools` / `:wp` — WorkerPools view
- `:workers` / `:wk` — Workers view
- `:atespace <name>` / `:as all` — Filter by atespace (or reset to all)
- `:q` / `:quit` — Quit

---

## Releasing a New Version

Tag a commit with `vX.Y.Z` and push (or run the **Release** workflow manually from the GitHub Actions tab):

```bash
git tag v0.1.0
git push origin v0.1.0
```

GitHub Actions automatically runs tests, cross-compiles binaries for macOS, Linux, and Windows, generates `checksums.txt`, and publishes a GitHub Release.
