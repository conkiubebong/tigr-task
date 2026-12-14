# Testing

From a clone of the repository (tests are not part of the installed package):

```sh
powershell -NoProfile -ExecutionPolicy Bypass -File tests\run_tests.ps1 -Daomai path\to\daomai.exe [-NoLinux] [-NetPath path\to\tigr-net]
```

Each test is built natively for Windows and, unless `-NoLinux` is given, for Linux and run in WSL. `test_driver` needs a tigr-net checkout.

| Test | What it checks |
| --- | --- |
| `test_golden` | 11,205 random operations (timers, tickers, contexts with deadlines, causes and values, channel operations) in 400 scenarios, recorded from the Go runtime under `testing/synctest` ([`gen_test.go`](../../tests/golden/gen_test.go)), give the same results |
| `test_traces` | 8 goroutine programs (errgroup uses the real `golang.org/x/sync/errgroup`) produce the same events at the same millisecond as their state machine versions |
| `test_wheel` | The timer wheel against a naive model: 60 seeds of 3,000 random steps |
| `test_chan`, `test_ctx`, `test_sync` | Semantics one operation at a time: rendezvous, close, select fairness, nil channels, abort, cancellation, WaitGroup, Notify, watch, mutex, errgroup |
| `smoke`, `example_readme`, `test_import` | A producer and consumer, the [getting started](getting-started.md) program, the `task` import |
| `test_driver` | Real clock and sockets: timers, a context deadline, a 300 client echo server, idle timeouts, shutdown by cancellation |

The Go vectors in [`tests/vectors`](../../tests/vectors) are checked in. Regenerate them with `tests\golden\regen.ps1` (needs Go 1.25 or later).
