# Performance

One run of the benchmarks with native builds of DaoMai 0.2.7 on an Intel Xeon E5-2686 v4 (2.30 GHz), Windows x64 and Linux x64 in WSL2. Numbers vary between runs and machines.

| Benchmark | windows-x64 | linux-x64 (WSL2) |
| --- | --- | --- |
| task polls, 1 task yielding | 7.7 M/s | 7.5 M/s |
| task polls, 1,000 tasks yielding | 8.9 M/s | 4.7 M/s |
| unbuffered channel, ping-pong between 2 tasks | 1.08 M messages/s | 0.95 M messages/s |
| buffered channel (cap 64), producer and consumer | 3.27 M messages/s | 3.07 M messages/s |
| `select` over 3 channels | 0.47 M/s | 0.79 M/s |
| timer wheel: add | 7.1 M/s | 6.5 M/s |
| timer wheel: add and cancel | 15.4 M/s | 13.3 M/s |
| timer wheel: expiring 200,000 timers | 2.3 M/s | 1.4 M/s |
| `ctx_with_timeout` child created and cancelled by its parent | 0.42 M/s | 0.56 M/s |
| TCP echo, 100 connections x 50 | 20.0 k round trips/s | 31.8 k round trips/s |
| TCP echo, 1,000 connections x 20 | 9.6 k round trips/s | 20.7 k round trips/s |
| TCP echo, 2,000 connections x 10 | 5.7 k round trips/s | 17.7 k round trips/s |

The echo rows run server and clients on one thread in one process and include creating the clients, with one `poll` over all awaited sockets per loop iteration.

A blocking 100 ms call in one task stretched the gap between 10 ms ticks of another to 124 ms on Windows and 111 ms on Linux.

To reproduce, from the repository root (add `--target=linux --path tests/select_linux` for Linux):

```sh
daomai build tests/bench.tg --path . --path <tigr-net> -o bench.exe
daomai build tests/bench_net.tg --path . --path <tigr-net> -o bench_net.exe
daomai build tests/bench_block.tg --path . --path <tigr-net> -o bench_block.exe
```
