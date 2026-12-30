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
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MenuItem is an entry of a menu.
type MenuItem struct {
	// Label is the text of the entry.
	Label string
	// Icon is the icon before it, if any.
	Icon string
	// Danger draws the entry in the colour of errors, for destructive
	// actions.
	Danger bool
	// Disabled makes the entry inert.
	Disabled bool
	// Selected marks the entry that holds the current value of a dropdown.
	Selected bool
	// OnClick runs when the entry is chosen, after the menu has closed.
	OnClick func()
}

// MenuOptions are the options of a menu.
type MenuOptions struct {
	// AlignEnd aligns the right edge of the menu with the right edge of its
	// anchor, for anchors at the end of a row.
	AlignEnd bool
	// MatchWidth makes the menu at least as wide as its anchor, for dropdowns.
	MatchWidth bool
}

// menuEdge is the room that a menu leaves between itself and the edge of the window, in dp: a panel that is wider or taller
// than the window, or that a font makes taller, stays within its edge, and what it holds beyond the room on its side scrolls.
const menuEdge = 8

// Menu shows the entries below the anchor while open is true: a press outside the menu, or Escape, closes it, and so does
// choosing an entry. The entries are made as the menu opens, from what items gives then; while it is open, each says the
// label of the item at its place, and does what that item does, as items gives them, so that a menu that is open as the
// language changes says its entries in the new one. Where items gives more or fewer of them, as an item that comes once
// what it needs has loaded, the entries are made again: an entry would stand for another item than the one that it was
// made as.
func Menu(k Ctx, anchor ui.Element, open *ui.Signal[bool], items func() []MenuItem, o MenuOptions) {
	cs := k.Colors()
	place := ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4, EdgeMargin: menuEdge}
	originX := float32(0)
	if o.AlignEnd {
		place.Align, originX = s.End, 1
	}
	// How the menu comes and goes: what makes the menu outlives it, it unrolls from the box of its anchor, and rolls up into it as it
	// goes.
	pop := newPop(k, popMenu, DefaultSpatial, false).growsFrom(anchor)
	ui.Watch(open.Get, func(opened, was bool) {
		if was && !opened {
			pop.out()
		}
	})
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		minWidth := func() float32 {
			if o.MatchWidth {
				return max(112, anchor.Size().Get().Width)
			}
			return 112
		}
		panel.Style(s.Padding(8, 0), s.Radius(CornerLarge), k.Background(cs.SurfaceContainer),
			s.MinWidth(minWidth), s.MaxWidth(func() float32 { return max(minWidth(), 280) }), k.Elevation(3))
		panel.FocusGroup(ui.Vertical).Role(ui.RoleMenu)
		// Where the menu is is what the census asks of it: it is in the window.
		en := k.register(panel, Node{Role: RoleMenu, Enabled: true, Modal: true}, liveNode{})
		if en != nil {
			en.opens = scopeOf{modal: true}
		}
		paints(k, panel, en, func(*ui.Painter, ui.Rect) { k.Env.PaintsAgain() }, nil)
		pop.in(panel, originX)
		now := ui.NewMemoFunc(items, nil)
		// The entries keep their elements, and the focus that one has, as the items change (entryIDs).
		var identity entryIDs
		ids := ui.NewMemoFunc(func() []int { return identity.of(now.Get()) }, slices.Equal)
		ui.ScrollView().Style(s.Shrink(1)).Children(func() {
			// The entry that takes the focus as the menu opens, the one chosen or else the first that can be: entries that
			// come as it is open leave the focus where it is.
			first, opening := -1, true
			if i := focusIndex(ui.Untrack(now.Get)); i >= 0 {
				first = ui.Untrack(ids.Get)[i]
			}
			// The elements of the entries, and the entry that had the focus last, to hand it on as that entry goes.
			elements, focused := map[int]ui.Element{}, -1
			// The entries that the menu opens with come in one after the other (Entrance), the first few of them: entered counts them. A
			// menu is in view whole, unlike a long list, so the entries after the last that takes part come in with it: none is
			// there before one above it.
			entered := 0
			ui.For(ids.Get, func(id int) int { return id }, func(id int) {
				// The item of the entry as it is, and as it was last where the list has it no more.
				var item MenuItem
				at := func(items []MenuItem, ids []int) {
					if i := slices.Index(ids, id); i >= 0 && i < len(items) {
						item = items[i]
					}
				}
				at(ui.Untrack(now.Get), ui.Untrack(ids.Get))
				live := func() MenuItem {
					at(now.Get(), ids.Get())
					return item
				}
				el := menuItem(k, anchor, open, ui.Untrack(live), live, opening && id == first)
				if opening {
					Pose(el, Entrance(k, min(entered, StaggerMax-1)))
					entered++
				}
				elements[id] = el
				ui.Effect(func() {
					if el.Focused() {
						focused = id
					}
				})
				// An element that goes has lost the focus by then, which the effect saw it have.
				ui.OnCleanup(func() {
					delete(elements, id)
					if focused != id || !open.Peek() {
						return
					}
					for _, other := range ui.Untrack(ids.Get) {
						if next, ok := elements[other]; ok {
							next.Focus()
							return
						}
					}
				})
			})
			opening = false
		})
	}, place)
}

// entryIDs tells the entries of a menu that is open apart as its items change: as many items as before are the same
// entries at their places, which say other labels, as in another language, and where there are more or fewer, the entry of a
// label stays that of the label, and the others are new.
type entryIDs struct {
	labels []string
	ids    []int
	next   int
}

// of gives the entry of each of items.
func (e *entryIDs) of(items []MenuItem) []int {
	ids := make([]int, len(items))
	used := make([]bool, len(e.ids))
	for i, item := range items {
		ids[i] = -1
		if len(items) == len(e.ids) {
			ids[i] = e.ids[i]
			continue
		}
		for j, label := range e.labels {
			if !used[j] && label == item.Label {
				ids[i], used[j] = e.ids[j], true
				break
			}
		}
	}
	labels := make([]string, len(items))
	for i, item := range items {
		labels[i] = item.Label
		if ids[i] < 0 {
			ids[i] = e.next
			e.next++
		}
	}
	e.labels, e.ids = labels, ids
	return slices.Clone(ids)
}

// focusIndex is the item that takes the focus as a menu opens: the one that is chosen, or else the first that is not
// disabled, and -1 where all are.
func focusIndex(items []MenuItem) int {
	selected := hasSelected(items)
	for i, item := range items {
		if !item.Disabled && (item.Selected || !selected) {
			return i
		}
	}
	return -1
}

func hasSelected(items []MenuItem) bool {
	for _, item := range items {
		if item.Selected && !item.Disabled {
			return true
		}
	}
	return false
}

// menuItem is an entry of a menu of the anchor, made as item is, which says the label of live and does what live does.
func menuItem(k Ctx, anchor ui.Element, open *ui.Signal[bool], item MenuItem, live func() MenuItem, focus bool) ui.Element {
	cs := k.Colors()
	foreground, iconColor := cs.OnSurface, cs.OnSurfaceVariant
	if item.Selected {
		foreground, iconColor = cs.OnSecondaryContainer, cs.OnSecondaryContainer
	}
	if item.Danger {
		foreground, iconColor = cs.Error, cs.Error
	}
	if item.Disabled {
		foreground = cs.OnSurface.Alpha(0.38)
		iconColor = foreground
	}
	el, in, en := press(k, pressSpec{
		id: item.Label, role: RoleMenuItem,
		name:     func() string { return live().Label },
		disabled: func() bool { return live().Disabled },
		onClick: func() func() {
			return func() {
				run := peek(live).OnClick
				open.Set(false)
				if run != nil {
					// A dialog that the entry opens grows from the anchor of the menu, which stays, and not from the entry,
					// which goes with the menu.
					done := k.Env.activate(anchor)
					run()
					done()
				}
			}
		},
	})
	// An entry is 48 dp high, and as high as its lines need where the text is larger, or longer than the menu is wide.
	el.Style(s.MinHeight(48), s.PaddingX(12), s.PaddingY(4), s.Gap(12), s.Justify(s.Start), k.TextColor(foreground))
	if item.Selected {
		el.Style(k.Background(cs.SecondaryContainer))
	}
	// What assistive technology is told: an entry of a menu, and not a plain button.
	el.Role(ui.RoleMenuItem)
	if focus {
		el.AutoFocus()
	}
	paintPress(k, el, en, in, func() Radii { return Radii{} }, k.Color(foreground))
	el.Children(func() {
		if item.Icon != "" {
			Icon(k, item.Icon, 24, iconColor, 0)
		}
		Label(k, func() string { return live().Label }, Type(BodyLarge), foreground, Breakable()).Style(s.Grow(1), s.Shrink(1))
	})
	return el
}

// Choice is an entry of a dropdown.
type Choice struct {
	// Value identifies the entry.
	Value string
	// Label is the text of the entry.
	Label string
}

// DropdownSpec describes a dropdown.
type DropdownSpec struct {
	// ID names the dropdown for the automation of the end-to-end tests (Element.Key), as it is made.
	ID string
	// Value is the value of the chosen entry; none is chosen when no entry has
	// it.
	Value string
	// Choices are the entries.
	Choices []Choice
	// OnSelect runs with the value of the entry the user chose.
	OnSelect func(value string)
	// Disabled makes the dropdown inert.
	Disabled bool
	// Width is the width in dp; 240 by default.
	Width float32
	// Color is the colour of the field when it is set, the highest surface
	// container otherwise: a field on a card of that colour needs another one to show.
	Color Color
}

// DropdownValue is what Dropdown takes: a DropdownSpec, which it reads once, or a function giving one, which it follows.
type DropdownValue interface {
	DropdownSpec | func() DropdownSpec
}

// label is the label of the chosen entry.
func (d DropdownSpec) label() string {
	for _, choice := range d.Choices {
		if choice.Value == d.Value {
			return choice.Label
		}
	}
	return ""
}

// Dropdown is a filled field that shows the chosen entry and opens a menu of all
// of them.
func Dropdown[D DropdownValue](k Ctx, spec D) ui.Element {
	d := follow[DropdownSpec](spec)
	cs := k.Colors()
	open := ui.NewSignal(false)
	el, in, en := press(k, pressSpec{
		id: peek(d).ID, role: RoleButton,
		name:     func() string { return d().label() },
		disabled: func() bool { return d().Disabled || d().OnSelect == nil },
		onClick:  func() func() { return func() { open.Set(!open.Peek()) } },
	})
	content := func() Color {
		if d().Disabled {
			return cs.OnSurface.Alpha(0.38)
		}
		return cs.OnSurface
	}
	turn := k.Animate(func() float32 { return 180 * Flag(open.Get()) }, FastSpatial)
	field := func() s.Color {
		if c := d().Color; c.IsSet() {
			return c.In(k.Env.theme.Get())
		}
		return cs.SurfaceContainerHighest.In(k.Env.theme.Get())
	}
	// The field is 56 dp high, and as high as its label needs when the label goes on more lines than one, or the text is larger.
	el.Style(s.Width(func() float32 {
		if w := d().Width; w != 0 {
			return w
		}
		return 240
	}), s.MinHeight(56), s.PaddingX(16), s.PaddingY(4), s.Gap(8), s.Justify(s.Start), s.Radius(CornerMedium),
		s.Background(field), s.TextColor(func() s.Color { return content().In(k.Env.theme.Get()) }),
		s.BorderWidth(func() float32 {
			if open.Get() || in.keyboard() {
				return 2
			}
			return 0
		}), k.BorderColor(cs.Primary))
	// The border of the focus is the ring of the field.
	el.FocusRing(false)
	in.ownRing = true
	paintPress(k, el, en, in, func() Radii { return Uniform(CornerMedium) }, func() s.Color { return content().In(k.Env.theme.Get()) })
	el.Children(func() {
		Label(k, func() string { return d().label() }, Type(BodyLarge), content, Breakable()).Style(s.Grow(1), s.Shrink(1))
		Icon(k, "expandMore", 24, cs.OnSurfaceVariant, 0).Style(ui.LivePose(ui.AnimatedPose{Rotate: turn}))
	})
	Menu(k, el, open, func() []MenuItem {
		spec := d()
		items := make([]MenuItem, len(spec.Choices))
		for i, choice := range spec.Choices {
			value := choice.Value
			items[i] = MenuItem{Label: choice.Label, Selected: value == spec.Value, OnClick: func() {
				if now := peek(d); now.OnSelect != nil && value != now.Value {
					now.OnSelect(value)
				}
			}}
		}
		return items
	}, MenuOptions{MatchWidth: true})
	return el
}
