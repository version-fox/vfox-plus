// Copyright 2026 Han Li and contributors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package pages

// What the drawn parts of a task share (the wave, the row of the stages and the mark): the clock that each of them is awake by, the
// touches that wake them together, and the springs that their frames step. A part is awake on touch (docs/en/dev/design-system.md#awake-on-touch):
// it is touched at its entrance, while the pointer is over its row or moves over it, on a key or a scroll, and when the state of its task changes, and a
// task that runs holds it awake (kit.TouchState) for as long as it runs; its energy eases out over the tail after, and then it draws no frame,
// runs no timer and asks for no tick.

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// taskStill says that nothing of a task moves: the theme moves nothing, or the desktop or the phone asks for less motion.
func taskStill(k kit.Ctx) bool {
	return ui.Untrack(k.Theme).Still(ui.Untrack(ui.Current().Preferences).ReduceMotion)
}

// Motion says how the drawn parts of the tasks of an application move.
type Motion struct {
	// Tail is how long a part keeps moving after the last touch: kit.DesktopTail by default, kit.PhoneTail for a finger, which covers what it touches.
	Tail time.Duration
}

// tail is the tail of the motion, which is the desktop's where it says none.
func (m Motion) tail() time.Duration {
	if m.Tail <= 0 {
		return kit.DesktopTail
	}
	return m.Tail
}

// The most that the springs of a part take as one step: a frame that comes after a long rest, or from a display that paints slowly, moves them by
// no more than the display's frame, so that they do not jump.
const (
	longestStep = 50 * time.Millisecond
	firstStep   = 16 * time.Millisecond
)

// ticker steps the springs of a drawing, frame by frame: begin starts a frame, to moves a value one step towards its target on a spring.
type ticker struct {
	last time.Time
	// dt is the seconds that the frame steps the springs by.
	dt float64
	// still takes every value to its target at once, as with less motion, and moving says that a value moved in this frame.
	still, moving bool
}

// begin starts a frame at now.
func (t *ticker) begin(now time.Time, still bool) {
	t.dt = 0
	if !t.last.IsZero() {
		step := longestStep
		if !t.moving {
			step = firstStep
		}
		t.dt = min(max(now.Sub(t.last), 0), step).Seconds()
	}
	t.last, t.still, t.moving = now, still, false
}

// sprung is a value on its spring: where it is and how fast it goes. It starts at the first target that it is given.
type sprung struct {
	x, v float32
	set  bool
}

// to moves v towards target on the spring sp, as far as the frame takes it, and returns where it is.
func (t *ticker) to(v *sprung, target float32, sp kit.Spring) float32 {
	if !v.set {
		v.x, v.v, v.set = target, 0, true
		return target
	}
	if v.x == target && v.v == 0 {
		return target
	}
	if t.still {
		v.x, v.v = target, 0
		return target
	}
	var rests bool
	v.x, v.v, rests = sp.Step(v.x, v.v, target, t.dt)
	if !rests {
		t.moving = true
	}
	return v.x
}

// mixColor is the colour between a and b, with t from 0 (a) to 1 (b). The colours of the theme are made by the constructors of style, which mark them
// set, and so is the mix: a literal would draw in a painter and show nothing as a background.
func mixColor(a, b s.Color, t float32) s.Color {
	t = min(max(t, 0), 1)
	lerp := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return s.RGBA(lerp(a.R, b.R), lerp(a.G, b.G), lerp(a.B, b.B), float32(lerp(a.A, b.A))/255)
}

// region is a drawn part that is awake on touch: its clock, the element that it is drawn on and the time of its window.
type region struct {
	el   ui.Element
	wake *kit.Awake
	now  func() time.Time
}

// poke touches the part for a moment, and paints it again where it rested, which draws the first of the frames that follow.
func (r *region) poke(kind kit.Touch) {
	now := r.now()
	rested := !r.wake.Awake(now)
	r.wake.Poke(kind, now)
	if rested {
		r.el.Repaint()
	}
}

// hold touches the part while on says, and lets go of it when it does not.
func (r *region) hold(kind kit.Touch, on bool) {
	now := r.now()
	rested := !r.wake.Awake(now)
	r.wake.Hold(kind, on, now)
	if rested && on {
		r.el.Repaint()
	}
}

// Touches wakes the drawn parts of one row of the list of the tasks, or of the dock, together: the pointer that is over the row holds them, a key or a
// scroll on it touches them for a moment, and the keyboard focus that is on what it holds wakes them as it comes. The state of a task touches the
// parts that show it by itself. A window that is hidden, or that is not the one in use, stops them at once.
type Touches struct {
	k     kit.Ctx
	c     *ui.Context
	tail  time.Duration
	parts []*region
}

// NewTouches makes the touches of a row, whose parts move as motion says.
func NewTouches(k kit.Ctx, motion Motion) *Touches {
	return &Touches{k: k, c: ui.Current(), tail: motion.tail()}
}

// part makes the clock of a part that is drawn on el, which the touches wake with the others of the row.
func (t *Touches) part(el ui.Element, entrance time.Duration) *region {
	r := &region{el: el, wake: t.k.NewAwake(kit.AwakeSpec{Tail: t.tail, Entrance: entrance}), now: t.c.Now}
	t.parts = append(t.parts, r)
	// A part that goes with the view that made it is touched no more.
	ui.OnCleanup(func() { t.parts = slices.DeleteFunc(t.parts, func(other *region) bool { return other == r }) })
	return r
}

// poke touches every part for a moment.
func (t *Touches) poke(kind kit.Touch) {
	for _, r := range t.parts {
		r.poke(kind)
	}
}

// Attach has what touches el, the element of the row, touch the parts of the row. A part that is made after it is touched too.
func (t *Touches) Attach(el ui.Element) {
	el.OnHover(func(in bool) {
		for _, r := range t.parts {
			r.hold(kit.TouchPointer, in)
		}
	})
	el.OnKey(func(ui.KeyEvent) bool {
		t.poke(kit.TouchKey)
		return false
	})
	el.OnScroll(func(ui.ScrollEvent) bool {
		t.poke(kit.TouchScroll)
		return false
	})
	ui.Effect(func() {
		if el.FocusWithin() {
			t.poke(kit.TouchKey)
		}
	})
	active, hidden := t.c.WindowActive(), t.c.WindowHidden()
	ui.Effect(func() {
		paused := !active.Get() || hidden.Get()
		now := t.c.Now()
		for _, r := range t.parts {
			r.wake.Pause(paused, now)
			r.el.Repaint()
		}
	})
}
