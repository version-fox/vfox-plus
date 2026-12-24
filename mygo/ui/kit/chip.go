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

const (
	chipHeight = 32
	chipIcon   = 18
)

// ChipSpec describes a filter chip.
type ChipSpec struct {
	// ID names the chip for the automation of the end-to-end tests (Element.Key), as it is made.
	ID string
	// Label is the text of the chip.
	Label string
	// Selected tells whether the filter is on.
	Selected bool
	// OnClick runs when the user flips the filter.
	OnClick func()
	// Disabled makes the chip inert.
	Disabled bool
}

// ChipValue is what FilterChip takes: a ChipSpec, which it reads once, or a function giving one, which it follows.
type ChipValue interface {
	ChipSpec | func() ChipSpec
}

// FilterChip is a Material 3 filter chip: an 8 dp pill with an outline while
// the filter is off, and a secondary container with a check mark while it is on
// (docs/en/dev/design-system.md#components). It morphs with a spatial spring: the
// corners grow to the full height when the filter comes on and pinch to 4 dp
// while the chip is pressed, and the check mark slides in by widening the chip.
func FilterChip[C ChipValue](k Ctx, spec C) ui.Element {
	c := follow[ChipSpec](spec)
	env := k.Env
	cs := k.Colors()
	el, in, en := press(k, pressSpec{
		id: peek(c).ID, role: RoleButton,
		name:     func() string { return c().Label },
		selected: func() bool { return c().Selected },
		choice:   ui.RoleToggleButton,
		disabled: func() bool { return c().Disabled },
		onClick:  func() func() { return peek(c).OnClick },
	})
	if en != nil {
		en.node.Choice = true
	}
	// The chip breathes while the pointer is over it, and its corners pinch while it is pressed.
	in.breathes(k)
	selection := k.Animate(func() float32 { return Flag(c().Selected) }, FastSpatial)
	pressed := k.Animate(func() float32 { return Flag(in.pressing()) }, FastSpatial)
	const full = chipHeight / 2
	radius := func() float32 {
		return min(max(Lerp(Lerp(CornerSmall, full, selection.Get()), CornerExtraSmall, pressed.Get()), 0), full)
	}
	content := func() s.Color {
		t := env.theme.Get()
		if c().Disabled {
			return cs.OnSurface.Alpha(0.38).In(t)
		}
		return cs.OnSurfaceVariant.In(t).Mix(cs.OnSecondaryContainer.In(t), selection.Get())
	}
	border := func() s.Color {
		t := env.theme.Get()
		if c().Disabled {
			return cs.OnSurface.Alpha(0.12).In(t)
		}
		return cs.OutlineVariant.Alpha(1 - selection.Get()).In(t)
	}
	// A label that does not fit goes on as many lines as it needs, where the chip is as high as they are, and not cut by an
	// ellipsis: the label is the name of a choice. A line of it is 32 dp high, with the border that is 1 dp at each side.
	el.Style(s.Shrink(1), s.MinWidth(0), s.MinHeight(chipHeight), s.PaddingX(12), s.PaddingY((chipHeight-Type(LabelLarge).Line-2)/2),
		s.Radius(radius), s.TextColor(content),
		s.Background(func() s.Color { return cs.SecondaryContainer.Alpha(selection.Get()).In(env.theme.Get()) }),
		s.BorderWidth(1), s.BorderColor(border))
	paintPress(k, el, en, in, func() Radii { return Uniform(radius()) }, content)
	ink := func() Color { return Fixed(content()) }
	return el.Children(func() {
		// The check mark and the space after it have no width while the filter is off. The room that they take grows from nothing as
		// the filter is turned on, and collapses as it is turned off, on the spring that morphs the chip, which gives a little: the
		// label settles into its place, and the chips after it follow. The check is clipped to that room, so it is drawn as it is
		// uncovered, and no layer is made (the theme draws no transitions, Theme.Transitions, whose layers cost memory); where the
		// theme moves nothing, or the desktop asks for less motion, it comes and goes at once.
		ui.Row().Key("check").Style(s.Overflow(s.ClipX)).Children(func() {
			ui.Show(func() bool { return c().Selected }, func() {
				ui.Row().Style(s.Dynamic(func() s.Attr {
					return s.Of(s.Enter(s.Collapse(true)), s.Exit(s.Collapse(true)),
						transition(env.theme.Get(), FastSpatial, ui.Transition{Pose: true}))
				})).Children(func() {
					Icon(k, "check", chipIcon, ink, 0).Style(s.Margin(0, 8, 0, 0))
				})
			})
		})
		Label(k, func() string { return c().Label }, Type(LabelLarge), ink, Breakable()).Style(s.Shrink(1))
		touchTarget(chipHeight)
	})
}
