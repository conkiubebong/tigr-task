# Programming model

## Five rules

1. **A task is a row, not a closure.** `rt.spawn(kind, arg)` returns a task id. The program has one class with one method `poll(self, rt, tid) -> int` and dispatches on `rt.kind(tid)`. A task keeps its progress in `rt.state(tid)` (an int, starting at 0) and four int registers (`rt.reg(tid, i)`, `rt.set_reg(tid, i, v)`), or in objects of the program indexed by `tid` or `rt.arg(tid)`.
2. **`poll` returns** `POLL_DONE` (write `return rt.done(tid, exit_code)`), `POLL_PENDING` (parked: something will wake the task) or `POLL_YIELD` (run again after the other runnable tasks).
3. **A blocking call is repeated.** `recv`, `send`, `select`, `sleep`, `acquire`, `wg_wait`, `notified`, `join`, `group_wait` and `watch_changed` return `PENDING` when the task cannot continue; the step then returns `POLL_PENDING`. When the task is polled again it makes the same call first, which now returns the stored result. A send on an unbuffered channel hands over its value exactly when a receiver takes it. A task that is woken and decides not to repeat the call must call `rt.cancel_op(tid)`.
4. **Results of channel operations** are read right after the call: `rt.ok()`, `rt.val()`, `rt.text()`. See [Channels](channels.md).
5. **Ids are released explicitly:** `chan_free`, `timer_free`, `ctx_release`, `wg_free`, `watch_free`, `group_free`, `io_unwatch`. There is no garbage collector for ids.

## Tasks

| Call | Effect |
| --- | --- |
| `spawn(kind, arg)` | Detached task: its row is recycled when it finishes |
| `spawn_joinable(kind, arg)` | Task whose `exit_code(tid)` can be read; `join(waiter, target)` waits for it, `done_chan(tid)` is a channel closed when it finishes, `reap(tid)` releases it |
| `sleep(tid, ticks)` | `PENDING` until the time has passed, then `OK` |
| `abort(tid)` | The task never runs again; exit code `ABORTED`. Its parked operation and its sleep timer are dropped; other timers, channels and mutexes it holds are not |
| `set_priority(tid, 1)` | Polled before every ordinary runnable task (for an accept loop or a control task). A high priority task that never parks starves the others |
| `wake(tid)` | Make a task that returned `POLL_PENDING` runnable (your own wake-ups) |
| `alive()`, `runnable()`, `is_done(tid)` | Counts and state |

`rt.join(waiter, target)` needs a joinable target.

## Loops

`Runtime(start_tick, select_seed)` holds all state. Time is an integer number of ticks and moves only when `advance(t)` is called. `next_deadline()` is the earliest tick at which `advance` has work, or -1; it can be a timer wheel cascade point before the first expiry, so call both in a loop.

- `run_ready(app, rt, max_polls)` polls runnable tasks until none is left or `max_polls` steps ran. It does not move the clock.
- `run_virtual(app, rt, until_tick)` is the fake clock: it runs every task until all are parked, jumps to the next timer and repeats, until no task is alive, nothing can run again, or the next timer is later than `until_tick`.
- `drive` runs on the real clock: see [Real clock and sockets](driver.md).

To write your own loop, use `next()` (-1 when nothing is runnable) and `after_poll(tid, r)`:

```tigr
from task import Runtime, POLL_DONE, POLL_YIELD

class App:
    def poll(self, rt: Runtime, tid: int) -> int:
        n: int = rt.reg(tid, 0)
        if n == 3:
            return rt.done(tid, 0)
        print("step " + str(n))
        rt.set_reg(tid, 0, n + 1)
        return POLL_YIELD

def main() -> int:
    rt: Runtime = Runtime(0, 1)
    app: App = App()
    rt.spawn(1, 0)
    while True:
        tid: int = rt.next()
        if tid < 0:
            break
        rt.after_poll(tid, app.poll(rt, tid))
    return 0

main()
```

## Constants

`PENDING` (-2), `WOULD_BLOCK` (-1), `OK` (0), `ABORTED` (-1, an exit code), `POLL_DONE`, `POLL_PENDING`, `POLL_YIELD`, `ERR_NONE`, `ERR_CANCELED`, `ERR_DEADLINE`, `NO_DEADLINE`, `SEL_PENDING` (-2), `SEL_DEFAULT` (-1), `CASE_RECV`, `CASE_SEND`.

The package also exports the building blocks `Chans`, `Cases`, `Wheel` and `Ops` (the record of the one operation each parked task has). Programs normally use `Runtime`, `Cases` and, for timers alone, `Wheel`.
