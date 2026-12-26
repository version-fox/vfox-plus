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

package ui

import (
	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// versionsLeaving are the rows of the versions installed that are in view as the tab of the versions goes, where they are rows of the
// list of the details (versionsInTheTab) and not of the row of the tab. The list drops a row that goes at once, so those rows stay in it
// while they leave, above the row of the tab, where the options grow in under them: what is left of the block that they make collapses
// from its bottom, the rows drawn as they were and clipped to it, as the part of a short list does (kit.CollapseRoom) and on the same
// spring, and then they go. The list keeps the rows that it has made: no row is made for it, the rows out of view go at once, and no
// layer is drawn.
//
// A person who comes back to the versions before the rows have gone finds them where they were: they grow back on the same spring,
// above the row of the tab, under which the options collapse, and they stay above it until the view goes on.
type versionsLeaving struct {
	k kit.Ctx
	// on says that rows are leaving or growing back, and back that the person came back to the versions while they left.
	on, back *mui.Signal[bool]
	// versions are those that leave, in the order of the list, spans where each lies in the block, and els their rows.
	versions []string
	spans    map[string]leavingSpan
	els      []mui.Element
	// whole is how high the block is, and left how much of it is there, both in dp from its top.
	whole float32
	left  *mui.Animated
	loop  *mui.FrameLoop
}

// leavingSpan is where a row that leaves lies in the block: how far under its top, and how high it is.
type leavingSpan struct{ top, height float32 }

// leavingRow is a row of a version that may leave.
type leavingRow struct {
	version string
	el      mui.Element
}

// newVersionsLeaving makes the leaving of the rows of one view of the details.
func newVersionsLeaving(k kit.Ctx) *versionsLeaving {
	l := &versionsLeaving{k: k, on: mui.NewSignal(false), back: mui.NewSignal(false), left: mui.NewAnimated(0, mui.Animation{})}
	l.loop = mui.OnFrame(l.step)
	return l
}

// above tells whether rows of the versions are in the list above the row of the tab, and not after it, on the tab of tab, which a
// binding follows: kept, those that leave (versions), as the options come or while they grow back, and all, every version, once
// those that came back are whole.
func (l *versionsLeaving) above(tab string) (kept, all bool) {
	on, back := l.on.Get(), l.back.Get()
	switch {
	case tab == tabOptions:
		return on && !back, false
	case back && on:
		return true, false
	}
	return false, back
}

// start has the rows leave, those in view from the first version down. Nothing leaves where the theme or the desktop asks for less
// motion. Rows that are growing back leave again from what is left of them, whichever rows are given.
func (l *versionsLeaving) start(rows []leavingRow) {
	theme := mui.Untrack(l.k.Env.Theme)
	if l.on.Peek() && l.back.Peek() {
		l.back.Set(false)
		l.take(false)
		l.turn(0)
		return
	}
	l.back.Set(false)
	if len(rows) == 0 || theme.Still(mui.Untrack(mui.Current().Preferences).ReduceMotion) {
		return
	}
	l.versions, l.els = l.versions[:0], l.els[:0]
	l.spans = make(map[string]leavingSpan, len(rows))
	top := rows[0].el.LayoutBounds().Y
	l.whole = 0
	for _, row := range rows {
		bounds := row.el.LayoutBounds()
		l.versions = append(l.versions, row.version)
		l.els = append(l.els, row.el)
		l.spans[row.version] = leavingSpan{top: bounds.Y - top, height: bounds.H}
		l.whole = bounds.Y - top + bounds.H
	}
	l.take(false)
	l.left.Jump(l.whole)
	l.on.Set(true)
	l.left.Animate(0, theme.Motion.DefaultSpatial.Anim())
	l.loop.Start()
}

// reverse has the rows that leave grow back where they are, as the person comes back to the versions before they have gone: what is
// cut off comes out from under what shows.
func (l *versionsLeaving) reverse() {
	l.back.Set(true)
	l.take(true)
	l.turn(l.whole)
}

// turn takes the block from what is left of it toward goal, from rest: without the speed that it had the other way, which would cut
// off more of what shows for a few frames before it came back.
func (l *versionsLeaving) turn(goal float32) {
	l.left.Jump(l.left.Get())
	l.left.Animate(goal, mui.Untrack(l.k.Env.Theme).Motion.DefaultSpatial.Anim())
	l.loop.Start()
}

// take has the rows that leave take input and be read by assistive technology, or not: what goes takes no press and is not read.
func (l *versionsLeaving) take(input bool) {
	for _, el := range l.els {
		if el.Valid() {
			el.IgnoreInput(!input).AccessHidden(!input)
		}
	}
}

// stop ends the leaving, or what came back, where the view goes on to another tab, or to the versions to download: the rows that
// stay are whole again and take input, and go where the rows of that view are.
func (l *versionsLeaving) stop() {
	l.back.Set(false)
	if !l.on.Peek() {
		return
	}
	l.on.Set(false)
	l.take(true)
}

// step is what the loop does in each frame while the rows leave or grow back: once less than half a dp of them is left to go, or to
// come, which shows nothing, that is over, without waiting for the spring to settle past where it goes.
func (l *versionsLeaving) step(mui.Frame) bool {
	if !l.on.Peek() {
		return false
	}
	goal := float32(0)
	if l.back.Peek() {
		goal = l.whole
	}
	if left := l.left.Get(); left-goal > 0.5 || goal-left > 0.5 {
		return true
	}
	l.on.Set(false)
	return false
}

// clip has el, the row of version, show what is left of it while it leaves.
func (l *versionsLeaving) clip(el mui.Element, version string) {
	el.Style(s.Dynamic(func() s.Attr {
		if !l.on.Get() {
			return s.Of()
		}
		span, ok := l.spans[version]
		if !ok {
			return s.Of()
		}
		height := func() float32 { return min(max(l.left.Get()-span.top, 0), span.height) }
		return s.Of(s.Height(height), s.Overflow(s.Clip))
	}))
}
