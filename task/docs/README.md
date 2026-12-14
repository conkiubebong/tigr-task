# tigr-task documentation

Tasks written in the style of Go or Rust servers (connections, tickers, timeouts, cancellation, worker pipelines) run on one thread. Each task is an explicit state machine.

| Page | Contents |
| --- | --- |
| [Getting started](getting-started.md) | Install, a complete program with backpressure and a deadline |
| [Programming model](programming-model.md) | Tasks, the `poll` method, repeating blocking calls, run loops, fake clock |
| [Channels and select](channels.md) | Channels, `select`, messages, closing |
| [Timers and contexts](timers-and-contexts.md) | Sleep, timers, tickers, deadlines, cancellation, values, the timer wheel |
| [Synchronisation and errgroup](sync-and-groups.md) | Wait groups, mutex, semaphore, `Notify`, `watch`, errgroup |
| [Real clock and sockets](driver.md) | `tigr_task.driver`, I/O readiness, Windows and Linux |
| [Architecture](architecture.md) | Design, what the compiler allows, origin |
| [Troubleshooting and limits](troubleshooting.md) | Common mistakes and what the module cannot do |
| [Testing](testing.md) | Test suite and Go vectors |
| [Performance](performance.md) | Measured numbers |

Platforms: windows-x64 and linux-x64 are tested (native builds; Linux in WSL2 Debian). macOS and Android are untested.
