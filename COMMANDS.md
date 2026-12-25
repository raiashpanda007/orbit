# Orbit commands

Every command for building, running and using Orbit, with what it does underneath.
Written from `main` at `97e23be` plus uncommitted changes (2026-12-25). For the HTTP routes behind the commands, see [ROUTES.md](ROUTES.md).

Orbit has two binaries:

| Binary | What it is |
|---|---|
| `orbitd` | The daemon. It runs as a **master** or a **worker** and keeps running in the background. |
| `orbit` | The CLI. It talks to the daemon on **the same machine** over a Unix socket and exits. |

## Quick start

```sh
make build                      # builds bin/orbit and bin/orbitd

./bin/orbitd master             # terminal 1, on the master's machine
./bin/orbitd worker             # terminal 2, on a worker's machine (start it within 10 s of the master)

./bin/orbit status              # on the master's machine
./bin/orbit nodes list          # on the master's machine
./bin/orbit worker status       # on a worker's machine
```

Which machine each command runs on:

| Commands | Run on | Talks to |
|---|---|---|
| `orbit status`, `orbit nodes ...` | the master's machine | `orbitd master` over `~/.orbit/master.sock` |
| `orbit worker ...` | a worker's machine | `orbitd worker` over `~/.orbit/worker.sock` |

## Build and test

| Command | What it does |
|---|---|
| `make build` | Builds both binaries into `bin/` (`go build -o bin/ ./cmd/...`). |
| `go build -o bin/orbit ./cmd/orbit` | Builds only the CLI. |
| `go build -o bin/orbitd ./cmd/orbitd` | Builds only the daemon. |
| `make e2e` | Builds, then runs every end-to-end test in Docker (1 master, 3 workers). Needs Docker running. |
| `make e2e run=TestWorkersPair` | Same, for one test. |
| `gofmt -l .` / `go vet ./...` | Format and vet checks. There are no unit tests yet. |
| `docker compose up -d --build` then `docker compose exec linux bash` | Opens the Linux dev container with the repo at `/workspace`. Use it on macOS, where mDNS discovery stalls. |

Go 1.27.3 or newer is needed (see `go.mod`).

## `orbitd`: the daemon

```sh
orbitd master
orbitd worker
```

The role is the only argument. The daemon logs at info level to the console and to its log file (macOS `~/Library/Logs/Orbit/orbitd.log`, Linux `~/.local/state/orbit/orbitd.log`). Stop it with `Ctrl+C` or `kill <pid>`.

### `orbitd master`

- **First start:**
  - Creates `~/.orbit/master.json` with a new ID and a random name, and serves workers on a random TCP port.
  - Opens `~/.orbit/master.sock` for the CLI.
  - Browses mDNS (`_orbit._tcp`) for 10 s and pairs with every worker it finds.
- **Restart:**
  - Reloads `master.json` and serves on the saved port, or on a new random one if that port is taken.
  - Sends its new details to every saved worker and marks each `ONLINE` or `NO_RESP`.
  - Doesn't browse mDNS; use `orbit nodes discover` for that.
- **While running:** pings every worker every 5 s. After repeated failures a worker is saved as `OFFLINE`.

### `orbitd worker`

- **First start:**
  - Creates `~/.orbit/worker.json` with its node: a new ID, a random name, and for now a fixed 1 CPU, 1 GiB memory and 1 GiB storage.
  - Serves the master on a random TCP port and opens `~/.orbit/worker.sock` for the CLI.
  - Advertises over mDNS for 60 s, or until a master pairs with it.
- **Restart:**
  - Reloads `worker.json` and serves on the saved port, or on a new one if it's taken.
  - Sends its node to the saved master (`PUT /node`, or `POST /node` if the master lost it).
  - Advertises over mDNS only if that fails.
- **While running:** pings the master every 5 s.

### Exit and errors

| Case | Result |
|---|---|
| `Ctrl+C` / SIGTERM | Logs the shutdown, exits 0. |
| Stopped by `orbit nodes kill/delete` or `orbit worker kill/shutdown/delete` | Exits 0. |
| Fatal daemon error | Exits 1. |
| Unknown role (`orbitd foo`) | Logs `Invalid role to start daemon`, exits 0. |
| No role (`orbitd`) | **Crashes** with `index out of range` (known bug: `cmd/orbitd/main.go:55` checks `len(os.Args) < 1`, which is never true). |

### Master and worker on one machine

Both daemons keep their data in `~/.orbit`, so give each its own `HOME`. The CLI finds the socket through `HOME` too, so use the same `HOME` as the daemon you want to reach:

```sh
HOME=/tmp/orbit-master ./bin/orbitd master &
HOME=/tmp/orbit-worker ./bin/orbitd worker &

HOME=/tmp/orbit-master ./bin/orbit nodes list
HOME=/tmp/orbit-worker ./bin/orbit worker status
```

With a shared `HOME`, `orbit worker delete` wipes the master's data too.

## `orbit`: the CLI

### Global flags

These work on every command.

| Flag | Default | What it does |
|---|---|---|
| `-o`, `--output` | `table` | Result format: `table` or `json`. |
| `--log-level` | `warn` | `debug`, `info`, `warn` or `error`. `debug` shows each daemon call and how long it took. |
| `--log-output` | `console` | `console` (stderr), `file` or `both`. |
| `--log-file` | macOS `~/Library/Logs/Orbit/orbit.log` | The log file used when `--log-output` is `file` or `both`. |
| `-h`, `--help` | | Help for any command. |

Results go to stdout. Progress messages, prompts and errors go to stderr.

### Exit codes and messages

| Case | Exit | What you see |
|---|---|---|
| Success | 0 | `✓ ...` and the result. |
| Error | 1 | `Error: ...`, and often a `Hint: ...` line. |
| Daemon not running | 1 | `Error: the master daemon isn't running on this machine` (or `worker`), with `Hint: start it with "orbitd master"` (or `"orbitd worker"`). |
| Half done (the daemon did its part, the other side didn't answer) | 0 | A plain message saying what is left to do by hand. Used by `orbit nodes delete`, `orbit worker update` and `orbit worker delete`. |
| A confirm question with no terminal (script, pipe) | 1 | `Error: can't ask for confirmation without a terminal`, `Hint: pass --yes`. |

### Node IDs

`orbit nodes list` shows the first 8 characters of each ID. Every `<node-id>` argument accepts any start of an ID that matches exactly one node. Before acting, the CLI calls `GET /nodes` to turn it into the full ID. If the start matches several nodes, it lists them and asks for more characters. An unknown ID gives `Hint: see the node ids with "orbit nodes list"`.

---

## Master commands

Run these on the master's machine.

### `orbit status`

Shows the master on this machine: name, ID, port, and how many nodes it has by status.

```sh
orbit status
orbit status -o json      # the master's store info plus the full node list
```

Calls `GET /master`.

### `orbit nodes list`

Lists every node the master has saved: short ID, name, status, address, and CPU/memory/storage as used/limit.

```sh
orbit nodes list
orbit nodes list --status ONLINE
orbit nodes list -o json | jq '.[].name'
```

| Flag | What it does |
|---|---|
| `--status` | Shows only nodes with this status: `ONLINE`, `NO_RESP`, `OFFLINE` or `UNKNOWN` (any case). |

Calls `GET /nodes`. Statuses: `ONLINE` answers pings; `NO_RESP` missed a ping; `OFFLINE` missed several or was killed; `UNKNOWN` hasn't been checked since the master restarted.

### `orbit nodes get <node-id>`

Shows one node in full: name, ID, status, address, metadata, and used / limit / capacity for CPU, memory and storage.

```sh
orbit nodes get 8b1e6c52
orbit nodes get 8b1e6c52 -o json
```

Calls `GET /nodes/{id}?id=`.

### `orbit nodes update <node-id> [flags]`

Changes a node's name, limits or metadata. Only the flags you give are changed.

```sh
orbit nodes update 8b1e6c52 --name build-box
orbit nodes update 8b1e6c52 --cpu 2 --memory 4GiB
orbit nodes update 8b1e6c52 --metadata gpu,rack-1
orbit nodes update 8b1e6c52 --metadata ""          # clears the metadata
```

| Flag | What it does |
|---|---|
| `--name` | New name. Can't be empty. |
| `--cpu` | CPU cores Orbit may use (limit). |
| `--memory` | Memory Orbit may use: `512MiB`, `4GiB`, or plain bytes. |
| `--storage` | Storage Orbit may use, same format. |
| `--metadata` | Comma-separated labels. Replaces the whole list; `""` clears it. |

Rules: give at least one flag. Each limit must be at least 1 and at most the machine's capacity.

What happens: master `PUT /nodes/{id}` → the master checks the rules → it sends the edit to the worker (`PUT /update`, 5 s) → only if the worker answers 200, the master saves it. If the worker doesn't accept it, nothing is saved and you get an error (502).

### `orbit nodes kill <node-id> [--yes]`

Stops the node's worker daemon. The worker's data and its place on the master are kept, so it rejoins when you start `orbitd worker` on that machine again.

```sh
orbit nodes kill 8b1e6c52
orbit nodes kill 8b1e6c52 --yes
```

| Flag | What it does |
|---|---|
| `-y`, `--yes` | Don't ask for confirmation. |

What happens: master `POST /nodes/{id}/kill` → the master calls the worker's `PATCH /kill` (5 s) → the worker replies and stops → the master marks the node `OFFLINE` and stops pinging it. If the worker can't be reached, you get an error and nothing changes.

### `orbit nodes delete <node-id> [--yes]`

Removes a node from the master, stops its worker and wipes the worker's data. This can't be undone.

```sh
orbit nodes delete 8b1e6c52
orbit nodes delete 8b1e6c52 --yes
```

| Flag | What it does |
|---|---|
| `-y`, `--yes` | Don't ask for confirmation. Needed in scripts. |

What happens: master `DELETE /nodes/{id}` → the master calls the worker's `DELETE /delete` (5 s) → the worker deletes `~/.orbit`, replies and stops → the master removes the node and stops pinging it.

If the worker can't be reached, the node is still removed from the master. The command then tells you to finish on the worker's machine: stop `orbitd`, then delete `~/.orbit/worker.json`. Otherwise the worker adds itself back when it restarts.

### `orbit nodes discover`

Looks for new workers on the network, pairs with them, and lists only the new ones. Takes about 12 s.

```sh
orbit nodes discover
```

Only workers that are advertising are found. A worker advertises for 60 s after it starts, or until a master pairs with it. Calls `POST /nodes/`, which browses mDNS for 10 s.

---

## Worker commands

Run these on a worker's machine. They act on the worker on this machine, so they take no node ID.

### `orbit worker status`

Shows this worker (name, ID, port, metadata), its resources, and the master it's paired with (name, ID, status, address), or `Not paired yet`.

```sh
orbit worker status
orbit worker status -o json      # { "node": {...}, "master": {...} }
```

```text
Worker
  Name      test-box
  ID        4bdb098b-d4be-43ac-aac7-90745cc4cddb
  Port      50016
  Metadata  gpu, rack-1

Resources
           USED  LIMIT  CAPACITY
  CPU      0     1      1
  Memory   0     1GiB   1GiB
  Storage  0     1GiB   1GiB

Master
  Not paired yet
```

Calls `GET /node`. The worker only knows a placeholder IP for itself, so it shows its port only.

### `orbit worker update [flags]`

Changes this worker's name, limits or metadata. It takes the same flags and rules as `orbit nodes update`, then prints `orbit worker status`.

```sh
orbit worker update --name build-box
orbit worker update --cpu 2 --memory 4GiB
orbit worker update --metadata ""
```

What happens: worker `PUT /node` → the worker checks the rules and saves the edit → it sends its whole node to the master (`PUT /node`, 5 s).

| Case | Result |
|---|---|
| Paired, and the master answers | `✓ Worker updated`; `orbit nodes list` on the master shows the change. |
| Paired, but the master is down | The edit stays on the worker. The master gets it when this worker restarts. You see a message, exit 0. |
| Not paired yet | Saved on the worker only. |

This is the opposite order from `orbit nodes update`, where the worker is changed first.

### `orbit worker kill [--yes]`

Stops this worker and everything it runs. Its data and its place on the master are kept. Nothing runs on a worker yet, so today it does the same as `shutdown`.

```sh
orbit worker kill
orbit worker kill --yes
```

Calls `POST /node/kill`: the worker replies, then stops. The master sees the worker stop answering pings: `NO_RESP`, then `OFFLINE`. Start it again with `orbitd worker`.

### `orbit worker shutdown [--yes]`

Stops this worker. Its data and its place on the master are kept, so it rejoins the master when you start `orbitd worker` again.

```sh
orbit worker shutdown
orbit worker shutdown --yes
```

Calls `POST /node/shutdown`. Until the worker restarts, the master shows it as `NO_RESP`, then `OFFLINE`.

### `orbit worker delete [--yes]`

Removes this worker from its master, wipes `~/.orbit` on this machine and stops the worker. This can't be undone.

```sh
orbit worker delete
orbit worker delete --yes
```

What happens: worker `DELETE /node` → the worker asks the master to drop it (`DELETE /node?id=`, 5 s) → it deletes `~/.orbit` → it replies and stops.

- `~/.orbit` is wiped completely, including a master's data if a master also runs on this machine with the same `HOME`.
- **The master has no route for this yet**, so a paired worker is wiped and stopped, but stays on the master. The command tells you to run `orbit nodes delete <id>` on the master's machine.

Starting `orbitd worker` again afterwards creates a brand-new worker with a new ID.

---

## Other commands

| Command | What it does |
|---|---|
| `orbit` | Prints help. |
| `orbit help [command]` | Help for a command, same as `--help`. |
| `orbit completion bash\|zsh\|fish\|powershell` | Prints a shell completion script (added by the CLI library). Example: `orbit completion zsh > "${fpath[1]}/_orbit"`. |
