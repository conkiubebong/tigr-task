# Real clock and sockets

`tigr_task.driver` is the only part that touches the operating system. It needs [tigr-net](https://github.com/conkiubebong/tigr-net) 0.2.0:

```sh
daomai install tigr-net
```

| Call | Effect |
| --- | --- |
| `new_runtime(seed)` | A `Runtime` starting at the monotonic millisecond clock |
| `drive(app, rt, main_tid, batch)` | Run until task `main_tid` finishes (-1: until no task is alive), polling at most `batch` tasks between looks at sockets and timers. Returns 0; -1 when every task is parked with no timer and no awaited socket (deadlock); or a negative tigr_net error |
| `poll_io(rt, timeout_ms, sleeper_fd)` | One wait for readiness, for a loop of your own |

## Timers on the real clock

```tigr
from task import Runtime, PENDING, POLL_PENDING
from tigr_task.driver import drive, new_runtime

class App:
    def poll(self, rt: Runtime, tid: int) -> int:
        if rt.sleep(tid, 50) == PENDING:
            return POLL_PENDING
        print("50 ms later")
        return rt.done(tid, 0)

def main() -> int:
    rt: Runtime = new_runtime(1)
    app: App = App()
    rt.spawn(1, 0)
    drive(app, rt, -1, 256)
    return 0

main()
```

## Sockets

`rt.io_watch(fd, READABLE)` (or `WRITABLE`, both from `tigr_net`) returns a channel that receives readiness bits while some task is waiting on it, so it can be a `select` case. Release it with `io_unwatch`, not `chan_free`. An idle connection that nobody waits on is not polled.

Use non-blocking calls (`try_accept`, `try_read`): when they report `NET_E_WOULDBLOCK`, receive from the readiness channel. This program accepts one connection and reads one message:

```tigr
from tigr_net import Conn, Listener, listen, dial, READABLE, NET_E_WOULDBLOCK
from task import Runtime, PENDING, POLL_PENDING
from tigr_task.driver import drive, new_runtime

class App:
    ln: Listener
    conns: list[Conn]
    buf: list[u8]

    def __init__(self) -> None:
        self.ln = listen("127.0.0.1:0", 16)
        self.conns = []
        self.buf = []
        for i in range(64):
            self.buf.append(u8(0))

    def poll(self, rt: Runtime, tid: int) -> int:
        while True:
            st: int = rt.state(tid)
            if st == 0:
                rt.set_reg(tid, 0, rt.io_watch(self.ln.fd, READABLE))
                rt.set_state(tid, 1)
            elif st == 1:
                c: Conn = self.ln.try_accept()
                if c.err == 0:
                    self.conns.append(c)
                    rt.io_unwatch(rt.reg(tid, 0))
                    rt.set_reg(tid, 0, rt.io_watch(c.fd, READABLE))
                    rt.set_state(tid, 3)
                elif c.err == -NET_E_WOULDBLOCK:
                    rt.set_state(tid, 2)
                else:
                    return rt.done(tid, 1)
            elif st == 2:
                if rt.recv(tid, rt.reg(tid, 0), True) == PENDING:
                    return POLL_PENDING
                rt.set_state(tid, 1)
            elif st == 3:
                n: int = self.conns[0].try_read(self.buf, 0, 64)
                if n == -NET_E_WOULDBLOCK:
                    rt.set_state(tid, 4)
                else:
                    print("received " + str(n) + " bytes")
                    rt.io_unwatch(rt.reg(tid, 0))
                    self.conns[0].close()
                    return rt.done(tid, 0)
            else:
                if rt.recv(tid, rt.reg(tid, 0), True) == PENDING:
                    return POLL_PENDING
                rt.set_state(tid, 3)

def main() -> int:
    rt: Runtime = new_runtime(1)
    app: App = App()
    client: Conn = dial("127.0.0.1:" + str(app.ln.addr().port), 3000)
    client.write_text("hello\n")
    main_tid: int = rt.spawn_joinable(1, 0)
    drive(app, rt, main_tid, 64)
    client.close()
    app.ln.close()
    return 0

main()
```

[`tests/echo_app.tg`](../../tests/echo_app.tg) in the repository is a larger server: many clients, idle timeouts and shutdown by cancellation (tests are not part of the installed package).

## Linux

Windows needs nothing extra. For Linux, put a file `tigr_net_sys.tg` next to your program with one line, as tigr-net describes:

```
from tigr_net.linux.sys import *
```

Then build with `daomai build app.tg --target=linux -o app`.
