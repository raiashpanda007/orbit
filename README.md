# Orbit

**Turn the machines on your local network into one cloud.**

> [!WARNING]
> Orbit is in **early development** and is **not production-ready**. A master and its workers can find each other over mDNS, pair, find each other again after a restart, and ping each other every 5 seconds. Each side saves the other's status (`ONLINE`, `NO_RESP`, `OFFLINE`, `UNKNOWN`). The `orbit` CLI can show, update, delete and discover nodes on the master. There are no workloads yet. See [Status](#status) for exactly what exists today.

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

Today the CLI talks to the **master** or the **worker** on the same machine (see [Run the CLI](#run-the-cli)). The daemons do the rest:
- `orbitd worker` advertises itself over mDNS.
- `orbitd master` finds it and pairs with it.
- After a restart, each side reloads its saved store, serves on its saved port (or a new one if that port is taken) and tells the other side where it is now.
- Once paired, each side pings the other every 5 seconds.

## Architecture

```mermaid
flowchart LR
    user([User]) --> cli["orbit CLI"]

    subgraph local["This machine"]
        cli -- "Unix socket (master only)" --> daemon["orbitd"]
        daemon --> store[("~/.orbit/role.json")]
        daemon --> http["HTTP on saved or random port"]
    end

    subgraph lan["Local network"]
        master["orbitd master"]
        w1["orbitd worker"]
        w1 -- "mDNS advertise _orbit._tcp" --> master
        master -- "HTTP: pair, reconcile" --> w1
        w1 -- "HTTP: PUT /node after restart" --> master
        master -- "GET /worker/ping every 5s" --> w1
        w1 -- "GET /master/ping every 5s" --> master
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
    orbitd --> worker["internal/daemon/worker"]
    cli --> logger
    master --> store["internal/store"]
    worker --> store
    store --> routes["master and worker routes + controllers"]
    store --> reconcile["master/workers and worker/master reconcile"]
    routes --> utils["internal/utils"]
    store --> types["internal/types"]
    master --> mdnsB["master/mdns: browse"]
    worker --> mdnsR["worker/mdns: register"]
    master --> ping["utils: ping loop"]
    worker --> ping
    store -- "ping channel: CREATE / UPDATE" --> ping
```

## Status

Checked against the tree on 3 Dec 2026. "Partial" means the code is in the repo and does not yet meet the behavior described.

| Area | Status |
|---|---|
| Shared structured logger (`log/slog`; console / file / both; levels; timestamps; source file:line; per-OS log path) | ✅ Implemented |
| CLI root command (Cobra) with `--log-level`, `--log-output`, `--log-file` | ✅ Implemented |
| Daemon error handling (warn and continue, or fatal shutdown with exit 1) | ✅ Implemented |
| `orbitd` process: root context, logger, SIGINT/SIGTERM, `master` or `worker` argument | ✅ Implemented |
| JSON store file (`~/.orbit/master.json` or `worker.json`), UUID, random name, mutex, save on mutation | ✅ Implemented |
| Store reload on restart (same identity, saved port, random-port fallback if the port is taken) | ✅ Implemented (master and worker) |
| mDNS: worker advertises `_orbit._tcp`; master browses for it | 🟡 Partial (master browses for 10 s on its first start only, not on a restart; Go mDNS stalls on macOS) |
| Pairing: master sends its info to the worker, worker replies with its node, master saves it (a known id is updated, a new id is added) | ✅ Implemented |
| Reconcile after a master restart (master pushes its new details to every saved worker, marks each `ONLINE` / `NO_RESP`) | ✅ Implemented |
| Reconcile after a worker restart (worker sends its node to the saved master, marks the master `ONLINE` / `NO_RESP`) | ✅ Implemented |
| Ongoing health checks / heartbeats | 🟡 Partial (master and worker ping each other every 5 s; a failing device is saved as `OFFLINE`, but `NO_RESP` and recovery to `ONLINE` from pings aren't sent yet; deleting a node stops its pings) |
| CLI ↔ daemon: `orbit status` and `orbit nodes list / get / update / kill / delete / discover` over `~/.orbit/master.sock`; `orbit worker status / update / kill / shutdown / delete` over `~/.orbit/worker.sock` | 🟡 Partial (`orbit worker delete` can't remove the node from the master yet) |
| Resource reporting (CPU, memory, disk) | 🟡 Partial (fixed placeholder values) |
| Workload scheduling | 🛠 Not built |
| End-to-end tests of the basic flow (`make e2e`) | ✅ Implemented (pairing, `orbit nodes discover` and `orbit nodes delete`) |
| Unit tests and CI | 🛠 Not built |

### How it works today

**First start (no store file)**
1. `orbitd` opens the logger and starts the error loop. Code 3 shuts the daemon down; codes 1 and 2 are logged and ignored.
2. `InitStore` creates `~/.orbit/<role>.json` with a new UUID and a random name, starts the role's HTTP server on a random port, and saves the port.
   - A worker also saves its own node: placeholder IP `127.0.0.1`, 1 CPU, 1 GiB memory, 1 GiB storage, and an empty master entry.
3. Both roles start their ping loop (see [Health pings](#health-pings)).
4. **Master:** browses mDNS for `_orbit._tcp` for 10 seconds. This happens on a first start only.
   **Worker:** advertises `_orbit._tcp` on its port until a master contacts it.

**Pairing (mDNS handshake)**
1. The master finds the worker over mDNS and calls `POST /master` on it with its own id, name and port.
2. The worker saves the master's info, using the IP the request came from, and marks the master `ONLINE`. It stops advertising and replies `201` with its node. It starts pinging the master.
3. The master takes the IP and port it reached the worker on, and checks the node's id:
   - **Known id:** it updates the saved node (`UpdateNode`), and the ping loop moves that worker's pinger to the new address.
   - **New id:** it adds the node (`AddNodes`) and starts pinging it.
   - The paired node is saved as `ONLINE`, since it just replied.

```mermaid
sequenceDiagram
  participant M as master (Discover)
  participant W as worker
  participant S as master store
  participant P as master ping loop
  W-->>M: mDNS _orbit._tcp (ip, port)
  M->>W: POST /master {id, name, port}
  W-->>M: 201 {node}
  M->>S: UpdateNode(node)
  alt id already saved
    S-->>P: UPDATE (new ip/port)
  else ErrNodeNotFound
    M->>S: AddNodes(node)
    S-->>P: CREATE
  end
```

**Master restart**
1. It reloads `master.json`, sets every saved node to `UNKNOWN` (the saved statuses are stale), and serves on the saved port. If that port is taken, it logs `SAVED PORT IN USE, MOVING TO RANDOM PORT`, moves to a random port and saves it.
2. It calls `POST /node` on every saved worker with its current id, name and port, so workers learn its new port. Workers are contacted in parallel with a 10 s timeout each.
3. Each node is saved as `ONLINE` (replied `201`) or `NO_RESP` (no answer); the pings decide `OFFLINE` later. A worker that doesn't answer never stops the master.
4. Each worker that answered is handed to the ping loop.
5. **No mDNS discovery on a restart.** If the master and a worker both restarted on new ports, they won't find each other until discovery is run again (`orbit nodes discover`).

**Worker restart**
1. It reloads `worker.json`, sets the saved master (if any) to `UNKNOWN`, and serves on the saved port, with the same random-port fallback.
2. If it has a saved master, it hands the master to its ping loop first, so the master is pinged even if it's down right now.
3. It calls `PUT /node` on the master with its node and current port.
   - The master updates the node, and its ping loop moves that worker's pinger to the new port.
   - If the master doesn't know the node (`404`), it falls back to `POST /node`.
   - It saves the master as `ONLINE` or `NO_RESP` depending on whether the master answered.
   - A master that's down is only a warning; the worker keeps running.
4. It advertises over mDNS again. A restarted master doesn't browse, so this only matters for a master on its first start.

### Health pings

Each daemon runs one ping loop (`utils.ProcessPingMessages`), started before its store loads.

1. The store and the reconcile code send `CREATE` or `UPDATE` messages on the ping channel:
   - **Master:** `AddNodes` (`CREATE`), `UpdateNode` (`UPDATE`), and the restart reconcile (`CREATE` per worker that answered).
   - **Worker:** saving the master's info on `POST /master` or `POST /node` (`CREATE`), and the restart reconcile (`CREATE`).
2. The loop keeps **one pinger per id**:
   - **New id:** starts a pinger (`PING STARTED`).
   - **Known id, same address:** nothing changes (`PING UNCHANGED`).
   - **Known id, new address:** updates the address under a mutex (`PING UPDATED`). The pinger uses it from its next tick.
   - **`DELETE`:** stops that id's pinger (`PING STOPPED`); an unknown id is ignored. The master sends it when a node is deleted.
3. Each pinger calls `GET /worker/ping` (master → worker) or `GET /master/ping` (worker → master) every 5 seconds, with a 2 s timeout, and logs `PING OK` on `200`.
4. A device that fails 2 pings in a row is sent as `OFFLINE` on the output channel. `ProcessOutputMsgChan` reads it and saves it (`SetNodeStatus` on the master, `SetMasterStatus` on the worker). `NO_RESP` and recovery to `ONLINE` aren't sent yet (retry rework in progress).

```mermaid
sequenceDiagram
  participant S as store / reconcile
  participant L as ProcessPingMessages
  participant P as pinger (one per id)
  participant D as other daemon
  S->>L: CREATE {id, ip, port}
  L->>P: start
  loop every 5s
    P->>D: GET /worker/ping or /master/ping
    D-->>P: 200
    P->>P: log PING OK
  end
  S->>L: UPDATE {id, new ip/port}
  L->>P: set new address (mutex)
  Note over P: next tick uses the new address
```

### HTTP routes

Both servers listen on all interfaces, with no path prefix. Responses use one shape: `{ "success", "message", "data", "error" }`.

**Master**

| Method | Path | Behavior |
|---|---|---|
| `POST` | `/node` | Saves a node (appends it to the node list) as `ONLINE`. `201`. |
| `PUT` | `/node` | Replaces the saved node with the same `id`. The IP comes from the request, and `status` is set to `ONLINE`. `200`; `404` for an unknown id; `400` for a bad body or missing id. |
| `GET` | `/master/ping` | Returns success (`200`). Workers ping it to check the master is alive. |
| `GET` | `/master` | Returns id, role, name, ip and port. The node list is left off. |

**Worker**

| Method | Path | Behavior |
|---|---|---|
| `POST` | `/master` | Pairing. Saves the master's info, marks the master `ONLINE`, stops mDNS, and replies `201` with this worker's node. |
| `POST` | `/node` | Reconcile from a restarted master. Same handler as `/master`. |
| `GET` | `/worker/ping` | Returns success (`200`). The master pings it to check the worker is alive. |

### Store payloads

The store file holds the daemon's `id`, `role`, `name`, `ip` and `networkPort`, plus a JSON `payload`:

| Role | Payload |
|---|---|
| Master | `{ "nodes": [ node, ... ] }` |
| Worker | `{ "node": node, "master": { "id", "name", "ip", "port", "status" } }` |

Node fields: `id`, `name`, `ip`, `port`, `totalCPU`, `usedCPU`, `totalMemory`, `usedMemory`, `totalStorage`, `usedStorage`, optional `metadata`, and `status`.

`status` (node and `master`) is one of:

| Value | Meaning |
|---|---|
| `ONLINE` | Answered the last contact (pairing, reconcile or ping). |
| `NO_RESP` | Missed a contact, not yet declared offline. |
| `OFFLINE` | Failed enough pings in a row to be declared down. Still pinged. |
| `UNKNOWN` | Not checked since the daemon restarted. |

`SetNodeStatus` / `SetMasterStatus` reject any other value. Store files written before this change hold `true`/`false` and no longer load: delete `~/.orbit/*.json`.

### Known holes

- **Discovery is a single 10 s window** on the master's first start only. A worker that starts later isn't found until discovery is run again (`orbit nodes discover`).
- **No discovery on a master restart.** If the master and a worker both restart on new ports while the other is down, they don't find each other again.
- **mDNS on macOS:** Go's `grandcat/zeroconf` stalls on macOS (see `dev/NOTES.md` #4). Run Orbit in the Linux container for now.
- **Ping results are partly saved:** a failing device is saved as `OFFLINE`, but it isn't set back to `ONLINE` by a ping, only by pairing or a reconcile.
- **Deleting a worker wipes its whole `~/.orbit`.** If a master runs under the same user on that machine, its `master.json` and `master.sock` are deleted too.
- **Deleting an unreachable node is slow:** the master waits up to 5 s for the worker, and other requests that need the store wait too.
- **Old duplicates stay:** mDNS pairing now updates a known id instead of appending it. A store saved before this change can still hold the same id twice; `UpdateNode` updates only the first one.
- **Stale address:** if both the master and a worker move ports while the other is down, neither can reach the other.
- **No single-instance lock:** a second daemon of the same role on the same machine moves to a random port and shares the same store file.
- **The master's own IP is never saved.** Workers fill it in from the address the request came from.
- After a worker moves port, its own `node.port` in `worker.json` keeps the old value. The master gets the right port anyway.
- `save()` writes the JSON file in place. It is not an atomic replace.
- `orbitd` does not wait on the HTTP server's `WaitGroup`, so process exit can race server shutdown.
- Only the basic flow is tested (see [End-to-end tests](#end-to-end-tests)). There are no unit tests and no CI.

## Technology stack

| Purpose | Choice | Status |
|---|---|---|
| Language | Go 1.27 | ✅ In use |
| CLI framework | [`spf13/cobra`](https://github.com/spf13/cobra) | ✅ In use |
| Logging | `log/slog` (standard library) | ✅ In use |
| HTTP routing | [`go-chi/chi/v5`](https://github.com/go-chi/chi) | ✅ In use |
| Node identity | [`google/uuid`](https://github.com/google/uuid) | ✅ In use |
| Random node name | [`moby` namesgenerator](https://github.com/moby/moby) | ✅ In use |
| LAN discovery | [`grandcat/zeroconf`](https://github.com/grandcat/zeroconf) | ✅ In use (stalls on macOS) |
| Persistence | JSON files under `~/.orbit` (no database) | ✅ In use |

The standard library is preferred wherever it is sufficient.

## Repository structure

```text
orbit/
├── cmd/
│   ├── orbit/                 # CLI binary
│   └── orbitd/                # Daemon binary (master and worker)
├── internal/
│   ├── cli/                   # Cobra root command and global flags
│   │   ├── commands/          # One file per command: flags, client call, UI
│   │   ├── client/            # Calls the master over its Unix socket
│   │   ├── ui/                # Tables, JSON, messages, colours, sizes
│   │   └── service/           # Daemon side: starts the CLI socket server
│   ├── logger/                # Shared slog logger and default log paths
│   ├── error/                 # Daemon error codes and fatal shutdown
│   ├── store/                 # InitStore: first start and reload of ~/.orbit/<role>.json
│   ├── types/                 # Node, store (payloads, update helpers) and HTTP response types
│   ├── utils/                 # HTTP server on a given/random port, JSON responses, ping loop
│   └── daemon/
│       ├── daemon.go          # Daemon: role, root ctx + cancel, store, log, sysErr; passed everywhere
│       ├── master/
│       │   ├── controllers/   # /node (POST, PUT), /master/ping, /master
│       │   ├── routes/
│       │   ├── mdns/          # 10 s mDNS browse → pair with each worker
│       │   └── workers/       # Pairing client and reconcile after a master restart
│       └── worker/
│           ├── controllers/   # /master and /node: save master info; /worker/ping
│           ├── routes/
│           ├── mdns/          # mDNS advertise until a master is found
│           └── master/        # Reconcile with the master after a worker restart
├── dev/                       # Notes and todo
├── e2e/                       # End-to-end tests, with their own Dockerfile and Compose file
├── Dockerfile          # Linux Go workspace image
├── docker-compose.yml  # Mounts this repo into that workspace
├── Makefile            # make build, make e2e
├── go.mod
└── README.md
```

## Getting started

### Requirements

- **Docker** (Compose v2) for the Linux workspace below, **or**
- Go **1.27.3** or newer on the host (see `go.mod`) if you build natively

Orbit uses Linux features (namespaces, cgroups, mDNS). On macOS or Windows, use the container so you are compiling and running on Linux while still editing files on the host. This matters for discovery: mDNS stalls on macOS.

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

Build both binaries into `bin/`:

```sh
make build
```

Or build them independently:

```sh
go build -o bin/orbit  ./cmd/orbit
go build -o bin/orbitd ./cmd/orbitd
```

### Run the CLI

`orbit status` and `orbit nodes` talk to the `orbitd master` running on the same machine, over `~/.orbit/master.sock`. `orbit worker` talks to the `orbitd worker` on the same machine, over `~/.orbit/worker.sock`.

Every command, flag and exit code is explained in [COMMANDS.md](COMMANDS.md).

| Command | What it does |
|---|---|
| `orbit status` | Shows the master and how many nodes it has, by status |
| `orbit nodes list [--status ONLINE]` | Lists the saved nodes |
| `orbit nodes get <node-id>` | Shows one node in full |
| `orbit nodes update <node-id> [flags]` | Changes a node's name, limits or metadata |
| `orbit nodes kill <node-id> [--yes]` | Stops a node's worker; its data and its place on the master are kept |
| `orbit nodes delete <node-id> [--yes]` | Removes a node from the master, stops its worker and wipes its data |
| `orbit nodes discover` | Looks for new workers on the network (about 12 s) |
| `orbit worker status` | Shows the worker on this machine and the master it is paired with |
| `orbit worker update [flags]` | Changes this worker's name, limits or metadata (same flags as `orbit nodes update`) |
| `orbit worker kill [--yes]` | Stops this worker and everything it runs; its data is kept. Nothing runs on a worker yet, so it's the same as `shutdown` today |
| `orbit worker shutdown [--yes]` | Stops this worker; its data and its place on the master are kept |
| `orbit worker delete [--yes]` | Tells the master to drop this worker, wipes `~/.orbit` on this machine and stops the worker |

`orbit nodes list` shows the first 8 characters of each node's ID, and `<node-id>` accepts any start of an ID that matches one node. `orbit nodes get` and `-o json` show the full ID.

`orbit nodes update` changes only the flags you give. The worker gets the change first; if it doesn't accept it, nothing is saved.

| Flag | Description |
|---|---|
| `--name` | New name |
| `--cpu` | CPU cores Orbit may use |
| `--memory`, `--storage` | Amount Orbit may use: a size such as `512MiB` or `4GiB`, or plain bytes |
| `--metadata` | Comma-separated labels; replaces the whole list, `""` clears it |

```sh
./bin/orbit nodes update <node-id> --name build-box --memory 512MiB --metadata gpu,rack-1
./bin/orbit nodes list -o json | jq '.[].name'
```

`orbit nodes kill` stops the worker's daemon and nothing else, so it rejoins when you start `orbitd` on that machine again. It asks first, like `delete`, because a restart needs that machine; `--yes` (`-y`) skips the question.

`orbit nodes delete` wipes the worker's data, stops it and removes the node from the master. This can't be undone, so it asks first; `--yes` (`-y`) skips the question and is required when there's no terminal, such as in a script. It takes one node at a time.

If the master can't stop the worker (it's down or unreachable, for example), the node is still removed from the master, and the command tells you to finish the job on the worker's machine:

1. Stop `orbitd`.
2. Delete `~/.orbit/worker.json`. A worker that still has it adds itself back to the master when it restarts.

`orbit worker update` saves the change on the worker first, then sends the node to its master. If the master can't be reached, the change stays on the worker and reaches the master when the worker restarts.

`orbit worker delete` wipes all of `~/.orbit`, including a master's data if a master also runs on this machine. The master has no route yet to drop a node on a worker's request, so a paired worker is wiped and stopped, and the command tells you to run `orbit nodes delete <id>` on the master's machine.

Results go to stdout; progress and errors go to stderr, and an error exits 1. Global flags:

| Flag | Default | Description |
|---|---|---|
| `-o`, `--output` | `table` | `table` or `json` |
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

Start the worker first, or within 10 seconds of the master, so the master's discovery window sees it. Log lines to look for:

| Log | Meaning |
|---|---|
| `http server listening` | The server is up; shows the port |
| `DISCOVERED NODE` / `WORKER SAVED` | Master found and paired with a worker |
| `MASTER INFO SAVED` | Worker received the master's details |
| `NODE RECONCILED ... status=ONLINE/NO_RESP` | Master restart: result per saved worker |
| `MASTER RECONCILED` / `MASTER DID NOT ANSWER` | Worker restart: result with the saved master |
| `SAVED PORT IN USE, MOVING TO RANDOM PORT` | Saved port was taken; a new one is saved |

Stop either process with `Ctrl+C` or `kill <pid>` (SIGINT/SIGTERM). It logs the shutdown and exits. A fatal daemon error exits 1.

**Master and worker in one container:** both use `~/.orbit`, so give each its own `HOME`:

```sh
HOME=/tmp/orbit-master ./bin/orbitd master &
HOME=/tmp/orbit-worker ./bin/orbitd worker &
```

### Store files

| Role | Path |
|---|---|
| Master | `~/.orbit/master.json` |
| Worker | `~/.orbit/worker.json` |

The directory is created as `0700`. The first empty file is created as `0600`. Later saves use `0644`. Delete a file to make that role start fresh with a new identity. A worker that's reset this way has to pair again.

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

There are no unit tests yet, and `go test ./...` skips the end-to-end tests below, because they need the `e2e` build tag.

### End-to-end tests

These tests only check the basic flow. They are there to make sure later changes don't break it: the daemons start, the master and workers pair, the master's store keeps the nodes, and the CLI can read them. They are not meant to cover every case. Proper unit tests aren't needed at this stage and can come later.

With Docker running, from the repository root on the host:

```sh
make e2e                        # build, then run every e2e test
make e2e run=TestWorkersPair    # build, then run one test
```

Each test starts real `orbitd` daemons in Docker (1 master and 3 workers), runs the real `orbit` CLI inside the master's container, and removes the containers at the end. The daemons run on Linux, so this also works from macOS.

| Test | What it checks |
|---|---|
| `TestWorkersPair` | The master finds and pairs with all 3 workers, and they show as `ONLINE` |
| `TestDiscoverNewWorkers` | 2 workers added later are unknown until `orbit nodes discover` runs; then all 5 are `ONLINE` |
| `TestDeleteOneWorker` | `orbit nodes delete` removes the node from the master, stops its worker and stops its pings |
| `TestDeleteDeadWorker` | A killed worker's node is still removed, and the CLI says to stop the worker by hand |

To add a test, create a `*_test.go` file in `e2e/` that starts with `//go:build e2e`, and call `startContainer(t)` first.

## Roadmap

1. **Foundation**: repository layout, shared logger, CLI root, daemon entry, fatal-error shutdown. *(done)*
2. **Daemon core**: a JSON store that reloads the same identity and serves on its saved port after a restart. *(done; atomic writes still open)*
3. **Discovery and pairing**: worker advertises over mDNS, master finds and pairs with it. *(done; single 10 s browse window, stalls on macOS)*
4. **Restart reconcile**: master and worker each tell the other their new address after a restart. *(done)*
5. **Health**: periodic pings from the master to workers (and worker to master), up/down tracking, re-advertising when the master is lost. *(next)*
6. **CLI ↔ daemon**: a local-only server in each daemon, plus the first real commands (`orbit status`, `orbit nodes`). *(done for the master and the worker)*
7. **Node management**: removing nodes from the CLI; real resource reporting.
8. **Workloads**: scheduling work onto workers.

The order and scope may change as the project evolves.

## Contributing

Contribution guidelines will be added once the core architecture settles. Until then, feel free to open an issue to discuss ideas or report problems.

## License

Copyright (C) 2026 Ashwin Rai. Licensed under the [GNU Affero General Public License v3.0](LICENSE) (AGPL-3.0).
