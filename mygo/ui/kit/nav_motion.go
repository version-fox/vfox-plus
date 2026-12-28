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

package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The motion of the navigation (docs/en/dev/design-system.md#the-chrome-in-motion): the badge of a destination pops in as its count
// rises above zero and pops out as it falls to zero, and rolls its digits while it stays and the count changes; and the icon of a
// destination that becomes selected bounces. Each is a spring of the kit on the fast spatial scheme, which asks for frames only
// while it moves, and each is at its end at once where the theme or the desktop asks for less motion (Theme.Still). None makes a
// layer: a pose is the scale of one small part. The web interface does the same with the animations of
// mygo/web/src/badge-motion.ts and rail-motion.ts, on the same numbers.

const (
	// NavBounceFrom is the scale that the icon of a destination that becomes selected starts from, before it settles in its size on the
	// fast spatial spring, which takes it past its size by about 3 % and back.
	NavBounceFrom = 0.7
	// badgeInkFrom and badgeInkTo are how far the pill of a badge has grown where its digits begin to be drawn and where they are
	// drawn fully: the digits are never scaled (text under a scale makes a font for each of the sizes that it passes through, 25 of
	// them about 8 MB of memory, docs/en/dev/memory.md#motion-and-memory), so they come with the pill that grows under them, and go
	// as it shrinks away.
	badgeInkFrom = 0.5
	badgeInkTo   = 0.9
	// badgePopFloor is the least scale that the pill of a badge is given: a pose of 0 keeps the size, and the fast spatial spring goes
	// a little below 0 as the pill shrinks away.
	badgePopFloor = 0.001
)

// iconBounce is the scale of the icon of a destination, which a pose of the icon follows: 1 at rest, NavBounceFrom as the
// destination becomes selected, settling in 1 on the fast spatial spring. The destination that is selected as it is made does not
// bounce, nor does one that becomes selected where the theme or the desktop asks for less motion.
func iconBounce(k Ctx, selected func() bool) *ui.Animated {
	scale := ui.NewAnimated(1, ui.Animation{})
	ready := false
	// The theme is read too, as Ctx.Animate reads it: a destination that is always selected follows no signal else.
	ui.Watch(func() bool { k.Env.theme.Get(); return selected() }, func(now, _ bool) {
		if !ready {
			ready = true
			return
		}
		theme := k.Theme()
		if !now || theme.Still(ui.Current().Preferences().ReduceMotion) {
			return
		}
		scale.Jump(NavBounceFrom)
		scale.Animate(1, theme.Motion.FastSpatial.Anim())
	})
	return scale
}

// badgeLife is the life of the badge of a destination: whether it is in the tree, which it is while the count is above zero and
// while it pops out, and the scale of its pill, which is 1 while it shows a count, 0 where it has none and goes between them on the
// fast spatial spring.
type badgeLife struct {
	// pop is the scale of the pill, which the digits follow.
	pop *ui.Animated
	// shown says that the badge is in the tree.
	shown *ui.Signal[bool]
	// last is the last count above zero, which the badge keeps saying while it pops out.
	last int
}

// newBadgeLife makes the life of the badge that count gives, as the view of its destination is made; the badge of a destination that
// has a count as it is made is there, in its size, and does not pop in.
func newBadgeLife(k Ctx, count func() int) *badgeLife {
	present := func() bool { return count() > 0 }
	life := &badgeLife{
		pop:   ui.NewAnimated(Flag(ui.Untrack(present)), ui.Animation{}),
		shown: ui.NewSignal(ui.Untrack(present)),
		last:  max(ui.Untrack(count), 0),
	}
	type state struct{ present, settled bool }
	ready := false
	// One watch reads both, so that the pill is made to move before what ends its move is told: that it settled, which is the
	// moment that it has gone, and the badge with it.
	ui.Watch(func() state { return state{present(), life.pop.Settled()} }, func(now, before state) {
		if !ready {
			ready = true
			return
		}
		theme := k.Theme()
		still := theme.Still(ui.Current().Preferences().ReduceMotion)
		switch {
		case now.present && !before.present:
			life.shown.Set(true)
			if still {
				life.pop.Jump(1)
			} else {
				life.pop.Animate(1, theme.Motion.FastSpatial.Anim())
			}
		case !now.present && before.present:
			if still {
				life.pop.Jump(0)
				life.shown.Set(false)
			} else {
				life.pop.Animate(0, theme.Motion.FastSpatial.Anim())
			}
		case !now.present && now.settled && !before.settled:
			life.shown.Set(false)
		}
	})
	return life
}

// count is the count that the badge says: the one that it has, and the last one while it pops out.
func (b *badgeLife) count(count func() int) func() int {
	return func() int {
		if n := count(); n > 0 {
			b.last = n
		}
		return b.last
	}
}

// ink is how strongly the digits of the badge are drawn, from 0 to 1.
func (b *badgeLife) ink() float32 {
	return clamp01((b.pop.Get() - badgeInkFrom) / (badgeInkTo - badgeInkFrom))
}

// scale is the scale of the pill, never 0, which keeps the size.
func (b *badgeLife) scale() s.Transform {
	return s.Transform{Scale: max(b.pop.Get(), badgePopFloor)}
}
