# Synchronisation and errgroup

## Wait groups, mutex, semaphore, Notify, watch

| Call | Effect |
| --- | --- |
| `wg_new()`, `wg_add(wg, n)`, `wg_done(wg)`, `wg_wait(tid, wg)`, `wg_free(wg)` | Go `sync.WaitGroup`. `wg_add` returns false, changing nothing, when the counter would go negative |
| `mutex_new()`, `semaphore_new(n)`, `acquire(tid, s)`, `try_acquire(tid, s)`, `release(tid, s)` | A mutex or semaphore is a channel (acquire sends, release receives), FIFO, usable in `select`; free it with `chan_free` |
| `notify_new()`, `notify_one(n)`, `notify_waiters(n)`, `notified(tid, n)` | tokio `Notify`: `notify_one` wakes the longest waiting task or stores one permit; `notify_waiters` wakes the current waiters only |
| `watch_new(val, text)`, `watch_send(w, val, text)`, `watch_changed(tid, w, seen)`, `watch_version(w)`, `watch_value(w)`, `watch_text(w)`, `watch_free(w)` | tokio `watch`: one value of which readers see only the latest; versions start at 0 |

A mutex held by an aborted task stays held: nothing unlocks it for you.

## errgroup

| Call | Effect |
| --- | --- |
| `group_new(parent_ctx, limit)` | A group with its own cancel context; `limit` of 0 or less means unlimited |
| `group_go(g, kind, arg)` | Start a task; returns its id, or -1 when it was queued because the limit is reached |
| `group_try_go(g, kind, arg)` | Start a task, or return -1 without queueing |
| `group_wait(tid, g)` | `PENDING` until every task finished, then `OK`; cancels the group context |
| `group_err(g)`, `group_ctx(g)` | First non-zero exit code; the group context |
| `group_free(g)` | Recycle the group |

The first task that finishes with a non-zero exit code cancels the group context with that code as its cause. Queued tasks still start.

```tigr
from task import Runtime, run_virtual, PENDING, POLL_PENDING, ERR_CANCELED

MAIN: int = 1
JOB: int = 2

class App:
    g: int

    def __init__(self) -> None:
        self.g = -1

    def poll(self, rt: Runtime, tid: int) -> int:
        if rt.kind(tid) == MAIN:
            if rt.group_wait(tid, self.g) == PENDING:
                return POLL_PENDING
            print("first error " + str(rt.group_err(self.g)))
            return rt.done(tid, 0)
        if rt.sleep(tid, 10 * rt.arg(tid)) == PENDING:
            return POLL_PENDING
        code: int = 0
        if rt.arg(tid) == 2:
            code = 7                                   # this job fails
        if rt.ctx_err(rt.group_ctx(self.g)) == ERR_CANCELED:
            print("job " + str(rt.arg(tid)) + " sees the group cancelled")
        return rt.done(tid, code)

def main() -> int:
    rt: Runtime = Runtime(0, 1)
    app: App = App()
    app.g = rt.group_new(0, 0)
    for i in range(1, 4):
        rt.group_go(app.g, JOB, i)
    rt.spawn(MAIN, 0)
    run_virtual(app, rt, 1 << 40)
    return 0

main()
```

Output:

```
job 3 sees the group cancelled
first error 7
```
