// gen_test.go writes tests/vectors/ops.txt: random scripts of timer, ticker, context and channel
// operations executed by the REAL Go runtime under a fake clock (testing/synctest), with the
// observed result of every operation. tests/test_golden.tg replays the same scripts against
// tigr_task and must produce the same results.
//
//   go test -run TestGenOps ./tests/golden        (writes ../vectors/ops.txt)
//
// Format: one operation per line, "op args<TAB>expected"; a line "---" starts a new scenario.
package golden

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type key int

type env struct {
	t        *testing.T
	base     time.Time
	rng      *rand.Rand
	out      *strings.Builder
	timers   [6]*time.Timer
	tickers  [4]*time.Ticker
	ctxs     [12]context.Context
	cancels  [12]context.CancelCauseFunc
	chans    [5]chan int
	hasTimer [6]bool
	hasTick  [4]bool
	hasCtx   [12]bool
	hasChan  [5]bool
	hasCause [12]bool
}

func (e *env) ms() int64 { return time.Since(e.base).Milliseconds() }

func (e *env) emit(line, result string) { fmt.Fprintf(e.out, "%s\t%s\n", line, result) }

func recvStr(c <-chan time.Time, base time.Time) string {
	select {
	case v := <-c:
		return fmt.Sprint("val@", v.Sub(base).Milliseconds())
	default:
		return "none"
	}
}

func b(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func errName(err error) string {
	switch {
	case err == nil:
		return "nil"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline"
	}
	return err.Error()
}

func (e *env) pickCtx() int {
	for {
		i := e.rng.Intn(12)
		if i == 0 || e.hasCtx[i] {
			return i
		}
	}
}

func (e *env) ctxAt(i int) context.Context {
	if i == 0 {
		return context.Background()
	}
	return e.ctxs[i]
}

func (e *env) step() {
	r := e.rng
	switch r.Intn(30) {
	case 0, 1, 2, 3, 4:
		d := []int{0, 1, 2, 5, 10, 17, 40, 100, 3000}[r.Intn(9)]
		if r.Intn(3) == 0 {
			d = r.Intn(30)
		}
		line := fmt.Sprintf("sleep %d", d)
		time.Sleep(time.Duration(d) * time.Millisecond)
		synctest.Wait()
		e.emit(line, "")
	case 5:
		n := r.Intn(6)
		d := []int{0, 1, 5, 10, 25, 100}[r.Intn(6)]
		if e.hasTimer[n] {
			e.timers[n].Stop()
		}
		e.timers[n] = time.NewTimer(time.Duration(d) * time.Millisecond)
		e.hasTimer[n] = true
		e.emit(fmt.Sprintf("timer %d %d", n, d), "")
	case 6, 7:
		n := r.Intn(6)
		if e.hasTimer[n] {
			e.emit(fmt.Sprintf("tstop %d", n), b(e.timers[n].Stop()))
		}
	case 8:
		n := r.Intn(6)
		d := []int{0, 1, 5, 10, 25, 100}[r.Intn(6)]
		if e.hasTimer[n] {
			e.emit(fmt.Sprintf("treset %d %d", n, d), b(e.timers[n].Reset(time.Duration(d)*time.Millisecond)))
		}
	case 9, 10:
		n := r.Intn(6)
		if e.hasTimer[n] {
			e.emit(fmt.Sprintf("trecv %d", n), recvStr(e.timers[n].C, e.base))
		}
	case 11:
		n := r.Intn(4)
		p := []int{1, 3, 10, 25}[r.Intn(4)]
		if e.hasTick[n] {
			e.tickers[n].Stop()
		}
		e.tickers[n] = time.NewTicker(time.Duration(p) * time.Millisecond)
		e.hasTick[n] = true
		e.emit(fmt.Sprintf("ticker %d %d", n, p), "")
	case 12:
		n := r.Intn(4)
		if e.hasTick[n] {
			e.tickers[n].Stop()
			e.emit(fmt.Sprintf("kstop %d", n), "")
		}
	case 13:
		n := r.Intn(4)
		p := []int{1, 3, 10, 25}[r.Intn(4)]
		if e.hasTick[n] {
			e.tickers[n].Reset(time.Duration(p) * time.Millisecond)
			e.emit(fmt.Sprintf("kreset %d %d", n, p), "")
		}
	case 14, 15:
		n := r.Intn(4)
		if e.hasTick[n] {
			e.emit(fmt.Sprintf("krecv %d", n), recvStr(e.tickers[n].C, e.base))
		}
	case 16, 17:
		// contexts: cancel / cancel-cause / timeout / deadline children
		n := 1 + r.Intn(11)
		p := e.pickCtx()
		parent := e.ctxAt(p)
		var line string
		switch r.Intn(7) {
		case 0:
			ctx, cancel := context.WithCancel(parent)
			e.ctxs[n], e.cancels[n] = ctx, func(c error) { cancel() }
			line = fmt.Sprintf("cc %d %d", n, p)
		case 1:
			ctx, cancel := context.WithCancelCause(parent)
			e.ctxs[n], e.cancels[n] = ctx, cancel
			line = fmt.Sprintf("ccc %d %d", n, p)
		case 2:
			d := r.Intn(60) - 5
			ctx, cancel := context.WithTimeout(parent, time.Duration(d)*time.Millisecond)
			e.ctxs[n], e.cancels[n] = ctx, func(c error) { cancel() }
			line = fmt.Sprintf("ct %d %d %d", n, p, d)
		case 3:
			t := e.ms() + int64(r.Intn(70)-5)
			ctx, cancel := context.WithDeadline(parent, e.base.Add(time.Duration(t)*time.Millisecond))
			e.ctxs[n], e.cancels[n] = ctx, func(c error) { cancel() }
			line = fmt.Sprintf("cd %d %d %d", n, p, t)
		case 4:
			t := e.ms() + int64(r.Intn(70)-5)
			code := 10 + r.Intn(5)
			ctx, cancel := context.WithDeadlineCause(parent, e.base.Add(time.Duration(t)*time.Millisecond), fmt.Errorf("e%d", code))
			e.ctxs[n], e.cancels[n] = ctx, func(c error) { cancel() }
			line = fmt.Sprintf("cdc %d %d %d %d", n, p, t, code)
		case 5:
			k := key(r.Intn(3))
			v := r.Intn(100)
			e.ctxs[n] = context.WithValue(parent, k, v)
			e.cancels[n] = nil
			line = fmt.Sprintf("cv %d %d %d %d", n, p, int(k), v)
		case 6:
			e.ctxs[n] = context.WithoutCancel(parent)
			e.cancels[n] = nil
			line = fmt.Sprintf("cwc %d %d", n, p)
		}
		e.hasCtx[n] = true
		synctest.Wait()
		e.emit(line, "")
	case 18, 19:
		n := 1 + r.Intn(11)
		if e.hasCtx[n] && e.cancels[n] != nil {
			if r.Intn(2) == 0 {
				e.cancels[n](nil)
				e.emit(fmt.Sprintf("cancel %d", n), "")
			} else {
				code := 10 + r.Intn(5)
				e.cancels[n](fmt.Errorf("e%d", code))
				e.emit(fmt.Sprintf("cancelcause %d %d", n, code), "")
			}
			synctest.Wait()
		}
	case 20, 21, 22, 23:
		n := r.Intn(12)
		if n == 0 || e.hasCtx[n] {
			c := e.ctxAt(n)
			done := "0"
			if d := c.Done(); d != nil {
				select {
				case <-d:
					done = "1"
				default:
				}
			}
			dl := int64(-1)
			if d, ok := c.Deadline(); ok {
				dl = d.Sub(e.base).Milliseconds()
			}
			e.emit(fmt.Sprintf("show %d", n), fmt.Sprintf("err=%s cause=%s done=%s dl=%d", errName(c.Err()), errName(context.Cause(c)), done, dl))
		}
	case 24:
		n := r.Intn(12)
		if n == 0 || e.hasCtx[n] {
			k := key(r.Intn(3))
			v := e.ctxAt(n).Value(k)
			s := "nil"
			if v != nil {
				s = fmt.Sprint(v)
			}
			e.emit(fmt.Sprintf("val %d %d", n, int(k)), s)
		}
	case 25:
		n := r.Intn(5)
		c := []int{0, 0, 1, 2, 3}[r.Intn(5)]
		e.chans[n] = make(chan int, c)
		e.hasChan[n] = true
		e.emit(fmt.Sprintf("mk %d %d", n, c), "")
	case 26, 27:
		n := r.Intn(5)
		if e.hasChan[n] {
			v := r.Intn(100)
			res := ""
			func() {
				defer func() {
					if recover() != nil {
						res = "closed"
					}
				}()
				select {
				case e.chans[n] <- v:
					res = "sent"
				default:
					res = "full"
				}
			}()
			e.emit(fmt.Sprintf("snb %d %d", n, v), res)
		}
	case 28:
		n := r.Intn(5)
		if e.hasChan[n] {
			res := ""
			select {
			case v, ok := <-e.chans[n]:
				if ok {
					res = fmt.Sprintf("v%d", v)
				} else {
					res = "closed"
				}
			default:
				res = "empty"
			}
			e.emit(fmt.Sprintf("rnb %d", n), res)
		}
	case 29:
		n := r.Intn(5)
		if e.hasChan[n] {
			res := "ok"
			func() {
				defer func() {
					if recover() != nil {
						res = "panic"
					}
				}()
				close(e.chans[n])
			}()
			e.emit(fmt.Sprintf("close %d", n), res)
			e.emit(fmt.Sprintf("len %d", n), fmt.Sprintf("%d/%d", len(e.chans[n]), cap(e.chans[n])))
		}
	}
}

func TestGenOps(t *testing.T) {
	var out strings.Builder
	for seed := int64(1); seed <= 400; seed++ {
		s := seed
		synctest.Test(t, func(t *testing.T) {
			e := &env{t: t, base: time.Now(), rng: rand.New(rand.NewSource(s)), out: &out}
			for i := 0; i < 60; i++ {
				e.step()
			}
			// stop everything so the bubble can end
			for i := range e.tickers {
				if e.hasTick[i] {
					e.tickers[i].Stop()
				}
			}
			for i := range e.cancels {
				if e.cancels[i] != nil {
					e.cancels[i](nil)
				}
			}
			synctest.Wait()
		})
		out.WriteString("---\n")
	}
	if err := os.WriteFile("../vectors/ops.txt", []byte(out.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
