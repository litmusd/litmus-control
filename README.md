# litmus-controller

Local Go/Gin controller for `litmus-engine`. This stage exposes the Rust actor API; no LLM, persistence, event replay or automatic reconnection. One authenticated Go controller per engine. Go never connects to Minecraft directly.

## Start in order

Use sibling checkouts of `litmus-mods`, `litmus-proto`, `litmus-engine` and `litmus-controller`. Supply three independent, nonempty secrets via the environment: `LITMUS_AUTH_TOKEN` for Minecraft ↔ Rust, `LITMUS_CONTROLLER_TOKEN` for Rust ↔ Go, `LITMUS_API_TOKEN` for HTTP bearer auth. Use paths in a private directory. Do not run the preview against the same server.

1. Start a SHM-enabled `litmus-server` with `LITMUS_SOCKET_PATH` and `LITMUS_AUTH_TOKEN` set. Wait for its socket.
2. In `litmus-engine`, set `LITMUS_AUTH_TOKEN` and `LITMUS_CONTROLLER_TOKEN`. Set `LITMUS_ENGINE_SOCKET` to a **different, unused** socket path. Run:

   ```sh
   cargo run --locked --release --bin litmus-engine -- \
     --socket "$LITMUS_SOCKET_PATH" --controller-socket "$LITMUS_ENGINE_SOCKET"
   ```

   Wait for the attached-bot count. The controller socket is optional for engine-only runs. If a forced exit leaves a stale socket, verify the old process is stopped before removing it.
3. In `litmus-controller`, set `LITMUS_ENGINE_SOCKET`, `LITMUS_CONTROLLER_TOKEN` and `LITMUS_API_TOKEN`. Run `go run ./cmd/litmus-controller`. HTTP defaults to `127.0.0.1:8080` (`LITMUS_CONTROLLER_ADDR` overrides). Keep this plaintext API local. Stop Go with SIGINT or SIGTERM.

## HTTP

`GET /healthz` is public and checks the Go process only. All other routes require `Authorization: Bearer <LITMUS_API_TOKEN>`. Request bodies are JSON, up to 16 KiB. Paths below are relative to `/api/v1`.

| Method | Path | Result |
| --- | --- | --- |
| GET | `/engine` | Rust version, workers, bot count, capabilities |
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

Go bindings are checked in. Regenerate after changes to the controller schema with `protoc` and `protoc-gen-go` v1.36.10 on PATH:

```sh
protoc -I ../litmus-proto --go_out=. --go_opt=module="$(go list -m)" litmus/engine/v1/engine.proto
```

See [the live verification note](docs/stage_1.md).
