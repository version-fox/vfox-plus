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

// Segment is a button of a ButtonGroup.
type Segment struct {
	// Value identifies the segment.
	Value string
	// Label is the text of the button.
	Label string
	// Count is the number that the Label says, which rolls as it changes, as that of a button does (ButtonSpec.Count): a tab that says
	// how many it holds (`Versions (3)`). The segment is named by the whole label, and fits as wide as the label and the places of its
	// number are. Whether the segment has a count is read as it is made; the number follows the spec. It is nil for a label that says no
	// number that changes.
	Count func() int
	// Icon is shown before the label, if any.
	Icon string
	// Tooltip describes the segment.
	Tooltip string
}

// ButtonGroupSpec describes a connected button group.
type ButtonGroupSpec struct {
	// ID names the group for the automation of the end-to-end tests (Element.Key), as it is made.
	ID string
	// Segments are the buttons, each kept while its value is.
	Segments []Segment
	// Selected is the value of the selected segment.
	Selected string
	// OnSelect runs with the value of a segment that the user chose.
	OnSelect func(value string)
	// Expand makes the group as wide as its space, its buttons sharing it.
	Expand bool
	// MaxWidth is the width in dp that the group has, or 0 for as much as it wants. A group that is wider than that
	// gives up what it can do without, the least visible first: 4 dp of the padding at each side of a segment (12 dp is
	// what Material 3 has), then the icons, and then 4 dp and 8 dp more. It measures the labels to know, so the fit
	// follows the language, the font and the text scale, and the page need not know how wide a group is.
	MaxWidth float32
	// Collapse makes the group a dropdown when its segments do not fit MaxWidth even when they give up all that they can:
	// the choice stays one choice, in the room that there is. Whether a group may collapse is read as it is made.
	Collapse bool
	// CollapsedName makes a group that collapses an icon button with the icon of the selected segment, which opens a menu
	// of them all, rather than a dropdown: for the header of a section, which has no room for a field. It names the
	// button, given the label of the selected segment.
	CollapsedName func(selected string) string
}

// ButtonGroupValue is what ButtonGroup takes: a ButtonGroupSpec, which it reads once, or a function giving one, which it
// follows.
type ButtonGroupValue interface {
	ButtonGroupSpec | func() ButtonGroupSpec
}

// segmentFit is how the segments of a group are drawn: with their icons or without, and with so much padding at each
// side.
type segmentFit struct {
	icons   bool
	padding float32
}

// segmentFits are what a group gives up to fit, from what it has at its best to the least that it can be: each is
// narrower than the one before.
var segmentFits = [...]segmentFit{
	{icons: true, padding: 16}, {icons: true, padding: 12}, {padding: 16}, {padding: 12}, {padding: 8},
}

// segmentGap is the space in dp between two segments.
const segmentGap = 2

// fit picks the first of the segmentFits in which the group is not wider than MaxWidth, or the last one when none is, and
// says whether it is. It measures at the text scale of the theme, which a binding that calls it follows.
func (g ButtonGroupSpec) fit(k Ctx) (segmentFit, bool) {
	if g.MaxWidth <= 0 || g.Expand || len(g.Segments) == 0 {
		return segmentFits[0], true
	}
	scale := k.TextScale()
	labels := make([]float32, len(g.Segments))
	for i, seg := range g.Segments {
		labels[i] = k.saidWidth(seg.Label, seg.Count, Type(LabelLarge), scale)
	}
	for _, fit := range segmentFits {
		width := float32(segmentGap * (len(g.Segments) - 1))
		for i, seg := range g.Segments {
			inner := labels[i]
			if fit.icons && seg.Icon != "" {
				inner += buttonIcon + segmentIconGap
			}
			width += max(segmentMinWidth, 2*fit.padding+inner)
		}
		if width <= g.MaxWidth {
			return fit, true
		}
	}
	return segmentFits[len(segmentFits)-1], false
}

// groupMode is how a group shows: its row of segments, a dropdown, or an icon button with a menu.
type groupMode int

const (
	groupRow groupMode = iota
	groupDropdown
	groupMenu
)

// mode is how the group shows, which follows its fit.
func (g ButtonGroupSpec) mode(k Ctx) groupMode {
	_, fits := g.fit(k)
	switch {
	case fits || !g.Collapse:
		return groupRow
	case g.CollapsedName != nil:
		return groupMenu
	}
	return groupDropdown
}

// ButtonGroup is a connected button group with a single selection
// (docs/en/dev/design-system.md#components): the outer corners are fully round, the
// inner ones 8 dp; the selected button becomes fully round, and a button that is
// pressed pinches its inner corners to 4 dp. A group that may collapse shows as a dropdown or a menu while its segments do
// not fit, and as its row again once they do.
func ButtonGroup[G ButtonGroupValue](k Ctx, spec G) ui.Element {
	g := follow[ButtonGroupSpec](spec)
	first := peek(g)
	if !first.Collapse {
		return groupRowOf(k, g)
	}
	holder := ui.Row()
	return holder.Children(func() {
		ui.DynamicOn(func() groupMode { return g().mode(k) }, func(mode groupMode) {
			switch mode {
			case groupMenu:
				groupMenuOf(k, g)
			case groupDropdown:
				Dropdown(k, func() DropdownSpec {
					spec := g()
					choices := make([]Choice, len(spec.Segments))
					for i, seg := range spec.Segments {
						choices[i] = Choice{Value: seg.Value, Label: seg.Label}
					}
					return DropdownSpec{ID: spec.ID, Value: spec.Selected, Choices: choices, OnSelect: spec.OnSelect, Width: spec.MaxWidth, Disabled: spec.OnSelect == nil}
				})
			default:
				groupRowOf(k, g)
			}
		})
	})
}

// groupMenuOf is the group as an icon button with the icon of the selected segment, which has the choices in a menu.
func groupMenuOf(k Ctx, g func() ButtonGroupSpec) ui.Element {
	return IconButton(k, func() IconButtonSpec {
		spec := g()
		items := make([]MenuItem, len(spec.Segments))
		selected := Segment{}
		for i, seg := range spec.Segments {
			if seg.Value == spec.Selected {
				selected = seg
			}
			items[i] = MenuItem{Label: seg.Label, Icon: seg.Icon, Selected: seg.Value == spec.Selected, OnClick: func() {
				if now := peek(g); seg.Value != now.Selected {
					now.OnSelect(seg.Value)
				}
			}}
		}
		return IconButtonSpec{
			ID: spec.ID, Kind: TonalIconButton, Icon: selected.Icon, Tooltip: spec.CollapsedName(selected.Label),
			Menu: items, MenuAlignEnd: true, Disabled: spec.OnSelect == nil,
		}
	})
}

// groupRowOf is the row of the segments of the group.
func groupRowOf(k Ctx, g func() ButtonGroupSpec) ui.Element {
	row := ui.Row().Style(s.Gap(segmentGap)).FocusGroup(ui.Horizontal)
	if id := peek(g).ID; hasKey(id) {
		row.Key(id)
	}
	fit := ui.NewMemo(func() segmentFit {
		f, _ := g().fit(k)
		return f
	})
	values := func() []string {
		segments := g().Segments
		values := make([]string, len(segments))
		for i, seg := range segments {
			values[i] = seg.Value
		}
		return values
	}
	return row.Children(func() {
		ui.For(values, func(v string) string { return v }, func(value string) {
			// Where the segment is in the group, and what it is now.
			at := func() (Segment, bool, bool) {
				segments := g().Segments
				for i, seg := range segments {
					if seg.Value == value {
						return seg, i == 0, i == len(segments)-1
					}
				}
				return Segment{Value: value}, false, false
			}
			connectedButton(k, g, at, fit.Get)
		})
	})
}

// The size of a segment: the least that it is wide, and the space between its icon and its label.
const (
	segmentMinWidth = 48
	segmentIconGap  = 8
)

func connectedButton(k Ctx, g func() ButtonGroupSpec, at func() (Segment, bool, bool), fit func() segmentFit) {
	env := k.Env
	cs := k.Colors()
	segment := func() Segment {
		seg, _, _ := at()
		return seg
	}
	selected := func() bool { return segment().Value == g().Selected }
	inert := func() bool { return g().OnSelect == nil }
	el, in, en := press(k, pressSpec{
		id: peek(segment).Value, role: RoleButton,
		name:     func() string { return segment().Label },
		tooltip:  func() string { return segment().Tooltip },
		selected: selected, disabled: inert, choice: ui.RoleToggleButton,
		onClick: func() func() {
			return func() {
				if spec := peek(g); spec.OnSelect != nil {
					spec.OnSelect(peek(segment).Value)
				}
			}
		},
	})
	if en != nil {
		en.node.Choice = true
	}
	colors := func() (container, content Color) {
		container, content = cs.SecondaryContainer, cs.OnSecondaryContainer
		if selected() {
			container, content = cs.Primary, cs.OnPrimary
		}
		if inert() {
			container = cs.OnSurface.Alpha(0.1)
		}
		return container, content
	}
	content := func() Color {
		_, c := colors()
		return c
	}
	selection := k.Animate(func() float32 { return Flag(selected()) }, FastSpatial)
	pressed := k.Animate(func() float32 { return Flag(in.pressing()) }, FastSpatial)
	const full = buttonHeight / 2
	radii := func() Radii {
		inner := min(max(Lerp(Lerp(CornerSmall, full, selection.Get()), CornerExtraSmall, pressed.Get()), 0), full)
		left, right := inner, inner
		if _, first, _ := at(); first {
			left = full
		}
		if _, _, last := at(); last {
			right = full
		}
		return Radii{left, right, right, left}
	}
	// As high as a button, and as its label needs beyond that: at 225 % its line is 45 dp.
	el.Style(s.MinHeight(buttonHeight), s.MinWidth(segmentMinWidth), s.PaddingX(func() float32 { return fit().padding }), s.Gap(segmentIconGap),
		s.Background(func() s.Color {
			c, _ := colors()
			return c.In(env.theme.Get())
		}), s.TextColor(func() s.Color { return content().In(env.theme.Get()) }), radiiAttr(radii))
	if peek(g).Expand {
		el.Style(s.Grow(1), s.Basis(0))
	}
	paintPress(k, el, en, in, radii, func() s.Color { return content().In(env.theme.Get()) })
	el.Children(func() {
		ui.Show(func() bool { return fit().icons && segment().Icon != "" }, func() {
			Icon(k, func() string { return segment().Icon }, buttonIcon, content, 0)
		})
		label := func() string { return segment().Label }
		plain := func() { Line(k, label, Type(LabelLarge), content).Style(s.Shrink(1)) }
		if peek(segment).Count == nil {
			plain()
		} else {
			// The number of the label rolls, as that of a button does: in a single line, as the label of a segment is.
			count := func() int {
				if c := segment().Count; c != nil {
					return c()
				}
				return -1
			}
			countedLabel(k, label, count, Type(LabelLarge), content, 1, plain)
		}
		touchTarget(buttonHeight)
	})
}

// SplitButtonSpec describes a split button.
type SplitButtonSpec struct {
	// ID names the button for the automation of the end-to-end tests (Element.Key), as it is made.
	ID string
	// Label is the text of the action.
	Label string
	// Icon is the icon of the action, if any.
	Icon string
	// OnClick runs the action.
	OnClick func()
	// Tooltip is the tip of the action: what it does with the key that does it, where it has one. The arrow that points down
	// opens the menu from the action, with the keyboard.
	Tooltip string
	// MenuTooltip names the trailing button.
	MenuTooltip string
	// Items are the entries of the menu.
	Items []MenuItem
	// Disabled makes both buttons inert.
	Disabled bool
	// Filled fills the buttons with the primary colour, for the main action of a
	// page.
	Filled bool
	// Wrap has the label of the action go on as many lines as it needs where what
	// holds the button has not the room for it, for a button on a row of its own. It is read as the button is made.
	Wrap bool
}

// SplitButtonValue is what SplitButton takes: a SplitButtonSpec, which it reads once, or a function giving one, which it
// follows.
type SplitButtonValue interface {
	SplitButtonSpec | func() SplitButtonSpec
}

// SplitButton is a button with an action and a menu next to it. The trailing
// button, which opens the menu, becomes a circle while the menu is open.
func SplitButton[B SplitButtonValue](k Ctx, spec B) ui.Element {
	b := follow[SplitButtonSpec](spec)
	first := peek(b)
	env := k.Env
	cs := k.Colors()
	colors := func() (container, content Color) {
		container, content = cs.SecondaryContainer, cs.OnSecondaryContainer
		spec := b()
		if spec.Filled {
			container, content = cs.Primary, cs.OnPrimary
		}
		if spec.Disabled {
			container, content = cs.OnSurface.Alpha(0.1), cs.OnSurface.Alpha(0.38)
		}
		return container, content
	}
	container := func() s.Color {
		c, _ := colors()
		return c.In(env.theme.Get())
	}
	contentInk := func() Color {
		_, c := colors()
		return c
	}
	content := func() s.Color { return contentInk().In(env.theme.Get()) }
	const (
		full         = buttonHeight / 2
		inner        = CornerExtraSmall
		pressedInner = CornerSmall
	)
	pair := ui.Row().Style(s.Gap(2))
	if hasKey(first.ID) {
		pair.Key(first.ID)
	}
	if first.Wrap {
		pair.Style(s.MaxWidth(s.Percent(100)))
	}
	disabled := func() bool { return b().Disabled }
	return pair.Children(func() {
		lead, in, en := press(k, pressSpec{
			id: "action", role: RoleButton,
			name: func() string { return b().Label }, disabled: disabled, tooltip: func() string { return b().Tooltip },
			onClick: func() func() { return peek(b).OnClick },
		})
		open := ui.NewSignal(false)
		lead.OnKey(func(key ui.KeyEvent) bool {
			if key.Key != ui.KeyDown || key.Mods != 0 || ui.Untrack(disabled) {
				return false
			}
			open.Set(true)
			return true
		})
		pressed := k.Animate(func() float32 { return Flag(in.pressing()) }, FastSpatial)
		// The lead is as high as its label needs, as a button is: at 225 % the line of a label is 45 dp, and a fixed height of 40 cut it top
		// and bottom. The trailing button is as high as the lead.
		radii := func() Radii {
			corner := Lerp(inner, pressedInner, pressed.Get())
			return Radii{full, corner, corner, full}
		}
		lead.Style(s.MinHeight(buttonHeight), s.Padding(0, 12, 0, 16), s.Gap(8), s.Background(container), s.TextColor(content),
			s.AlignSelf(s.Stretch), radiiAttr(radii))
		if first.Wrap {
			// Lines of the wrapped label keep clear of the edges, and one line is as high as before.
			padding := func() s.Edges {
				y := max(0, (buttonHeight-Type(LabelLarge).Line*k.TextScale())/2)
				return s.Pad(y, 12, y, 16)
			}
			lead.Style(s.MinWidth(0), s.Shrink(1), s.Padding(padding))
		}
		paintPress(k, lead, en, in, radii, content)
		lead.Children(func() {
			ui.Show(func() bool { return b().Icon != "" }, func() {
				Icon(k, func() string { return b().Icon }, buttonIcon, contentInk, 0)
			})
			if first.Wrap {
				Label(k, func() string { return b().Label }, Type(LabelLarge), contentInk, Breakable()).Style(s.Shrink(1))
			} else {
				Line(k, func() string { return b().Label }, Type(LabelLarge), contentInk)
			}
			touchTarget(buttonHeight)
		})

		trail, tin, ten := press(k, pressSpec{
			id: "menu", role: RoleButton,
			name:     func() string { return b().MenuTooltip },
			tooltip:  func() string { return b().MenuTooltip },
			selected: open.Get, disabled: disabled,
			onClick: func() func() { return func() { open.Set(!open.Peek()) } },
		})
		state := k.Animate(func() float32 { return Flag(open.Get()) }, FastSpatial)
		tpressed := k.Animate(func() float32 { return Flag(tin.pressing()) }, FastSpatial)
		tradii := func() Radii {
			radius := Lerp(Lerp(inner, pressedInner, tpressed.Get()), full, state.Get())
			return Radii{radius, full, full, radius}
		}
		trail.Style(s.Width(44), s.NoShrink(true), s.AlignSelf(s.Stretch), s.Background(container), s.TextColor(content), radiiAttr(tradii))
		paintPress(k, trail, ten, tin, tradii, content)
		turn := k.Animate(func() float32 { return 180 * Flag(open.Get()) }, FastSpatial)
		trail.Children(func() {
			// The chevron turns over while the menu is open.
			Icon(k, "expandMore", 22, contentInk, 0).Style(ui.LivePose(ui.AnimatedPose{Rotate: turn}))
			touchTarget(buttonHeight)
		})
		Menu(k, trail, open, func() []MenuItem { return b().Items }, MenuOptions{AlignEnd: true})
	})
}
