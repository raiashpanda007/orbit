# Orbit routes

Every route the master and worker daemons serve, and who calls it.
Written from `main` at `24ea056` plus uncommitted changes (2026-12-20). The delete routes were updated from `d40fdf7` (2026-12-24). The worker CLI routes were added from `97e23be` plus uncommitted changes (2026-12-25).

## Overview

```mermaid
flowchart LR
  cli["orbit CLI"] -- "Unix socket<br/>~/.orbit/master.sock" --> M["orbitd master"]
  cli -- "Unix socket<br/>~/.orbit/worker.sock" --> W
  M -- "POST /master<br/>POST /node<br/>PUT /update<br/>GET /worker/ping" --> W["orbitd worker"]
  W -- "PUT /node<br/>POST /node<br/>GET /master/ping" --> M
  W -. "mDNS _orbit._tcp" .-> M
```

| Server | Transport | Address | Router |
|---|---|---|---|
| Master, for the CLI | HTTP over Unix socket | `~/.orbit/master.sock` | [`MasterCliWorkerRouter`](internal/daemon/master/routes/master.routes.go#L29) |
| Master, for workers | HTTP over TCP | all interfaces, port saved in `~/.orbit/master.json` | [`MasterWorkerRouter`](internal/daemon/master/routes/master.routes.go#L17) |
| Worker, for the master | HTTP over TCP | all interfaces, port saved in `~/.orbit/worker.json` | [`WorkerMaster`](internal/daemon/worker/routes/worker_master.routes.go#L9) |
| Worker, for the CLI | HTTP over Unix socket | `~/.orbit/worker.sock` | [`WorkerCli`](internal/daemon/worker/routes/worker_cli.routes.go#L11) |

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
| `POST /nodes/{nodeID}/kill?id=` | `orbit nodes kill <id>` | Stops the worker (its `PATCH /kill`). The node and the worker's data stay | none | 200, 404, 500 |
| `DELETE /nodes/{nodeID}?id=` | `orbit nodes delete <id>` | Wipes and stops the worker. The node stays in the master's store, see [below](#delete-node) | none | 200, 206, 404, 500 |

Notes:

- The handlers read the node ID from `?id=`, not from the path. The CLI sends both. Without `?id=`, `GET /nodes/{nodeID}` returns the whole list.
- `get`, `update`, `kill` and `delete` call `GET /nodes` first, to turn a short ID into the full one.
- `PUT` body: any of `name`, `totalCPU`, `totalMemory`, `totalStorage`, `metadata`. Other fields are rejected with 400. Each total must be at least 1 and at most the node's capacity.
- `PUT` returns 502 if the worker does not accept the edit. The master then saves nothing.
- `POST /nodes/` returns 200 when it finds new nodes and 201 when it finds none. The `message` text is wrong in both cases; the CLI ignores it.

### Delete node

The route calls [`DeleteNode`](internal/daemon/master/controllers/master_cli.controller.go#L235) → [`STORE.DeleteNode`](internal/types/store.go#L524) → [`NODE.Delete`](internal/types/node.go#L76) → the worker's `DELETE /delete`.

The worker is wiped and stopped, but two problems are left on the master:

| # | Problem | Effect | How it was checked |
|---|---|---|---|
| 1 | Nothing removes the node from the master's store | A deleted node stays in `orbit nodes list` and goes `OFFLINE`; the 206 message says it was deleted on the master, but it wasn't | Run |
| 2 | `STORE.DeleteNode` holds the store lock while it waits for the worker | With an unreachable worker, other requests that read the store wait up to 5 s | Run |

The replies:

- 200: the worker answered `201`.
- 206: the worker answered anything else. The CLI reports this as an error.
- 404: no node has this ID.
- 500: the worker could not be reached, or the store could not be read.

## CLI → worker (Unix socket)

| Method and path | CLI command | What it does | `data` | Status codes |
|---|---|---|---|---|
| `GET /node` | `orbit worker status` (and before `kill`, `shutdown`, `delete`) | This worker's node (port from the running server) and its saved master | `{ node, master }` | 200, 500 |
| `PUT /node` | `orbit worker update` | Saves the edit on the worker, then sends the whole node to the master's `PUT /node` | node | 200, 206, 400, 500 |
| `POST /node/kill` | `orbit worker kill` | Replies, then stops the daemon. Data is kept. Will also kill workloads once they exist | none | 200 |
| `POST /node/shutdown` | `orbit worker shutdown` | Replies, then stops the daemon. Data is kept | none | 200 |
| `DELETE /node` | `orbit worker delete` | Calls the master's `DELETE /node?id=`, removes `~/.orbit`, replies, then stops the daemon | none | 200, 206, 500 |

- `PUT /node` body: same fields and rules as the master's `PUT /nodes/{nodeID}`. Not paired: 200 and the master is skipped. Master not reached: 206, and the edit stays on the worker.
- `DELETE /node` returns 206 when the master didn't confirm. **The master has no `DELETE /node` route yet**, so a paired worker always gets 206 today (the master answers 405).
- Kill, shutdown and delete flush the reply before they cancel the root context.

## Master → worker (TCP)

| Method and path | When the master calls it | Body | Success | Timeout |
|---|---|---|---|---|
| `POST /master` | Pairing, after mDNS finds the worker ([`AddNode`](internal/daemon/master/workers/client.go#L45)) | `{ id, name, ip, port }` of the master | 201 + the worker's node | 5 s |
| `POST /node` | Master restart, once per saved worker ([`reconcileNode`](internal/daemon/master/workers/reconcile.go#L24)) | same as above | 201 | 10 s |
| `PUT /update` | `orbit nodes update` ([`sendNodeUpdate`](internal/types/store.go#L420)) | `{ name, totalCPU, totalMemory, totalStorage, metadata }` | 200 + node | 5 s |
| `GET /worker/ping` | Every 5 s per worker | none | 200 | 2 s |
| `DELETE /delete` | `orbit nodes delete` ([`NODE.Delete`](internal/types/node.go#L76)). The worker removes `~/.orbit`, replies and stops | none | 201 | 5 s |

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

- **Fallback `POST /node` saves the wrong IP** (found by reading the code, not run). The worker's node holds the placeholder `127.0.0.1`. `PUT /node` replaces it with the connection's IP, but [`SaveNode`](internal/daemon/master/controllers/master_worker.controller.go#L30) does not. So a node added through the 404 fallback is saved and pinged at `127.0.0.1`.
- **`orbit worker delete` can't remove the node from the master.** The master has no route for it. It needs one that drops the node without calling the worker back (`STORE.MasterDeleteWorkerNode` calls `DELETE /delete` on the worker).
- **A deleted node stays in the master's store.** See [Delete node](#delete-node).
