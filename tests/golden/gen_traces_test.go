// gen_traces_test.go writes tests/vectors/traces.txt: event traces of goroutine programs (pipeline,
// worker pool with backpressure, select with timeout and context, per-request deadlines, errgroup,
// ticker with a slow consumer, semaphore, ping-pong) run by the real Go runtime under a fake clock.
// tests/test_traces.tg runs the same programs as tigr_task state machines and must produce the same
// events at the same instants. Events at the same instant are compared sorted (Go's order among
// simultaneous goroutines is unspecified).
//
// Format: "== name" starts a program; then "<ms><TAB><event>" lines.
package golden

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/sync/errgroup"
)

type tracer struct {
	mu    sync.Mutex
	base  time.Time
	lines []string
	at    []int64
}

func (t *tracer) log(format string, a ...any) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.at = append(t.at, time.Since(t.base).Milliseconds())
	t.lines = append(t.lines, fmt.Sprintf("%d\t%s", time.Since(t.base).Milliseconds(), fmt.Sprintf(format, a...)))
}

func ms(n int) time.Duration { return time.Duration(n) * time.Millisecond }

func run(t *testing.T, out *strings.Builder, name string, f func(tr *tracer)) {
	synctest.Test(t, func(t *testing.T) {
		tr := &tracer{base: time.Now()}
		f(tr)
		synctest.Wait()
		idx := make([]int, len(tr.lines))
		for i := range idx {
			idx[i] = i
		}
		// order: by instant, then by text (the order of simultaneous events is unspecified in Go)
		sort.SliceStable(idx, func(a, b int) bool {
			if tr.at[idx[a]] != tr.at[idx[b]] {
				return tr.at[idx[a]] < tr.at[idx[b]]
			}
			return tr.lines[idx[a]] < tr.lines[idx[b]]
		})
		fmt.Fprintf(out, "== %s\n", name)
		for _, i := range idx {
			fmt.Fprintln(out, tr.lines[i])
		}
	})
}

func TestGenTraces(t *testing.T) {
	var out strings.Builder

	run(t, &out, "pipeline", func(tr *tracer) {
		ch := make(chan int)
		go func() {
			for i := 0; i < 5; i++ {
				time.Sleep(ms(10))
				ch <- i
				tr.log("producer sent %d", i)
			}
			close(ch)
			tr.log("producer closed")
		}()
		for {
			v, ok := <-ch
			if !ok {
				tr.log("consumer saw close")
				break
			}
			tr.log("consumer got %d", v)
		}
	})

	run(t, &out, "pingpong", func(tr *tracer) {
		ping, pong := make(chan int), make(chan int)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := 0; i < 5; i++ {
				time.Sleep(ms(3))
				ping <- i
				tr.log("A sent %d", i)
				v := <-pong
				tr.log("A got %d", v)
			}
			close(ping)
		}()
		go func() {
			defer wg.Done()
			for v := range ping {
				tr.log("B got %d", v)
				time.Sleep(ms(5))
				pong <- v * 10
				tr.log("B replied %d", v*10)
			}
			tr.log("B done")
		}()
		wg.Wait()
		tr.log("all done")
	})

	run(t, &out, "workerpool", func(tr *tracer) {
		jobs := make(chan int, 4)
		results := make(chan int)
		var wg sync.WaitGroup
		for w := 0; w < 3; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := range jobs {
					tr.log("job %d start", j)
					time.Sleep(ms((j*7)%13 + 1))
					results <- j
				}
			}()
		}
		go func() {
			for j := 0; j < 12; j++ {
				jobs <- j
				tr.log("queued job %d", j)
			}
			close(jobs)
			wg.Wait()
			close(results)
		}()
		n := 0
		for r := range results {
			tr.log("result %d", r)
			n++
			if n%4 == 0 {
				time.Sleep(ms(3))
			}
		}
		tr.log("collected %d", n)
	})

	run(t, &out, "select_timeout", func(tr *tracer) {
		data := make(chan int)
		ctx, cancel := context.WithTimeout(context.Background(), ms(95))
		defer cancel()
		go func() {
			for i, d := range []int{30, 20, 41, 60, 10} {
				time.Sleep(ms(d))
				select {
				case data <- i:
				case <-ctx.Done():
					tr.log("sender stops: %v", ctx.Err())
					return
				}
			}
		}()
	loop:
		for {
			select {
			case v := <-data:
				tr.log("recv %d", v)
			case <-time.After(ms(25)):
				tr.log("timeout")
			case <-ctx.Done():
				tr.log("ctx done: %v", ctx.Err())
				break loop
			}
		}
		time.Sleep(ms(200))
	})

	run(t, &out, "requests", func(tr *tracer) {
		root, shutdown := context.WithCancel(context.Background())
		work := []int{10, 50, 31, 47, 20, 35}
		var wg sync.WaitGroup
		for i, w := range work {
			wg.Add(1)
			go func() {
				defer wg.Done()
				time.Sleep(ms(i * 5))
				ctx, cancel := context.WithTimeout(root, ms(40))
				defer cancel()
				tr.log("req %d start", i)
				select {
				case <-time.After(ms(w)):
					tr.log("req %d done", i)
				case <-ctx.Done():
					tr.log("req %d aborted: %v cause=%v", i, ctx.Err(), context.Cause(ctx))
				}
			}()
		}
		time.Sleep(ms(58))
		tr.log("shutdown")
		shutdown()
		wg.Wait()
	})

	run(t, &out, "errgroup", func(tr *tracer) {
		g, ctx := errgroup.WithContext(context.Background())
		g.SetLimit(2)
		dur := []int{30, 10, 20, 15, 12, 25}
		for i, d := range dur {
			g.Go(func() error {
				tr.log("task %d start", i)
				select {
				case <-time.After(ms(d)):
					if i == 2 {
						tr.log("task %d fails", i)
						return errors.New("boom")
					}
					tr.log("task %d ok", i)
					return nil
				case <-ctx.Done():
					tr.log("task %d canceled: %v", i, context.Cause(ctx))
					return ctx.Err()
				}
			})
		}
		err := g.Wait()
		tr.log("wait: %v ctxerr=%v", err, ctx.Err())
	})

	run(t, &out, "ticker_slow", func(tr *tracer) {
		ctx, cancel := context.WithTimeout(context.Background(), ms(105))
		defer cancel()
		tk := time.NewTicker(ms(10))
		defer tk.Stop()
		n := 0
		for {
			select {
			case v := <-tk.C:
				n++
				tr.log("tick %d scheduled %d", n, v.Sub(tr.base).Milliseconds())
				if n == 3 {
					time.Sleep(ms(25))
					tr.log("slow handler done")
				}
			case <-ctx.Done():
				tr.log("stop: %v after %d ticks", ctx.Err(), n)
				return
			}
		}
	})

	run(t, &out, "semaphore", func(tr *tracer) {
		sem := make(chan struct{}, 2)
		var wg sync.WaitGroup
		dur := []int{25, 10, 30, 10, 20, 15}
		for i, d := range dur {
			wg.Add(1)
			go func() {
				defer wg.Done()
				time.Sleep(ms(i))
				sem <- struct{}{}
				tr.log("job %d acquired", i)
				time.Sleep(ms(d))
				<-sem
				tr.log("job %d released", i)
			}()
		}
		wg.Wait()
		tr.log("all released")
	})

	if err := os.WriteFile("../vectors/traces.txt", []byte(out.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
