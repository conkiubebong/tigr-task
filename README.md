# tigr-task

Cooperative single-thread task scheduler for Tigr: tasks, timer wheel, Go-style channels and select, contexts with deadlines, wait groups, and socket readiness. Runs on Windows x64 and Linux x64.

## Install

```
daomai install tigr-task
```

## Quick start

```tigr
import tigr_task

# Build a runtime with a starting clock tick of 0 and select seed 1
rt = tigr_task.Runtime(0, 1)

# Spawn tasks (a task is a row: kind, arg, state, registers)
t1 = rt.spawn(KIND_FETCH, 0)
t2 = rt.spawn(KIND_TIMER, 0)

# Drive until all tasks finish (fake-clock simulation)
tigr_task.run_virtual(app, rt, 1 << 40)
```

## API

### `Runtime`
Central scheduler. Holds the task table, timer wheel, channels, contexts, and wait groups. The caller supplies the clock tick; the runtime never reads an OS clock.

Key methods:
- `spawn(kind: int, arg: int) -> int` — create a runnable task; returns its task id
- `next() -> int` — dequeue the next runnable task id (-1 when none)
- `after_poll(tid: int, r: int) -> None` — record `POLL_DONE`, `POLL_PENDING`, or `POLL_YIELD`
- `alive() -> int` — number of live tasks
- `advance(tick: int) -> None` — move the clock to `tick`, firing expired timers
- `next_deadline() -> int` — the earliest pending timer tick (-1 if none)
- `kind(tid: int) -> int` — the task's kind tag
- `arg(tid: int) -> int` — the task's constructor argument

### `run_ready(app, rt: Runtime, max_polls: int) -> int`
Poll runnable tasks (FIFO) up to `max_polls` steps. Returns the number of steps taken.

### `run_virtual(app, rt: Runtime, until: int) -> int`
Deterministic simulation: run until all tasks park, then advance the clock to the next timer, repeating until no task is alive or `until` is reached. Returns total steps.

### `Wheel`
Hierarchical timer wheel (8 levels × 32 slots). `add`, `cancel`, `reset` are O(1). Used internally by `Runtime`.

### `Chans` / `Cases`
Go-style buffered channels and select. Use via `Runtime.chan_make`, `Runtime.chan_send`, `Runtime.chan_recv`, `Runtime.select`.

### Constants
`POLL_DONE`, `POLL_PENDING`, `POLL_YIELD` — step-function return values.
`PENDING`, `WOULD_BLOCK`, `OK`, `ABORTED` — runtime call results.
`ERR_NONE`, `ERR_CANCELED`, `ERR_DEADLINE`, `NO_DEADLINE` — context error codes.
`SEL_PENDING`, `SEL_DEFAULT`, `CASE_RECV`, `CASE_SEND` — select constants.

## Platform support

| Platform | Status |
|----------|--------|
| Windows x64 | ✅ |
| Linux x64 | ✅ |
| Android ARM64 | ❌ |

## License
MIT or Apache-2.0 — see LICENSE files.
