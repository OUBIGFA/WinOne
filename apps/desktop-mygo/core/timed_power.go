package core

import (
	"fmt"
	"math"
	"reflect"
	"time"

	"github.com/egoist/mygo/ui"
	"winone/internal/timedpower"
	"winone/modules/nativeui/bindui"
)

// TimedPower shares one live task between the page and the global sidebar.
// Reads run off the UI thread. An idle task never keeps a polling timer alive.
type TimedPower struct {
	env        *Env
	Status     *timedpower.Snapshot
	Err        string
	clock      *ui.Signal[time.Time]
	cancelTick func()
	reading    bool
	generation uint64
	closed     bool
}

func NewTimedPower(env *Env) *TimedPower { return &TimedPower{env: env} }

func (p *TimedPower) Read() {
	p.read(nil)
}

func (p *TimedPower) read(clock *ui.Context) {
	if p.reading || p.closed {
		return
	}
	p.reading = true
	version := p.generation
	post := p.env.Post
	if clock != nil {
		post = clock.Post
	}
	p.env.spawn(func() {
		var s timedpower.Snapshot
		err := p.env.Host.CallInto("timed-power.snapshot", nil, &s)
		post(func() {
			p.reading = false
			if p.closed || version != p.generation {
				return
			}
			if err != nil {
				if p.Err == err.Error() {
					return
				}
				p.Err = err.Error()
			} else {
				if p.Err == "" && reflect.DeepEqual(p.Status, &s) {
					return
				}
				p.Update(s)
			}
			if clock != nil {
				bindui.Notify(clock)
			}
		})
	})
}

// Invalidate prevents an older read from undoing a start/cancel operation.
func (p *TimedPower) Invalidate() { p.generation++ }

func (p *TimedPower) Update(s timedpower.Snapshot) {
	p.Invalidate()
	if !s.Active {
		p.stopClock()
	}
	p.Status = &s
	p.Err = ""
}

func (p *TimedPower) Clear() { p.Invalidate(); p.stopClock(); p.Status = nil; p.Err = "" }
func (p *TimedPower) Close() { p.closed = true; p.Clear() }

func (p *TimedPower) stopClock() {
	if p.cancelTick != nil {
		p.cancelTick()
		p.cancelTick, p.clock = nil, nil
	}
}

// Clock is shared by the sidebar and the page. A document refresh between
// pointer down and up removes the pressed element, so ordinary ticks and
// unchanged Host replies must update only the timer text and progress.
func (p *TimedPower) Clock() func() time.Time {
	if p.clock != nil {
		return p.clock.Get
	}
	c := ui.Current()
	now := ui.NewSignal(time.Now())
	p.clock = now
	var tick func()
	tick = func() {
		now.Set(time.Now())
		p.read(c)
		p.cancelTick = c.After(time.Second, tick)
	}
	p.cancelTick = c.After(time.Second, tick)
	return now.Get
}

func PowerRemaining(deadline, now time.Time) string {
	seconds := int(math.Ceil(max(0, deadline.Sub(now).Seconds())))
	return fmt.Sprintf("%02d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
}
