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
	"image"
	"runtime"
	"testing"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

const (
	missingRow = "polyglot-monorepo: 3 versions are missing"
	lostRow    = "java@17-system lost its folder"
	emptyRow   = "php@8.3.28 has no commands"
	changedRow = "flutter@3.47.7-x64 changed"
	shadowRow  = "java@21.0.12.1+1-tem is shadowed on PATH"
)

// officialOverview is the overview of a machine that has every official plugin, with the projects of the census, in the
// light theme or the dark, in a window that shows what needs attention whole: all of the notices that are new, which the
// section lists five of until it is asked for the rest.
func officialOverview(t *testing.T, dark bool) *testApp {
	t.Helper()
	preferences := settings.DefaultSettings()
	if dark {
		preferences.Theme = settings.ThemeDark
	}
	preferences.Projects = officialFolders(t)
	goos := "linux"
	if runtime.GOOS == "windows" {
		goos = "windows"
	}
	ta := newTestAppOn(t, goos, testsupport.OfficialRunner(), 1280, 2400, settings.NewMemorySettingsStore(preferences))
	ta.start()
	ta.officialReady()
	ta.button("Show all 12 new")
	// The pointer rests where the button was, over a row that came there: the row shows its state layer. A person looks at the
	// page with the pointer away.
	ta.tester.MoveTo(mui.Point{X: -1, Y: -1})
	ta.settle()
	return ta
}

// colourAt is the colour that the window shows at a point, in dp, which are pixels of the picture of the tester.
func (ta *testApp) colourAt(img *image.RGBA, x, y float32) s.Color {
	ta.t.Helper()
	c := img.RGBAAt(int(x), int(y))
	return s.RGB(c.R, c.G, c.B)
}

// rowOf is the row of a list that is called name.
func (ta *testApp) rowOf(name string) *kit.Node {
	ta.t.Helper()
	row, ok := ta.find(kit.RoleListItem, name)
	if !ok {
		ta.t.Fatalf("no row %q on screen (%q)", name, ta.texts())
	}
	return row
}

// count is how many pixels of the part of the window that rect is have the colour.
func (ta *testApp) count(img *image.RGBA, rect mui.Rect, colour s.Color) int {
	ta.t.Helper()
	n := 0
	for y := int(rect.Y); y < int(rect.Y+rect.H); y++ {
		for x := int(rect.X); x < int(rect.X+rect.W); x++ {
			if p := img.RGBAAt(x, y); p.R == colour.R && p.G == colour.G && p.B == colour.B {
				n++
			}
		}
	}
	return n
}

// What is wrong shows at a glance: the row of an error is in the colours of errors and its avatar has the badge of an error, and
// the row of a warning is as the others, with the badge of the tertiary role: a row of an error and one of a warning do not look
// alike, whichever the plugin that they are about.
func TestTheOverviewShowsHowBadAFindingIsByTheColoursOfItsRow(t *testing.T) {
	for _, dark := range []bool{false, true} {
		ta := officialOverview(t, dark)
		cs := ta.app.env.Theme().Colors
		layers := ta.app.env.Theme().Layers
		img := ta.tester.Image()
		for _, name := range []string{missingRow, lostRow, emptyRow} {
			row := ta.rowOf(name)
			if got := ta.colourAt(img, row.Rect.X+4, row.Rect.Y+row.Rect.H/2); got != cs.ErrorContainer {
				t.Errorf("dark %t: the row %q is %v, want the error container %v", dark, name, got, cs.ErrorContainer)
			}
			avatar := mui.Rect{X: row.Rect.X, Y: row.Rect.Y, W: 56, H: row.Rect.H}
			if n := ta.count(img, avatar, cs.Error); n < 60 {
				t.Errorf("dark %t: the avatar of the row %q has %d pixels of the colour of errors: no badge", dark, name, n)
			}
		}
		for _, name := range []string{changedRow, shadowRow} {
			row := ta.rowOf(name)
			if got := ta.colourAt(img, row.Rect.X+4, row.Rect.Y+row.Rect.H/2); got != layers.Item {
				t.Errorf("dark %t: the row %q is %v, want that of an item, %v", dark, name, got, layers.Item)
			}
			avatar := mui.Rect{X: row.Rect.X, Y: row.Rect.Y, W: 56, H: row.Rect.H}
			if n := ta.count(img, avatar, cs.Tertiary); n < 40 {
				t.Errorf("dark %t: the avatar of the row %q has %d pixels of the tertiary colour: no badge of a warning", dark, name, n)
			}
			if n := ta.count(img, avatar, cs.Error); n != 0 {
				t.Errorf("dark %t: the avatar of the row %q, a warning, has %d pixels of the colour of errors", dark, name, n)
			}
		}
	}
}

// The titles of what needs attention are in the emphasized weight, except those of notices, and the titles of the sections of the
// page lead over the rest: they are larger than the titles of a group, and emphasized.
func TestTheOverviewEmphasizesWhatNeedsAttentionAndLeadsWithItsSections(t *testing.T) {
	ta := officialOverview(t, false)
	emphasized, baseline := kit.Emph(kit.BodyLarge), kit.Type(kit.BodyLarge)
	title := func(text string) *kit.Node {
		ta.t.Helper()
		for _, n := range ta.nodes() {
			if n.Role == kit.RoleText && n.Text == text {
				return n
			}
		}
		ta.t.Fatalf("no text %q on screen (%q)", text, ta.texts())
		return nil
	}
	for _, text := range []string{missingRow, lostRow, emptyRow, changedRow, shadowRow} {
		if n := title(text); n.Weight != emphasized.Weight || n.Size != emphasized.Size {
			t.Errorf("the title %q is %.0f at weight %d, want %.0f at weight %d", text, n.Size, n.Weight, emphasized.Size, emphasized.Weight)
		}
	}
	if n := title("flutter@system changed"); n.Weight != baseline.Weight {
		t.Errorf("the title of a notice is at weight %d, want the baseline %d", n.Weight, baseline.Weight)
	}
	section, group := kit.Emph(kit.TitleLarge), kit.Type(kit.TitleSmall)
	for _, text := range []string{"Needs attention", "In use"} {
		n := title(text)
		if !n.Heading || n.Size != section.Size || n.Weight != section.Weight {
			t.Errorf("the title of the section %q is %.0f at weight %d, a heading %t; want %.0f at weight %d", text, n.Size, n.Weight, n.Heading, section.Size, section.Weight)
		}
		if n.Size <= group.Size {
			t.Errorf("the title of the section %q, %.0f, is not larger than that of a group, %.0f", text, n.Size, group.Size)
		}
	}
}

// Of the actions of what needs attention, the first is the filled button of the page, which is what the eye goes to, and the
// others are tonal: Install for the project that misses versions comes first.
func TestTheFirstActionOfWhatNeedsAttentionIsTheOneFilledButton(t *testing.T) {
	for _, dark := range []bool{false, true} {
		ta := officialOverview(t, dark)
		cs := ta.app.env.Theme().Colors
		img := ta.tester.Image()
		// What needs attention is what lies between its title and the title of the section after it.
		var from, to float32
		for _, n := range ta.nodes() {
			if n.Role == kit.RoleText && n.Heading && n.Text == "Needs attention" {
				from = n.Rect.Y
			}
			if n.Role == kit.RoleText && n.Heading && n.Text == "In use" {
				to = n.Rect.Y
			}
		}
		if from == 0 || to <= from {
			t.Fatalf("dark %t: the sections are at %v and %v", dark, from, to)
		}
		var filled, tonal []string
		for _, n := range ta.nodes() {
			if n.Role != kit.RoleButton || n.Modal || n.Rect.Y < from || n.Rect.Y+n.Rect.H > to {
				continue
			}
			switch ta.colourAt(img, n.Rect.X+8, n.Rect.Y+n.Rect.H/2) {
			case cs.Primary:
				filled = append(filled, n.Name)
			case cs.SecondaryContainer:
				tonal = append(tonal, n.Name)
			}
		}
		if len(filled) != 1 || filled[0] != "Install" {
			t.Errorf("dark %t: the filled buttons of what needs attention are %q, want only Install (tonal: %q)", dark, filled, tonal)
		}
		if !contains(tonal, "Unlink") || !contains(tonal, "Reinstall") {
			t.Errorf("dark %t: the other actions are not tonal buttons: %q", dark, tonal)
		}
	}
}

func contains(list []string, name string) bool {
	for _, item := range list {
		if item == name {
			return true
		}
	}
	return false
}

// The desktop stands its panes out of the window and its lists out of the panes, which the phone, with its one pane, does not.
func TestTheDesktopThemeStandsItsPanesApart(t *testing.T) {
	for _, dark := range []bool{false, true} {
		theme := newTheme(settings.DefaultSeedColor, dark, false, 1)
		plain := kit.NewTheme(settings.DefaultSeedColor, dark, false, 1)
		if theme.Layers == plain.Layers || theme.Layers.Pane == theme.Colors.SurfaceContainerLow {
			t.Errorf("dark %t: the desktop has the layers of the default: %+v", dark, theme.Layers)
		}
		if got := theme.UI().Background; got != theme.Layers.Window {
			t.Errorf("dark %t: the window is %v, want %v", dark, got, theme.Layers.Window)
		}
	}
}
