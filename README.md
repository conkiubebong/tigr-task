# tigr-task

Cooperative single-thread task scheduler for Tigr: tasks, a timer wheel, Go-style channels and `select`, contexts with deadlines, wait groups, errgroup and socket readiness. The core never reads a clock, so a program runs under a fake clock in tests and under a real-time driver in production. Verified on windows-x64 and linux-x64.

## Install

```sh
daomai install tigr-task
```

## Example

```tigr
from task import Runtime, run_virtual, PENDING, POLL_PENDING

class App:
    def poll(self, rt: Runtime, tid: int) -> int:
        if rt.sleep(tid, 10 * rt.arg(tid)) == PENDING:
            return POLL_PENDING
        print(str(rt.now()) + ": task " + str(rt.arg(tid)) + " woke")
        return rt.done(tid, 0)

def main() -> int:
    rt: Runtime = Runtime(0, 1)        # start tick 0, select seed 1
    app: App = App()
    rt.spawn(1, 2)                     # kind 1, argument 2
    rt.spawn(1, 1)
    run_virtual(app, rt, 1 << 40)      # fake clock: jumps from timer to timer
    return 0

main()
```

Output:

```
10: task 1 woke
20: task 2 woke
```

`from task import ...` needs a release newer than v0.1.0; in v0.1.0 use `from tigr_task import ...`, which keeps working.

## Imports

| Import | What it is | Documentation |
| --- | --- | --- |
| `task` | Main import: the clock-free core | [Getting started](task/docs/getting-started.md) |
| `tigr_task` | The same core under its original name | [Programming model](task/docs/programming-model.md) |
| `tigr_task.driver` | Real clock and sockets; needs `tigr-net` | [Real clock and sockets](task/docs/driver.md) |

All pages: [task/docs](task/docs/README.md).

## License

MIT or Apache-2.0, see [LICENSE-MIT](task/LICENSE-MIT) and [LICENSE-APACHE](task/LICENSE-APACHE). Notices for the projects whose semantics are reimplemented: [LICENSE-UPSTREAM](task/LICENSE-UPSTREAM).
