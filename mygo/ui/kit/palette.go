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

// The command palette (docs/en/dev/design-system.md#components): a dialog of a field and the entries that answer what is
// typed in it, in groups, which the arrow keys choose among while the field keeps the focus, and Enter runs.

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// paletteHeight is the most that the entries of the palette take, in dp, and paletteWidth the widest the palette gets.
const (
	paletteHeight = 440
	paletteWidth  = 640
)

// PaletteResultsAfter is how long after the palette opens its first entries set off: they come into a panel that is still growing
// from the control that opened it, and wait for it to have grown. The entries that come later, as the query changes, do not wait. The
// web interface has the same number (RESULTS_AFTER of mygo/web/src/palette-motion.ts).
const PaletteResultsAfter = 90 * time.Millisecond

// paletteComing says which of the entries that come into the palette in the same frame is which, for the entrance of each: the
// entries that are new come in one after another (Entrance), the first StaggerMax of them, and the entries that stay where they are
// do not move. The first entries, those of the frame that the palette opens in, wait for the panel (PaletteResultsAfter).
type paletteComing struct {
	// made is how many entries were made in this frame, which is the index of the next in the order that they come in.
	made int
	// opening says that the palette has not yet drawn a frame.
	opening bool
	// reset is the loop that starts the count again in the frame after the one that the entries came in.
	reset *ui.FrameLoop
}

// newPaletteComing is the count of the entries of a palette that is made now.
func newPaletteComing() *paletteComing {
	c := &paletteComing{opening: true}
	c.reset = ui.OnFrame(func(ui.Frame) bool {
		c.made, c.opening = 0, false
		return false
	})
	return c
}

// part is the entrance of the entry that is made now: its turn is the number of entries that were made before it in this frame.
func (c *paletteComing) part(k Ctx) Part {
	index := c.made
	c.made++
	c.reset.Start()
	var after time.Duration
	if c.opening {
		after = PaletteResultsAfter
	}
	return EntranceAfter(k, index, after)
}

// PaletteRow is an entry of the command palette.
type PaletteRow struct {
	// ID tells the entries apart.
	ID string
	// Heading is the title of the group that the entry starts, empty for one that goes on with the group of the one before.
	Heading string
	// Title is what the entry does, and Subtitle the line under it.
	Title, Subtitle string
	// Icon is the icon before the text; Avatar, where it is set, is the name of an avatar in its place.
	Icon, Avatar string
	// Run does what the entry says, after the palette has closed.
	Run func()
}

// PaletteSpec describes the command palette.
type PaletteSpec struct {
	// Title names the palette for assistive technology, which Hint, shown in the empty field, says in more words, and Keys
	// says which keys work in it, at its end.
	Title, Hint, Keys func() string
	// Rows are the entries that answer the query, which the palette follows as it follows what Rows reads.
	Rows func(query string) []PaletteRow
	// Empty says that nothing answers the query.
	Empty func(query string) string
	// Mods and Key are the keys that open it, which close it as well.
	Mods ui.Modifiers
	Key  ui.Key
	// Left reports that what the palette is over, such as the page that its entries are of, was left, which closes it; a
	// binding follows it. Without it, only the person closes the palette.
	Left func() bool
}

// ShowPalette opens the command palette; one that is open is left as it is.
func (e *Env) ShowPalette(spec PaletteSpec) {
	e.ShowDialog("palette", func(k Ctx, closeDialog func()) DialogSpec {
		return DialogSpec{
			Headless: true, TitleFunc: spec.Title, MaxWidth: paletteWidth,
			Content: func() { palette(k, spec, closeDialog) },
		}
	})
}

// paletteChoice is the entry that the palette highlights: its ID, and where it was, which the entry that takes its place
// is highlighted at where it goes. The zero value is the first entry.
type paletteChoice struct {
	id string
	at int
}

// palette is what the dialog of the palette holds.
func palette(k Ctx, spec PaletteSpec, closeDialog func()) {
	cs := k.Colors()
	query := ui.NewSignal("")
	rows := ui.NewMemoFunc(func() []PaletteRow { return spec.Rows(query.Get()) }, nil)
	// slots are the entries as the rows of the list are made of them: what an entry is made anew with, and not what it says, which
	// follows the entries as they are now. An entry has a function to run, which the rows could not be told unchanged by (two
	// functions are never equal): each update would make every row anew, and the entries that were there would come in again.
	slots := ui.NewMemoFunc(func() []paletteSlot {
		list := rows.Get()
		out := make([]paletteSlot, len(list))
		for i, row := range list {
			out[i] = paletteSlot{id: row.ID, heading: row.Heading, avatar: row.Avatar}
		}
		return out
	}, slices.Equal[[]paletteSlot])
	// held is the entry that is highlighted, by its ID as soon as there is one, so that entries that come and go around it,
	// as once vfox answers or a task ends, leave it highlighted; moved says that the arrows or the query changed it.
	var held paletteChoice
	moved := ui.NewSignal(0)
	hold := func(choice paletteChoice) {
		held = choice
		moved.Set(moved.Peek() + 1)
	}
	// selected is the index of the entry that Enter runs.
	selected := func() int {
		list := rows.Get()
		moved.Get()
		if len(list) == 0 {
			return 0
		}
		i := slices.IndexFunc(list, func(row PaletteRow) bool { return row.ID == held.id })
		if i < 0 {
			i = max(0, min(held.at, len(list)-1))
		}
		held = paletteChoice{list[i].ID, i}
		return i
	}
	run := func(row PaletteRow) {
		closeDialog()
		if row.Run != nil {
			// What the entry does comes once the palette has gone, whose focus goes back to where it was first.
			ui.Current().Post(row.Run)
		}
	}
	move := func(by int) {
		list := ui.Untrack(rows.Get)
		if n := len(list); n > 0 {
			i := ((ui.Untrack(selected)+by)%n + n) % n
			hold(paletteChoice{list[i].ID, i})
		}
	}
	var input ui.Element
	coming := newPaletteComing()
	if spec.Left != nil {
		ui.Watch(spec.Left, func(left, _ bool) {
			if left {
				closeDialog()
			}
		})
	}
	// Escape closes the palette, which the dialog does, and the keys that open it close it too.
	ui.Column().Style(s.Shrink(1)).OverlayShortcut(spec.Mods, spec.Key, closeDialog).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Padding(8, 20), s.MinHeight(56), s.NoShrink(true)).Children(func() {
			Icon(k, "search", 24, cs.OnSurfaceVariant, 0)
			in := ui.TextInputBase(query).Placeholder(spec.Hint).Capitalize(ui.CapitalizeNone).Autocorrect(false)
			in.OnChange(func() { hold(paletteChoice{}) })
			input = in.Element
			input.Label(spec.Title).AutoFocus().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.MinHeight(40), s.FontSize(func() float32 {
				return Type(BodyLarge).Size * k.TextScale()
			})).OnKey(func(key ui.KeyEvent) bool {
				if key.Mods != 0 {
					return false
				}
				switch key.Key {
				case ui.KeyUp:
					move(-1)
				case ui.KeyDown:
					move(1)
				case ui.KeyEnter:
					if list := ui.Untrack(rows.Get); len(list) > 0 {
						run(list[ui.Untrack(selected)])
					}
				default:
					return false
				}
				return true
			})
			paints(k, input, k.register(input, Node{Role: RoleTextField, Enabled: true}, liveNode{name: spec.Title, text: query.Get}), nil, nil)
		})
		ui.Box().Style(s.Height(1), s.NoShrink(true), k.Background(cs.OutlineVariant))
		list := ui.ScrollView().Style(s.Shrink(1), s.Padding(0, 8), s.MaxHeight(func() float32 {
			_, height := dialogRoom()
			return max(120, min(paletteHeight, height-2*dialogEdge-120))
		})).Role(ui.RoleListBox)
		list.Label(spec.Title)
		list.Children(func() {
			ui.For(slots.Get, paletteKey, func(slot paletteSlot) {
				paletteRow(k, slot, rows, selected, input, run, coming)
			})
			ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
				Label(k, func() string { return spec.Empty(query.Get()) }, Type(BodyMedium), cs.OnSurfaceVariant, Centered(), Breakable()).
					Style(s.Padding(24, 16))
			})
		})
		ui.Box().Style(s.Height(1), s.NoShrink(true), k.Background(cs.OutlineVariant))
		Label(k, spec.Keys, Type(BodySmall), cs.OnSurfaceVariant, Breakable()).Style(s.Padding(8, 20), s.NoShrink(true))
	})
}

// paletteSlot is what a row of the palette is made once for: the entry, the title of its group where it starts it, and its avatar.
type paletteSlot struct{ id, heading, avatar string }

// paletteKey is what an entry is made anew with: it keeps its element while it stays at the head of its group, or in it.
func paletteKey(slot paletteSlot) string { return slot.heading + "\x00" + slot.id }

// paletteRow is an entry of the palette, under the title of its group where it starts it. What it says follows the entry
// as the entries are now.
func paletteRow(k Ctx, slot paletteSlot, rows *ui.Memo[[]PaletteRow], selected func() int, input ui.Element, run func(PaletteRow), coming *paletteComing) {
	cs := k.Colors()
	at := func(list []PaletteRow) int {
		return slices.IndexFunc(list, func(each PaletteRow) bool { return each.ID == slot.id })
	}
	var last PaletteRow
	if list := ui.Untrack(rows.Get); at(list) >= 0 {
		last = list[at(list)]
	}
	now := func() PaletteRow {
		if list := rows.Get(); at(list) >= 0 {
			last = list[at(list)]
		}
		return last
	}
	chosen := func() bool {
		list, i := rows.Get(), selected()
		return i < len(list) && list[i].ID == slot.id
	}
	if slot.heading != "" {
		Label(k, func() string { return now().Heading }, Type(LabelLarge), cs.Primary, Heading()).Style(s.Padding(12, 12, 4, 12))
	}
	name := func() string {
		if subtitle := now().Subtitle; subtitle != "" {
			return now().Title + ", " + subtitle
		}
		return now().Title
	}
	el, in, en := press(k, pressSpec{
		id: slot.id, role: RoleListItem, name: name, selected: chosen,
		onClick: func() func() { return func() { run(ui.Untrack(now)) } },
	})
	foreground := func() Color {
		if chosen() {
			return cs.OnSecondaryContainer
		}
		return cs.OnSurface
	}
	secondary := func() Color {
		if chosen() {
			return cs.OnSecondaryContainer
		}
		return cs.OnSurfaceVariant
	}
	// The field keeps the focus, and the entry that it chooses is what screen readers read.
	el.TabStop(false).Role(ui.RoleOption).Checked(chosen)
	el.Style(s.Gap(12), s.Padding(8, 12), s.MinHeight(48), s.NoShrink(true), s.Align(s.Center), s.Radius(CornerLarge),
		s.Background(func() s.Color {
			if chosen() {
				return cs.SecondaryContainer.In(k.Env.theme.Get())
			}
			return s.Transparent
		}))
	paintPress(k, el, en, in, func() Radii { return Uniform(CornerLarge) }, func() s.Color { return foreground().In(k.Env.theme.Get()) })
	// An entry that is new comes in on its turn; the title of its group, which is not an entry, and the entries that were there stay.
	Pose(el, coming.part(k))
	ui.Effect(func() {
		if chosen() {
			input.ActiveDescendant(el)
			el.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
	el.Children(func() {
		if slot.avatar != "" {
			Avatar(k, AvatarSpec{Name: slot.avatar, Size: 32})
		} else {
			ui.Box().Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				Icon(k, func() string { return now().Icon }, 24, secondary, 0)
			})
		}
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Align(s.Start)).Children(func() {
			Label(k, func() string { return now().Title }, Type(BodyLarge), foreground, Breakable())
			ui.Show(func() bool { return now().Subtitle != "" }, func() {
				Label(k, func() string { return now().Subtitle }, Type(BodySmall), secondary, Lines(2), Breakable())
			})
		})
		ui.Show(chosen, func() { Icon(k, "run", 20, secondary, 0) })
	})
}
