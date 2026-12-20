# Orbit routes

Every route the master and worker daemons serve, and who calls it.
Written from `main` at `24ea056` plus uncommitted changes (2026-12-20).

> **The master does not start with the current code.** The new `DELETE` route is registered without a leading `/`, so chi panics. See [Delete node](#delete-node-new-not-working-yet).

## Overview

```mermaid
flowchart LR
  cli["orbit CLI"] -- "Unix socket<br/>~/.orbit/master.sock" --> M["orbitd master"]
  M -- "POST /master<br/>POST /node<br/>PUT /update<br/>GET /worker/ping" --> W["orbitd worker"]
  W -- "PUT /node<br/>POST /node<br/>GET /master/ping" --> M
  W -. "mDNS _orbit._tcp" .-> M
```

| Server | Transport | Address | Router |
|---|---|---|---|
| Master, for the CLI | HTTP over Unix socket | `~/.orbit/master.sock` | [`MasterCliWorkerRouter`](internal/daemon/master/routes/master.routes.go#L33) |
| Master, for workers | HTTP over TCP | all interfaces, port saved in `~/.orbit/master.json` | [`MasterWorkerRouter`](internal/daemon/master/routes/master.routes.go#L21) |
| Worker, for the master | HTTP over TCP | all interfaces, port saved in `~/.orbit/worker.json` | [`WorkerMaster`](internal/daemon/worker/routes/worker_master.routes.go#L12) |
| Worker, for the CLI | **none yet** | | [`InitWorkerCLI`](internal/daemon/worker/cli/worker.cli.go) is empty |

The TCP port is random on first start. A restart reuses it, or takes a new random one if it is busy.
No route has authentication, so any machine that can reach the port can call it.

Every reply has this shape:

```json
{ "success": true, "message": "...", "data": {}, "error": "..." }
```

## CLI → master (Unix socket)

| Method and path | CLI command | What it does | `data` | Status codes |
|---|---|---|---|---|
| `GET /master` | `orbit status` | Master's own details, including the node list as a JSON string in `payload` | store info | 200 |
| `GET /nodes` | `orbit nodes list` | All saved nodes | `{ "nodes": [...] }` | 200, 500 |
| `GET /nodes/{nodeID}?id=` | `orbit nodes get <id>` | One node | node | 200, 404, 500 |
| `PUT /nodes/{nodeID}?id=` | `orbit nodes update <id>` | Edits a node on the worker, then on the master | node | 200, 400, 404, 500, 502 |
| `POST /nodes/` | `orbit nodes discover` | Browses mDNS, pairs with workers, returns the new ones. Takes about 12 s | `[node, ...]` | 200, 201, 500 |
| `DELETE /nodes/{nodeID}?id=` | **none yet** | Meant to remove a node. **Not working yet**, see below | none | meant: 200, 206, 404, 500 |

Notes:

- The handlers read the node ID from `?id=`, not from the path. The CLI sends both. Without `?id=`, `GET /nodes/{nodeID}` returns the whole list.
- `get` and `update` call `GET /nodes` first, to turn a short ID into the full one.
- `PUT` body: any of `name`, `totalCPU`, `totalMemory`, `totalStorage`, `metadata`. Other fields are rejected with 400. Each total must be at least 1 and at most the node's capacity.
- `PUT` returns 502 if the worker does not accept the edit. The master then saves nothing.
- `POST /nodes/` returns 200 when it finds new nodes and 201 when it finds none. The `message` text is wrong in both cases; the CLI ignores it.

### Delete node (new, not working yet)

The route calls [`DeleteNode`](internal/daemon/master/controllers/master_cli.controller.go#L244) → [`STORE.DeleteNode`](internal/types/store.go#L524) → [`NODE.Delete`](internal/types/node.go#L76).

| # | Problem | Effect | How it was checked |
|---|---|---|---|
| 1 | The pattern is `"nodes/{nodeID}"`, without the leading `/` ([routes](internal/daemon/master/routes/master.routes.go#L42)) | `orbitd master` exits at startup with `chi: routing pattern must begin with '/'` | Run |
| 2 | `STORE.DeleteNode` holds `s.mu.Lock()` and then calls `MasterPayload()`, which takes `s.mu.RLock()` | The request hangs, and so does every later request that reads the store | Run, on a copy with problem 1 fixed |
| 3 | `NODE.Delete` calls `DELETE /delete` on the worker, which the worker does not serve | The worker would answer 404 | Read from code |
| 4 | Nothing removes the node from the master's store | The 206 reply says the node was deleted on the master, but it stays saved | Read from code |

The intended replies, once it runs:

- 200: the worker answered `201`.
- 206: the worker answered anything else.
- 404: no node has this ID.
- 500: the worker could not be reached, or the store could not be read.

## Master → worker (TCP)

| Method and path | When the master calls it | Body | Success | Timeout |
|---|---|---|---|---|
| `POST /master` | Pairing, after mDNS finds the worker ([`AddNode`](internal/daemon/master/workers/client.go#L52)) | `{ id, name, ip, port }` of the master | 201 + the worker's node | 5 s |
| `POST /node` | Master restart, once per saved worker ([`reconcileNode`](internal/daemon/master/workers/reconcile.go#L24)) | same as above | 201 | 10 s |
| `PUT /update` | `orbit nodes update` ([`sendNodeUpdate`](internal/types/store.go#L420)) | `{ name, totalCPU, totalMemory, totalStorage, metadata }` | 200 + node | 5 s |
| `GET /worker/ping` | Every 5 s per worker | none | 200 | 2 s |
| `DELETE /delete` | Delete node. **Never sent yet, and the worker has no such route** | none | 201 | 5 s |

- `POST /master` and `POST /node` use the same handler, `SaveMasterInfo`. It saves the master, marks it `ONLINE`, stops mDNS and starts pinging the master. The master sends an empty `ip`, so the worker takes it from the connection.
- `PUT /update` overwrites all five fields, so the body must be complete. Errors: 400 bad JSON, 500 save failed.

## Worker → master (TCP)

| Method and path | When the worker calls it | Body | Success | Timeout |
|---|---|---|---|---|
| `PUT /node` | Worker restart with a saved master ([`RetryWithMaster`](internal/daemon/worker/master/reconcile.go#L48)) | the worker's node | 200 + node | 10 s |
| `POST /node` | Only if `PUT /node` returned 404 | the worker's node | 201 + node ID | 10 s |
| `GET /master/ping` | Every 5 s | none | 200 | 2 s |

- `PUT /node` replaces the saved node with the same `id`. The master takes the IP from the connection and sets `ONLINE`. Errors: 400, 404, 500.
- `POST /node` appends the node without checking for a duplicate, and sets `ONLINE`. Errors: 400.

The master also serves `GET /master` over TCP (master details without the node list). Nothing in the code calls it.

## Flows

### Pairing

```mermaid
sequenceDiagram
  participant C as orbit CLI
  participant M as master
  participant W as worker
  C->>M: POST /nodes/ (socket)
  Note over M: a first start browses mDNS without the CLI
  W-->>M: mDNS _orbit._tcp (ip, port)
  M->>W: POST /master
  W-->>M: 201 {node}
  Note over M,W: both sides start pinging every 5 s
  M-->>C: new nodes
```

A worker advertises for 60 s after it starts, or until a master contacts it.

### Node edit

```mermaid
sequenceDiagram
  participant C as orbit CLI
  participant M as master
  participant W as worker
  C->>M: PUT /nodes/{id}?id= (socket)
  M->>W: PUT /update
  alt worker answers 200
    W-->>M: node
    M->>M: save
    M-->>C: 200 node
  else no answer or other status
    M-->>C: 502, nothing saved
  end
```

### Restarts

```mermaid
sequenceDiagram
  participant M as master
  participant W as worker
  Note over M: master restarts
  M->>W: POST /node
  W-->>M: 201
  Note over W: worker restarts
  W->>M: PUT /node
  alt master knows the node
    M-->>W: 200
  else 404
    W->>M: POST /node
    M-->>W: 201
  end
```

## Known gaps

- **Fallback `POST /node` saves the wrong IP** (found by reading the code, not run). The worker's node holds the placeholder `127.0.0.1`. `PUT /node` replaces it with the connection's IP, but [`SaveNode`](internal/daemon/master/controllers/master_worker.controller.go#L38) does not. So a node added through the 404 fallback is saved and pinged at `127.0.0.1`.
- **No worker CLI.** `orbit` only dials `master.sock`. [`worker_cli.controller.go`](internal/daemon/worker/controllers/worker_cli.controller.go) declares `UpdateWorker`, `KillWorker`, `DeleteWorker` and `ShutDownWorker`, with no implementation or routes.
- **Nodes still can't be removed.** See [Delete node](#delete-node-new-not-working-yet).
