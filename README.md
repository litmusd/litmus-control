# litmus-control

Litmus's L2/L1 control backend, written in Go using Gin.

```sh
go run ./cmd/litmus-control
```

Set `LITMUS_CONTROL_ADDR` to change the listen address (default `:8080`).
Check health with `curl http://localhost:8080/healthz`. Send SIGINT or SIGTERM for graceful shutdown.

## Test and build

```sh
go test -v ./...
go build -o bin/litmus-control ./cmd/litmus-control
```
