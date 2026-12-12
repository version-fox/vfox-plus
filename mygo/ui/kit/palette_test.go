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
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// paletteOf opens a palette of the entries that list holds, whose Enter writes the ID of the entry that it ran into ran.
func paletteOf(t *testing.T, list *ui.Signal[[]string], ran *[]string) *tested {
	t.Helper()
	h := newTested(t, 800, 600, func(Ctx) {})
	h.env.ShowPalette(PaletteSpec{
		Title: func() string { return "Commands" }, Hint: func() string { return "Type a command" }, Keys: func() string { return "Keys" },
		Rows: func(string) []PaletteRow {
			var rows []PaletteRow
			for _, id := range list.Get() {
				rows = append(rows, PaletteRow{ID: id, Title: "entry " + id, Run: func() { *ran = append(*ran, id) }})
			}
			return rows
		},
		Empty: func(string) string { return "Nothing" },
	})
	h.frame()
	return h
}

// frame draws until what was posted and what moves has settled.
func (h *tested) frame() {
	h.tester.Frame()
	h.tester.Advance(time.Second)
	h.tester.Frame()
}

// The entry that is highlighted stays the one that Enter runs while entries come and go around it, as when a task ends
// and "Clear finished" appears, and where it goes, the one that took its place is highlighted.
func TestTheHighlightOfThePaletteStaysOnItsEntry(t *testing.T) {
	for name, c := range map[string]struct {
		before []string
		downs  int
		after  []string
		want   string
	}{
		"one comes above the one that was moved to":  {before: []string{"a", "b"}, downs: 1, after: []string{"z", "a", "b"}, want: "b"},
		"one comes above the first, nothing moved":   {before: []string{"a", "b"}, downs: 0, after: []string{"z", "a", "b"}, want: "a"},
		"one above the one that was moved to goes":   {before: []string{"a", "b", "c"}, downs: 2, after: []string{"b", "c"}, want: "c"},
		"the one that was moved to goes":             {before: []string{"a", "b", "c"}, downs: 1, after: []string{"a", "c"}, want: "c"},
		"the last, which was moved to, goes":         {before: []string{"a", "b", "c"}, downs: 2, after: []string{"a", "b"}, want: "b"},
		"entries come where there were none to take": {before: []string{}, downs: 0, after: []string{"a", "b"}, want: "a"},
	} {
		t.Run(name, func(t *testing.T) {
			list := ui.NewSignalFunc(c.before, slices.Equal[[]string])
			var ran []string
			h := paletteOf(t, list, &ran)
			for range c.downs {
				h.tester.Key(0, ui.KeyDown)
				h.frame()
			}
			list.Set(c.after)
			h.frame()
			h.tester.Key(0, ui.KeyEnter)
			h.frame()
			if !slices.Equal(ran, []string{c.want}) {
				t.Errorf("Enter ran %q, want %q; the screen shows %q", ran, c.want, h.tester.Texts())
			}
		})
	}
}

// Pressing what is no entry, as the title of a group, the room around the entries or the line of the keys, leaves the
// keyboard with the palette: its keys keep working.
func TestTheKeysOfThePaletteWorkAfterAPressBesideTheEntries(t *testing.T) {
	for _, press := range []string{"heading", "room", "keys"} {
		t.Run(press, func(t *testing.T) {
			var ran []string
			h := newTested(t, 800, 600, func(Ctx) {})
			h.env.ShowPalette(PaletteSpec{
				Title: func() string { return "Commands" }, Hint: func() string { return "Type a command" }, Keys: func() string { return "Keys of it" },
				Rows: func(string) []PaletteRow {
					return []PaletteRow{
						{ID: "a", Heading: "The group", Title: "entry a", Run: func() { ran = append(ran, "a") }},
						{ID: "b", Title: "entry b", Run: func() { ran = append(ran, "b") }},
					}
				},
				Empty: func(string) string { return "Nothing" },
			})
			h.frame()
			switch press {
			case "heading":
				h.click("The group")
			case "keys":
				h.click("Keys of it")
			default:
				// The room at the side of the entries, which is of the list.
				entry, ok := h.node(RoleListItem, "entry b")
				if !ok {
					t.Fatalf("no entry: %q", h.tester.Texts())
				}
				rect := entry.Rect
				h.tester.ClickAt(ui.Point{X: rect.X - 3, Y: rect.Y + rect.H/2})
			}
			h.frame()
			h.tester.Key(0, ui.KeyDown)
			h.frame()
			h.tester.Key(0, ui.KeyEnter)
			h.frame()
			if !slices.Equal(ran, []string{"b"}) {
				t.Errorf("the keys ran %q, want b; the screen shows %q", ran, h.tester.Texts())
			}
		})
	}
}
