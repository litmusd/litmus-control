# litmus-controller

Local HTTP and SSE gateway for any service implementing [Engine v1](proto/litmus/engine/v1/engine.proto). Build and test with Go 1.27.5 on Linux; no other checkout, Minecraft installation or code generator is needed.

```sh
go test -race ./...
go build -o bin/litmus-controller ./cmd/litmus-controller
```

## Connect to an engine

Set `LITMUS_ENGINE_SOCKET` to a running engine's Unix socket in a private directory. Supply `LITMUS_CONTROLLER_TOKEN` for that connection and a different `LITMUS_API_TOKEN` for HTTP bearer auth. This process never needs a Minecraft token. Run `./bin/litmus-controller`. HTTP defaults to `127.0.0.1:8080` (`LITMUS_CONTROLLER_ADDR` overrides). Keep this plaintext API local. Stop with SIGINT or SIGTERM.

The gateway authenticates before starting HTTP. It uses the engine's single controller connection and exits on disconnect; there is no automatic reconnection or replay.

## Go client instead of HTTP

Import `git.tryst.online/potato/litmus-controller/client` and `git.tryst.online/potato/litmus-controller/client/pb` from your own Go module. For a local checkout use `go mod edit -replace=git.tryst.online/potato/litmus-controller=/absolute/path/to/checkout` and `go mod tidy` after importing. Try `go run ./examples/info` with the engine socket and controller token **instead of** starting the gateway.

Share one `client.Dial` connection across calls, check `Done()` for disconnect and `Close()` when finished. Use `Subscribe` before `Start`; a slow subscriber's channel closes. Pass the exact `Target` from the observation that motivated your decision, including generation and control epoch. On conflict read fresh state; a local timeout does not cancel an admitted operation. `Cancel` needs the original execution ID.

## HTTP

See the [OpenAPI contract](docs/openapi.yaml) for payloads and SSE framing. This project owns HTTP v1. Keep changes additive; introduce a new path version for incompatible behavior. Product tags `vX.Y.Z` release a Linux x86-64 binary archive and the API specification.

`GET /healthz` is public and checks the Go process only. All other routes require `Authorization: Bearer <LITMUS_API_TOKEN>`. Request bodies are JSON, up to 16 KiB. Paths below are relative to `/api/v1`.

| Method | Path | Result |
| --- | --- | --- |
| GET | `/engine` | Engine version, workers, bot count, capabilities |
| GET | `/bots` | Attached bots |
| POST | `/bots` | `201` bot; supply `name`, `position:{x,y,z}`, optional `dimension`, `yaw`, `pitch` |
| GET | `/bots/:id` | Status, `current_operation` progress and `last_result` (latest terminal status only) |
| DELETE | `/bots/:id` | `204` after server removal and actor retirement |
| POST | `/bots/:id/respawn` | `202` requested for a dead bot; wait for fresh `alive:true` |
| GET | `/bots/:id/observation` | Physical state and personally visible entities, not the world mirror |
| POST | `/bots/:id/operations` | `202` admission and actor-local `execution_id`, not completion |
| DELETE | `/bots/:id/operations/:execId` | Cancel this execution only |
| GET | `/events` | Live SSE, optional `?bot_id=1` |

Subscribe before issuing operations. Events: `operation.finished` (succeeded, failed or cancelled), `operation.interrupted`, `reflex.started`, `reflex.finished`. Successful scan events include a bounded summary of sightings, not current visibility. Notifications are best effort; slow consumers can miss events or be disconnected. No operation history. Correlate by **both** bot and execution ID within the bot's lifetime. The manual HTTP handlers obtain current actor/epoch internally; future asynchronous callers should use their original observation's `Target` with the typed Go client.

Example in a disposable world with safe ground at y=60 (replace `1` with the returned ID):

```sh
api=http://127.0.0.1:8080/api/v1
call() { curl -sS -H "Authorization: Bearer $LITMUS_API_TOKEN" "$@"; }
call -N "$api/events"   # separate terminal
call "$api/bots" --json '{"name":"Alice","position":{"x":0.5,"y":61,"z":0.5},"pitch":52}'
call "$api/bots/1/observation"
call "$api/bots/1/operations" --json '{"type":"wait","params":{"ticks":40}}'
call "$api/bots/1"
call -X DELETE "$api/bots/1"
```

Operation bodies (one active operation per bot):

```json
{"type":"wait","params":{"ticks":40}}
{"type":"scan","params":{"mode":"ground"}}
{"type":"look_at","params":{"x":0.5,"y":61,"z":5.5}}
{"type":"move_to","params":{"x":0,"y":61,"z":4,"allow_water":false}}
```

Wait uses 1–1200 simulated ticks. Scan modes: `ground`, `horizon`, `surroundings`. Movement targets an integer feet cell with visible support and known clearance. Water defaults off. A new bot may have `observed:false`; wait for its first observation before using `alive` or commanding it. Errors: `400` malformed request, `401` missing/wrong bearer, `404` unknown bot, `409` not ready/busy/stale/mismatched execution, `422` admission rejection, `502` upstream failure.

## Verification and bindings

```sh
go test -race ./...
go vet ./...
go build -o bin/litmus-controller ./cmd/litmus-controller
```

Bindings are checked in. To regenerate from the [local snapshot](proto/README.md), install protoc 33.5 and put `protoc-gen-go` v1.36.10 on PATH:

```sh
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.10
PATH="$(go env GOPATH)/bin:$PATH" ./scripts/generate.sh
```

See [the live verification note](docs/stage_1.md).
