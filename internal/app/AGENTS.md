# internal/app

The composition root: the one package that imports every server layer and decides which implementation
backs each port.

## Reading order

1. `config.go`, `config_accounts.go`, `config_discovery.go`, `hosted.go`, `localmode.go`: the `CADENZA_*`
   settings (`LoadConfig`).
2. `provider.go`: turns the `Config` into each layer's `Settings` and lists the app's own providers.
3. `wire.go` (build tag `wireinject`): the injector, `wire.Build` over every layer's provider set.
4. `wire_gen.go`: what wire generated from it. Never edit; run `make gen`.
5. `server.go`: `New`, `assemble` (routing and middleware), `Run` and the background jobs (including LAN
   discovery), `Close`.

## Rules here

- Only this package reads the configuration; lower layers get a `Settings` struct.
- Every program and test builds the server through `New` (`cmd/cadenza-server`, `internal/e2e`,
  `internal/bench`), so there is one wiring. `WithDriverWrapper` is the benchmarks' hook.
- A background job is started in `Run` with the server's context and stops when it ends.
- HTTP middleware here is cross-cutting only (security headers, CORS, Local mode, takedowns); API logic
  belongs in `internal/adapters`.

## Commands

```sh
make gen                     # regenerates wire_gen.go among the rest
go run github.com/google/wire/cmd/wire@v0.7.0 check ./internal/app
go test ./internal/app/...
```
