# Getting started

```sh
daomai install tigr_task
```

`task` and `tigr_task` are the same core and have no dependencies. `from task import ...` needs a release newer than v0.1.0; in v0.1.0 use `tigr_task`. The real clock and sockets are in [`tigr_task.driver`](driver.md).

## A producer and a worker with a deadline

The producer queues jobs in a channel of capacity 2, so it waits when the worker is behind. The worker needs 10 ticks per job and stops when a 35 tick context deadline expires.

```tigr
from task import Runtime, Cases, run_virtual, PENDING, POLL_PENDING

PRODUCER: int = 1
WORKER: int = 2

class App:
    jobs: int
    ctx: int

    def __init__(self) -> None:
        self.jobs = -1
        self.ctx = 0

    # The one step function of the program: dispatch on the task kind.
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
                cs: Cases = Cases()                                    # select
                cs.recv(self.jobs)                                     # case j := <-jobs
                cs.recv(rt.ctx_done(self.ctx))                         # case <-ctx.Done()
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

Output (a choice between two ready `select` cases is random but seeded, so the same seed gives the same output):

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

Error code 2 is `ERR_DEADLINE`.

Next: [Programming model](programming-model.md).
