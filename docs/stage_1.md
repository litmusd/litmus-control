# Stage 1 — local brain/engine API

Approved scope: one local Go controller, one continuously connected Rust engine and Minecraft server. Expose 11 HTTP routes, including live SSE, over an authenticated length-framed Protobuf socket. Reuse Rust's worker ownership, command validation and private observations. No replay, reconnect protocol, history service, LLM or database. Start Minecraft, Rust, then Go.

## Implementation and checks

- `litmus-proto` `482b9f7`: independent `engine/v1` schema. Protoc compiled both schemas; Go bindings generated from the controller schema only. Rust builds both via prost.
- Rust `c088c91`, `246c9dc`, `cc25ab7`, `7b44f1e`: worker projections and latest terminal status, authenticated controller socket, lifecycle dispatch, snapshot and event mapping. All-target tests: **146 passed, 21 opt-in ignored**. Doc tests (none), strict all-target Clippy, release binary/preview builds and ASCII demo passed.
- Go `d24430b`, `29b6acd`: correlated client, 11 HTTP routes, live notification fan-out. `go test -race -count=1 ./...`, `go vet ./...`, `go build` and standalone module-root `gopls check` passed. An editor session incorrectly reported missing methods for handlers added after router creation; compiler, independent gopls and exercised routes verified those definitions.
- Review: inspected staged diffs, traced lifecycle and channel ownership, then requested a focused read-only Antigravity review. Fixed confirmed despawn ordering and oversized response handling; tested error ID and subsequent frame. Keep one bounded Rust outbound queue for simplicity: bursts can delay replies and live notifications may be dropped. No load guarantee.

## Live acceptance

Twice on a disposable Fabric 1.19.4 / Carpet server with its own world, loopback port, sockets, SHM, and temporary credentials. Repeat only in a disposable instance. Build a flat stone platform (`fill -12 60 -3 15 60 24 stone`, clear air y=61..65). Start the stack as in the README. Check health and engine info, subscribe to SSE, then use HTTP for all bot actions:

1. Spawn AliceAPI and BobAPI at (0.5,61,0.5) and (5.5,61,0.5), pitch 52, yaw 0. Check listing, status and separate observations. Live respawn must conflict.
2. Alice waits 40 ticks while Bob looks at (5.5,61,5.5). Busy start and wrong-execution cancel must return 409 without stopping the wait. Verify progress and both completions. Scan ground (five views); reject an unseen goal (422).
3. Look at (0.5,61,5.5), start moving to (0,61,5), cancel mid-walk and redirect to (0,61,4). Both runs reached the correct cell; console `data get entity AliceAPI Pos` independently showed z=4.46.
4. During a wait, inject `damage AliceAPI 3 minecraft:generic` via the server console; verify interruption and reflex events. After damage immunity expires inject lethal damage (100), observe death, request explicit respawn, wait for a fresh live observation under the same ID, and complete a new wait.
5. Both runs observed 14 SSE events. Despawn both via HTTP (204), check subsequent lookups (404), empty list and console zero players. Final repeat used rebuilt binaries after review fixes. Stop disposable services and discard credentials.
