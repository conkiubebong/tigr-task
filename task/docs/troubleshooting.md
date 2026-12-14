# Troubleshooting and limits

## Common problems

| Symptom | Cause and fix |
| --- | --- |
| Timers and other connections stall | A task made a blocking call (`dial`, `Conn.read`, a file read, an OS sleep). It stops the whole program: [`tests/bench_block.tg`](../../tests/bench_block.tg) measures it. Use the `try_*` calls with [`io_watch`](driver.md), and `rt.sleep` |
| A woken task gets a wrong or stale result | It did not repeat the same blocking call first. Repeat it, or call `rt.cancel_op(tid)` |
| `drive` returns -1 | Deadlock: every task is parked, no timer is pending and no socket is awaited |
| `run_virtual` returns while tasks are alive | Nothing can run again, or the next timer is later than `until`. Check `rt.alive()` |
| A Linux build rejects Winsock calls | Add the `tigr_net_sys.tg` selector: see [Linux](driver.md#linux) |
| Memory grows | Ids are not released: see rule 5 of the [programming model](programming-model.md) |

## Limits

- **No preemption and no parallelism.** A task runs until its step returns. Slice long work and return `POLL_YIELD`. A second core is not used.
- **No suspension inside nested calls.** There is no `await` or `yield`: each place where a task can wait is a state number.
- **No callbacks.** A task is a `kind` plus an argument that `poll` dispatches on.
- **No typed channels.** A message is an `int` and a `str`.
- **One class** with the `poll` method per program.
- **Readiness uses `poll` / `WSAPoll`**, O(n) in the awaited sockets per loop iteration: no epoll, kqueue or IOCP.
- **Ids are recycled.** Using an id after `*_free` or `ctx_release` is a bug the module cannot detect.
- A `Notify` created by `notify_new` has no `Runtime` call that frees it.
- A task row holds `kind`, `arg`, `state` and four registers; larger state belongs in the program's own arrays.
- macOS and Android are untested.
