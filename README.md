# Orbit

**Turn the machines on your local network into one cloud.**

> [!WARNING]
> Orbit is in **early development** and is **not production-ready**. The master process only serves on a first start, the worker does not start its work, and discovery is not wired in. See [Status](#status) for exactly what exists today.

---

## Overview

Most homes, labs and small offices have several capable machines sitting on the same network: a desktop, a couple of laptops, an old server, maybe a few single-board computers. Each one is managed on its own, and their combined compute mostly sits idle.

Orbit is an open-source, Go-based **local network cloud and distributed worker manager**. It aims to connect those machines and let you manage them as a single computing environment: see which machines are available, what they can contribute, and coordinate work across them, all from one CLI.

## Vision

Managing many machines on a LAN should feel like managing one cloud:

- **Zero-config discovery**: machines running Orbit find each other on the local network automatically.
- **One registry**: a single place that knows every node, its identity, its resources and its health.
- **One interface**: a CLI that works the same whether you have two machines or twenty.
- **Shared compute**: eventually, schedule work onto whichever worker has capacity.

Orbit is built incrementally. Each stage is kept small and solid before the next one starts.

## Roles

Every machine runs the Orbit daemon (`orbitd`) in one of two roles.

| Role | Responsibility |
|---|---|
| **Master** | Discovers worker machines, keeps the node registry, and coordinates operations across the cluster. |
| **Worker** | Contributes compute resources and communicates with the master. |

Users interact with their local daemon through the `orbit` CLI. The daemon does the long-running work: discovery, networking, node management and the other background services.

Today the CLI only prints help. `orbitd master` brings up a store and an HTTP server on the first start. `orbitd worker` accepts the role and then waits. It does not register or store anything yet.

## Architecture

```mermaid
flowchart LR
    user([User]) --> cli["orbit CLI"]

    subgraph local["This machine"]
        cli -- "not connected yet" --> daemon["orbitd"]
        daemon --> store[("~/.orbit/role.json")]
        daemon --> http["HTTP :random"]
    end

    subgraph lan["Local network"]
        master["orbitd master"]
        w1["orbitd worker"]
        master -. "mDNS helpers exist, not called" .-> w1
    end

    daemon -. "is one of" .-> lan
```

The repository is a **modular monolith**: one Go module, two binaries, and shared packages under `internal/`.

```mermaid
flowchart TB
    orbit["cmd/orbit"] --> cli["internal/cli"]
    orbitd["cmd/orbitd"] --> logger["internal/logger"]
    orbitd --> err["internal/error"]
    orbitd --> master["internal/daemon/master"]
    cli --> logger
    master --> store["internal/store"]
    master --> http["routes and controllers"]
    http --> utils["internal/utils"]
    store --> types["internal/types"]
    mdns["master/mdns and worker/mdns"] -.->|"not called from startup"| master
```

## Status

Checked against the tree on 28 Nov 2026. "Partial" means the code is in the repo and does not yet meet the behavior described.

| Area | Status |
|---|---|
| Shared structured logger (`log/slog`; console / file / both; levels; timestamps; source file:line; per-OS log path) | ✅ Implemented |
| CLI root command (Cobra) with `--log-level`, `--log-output`, `--log-file` | ✅ Implemented |
| Daemon error handling (warn and continue, or fatal shutdown with exit 1) | ✅ Implemented |
| `orbitd` process: root context, logger, SIGINT/SIGTERM, `master` or `worker` argument | ✅ Implemented |
| JSON store file (`~/.orbit/master.json` or `worker.json`), UUID, random name, mutex, save on mutation | 🟡 Partial |
| Master HTTP server on a random port, with shutdown | 🟡 Partial |
| Master routes: `POST /node`, `GET /health-check`, `GET /master` | 🟡 Partial |
| mDNS browse and register for `_orbit._tcp` | 🟡 Partial |
| Reload of an existing store on the next start | 🛠 Not built |
| Worker startup (store, advertise, find the master) | 🛠 Not built |
| CLI ↔ daemon communication and node commands | 🛠 Not built |
| Worker heartbeats and failure detection | 🛠 Not built |
| Resource reporting (CPU, memory, disk) | 🛠 Not built |
| Workload scheduling | 🛠 Not built |
| Tests and CI | 🛠 Not built |

### What a first `orbitd master` actually does

1. Opens the slog logger to the console and to the orbitd log file.
2. Starts the fatal-error loop. Error code 3 cancels the process. Codes 1 and 2 are logged and ignored.
3. If `~/.orbit/master.json` is missing or empty, creates it, mints a UUID, picks a random name, and starts an HTTP server on port `:0`.
4. The listen port is written back onto the store.
5. The process then waits for SIGINT, SIGTERM, or a fatal error.

Routes on that server, with no path prefix:

| Method | Path | Behavior |
|---|---|---|
| `POST` | `/node` | Decodes a node JSON body, appends it to the master payload, and writes the file. |
| `GET` | `/health-check` | Returns success. This is process liveness, not a worker heartbeat. |
| `GET` | `/master` | Returns id, role, name, ip, and port. The node list is left off. |

Node JSON fields are `id`, `name`, `ip`, `port`, `cpu`, `memory`, `storage`, and optional `metadata`. Nothing fills `cpu`, `memory`, or `storage`.

### What is in the tree and not running

- `internal/daemon/master/mdns.Discover` browses `_orbit._tcp` on `local.` for 10 seconds and logs each instance. It does not update the registry, and `master.Start` does not call it.
- `internal/daemon/worker/mdns.RegisterNode` would advertise the same service. Nothing calls it. The TXT record is empty.
- `STORE.AddMasterInfoForWorker` can save the master's id, name, ip, and port on a worker store. Nothing calls it.
- `orbitd worker` logs the role and waits. It does not create `~/.orbit/worker.json`.

### Known holes

- A **second** `orbitd master` sees a non-empty store file and returns without loading it and without listening. The process stays up and serves nothing.
- `save()` writes the JSON file in place. It is not an atomic replace.
- The node's IP is never set.
- `master.Start` does not wait on the HTTP server's `WaitGroup`, so process exit can race server shutdown.
- There are no tests.

## Technology stack

| Purpose | Choice | Status |
|---|---|---|
| Language | Go 1.27 | ✅ In use |
| CLI framework | [`spf13/cobra`](https://github.com/spf13/cobra) | ✅ In use |
| Logging | `log/slog` (standard library) | ✅ In use |
| HTTP routing | [`go-chi/chi/v5`](https://github.com/go-chi/chi) | ✅ In use |
| Node identity | [`google/uuid`](https://github.com/google/uuid) | ✅ In use |
| Random node name | [`moby` namesgenerator](https://github.com/moby/moby) | ✅ In use |
| LAN discovery | [`grandcat/zeroconf`](https://github.com/grandcat/zeroconf) | 🟡 Compiled in, not called from startup |
| Persistence | JSON files under `~/.orbit` (no database) | 🟡 In use on first master start |

The standard library is preferred wherever it is sufficient.

## Repository structure

```text
orbit/
├── cmd/
│   ├── orbit/                 # CLI binary
│   └── orbitd/                # Daemon binary (master and worker)
├── internal/
│   ├── cli/                   # Cobra root command and log flags
│   ├── logger/                # Shared slog logger and default log paths
│   ├── error/                 # Daemon error codes and fatal shutdown
│   ├── store/                 # ~/.orbit/<role>.json read and STORE init
│   ├── types/                 # Node, store, and HTTP response types
│   ├── utils/                 # Random-port HTTP server and JSON responses
│   └── daemon/
│       ├── master/            # master.Start, HTTP routes, mDNS browse
│       └── worker/mdns/       # mDNS register (not called yet)
├── Dockerfile          # Linux Go workspace image
├── docker-compose.yml  # Mounts this repo into that workspace
├── go.mod
└── README.md
```

## Getting started

### Requirements

- **Docker** (Compose v2) for the Linux workspace below, **or**
- Go **1.27.3** or newer on the host (see `go.mod`) if you build natively

Orbit uses Linux features (namespaces, cgroups, mDNS). On macOS or Windows, use the container so you are compiling and running on Linux while still editing files on the host.

### Linux development container

The Compose service `linux` is a Debian Bookworm image with Go 1.27.4, git, make, networking tools, and Avahi. The repo is bind-mounted at `/workspace`, so host edits are visible immediately. Module and build caches live in named volumes so `go` does not re-download on every start. The container runs privileged so later namespace and cgroup work can run inside it.

From the repository root:

```sh
docker compose up -d --build
docker compose exec linux bash
```

You should land in `/workspace` inside the container. Then build and run as usual:

```sh
go build -o bin/orbit  ./cmd/orbit
go build -o bin/orbitd ./cmd/orbitd

./bin/orbit --help
./bin/orbitd worker   # or: ./bin/orbitd master
```

Useful follow-ups:

| Command | What it does |
|---|---|
| `docker compose exec linux bash` | Open another shell in the already-running workspace |
| `docker compose logs -f linux` | Follow container stdout |
| `docker compose down` | Stop the workspace (named Go caches are kept) |
| `docker compose down -v` | Stop and delete the Go module/build cache volumes |
| `docker compose up -d --build` | Rebuild the image after `Dockerfile` changes |

The first `up --build` pulls the Go image and installs packages; later starts reuse the built image. If `go` commands fail with a missing toolchain, confirm you are inside the container (`cat /etc/os-release` should report Debian) and not a host shell without Go.

### Build (host or container)

The two binaries build independently:

```sh
go build -o bin/orbit  ./cmd/orbit
go build -o bin/orbitd ./cmd/orbitd
```

### Run the CLI

```sh
./bin/orbit --help
```

No node commands exist yet. The root command prints help and accepts the global logging flags:

| Flag | Default | Description |
|---|---|---|
| `--log-level` | `warn` | `debug`, `info`, `warn` or `error` |
| `--log-output` | `console` | `console` (stderr), `file` or `both` |
| `--log-file` | per-OS default (below) | Log file used when output is `file` or `both` |

```sh
./bin/orbit --log-level debug --log-output both
```

### Run the daemon

The role argument is required:

```sh
./bin/orbitd master
./bin/orbitd worker
```

On a first master start, watch the log for `http server listening` and the chosen port. A later start does not listen until store reload exists. The worker accepts the role and waits.

Stop either process with `Ctrl+C` or `kill <pid>` (SIGINT/SIGTERM). It logs the shutdown and exits. A fatal daemon error exits 1.

### Store files

| Role | Path |
|---|---|
| Master | `~/.orbit/master.json` |
| Worker | `~/.orbit/worker.json` |

The directory is created as `0700`. The first empty file is created as `0600`. Later saves use `0644`.

### Log files

Log lines are plain text with a timestamp, level and source location:

```text
time=2026-11-11T12:29:52.510+05:30 level=INFO source=orbitd/main.go:45 msg="orbitd started" pid=67464
```

`orbitd` always logs at info to the console and to its log file. The CLI flags above apply to `orbit`, not to `orbitd`.

Default log file locations (`<name>` is `orbit` or `orbitd`):

| OS | Path |
|---|---|
| macOS | `~/Library/Logs/Orbit/<name>.log` |
| Linux | `$XDG_STATE_HOME/orbit/<name>.log` (default `~/.local/state/orbit/<name>.log`) |
| Windows | `%LocalAppData%\Orbit\logs\<name>.log` |

### Development checks

```sh
gofmt -l .
go vet ./...
go test ./...
```

`go test ./...` currently has no tests to run.

## Roadmap

1. **Foundation**: repository layout, shared logger, CLI root, daemon entry, fatal-error shutdown. *(done)*
2. **Daemon core**: finish the JSON store so a restart loads the same identity and still serves; make writes atomic; set the node IP. *(in progress — this is the next slice)*
3. **Master API**: keep `POST /node`, `GET /health-check`, and `GET /master`, and have a worker call them. *(routes exist; only a fresh master serves them)*
4. **Discovery**: call the mDNS browse and register paths from startup, persist peers, and detect leave. *(helpers exist; not called)*
5. **CLI ↔ daemon**: local communication between the CLI and the daemon on the same machine, plus the first real commands (for example status).
6. **Membership**: worker registration with the master, heartbeats, and health tracking.
7. **Node management**: CLI commands to list, inspect, and manage nodes.
8. **Workloads**: scheduling work onto workers.

The order and scope may change as the project evolves.

## Contributing

Contribution guidelines will be added once the core architecture settles. Until then, feel free to open an issue to discuss ideas or report problems.

## License

To be decided.
