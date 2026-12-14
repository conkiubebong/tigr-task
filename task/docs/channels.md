# Channels and select

A message is an `int` and a `str`. Keep bulk bytes in the program's own arrays and send an index.

| Call | Effect |
| --- | --- |
| `chan_new(cap)` | New channel; capacity 0 is unbuffered (rendezvous) |
| `send(tid, ch, val, text, block)` | `OK`, `WOULD_BLOCK` (only with `block` false) or `PENDING` |
| `recv(tid, ch, block)` | Same results; the message is in `val()` and `text()` |
| `select(tid, cases, block)` | Index of the case that completed, `WOULD_BLOCK` (the default case) or `PENDING` |
| `close(ch)` | False when already closed |
| `chan_len(ch)`, `chan_cap(ch)` | Buffered values, capacity |
| `chan_free(ch)` | Close and recycle the id |

After a completed operation `ok()` is 1 (a value was received, or the value was sent) or 0 (the channel is closed).

Build the cases with `cs = Cases()`, `cs.recv(ch)` and `cs.send(ch, val, text)`; each returns the case index.

## Semantics

These follow the Go runtime (`runtime/chan.go`, `runtime/select.go`):

- A send on a closed channel is an error: it completes with `ok() == 0` (Go panics).
- A receive on a closed channel drains the buffer first, then gives zero values with `ok() == 0`.
- `close` wakes every parked receiver and sender.
- With several ready cases one is chosen uniformly, from the seed given to `Runtime`.
- A channel id of -1 (Go `nil`) is never ready.

```tigr
from task import Runtime, Cases, WOULD_BLOCK

def main() -> int:
    rt: Runtime = Runtime(0, 1)
    tid: int = rt.spawn(1, 0)          # the task id the operations belong to
    ch: int = rt.chan_new(1)
    cs: Cases = Cases()
    cs.recv(ch)
    if rt.select(tid, cs, False) == WOULD_BLOCK:
        print("empty")
    rt.send(tid, ch, 7, "seven", True)
    if rt.send(tid, ch, 8, "", False) == WOULD_BLOCK:
        print("full")
    rt.close(ch)
    rt.recv(tid, ch, True)
    print(str(rt.ok()) + " " + str(rt.val()) + " " + rt.text())
    rt.recv(tid, ch, True)
    print("ok after drain: " + str(rt.ok()))
    return 0

main()
```

Output:

```
empty
full
1 7 seven
ok after drain: 0
```

The bounded multi-producer queue of tokio (`mpsc`) is `chan_new(n)` with a non-blocking `send`. There is no broadcast channel: use one channel per subscriber, or [`watch`](sync-and-groups.md) when only the latest value matters.
