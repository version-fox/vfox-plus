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
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The entrance of a group of items (docs/en/dev/design-system.md#the-primitives-of-motion): they settle one after another, each on
// a spring of its own, from a little below where they end and transparent. It moves the items themselves, by their live pose and
// opacity, and makes no layer: the transitions of the toolkit that fade and move a view draw it in a layer, which costs the
// memory that the desktop does without them for (docs/en/dev/memory.md#motion-and-memory). The web interface does the same
// with `enter` of mygo/web/src/motion.ts, on the same numbers.
const (
	// StaggerMax is how many items of a group take part: the first ones. A long list is not staggered whole, since what is
	// below the fold is not seen to arrive, and the entrance would last as long as the list is long; the items after the
	// last that takes part are in their places from the start.
	StaggerMax = 8
	// StaggerStep is how long after an item the next one sets off.
	StaggerStep = 30 * time.Millisecond
	// StaggerRise is how far below its place an item starts, in dp. The whole entrance takes the delay of the last item,
	// 210 ms, and the time that the default spatial spring needs to settle (about 0.5 s): well within the 1.4 s that a page
	// that has just been shown is awake for.
	StaggerRise = 12
)

// StaggerDelay is how long after the entrance begins the item with the index (from 0) sets off, and whether it takes part: the
// first StaggerMax items do, StaggerStep apart; the others do not, and are in their places from the start.
func StaggerDelay(index int) (time.Duration, bool) {
	if index < 0 || index >= StaggerMax {
		return 0, false
	}
	return time.Duration(index) * StaggerStep, true
}

// Entrance is the part of the item with the index in a group that comes in: StaggerRise dp below its place and transparent as it
// is made, it sets off in the frame after, StaggerDelay after the first item, and settles in its place on the default spatial
// spring while it fades in on the default effects spring, which does not overshoot. It is made as the view of its item is, and
// gives the zero Part, which moves nothing, for an item that does not take part, and where the theme or the desktop asks for less
// motion: the item is then in its place in the first frame. Give the part to Pose, with those of the other motions of the element.
func Entrance(k Ctx, index int) Part {
	delay, takes := StaggerDelay(index)
	theme := k.Env.theme.Peek()
	if !takes || theme.Still(ui.Untrack(ui.Current().Preferences).ReduceMotion) {
		return Part{}
	}
	rise := ui.NewAnimated(StaggerRise, theme.Motion.DefaultSpatial.RiseAnim())
	fade := ui.NewAnimated(0, theme.Motion.DefaultEffects.Anim())
	// It sets off in the frame after the one that shows it where it starts.
	ui.OnFrame(func(ui.Frame) bool {
		up, in := theme.Motion.DefaultSpatial.RiseAnim(), theme.Motion.DefaultEffects.Anim()
		up.Delay, in.Delay = delay, delay
		rise.Animate(0, up)
		fade.Animate(1, in)
		return false
	})
	return Part{pose: func() s.Transform { return s.Transform{Y: rise.Get()} }, alpha: fade.Get}
}

// Stagger has the element, the item with the index in a group, come in on its turn (Entrance): the way to call it for an element
// that no other motion moves. It returns the element.
func Stagger(k Ctx, el ui.Element, index int) ui.Element { return Pose(el, Entrance(k, index)) }
