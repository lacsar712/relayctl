# damgate

Hydroelectric dam **spillway radial gate interlock** control service.

## Domain

- Reservoir level monitoring from multiple crest sensors with deep-copied store snapshots
- Radial gate FSM: illegal transitions do **not** emit hoist side effects
- Spillway discharge commands cancelled via `context` on emergency stop (cross-package)
- Hydraulics failures wrapped with `%w` so `errors.Is(err, hydraulics.ErrFlowExceeded)` works across packages
- Flush coordinator uses `defer` unlock so early returns never leave the mutex held
- Processing clock vs wall clock for hold-open timing windows

## Build & run

```bash
set GOTOOLCHAIN=local
go test ./...
go run ./cmd/damgate -addr :8090
```

Open `http://127.0.0.1:8090/` for the embedded spillway control desk.

## Module

`github.com/lacsar712/damgate` — Go 1.22
