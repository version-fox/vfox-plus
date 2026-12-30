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

// The rise and the entrance that waits (docs/en/dev/design-system.md#the-primitives-of-motion): the entrance of a group of items
// (Entrance), in the two forms that the pages ask for beyond it. A rise is the entrance without its fade, for what is as large as a
// section or a picture: the fade of an entrance is drawn into a layer as large as what fades, for as long as it fades, which a
// section of a page would keep in memory and a processor would paint again in each frame (docs/en/dev/memory.md#motion-and-memory);
// the rise is a pose and nothing else, which makes no layer; a whole section, where the processor draws the window, is laid out where
// it rises from instead (see MoveBy). An entrance that waits sets off a while after the group does, as the results of a palette do
// that come into a panel that is still growing. The web interface does the same with `enter` of mygo/web/src/motion.ts and its local
// copies, on the same numbers.

// enters is the part of the item with the index in a group that comes in on its turn (comes), posed where it is on its way.
func enters(k Ctx, index int, after time.Duration, fade bool) Part {
	rise, in := comes(k, index, after, fade)
	if rise == nil {
		return Part{}
	}
	env := k.Env
	part := Part{pose: func() s.Transform { return s.Transform{Y: env.Whole(rise.Get())} }}
	if in != nil {
		part.alpha = in.Get
	}
	return part
}

// comes has the item with the index in a group come in on its turn: it gives the distance below its place that it is at, which
// starts at StaggerRise dp, sets off in the frame after it is made, after and StaggerDelay after the first item, and settles at 0 on
// the default spatial spring, and, where fade says so, the opacity that it comes in with on the default effects spring. Both are nil
// for an item that does not take part (StaggerDelay), and where the theme or the desktop asks for less motion.
func comes(k Ctx, index int, after time.Duration, fade bool) (rise, in *ui.Animated) {
	delay, takes := StaggerDelay(index)
	theme := k.Env.theme.Peek()
	if !takes || theme.Still(ui.Untrack(ui.Current().Preferences).ReduceMotion) {
		return nil, nil
	}
	rise = ui.NewAnimated(StaggerRise, theme.Motion.DefaultSpatial.RiseAnim())
	if fade {
		in = ui.NewAnimated(0, theme.Motion.DefaultEffects.Anim())
	}
	// It sets off in the frame after the one that shows it where it starts.
	ui.OnFrame(func(ui.Frame) bool {
		up := theme.Motion.DefaultSpatial.RiseAnim()
		up.Delay = after + delay
		rise.Animate(0, up)
		if in != nil {
			fadeIn := theme.Motion.DefaultEffects.Anim()
			fadeIn.Delay = after + delay
			in.Animate(1, fadeIn)
		}
		return false
	})
	return rise, in
}

// risingBlock is Rise for what is as large as a section of a page or as a picture: where the processor draws the window it is laid
// out where it rises from, as MoveBy has what is large come in, and not posed.
func risingBlock(k Ctx, index int) Part {
	if !k.Env.Software.Peek() {
		return Rise(k, index)
	}
	rise, _ := comes(k, index, 0, false)
	if rise == nil {
		return Part{}
	}
	return Part{rise: k.Env.whole(rise)}
}

// EntranceAfter is Entrance that waits: the whole of the entrance sets off after later than it would, which is how long the thing that
// the items come into takes to be ready for them (the results of the command palette come into a panel that is growing).
func EntranceAfter(k Ctx, index int, after time.Duration) Part { return enters(k, index, after, true) }

// Rise is the part of the item with the index in a group that rises into its place, as Entrance has it do and without the fade: it
// starts StaggerRise dp below its place and settles on the default spatial spring, StaggerDelay after the first item. It is for
// what is as large as a section of a page or as a picture, whose fade would be a layer as large as it, and which the processor
// would paint again in each frame of it. The zero Part, which moves nothing, for an item that does not take part and where the theme
// or the desktop asks for less motion.
func Rise(k Ctx, index int) Part { return enters(k, index, 0, false) }

// RiseIn has the element, the item with the index in a group, rise into its place on its turn (Rise): the way to call it for an
// element that no other motion moves. It returns the element.
func RiseIn(k Ctx, el ui.Element, index int) ui.Element { return Pose(el, Rise(k, index)) }

// SectionColumn is the column that holds a section of a page, the title of a group and its list: as wide as the page, and as high as what
// build makes in it. The sections of a page are made so, whether they come in on their turn (RisingSection, Arrivals.Section) or not.
func SectionColumn(build func()) ui.Element {
	return ui.Column().Style(s.Width(s.Fill)).Children(build)
}

// RisingSection is SectionColumn that comes in on its turn among the sections of a page, as the item with the index in a group does: it rises
// StaggerRise dp into its place (risingBlock), StaggerDelay after the first of the first StaggerMax of them, and without a fade, which would be a
// layer as large as the section for as long as it fades (docs/en/dev/memory.md#motion-and-memory). It is in its place at once where the theme
// or the desktop asks for less motion, and for a section after the eighth. It returns the column.
func RisingSection(k Ctx, index int, build func()) ui.Element {
	return Pose(SectionColumn(build), risingBlock(k, index))
}
