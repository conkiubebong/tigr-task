# Architecture

## How it is built

- **Sans-IO core, thin driver.** `Runtime` owns tasks, channels, timers, contexts and sync objects and never calls the operating system or reads a clock; `advance(now)` is the only way time moves. `tigr_task.driver` advances to the monotonic clock, polls a batch of tasks, waits with `poll(2)` or `WSAPoll` on the sources somebody waits on, and delivers.
- **One parked operation per task** (`ops.tg`). A task parks inside at most one call; the counterpart stores the result in the task's slot and wakes it. With the repeat-the-call protocol a polled step can express an unbuffered rendezvous without threads. Parked waiters are intrusive doubly linked queues, so a `select` parked on a shared `Done` channel removes its waiters cheaply when one case fires.
- **Everything is a channel.** Timers, tickers, `Done`, task completion, mutexes, semaphores and socket readiness are channels, so one `select` waits on any mix. Readiness is wait-driven: a descriptor is polled only while a task waits on its channel, so backpressure reaches the socket buffer.
- **Hierarchical timer wheel** (`wheel.tg`): 8 levels of 32 slots (horizon 2^40 ticks; farther deadlines cascade again), O(1) add and cancel, entries in parallel arrays with intrusive slot lists. The design is tokio's, with 32 slots so the occupancy masks fit in an `int`. `next_deadline` returns the start of the next occupied slot, which can be earlier than the first expiry.
- **Select is uniform** among ready cases: they are counted and one is chosen by a seeded xorshift, so a program is reproducible for a given seed.
- **Contexts are a pure tree** (`ctx.tg`) that returns the contexts that just became done; the runtime closes their `Done` channels and drops their deadline timers.
- **Handles, not pointers.** Every object is an index into parallel arrays.

Departures from the originals: tokio's `mpsc` has no unbuffered form, here `chan_new(0)` is Go's; a semaphore is a channel and so can be used in `select`; there are no mutex guards; tokio's `broadcast` and `mpsc` permits are not included.

## Why tasks are state machines

The design was chosen from what the compiler could build. Measured with DaoMai 0.2.4 (not re-checked with later releases):

| Language feature | Windows x64 | Linux x64 | Consequence |
| --- | --- | --- | --- |
| classes, `list[Class]`, `dict`, `try/except`, `int` math, `str` | yes | yes | the whole core |
| function values, lambdas, nested `def` closures | yes | rejected | no `spawn(fn)`, no callbacks |
| virtual method call through a base class | yes | rejected | no `Task` interface |
| tuples, module variable assignment, floats | yes | rejected | integer ticks, state in objects |
| generators (`yield`), `async`/`await` | no | no | tasks cannot be coroutines |
| generic classes | no | no | channels carry `int` and `str` |
| unannotated parameter used with two classes | no | no | one `App` class per program |
| threads, fibers, `ucontext` | no | no | one thread, no stack switching |

The module has to behave the same on both targets, so it uses only what both accept.

## Origin

Implemented from the documented semantics and published designs of **tokio** 1.x (MIT, <https://github.com/tokio-rs/tokio>: timer wheel design, `Notify`, `watch`), **the Go runtime and standard library** go1.27.4 (BSD-3-Clause, <https://go.dev>: `runtime/chan.go`, `select.go`, `time.go`, `context`, `sync.WaitGroup`) and **golang.org/x/sync** v0.25.0 (BSD-3-Clause: errgroup). No source file of these projects is included: the algorithms were written for Tigr, and the Go behaviour is checked by running the real Go code and comparing results (see [Testing](testing.md)). The upstream licenses are in [LICENSE-UPSTREAM](../LICENSE-UPSTREAM). The module's own code is MIT or Apache-2.0.
