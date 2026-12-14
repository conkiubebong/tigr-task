# Timers and contexts

All times are ticks. Under [`drive`](driver.md) a tick is a millisecond.

## Timers and tickers

A timer is a channel that receives the scheduled tick, so it works in `select`. To simply wait, use `rt.sleep(tid, ticks)`.

| Call | Effect |
| --- | --- |
| `timer_new(delay)` | Fires once, `delay` ticks from now; a delay of 0 or less is ready at once |
| `timer_stop(ch)` | True when it stopped a timer whose value had not been received |
| `timer_reset(ch, delay)` | Same result as `timer_stop`, then restarts |
| `ticker_new(period)` | A tick every `period` ticks; `period` must be greater than 0 |
| `ticker_stop(ch)`, `ticker_reset(ch, period)` | Stop or change the period |
| `timer_free(ch)` | Stop and recycle a timer or ticker |

As in Go 1.23, `Stop` and `Reset` discard a fired but unreceived value and return true in that case. A ticker keeps one tick and drops the rest; later ticks stay on the original grid.

## Contexts

Context 0 is `context.Background()`.

| Call | Go equivalent |
| --- | --- |
| `ctx_with_cancel(parent)`, `ctx_with_cancel_cause(parent)` | `WithCancel`, `WithCancelCause` |
| `ctx_with_deadline(parent, tick)`, `ctx_with_timeout(parent, ticks)` | `WithDeadline`, `WithTimeout` |
| `ctx_with_deadline_cause(parent, tick, code, text)`, `ctx_with_timeout_cause(parent, ticks, code, text)` | the `...Cause` forms |
| `ctx_with_value(parent, key, val, text)`, `ctx_without_cancel(parent)` | `WithValue`, `WithoutCancel` |
| `ctx_cancel(c)`, `ctx_cancel_cause(c, code, text)` | the cancel functions |
| `ctx_done(c)` | `Done()`: a channel closed on cancellation, -1 for Background |
| `ctx_err(c)` | `Err()`: `ERR_NONE`, `ERR_CANCELED` or `ERR_DEADLINE` |
| `ctx_cause(c)`, `ctx_cause_text(c)` | `Cause()` |
| `ctx_deadline(c)` | `Deadline()`: the tick, or `NO_DEADLINE` |
| `ctx_has_value(c, key)`, `ctx_value(c, key)`, `ctx_value_text(c, key)` | `Value()` |
| `ctx_release(c)` | Cancel `c` and its subtree and recycle their ids |

The first cancel wins. A child of a cancelled parent is cancelled when it is created, with the parent's error and cause. A deadline later than the parent's is a plain `WithCancel`. A deadline in the past cancels at once.

```tigr
from task import Runtime, ERR_DEADLINE, ERR_CANCELED

def main() -> int:
    rt: Runtime = Runtime(0, 1)
    parent: int = rt.ctx_with_timeout(0, 100)
    child: int = rt.ctx_with_cancel(rt.ctx_with_value(parent, 1, 42, "request"))
    print(str(rt.ctx_deadline(child)) + " " + str(rt.ctx_value(child, 1)) + " " + rt.ctx_value_text(child, 1))
    rt.advance(100)
    if rt.ctx_err(child) == ERR_DEADLINE:
        print("deadline")
    other: int = rt.ctx_with_cancel(0)
    rt.ctx_cancel_cause(other, 9, "client left")
    if rt.ctx_err(other) == ERR_CANCELED:
        print(str(rt.ctx_cause(other)) + " " + rt.ctx_cause_text(other))
    rt.ctx_release(parent)
    rt.ctx_release(other)
    return 0

main()
```

Output:

```
100 42 request
deadline
9 client left
```

## The timer wheel alone

`Wheel` is exported for programs that only need timers: `Wheel(start)`, `new_entry(tag)`, `add(id, tick)`, `cancel(id)`, `release(id)`, `advance(now)`, `take()` (tags that fired, in deadline order, equal deadlines in insertion order), `next_deadline()`, `count()`, `is_pending(id)`.

```tigr
from task import Wheel

def main() -> int:
    w: Wheel = Wheel(0)
    a: int = w.new_entry(10)
    b: int = w.new_entry(20)
    w.add(a, 500)
    w.add(b, 30)
    print(str(w.advance(1000)))
    for tag in w.take():
        print(str(tag))
    return 0

main()
```

Output:

```
2
20
10
```
