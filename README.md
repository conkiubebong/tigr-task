# tigr-task

Cooperative concurrency for a single-threaded language: tasks, a timer wheel, Go channels and `select`,
`context` with deadlines and causes, wait groups, errgroup, mutex and semaphore, tokio-style `Notify` and `watch`,
and socket readiness that `select` can wait on. The core never reads a clock: the caller says what time it is, so
programs run under a fake clock in tests and under a thin real-time driver in production, on Windows x64 and Linux x64.

Programs written in the style of Go or Rust servers (many connections, tickers, timeouts, cancellation, worker pipelines)
run on one thread. Tasks are written as explicit state machines. Section "Design" explains why and what the compiler allows.

## Install

```sh
daomai install tigr-task
```

Import `tigr_task` (the core, no dependencies) and, for the real clock and sockets, `tigr_task.driver`, which needs
`tigr-net` 0.2.0 (`daomai install tigr-net`). Verified targets: windows-x64 and linux-x64, both native builds (Linux run in WSL2
Debian). macOS and Android are untested.

## Example

A producer with backpressure, a worker that needs 10 ticks per job, and a 35 tick deadline, run under a fake clock
(`tests/example_readme.tg`, run by the test script):

```python
from tigr_task import Runtime, Cases, run_virtual, PENDING, POLL_PENDING, ERR_DEADLINE

PRODUCER: int = 1
WORKER: int = 2

class App:
    jobs: int
    ctx: int

    def __init__(self) -> None:
        self.jobs = -1
        self.ctx = 0

    # The one step function of the program: dispatch on the task kind. A blocking call that returns
    # PENDING parks the task; the task returns POLL_PENDING and repeats the same call when polled again.
    def poll(self, rt: Runtime, tid: int) -> int:
        if rt.kind(tid) == PRODUCER:
            while True:
                i: int = rt.reg(tid, 0)
                if i == 5:
                    rt.close(self.jobs)
                    return rt.done(tid, 0)
                if rt.send(tid, self.jobs, i, "", True) == PENDING:   # parks when the channel is full
                    return POLL_PENDING
                print(str(rt.now()) + ": queued job " + str(i))
                rt.set_reg(tid, 0, i + 1)
        while True:
            if rt.state(tid) == 0:
                cs: Cases = Cases()                                    # select { case j := <-jobs: ... case <-ctx.Done(): ... }
                cs.recv(self.jobs)
                cs.recv(rt.ctx_done(self.ctx))
                r: int = rt.select(tid, cs, True)
                if r == PENDING:
                    return POLL_PENDING
                if r == 1 or rt.ok() == 0:
                    print(str(rt.now()) + ": worker stops, ctx err " + str(rt.ctx_err(self.ctx)))
                    return rt.done(tid, 0)
                rt.set_reg(tid, 0, rt.val())
                rt.set_state(tid, 1)
            if rt.sleep(tid, 10) == PENDING:                           # time.Sleep(10)
                return POLL_PENDING
            print(str(rt.now()) + ": worker finished job " + str(rt.reg(tid, 0)))
            rt.set_state(tid, 0)

def main() -> int:
    rt: Runtime = Runtime(0, 1)                # start tick 0, select seed 1
    app: App = App()
    app.jobs = rt.chan_new(2)                  # make(chan int, 2)
    app.ctx = rt.ctx_with_timeout(0, 35)       # context.WithTimeout(context.Background(), 35)
    rt.spawn(PRODUCER, 0)
    rt.spawn(WORKER, 0)
    run_virtual(app, rt, 1 << 40)              # fake clock: jumps from timer to timer
    return 0

main()
```

Output (the choice between two ready `select` cases is random but seeded: the same seed gives the same output):

```
0: queued job 0
0: queued job 1
0: queued job 2
10: worker finished job 0
10: queued job 3
20: worker finished job 1
20: queued job 4
30: worker finished job 2
40: worker finished job 3
40: worker stops, ctx err 2
```

For the real clock replace the last line of `main` by `drive(app, rt, -1, 256)` and build `rt` with `new_runtime(seed)`:

```python
from tigr_task.driver import drive, new_runtime
rt = new_runtime(1)                   # starts at the monotonic millisecond clock
drive(app, rt, -1, 256)               # runs until no task is alive; sockets are polled between task batches
```

Time is an integer count of ticks (the driver uses milliseconds). Tick values returned by timers are absolute ticks.

## The programming model in five rules

1. **A task is a row, not a closure.** `rt.spawn(kind, arg)` returns a task id. The program has ONE class with ONE method
   `poll(self, rt, tid) -> int` and dispatches on `rt.kind(tid)`. A task keeps its progress in `rt.state(tid)` (an int, start 0) and
   four int registers `rt.reg(tid, i)`, or in objects of the program indexed by `tid` or `rt.arg(tid)`.
2. **`poll` returns** `POLL_DONE` (`return rt.done(tid, exit_code)`), `POLL_PENDING` (parked: something will wake it) or
   `POLL_YIELD` (run again after the other runnable tasks).
3. **A blocking call is repeated.** `rt.recv`, `rt.send`, `rt.select`, `rt.sleep`, `rt.acquire`, `rt.wg_wait`, `rt.notified`,
   `rt.join`, `rt.group_wait`, `rt.watch_changed` return `PENDING` when the task cannot continue; the step returns `POLL_PENDING`.
   When the task is polled again it makes the **same call first**, which now returns the stored result. A send on an unbuffered channel
   hands over its value exactly when a receiver takes it; the sender collects "done" on its next poll. (If a woken task decides
   not to repeat the call, call `rt.cancel_op(tid)`.)
4. **Results of channel operations** are read right after the call: `rt.ok()` (1: value, or sent; 0: channel closed), `rt.val()`,
   `rt.text()`. A message is an `int` plus a `str`; bulk bytes stay in the program's own arrays and travel as an index.
5. **Resources are explicit.** Channel, timer, context, wait group ids are ints recycled by `chan_free`, `timer_free`, `ctx_release`,
   `wg_free`. Closing is Go's `close`; there is no garbage collector for ids.

## API

Constants: `PENDING` (-2), `WOULD_BLOCK` (-1), `OK` (0), `POLL_DONE`, `POLL_PENDING`, `POLL_YIELD`, `ERR_NONE`, `ERR_CANCELED`
(`context.Canceled`), `ERR_DEADLINE` (`context.DeadlineExceeded`), `NO_DEADLINE`, `ABORTED` (exit code of an aborted task).

| Area | Calls on `Runtime` (`Runtime(start_tick, select_seed)`) |
| --- | --- |
| Clock | `now()`, `advance(t)` (fires everything due, returns how many), `next_deadline()` (earliest tick at which `advance` has work, -1: none; it can be a wheel cascade point before the first expiry, so loop) |
| Tasks | `spawn(kind, arg)` (detached: row recycled at exit), `spawn_joinable(kind, arg)` (+ `exit_code`, `join`, `done_chan`, `reap`), `next()`, `after_poll(tid, r)`, `runnable()`, `alive()`, `abort(tid)`, `wake(tid)`, `set_priority(tid, 1)`, `yield` = return `POLL_YIELD`, `sleep(tid, ticks)` |
| Channels | `chan_new(cap)`, `send(tid, ch, v, text, block)`, `recv(tid, ch, block)`, `select(tid, Cases, block)`, `close(ch)`, `chan_len`, `chan_cap`, `chan_free` |
| select | `cs = Cases(); cs.recv(ch); cs.send(ch, v, text)`; returns the case index, `WOULD_BLOCK` (default case, `block` false) or `PENDING`; a channel id of -1 (Go `nil`) is never ready; with several ready cases one is chosen uniformly |
| Timers | `timer_new(delay)`, `timer_stop`, `timer_reset` (both return Go's bool), `ticker_new(period)`, `ticker_stop`, `ticker_reset`, `timer_free`; the channel receives the scheduled tick |
| Context | `ctx_with_cancel`, `ctx_with_cancel_cause`, `ctx_with_deadline`, `ctx_with_timeout`, `..._cause`, `ctx_with_value`, `ctx_without_cancel`, `ctx_cancel`, `ctx_cancel_cause(c, code, text)`, `ctx_done`, `ctx_err`, `ctx_cause`, `ctx_cause_text`, `ctx_deadline`, `ctx_value`, `ctx_has_value`, `ctx_release`; `0` is `context.Background()` |
| Sync | `wg_new/add/done/wait/free`, `notify_new/notify_one/notify_waiters/notified`, `watch_new/send/changed/version/value/text`, `mutex_new`, `semaphore_new(n)`, `acquire`, `try_acquire`, `release` (mutex and semaphore are channels, so they work inside `select`; FIFO) |
| errgroup | `group_new(parent_ctx, limit)`, `group_go(g, kind, arg)` (queues past the limit), `group_try_go`, `group_wait(tid, g)`, `group_err`, `group_ctx` |
| I/O | `io_watch(fd, READABLE\|WRITABLE)` makes a channel that receives readiness bits while a task waits on it; `io_unwatch`; the driver calls `io_interest` and `io_ready` |
| Loops | `run_ready(app, rt, max_polls)`, `run_virtual(app, rt, until_tick)` (fake clock, auto-advance); `drive(app, rt, main_tid, batch)` in `tigr_task.driver` |

`Wheel` (`tigr_task.wheel`) is usable alone: `Wheel(start)`, `new_entry(tag)`, `add(id, when)`, `cancel(id)`, `advance(now)`,
`take()`, `next_deadline()`.

### Semantics worth knowing

* **Channels follow `runtime/chan.go`**: send on closed is an error (here `ok() == 0`, Go panics), receive on closed drains the buffer then
  returns zero with `ok() == 0`, `close` wakes every parked receiver and sender, a second `close` returns false.
* **Timers follow Go 1.23**: a fired but unreceived value is discarded by `Stop` and `Reset`, and the call returns true then; a timer whose delay
  is not positive is ready at once; a ticker keeps one tick and loses the rest (the oldest is delivered, the next is on the original grid).
* **Context follows `context.go`**: first cancel wins, children of a cancelled parent are cancelled at creation with the parent's error and
  cause, a later deadline under an earlier parent is a plain `WithCancel`, a deadline in the past cancels at once.
* **Mutex and Semaphore are channels** (lock = send, unlock = receive), FIFO, usable in `select` with a context's `Done`.
* **Priority.** One high priority level exists for tasks that must not queue behind thousands of connection tasks (an accept loop).
  In the benchmark below an in-process client burst without it made the listener's backlog overflow.

## Design

### What is and is not possible without threads (DaoMai 0.2.4, measured)

Each cell is the result of building a minimal program with the real compiler (daomai build, and --target=linux for the second column).

| Language feature | Windows x64 | Linux x64 | Consequence |
| --- | --- | --- | --- |
| classes, `list[Class]`, `dict`, `try/except`, `int` math, `str` | yes | yes | the whole core |
| function values, lambdas, nested `def` closures | yes | **rejected** (`fn_make`, `fn_call`) | no `spawn(fn)`, no callbacks |
| virtual method call through a base class | yes | **rejected** (`call_virtual`) | no `Task` interface |
| tuples, module variable assignment, floats | yes | **rejected** | integer ticks, state in objects |
| generators (`yield`), `async`/`await` | no | no | tasks cannot be coroutines |
| generic classes | no | no | channels carry `int` + `str` |
| unannotated parameter used with two classes | no | no | one `App` class per program |
| threads, fibers, `ucontext` (needs a callback into Tigr from `@extern`) | no | no | one thread and no stack switching |

**Possible:** everything that can be a state machine: servers with thousands of connections, tickers and timers, deadlines and
cancellation trees, worker pools with bounded queues and backpressure, fan-in and fan-out, errgroup, graceful shutdown, deterministic
simulation of all of it under a fake clock. All of the Go and Rust vocabulary above exists and has Go's semantics.

**Not possible:**

* *Preemption and parallelism.* A task runs until its step returns. A step that loops for 50 ms delays everything by 50 ms; slice long
  work and return `POLL_YIELD`. There is no use of a second core.
* *Blocking calls in a task.* `dial`, `Conn.read`, a file read or `sleep` from tigr-net or the OS stop the whole program. Measured
  (`tests/bench_block.tg`): one blocking 100 ms call produced a 125 ms gap between the ticks of a 10 ms ticker. Use the `try_*` calls and
  `io_watch`.
* *Straight-line code that suspends in the middle.* There is no `await`, `yield` or stack switching, so a function cannot suspend and
  resume inside a nested call. Each place where a task can wait is a state number. This is the price of the compiler, and the
  reason for rule 3 (repeat the call) which keeps the state machines short.
* *Callbacks and `go func() {...}()`.* A task is a `kind` plus an argument that the program's `poll` dispatches on. Windows would
  accept function values; Linux does not, and the module has to behave the same on both.
* *Typed channels.* A message is an `int` and a `str`.

### How it is built

* **Sans-IO core, thin driver.** `Runtime` owns tasks, channels, timers, contexts and sync objects and never calls the OS or reads a clock;
  `advance(now)` is the only way time moves. A fake clock is an `int` the test controls (`run_virtual` jumps to the next timer, like
  tokio's `time::pause`). `tigr_task.driver` is 100 lines: advance to the monotonic clock, poll a batch of tasks, `poll(2)` /
  `WSAPoll` over the sources somebody waits on, deliver.
* **One parked operation per task** (`ops.tg`). A task parks inside at most one call; the counterpart stores the result in the task's op
  slot and wakes it. This is the Go runtime's `sudog` design with the retry-the-same-call protocol on top, and it is what lets a polled step
  express an unbuffered rendezvous without threads. Parked waiters are intrusive doubly linked queues, so a `select` that parks on a shared
  `Done` channel removes its waiters in O(1) when one case fires (no garbage in long-lived queues).
* **Everything is a channel.** Timers and tickers (like Go 1.23), `context.Done()`, task completion, mutexes, semaphores and socket
  readiness are channels, so a single `select` waits on any mix. A readiness channel is *wait-driven*: the driver polls a descriptor
  only while some task is parked on its channel, so an idle connection costs nothing and a task that stopped reading is not woken by
  data it ignores. Backpressure therefore reaches the socket buffer.
* **Hierarchical timer wheel** (`wheel.tg`): 8 levels of 32 slots (horizon 2^40 ticks), O(1) add and cancel, entries in parallel arrays
  with intrusive slot lists, time injected. The design is tokio's (`runtime/time/wheel`) with 32 slots so that the occupancy masks fit the
  non-overflowing part of `int` (`u64` has no shifts in 0.2.4). `next_deadline` returns the start of the next occupied slot, which can be
  earlier than the first expiry: the driver wakes, the wheel cascades, the driver sleeps again.
* **Select is uniform** among ready cases (Go picks a random permutation): the number of ready cases is counted and one is chosen by a seeded
  xorshift, so a program is reproducible for a given seed.
* **Contexts are a pure tree** (`ctx.tg`) that returns the contexts that just became done; the runtime closes their `Done` channels and
  drops their deadline timers.
* **Handles, not pointers.** Everything is an index into parallel arrays (no per-object allocation on the hot path): 7 million task polls and
  1 million channel messages per second, see Performance.

Where it departs from the originals, and why: tokio has no unbuffered channel and Go no weighted semaphore; here `chan_new(0)` is Go's and
a semaphore is a channel (select-able, which `golang.org/x/sync/semaphore` is not). `Mutex` guards are not RAII (no destructors to run
on abort): `abort` releases waiters and timers owned by the task, never a mutex it holds. tokio's `broadcast` and `mpsc` permits are not
included: fan-out is one channel per subscriber, and `chan_new(n)` with `try_send` (`send(..., False)`) is the bounded mpsc.

## Tests

```sh
powershell -NoProfile -ExecutionPolicy Bypass -File tests\run_tests.ps1 -Daomai path\to\daomai.exe [-NoLinux] [-NetPath path\to\tigr-net]
```

Runs every test as a native Windows build and as a Linux x64 build in WSL (skip with `-NoLinux`). 11,205 + 16 + 76 + 82 + 38 + 56 +
12 + 4 checks on each OS at the last run, all passing:

| Test | What it proves |
| --- | --- |
| `test_golden` | 11,205 random operations (timers, tickers, contexts with deadlines, causes and values, channel operations) in 400 scenarios, recorded from **the real Go runtime under `testing/synctest`** (`tests/golden/gen_test.go`), give the same results in tigr_task |
| `test_traces` | 8 goroutine programs (pipeline, ping-pong, worker pool with backpressure, select with timeout and deadline, per-request deadlines, errgroup with limit and failure, ticker with a slow consumer, semaphore) recorded from Go (the errgroup program uses the real `golang.org/x/sync/errgroup`) produce the same events at the same millisecond as the state-machine versions |
| `test_wheel` | the wheel against a naive model: 60 seeds x 3000 random add/cancel/advance steps including deadlines past the horizon |
| `test_chan`, `test_ctx`, `test_sync` | semantics one operation at a time: rendezvous both ways, close, select fairness (3 ready cases, 3000 picks, each within 800 and 1200), nil channels, abort, cancellation wake-ups, subtree release, WaitGroup, Notify, watch, FIFO mutex, errgroup |
| `test_driver` | the real clock and sockets: real timers and a context deadline, a 300-connection echo server (one thread), idle timeouts, graceful shutdown by cancellation |

Regenerate the Go vectors with `tests\golden\regen.ps1` (Go 1.25+ for `testing/synctest`; the checked-in vectors came from go1.27.4).

## Performance

Measured with DaoMai 0.2.4 native builds, same machine (Windows x64, and Linux x64 in WSL2). `tests/bench.tg`, `tests/bench_net.tg`.

| | windows-x64 | linux-x64 (WSL2) |
| --- | --- | --- |
| task polls (a task that yields) | 6.8 M/s | 7.7 M/s |
| unbuffered channel, ping-pong between 2 tasks | 1.06 M messages/s | 1.42 M messages/s |
| buffered channel (cap 64), producer and consumer | 3.15 M messages/s | 3.25 M messages/s |
| `select` over 3 channels | 0.43 M/s | 0.93 M/s |
| timer wheel: add | 7.4 M/s | 8.3 M/s |
| timer wheel: add + cancel | 14.3 M/s | 13.3 M/s |
| timer wheel: expiring 200,000 timers | 2.8 M/s | 1.6 M/s |
| `ctx_with_timeout` child created and cancelled by its parent | 0.43 M/s | 0.58 M/s |
| TCP echo, one thread, server and clients in one process: 100 connections x 50 | 19.5 k round trips/s | 43 k round trips/s |
| the same, 1,000 connections x 20 | 10.6 k round trips/s | 25.7 k round trips/s |
| the same, 2,000 connections x 10 | 6.4 k round trips/s | 23.2 k round trips/s |

The echo rows include creating the clients and running their side on the same thread and one `poll` call over all awaited
sockets per loop iteration (O(n) per iteration, no `epoll`/IOCP), so they measure the whole loop under load, not a server alone.

## Limits

* One thread. See "What is not possible".
* Readiness uses `poll`/`WSAPoll` over the awaited sockets each iteration, O(n) per iteration; fine for thousands of connections, not
  for hundreds of thousands (no epoll, kqueue or IOCP: they would need callbacks or `epoll_event` structures that 0.2.4 cannot yet
  express portably).
* `tigr_task.driver` imports `tigr_net_sys.sys_poll`: build for Linux with the one-line `tigr_net_sys.tg` that tigr-net's README describes
  (`tests/select_linux/` is an example).
* Ids are recycled explicitly; using an id after `*_free`/`ctx_release` is a bug the module cannot detect.
* A task row holds `kind`, `arg`, `state` and four registers; larger state lives in program-owned arrays.
* macOS and Android untested.

## Origin

Implemented from the documented semantics and published designs of: **tokio** 1.x (MIT, `https://github.com/tokio-rs/tokio`; time wheel
design, `Notify`, `watch`, `MissedTickBehavior` reasoning), **the Go runtime and standard library** go1.27.4 (BSD-3-Clause,
`https://go.dev`; `runtime/chan.go`, `select.go`, `time.go`, `context`, `sync.WaitGroup`) and **golang.org/x/sync** v0.25.0
(BSD-3-Clause; errgroup). No source file of these projects was copied or translated: the algorithms were written afresh for Tigr, and the
Go behaviours are verified by running the real Go code and comparing results (`tests/vectors/`, produced by `tests/golden/*_test.go`). The
upstream licenses are kept in `LICENSE-UPSTREAM`. Own code: MIT OR Apache-2.0 (`LICENSE-MIT`, `LICENSE-APACHE`).
