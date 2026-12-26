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
type versionsLeaving struct {
	k  kit.Ctx
	on *mui.Signal[bool]
	// versions are those that leave, in the order of the list, spans where each lies in the block, and els their rows.
	versions []string
	spans    map[string]leavingSpan
	els      []mui.Element
	// left is how much of the block is still there, in dp from its top.
	left *mui.Animated
	loop *mui.FrameLoop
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
	l := &versionsLeaving{k: k, on: mui.NewSignal(false), left: mui.NewAnimated(0, mui.Animation{})}
	l.loop = mui.OnFrame(l.step)
	return l
}

// shows tells whether the rows that leave are in the list, under tab, which a binding follows.
func (l *versionsLeaving) shows(tab string) bool { return l.on.Get() && tab == tabOptions }

// start has the rows leave, those in view from the first version down. Nothing leaves where the theme or the desktop asks for less
// motion.
func (l *versionsLeaving) start(rows []leavingRow) {
	theme := mui.Untrack(l.k.Env.Theme)
	if len(rows) == 0 || theme.Still(mui.Untrack(mui.Current().Preferences).ReduceMotion) {
		return
	}
	l.versions, l.els = l.versions[:0], l.els[:0]
	l.spans = make(map[string]leavingSpan, len(rows))
	top, whole := rows[0].el.LayoutBounds().Y, float32(0)
	for _, row := range rows {
		bounds := row.el.LayoutBounds()
		l.versions = append(l.versions, row.version)
		l.els = append(l.els, row.el)
		l.spans[row.version] = leavingSpan{top: bounds.Y - top, height: bounds.H}
		whole = bounds.Y - top + bounds.H
		// What goes takes no press and is not read.
		row.el.IgnoreInput(true).AccessHidden(true)
	}
	l.left.Jump(whole)
	l.on.Set(true)
	l.left.Animate(0, theme.Motion.DefaultSpatial.Anim())
	l.loop.Start()
}

// stop ends the leaving where the view goes on to another tab, or to the versions to download, before the rows have gone: those that
// stay are whole again and take input.
func (l *versionsLeaving) stop() {
	if !l.on.Peek() {
		return
	}
	l.on.Set(false)
	for _, el := range l.els {
		if el.Valid() {
			el.IgnoreInput(false).AccessHidden(false)
		}
	}
}

// step is what the loop does in each frame while the rows leave: once less than half a dp of them is left, which shows nothing, they
// go, without waiting for the spring to settle past nothing.
func (l *versionsLeaving) step(mui.Frame) bool {
	if !l.on.Peek() {
		return false
	}
	if l.left.Get() > 0.5 {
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
