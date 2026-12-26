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

// The room that an item of a list keeps for its text before a control may sit beside it (textBasis) is the room of the text that the item says
// (Title, Subtitle), whether a widget draws that text or a plain label does: a row whose title a widget builds, and whose Title is what the
// widget stands for, has its mark and its menu where the row of the plain title has them, as high and as wide, in the narrowest window and at
// the larger text of the system. An item whose widget stands for no text asks for the room of six ems, which the page that builds it has
// the control go under when it needs to (ListItemSpec.Wrap).

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// titleMaker says how the title of a row is made in a test: by the plain label of the list, by a widget that draws what the plain label
// draws, or by a widget in the manner of the title of a tool, whose version rolls.
type titleMaker int

const (
	titlePlain titleMaker = iota
	// titleLabel is a widget that draws the title that it stands for as a label, which is what the plain title is, in a box of its own.
	titleLabel
	// titleRolled is the plugin as a label that is as wide as its text, and beside it the version, which rolls, in a row that wraps: the title
	// of the row of a tool.
	titleRolled
)

// toolTitleOf is a widget in the manner of the title of a row of a tool (ui/pages: toolTitle): the plugin and the version as one text for
// the census, drawn as the plugin in a label that is as wide as its text and the version beside it, rolling, in a row that goes on a second
// line where it has not the room.
func toolTitleOf(c Ctx, plugin string, version func() string) func(foreground func() Color) {
	style := Type(BodyLarge)
	return func(foreground func() Color) {
		room := func() float32 {
			width, _ := c.Measure(plugin, style, c.TextScale(), 0)
			apart, _ := c.Measure("a a", style, c.TextScale(), 0)
			joined, _ := c.Measure("aa", style, c.TextScale(), 0)
			return width + (apart - joined) + 1
		}
		ui.Row().Style(s.Wrap(true), s.Gap(0), s.GapY(0), s.Align(s.Center), s.MinWidth(0), s.MaxWidth(s.Percent(100))).Children(func() {
			Label(c, func() string { return plugin + " " + version() }, style, foreground).Style(s.SingleLine(true), s.Ellipsis(" "), s.Width(room), s.NoShrink(true))
			RollText(c, version, style, ui.Untrack(foreground)).AccessHidden(true)
		})
	}
}

// toolRowOf is the row of a tool as the narrowest window has it: an avatar before the text, and after it a mark and the menu, which are 76 dp
// wide together, as the end of the row of a tool in effect is. The title is the one that the maker gives it, standing for title, or for
// nothing where stands is false; the subtitle is the state, where there is one.
func toolRowOf(maker titleMaker, plugin, version, subtitle string, stands bool) func(c Ctx) {
	return func(c Ctx) {
		ui.Column().Style(c.Background(c.Colors().Surface), s.Padding(16)).Children(func() {
			spec := ListItemSpec{ID: "tool", Position: PosSingle, Title: plugin + " " + version, Subtitle: subtitle}
			switch maker {
			case titleLabel:
				spec.TitleWidget = func(foreground func() Color) {
					Label(c, plugin+" "+version, Type(BodyLarge), foreground, Breakable())
				}
			case titleRolled:
				spec.TitleWidget = toolTitleOf(c, plugin, ui.NewSignal(version).Get)
			}
			if !stands {
				spec.Title = ""
			}
			spec.Leading = func(func() Color) { Avatar(c, AvatarSpec{Name: plugin, Size: 40}) }
			spec.Trailing = func() {
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					Icon(c, "check", 24, c.Colors().Primary, 0)
					IconButton(c, IconButtonSpec{ID: "menu", Icon: "more", Tooltip: "More"})
				})
			}
			ListItem(c, func() ListItemSpec { return spec })
		})
	}
}

// rowPlaces are the rectangles of the row: the row, its mark and its menu.
type rowPlaces struct{ row, mark, menu ui.Rect }

func placesOf(h *tested) rowPlaces {
	var out rowPlaces
	for _, n := range h.nodes() {
		switch {
		case n.Role == RoleListItem:
			out.row = n.Rect
		case n.Role == RoleIcon && n.Name == "check":
			out.mark = n.Rect
		case n.Role == RoleButton && n.Name == "More":
			out.menu = n.Rect
		}
	}
	return out
}

// A row whose title a widget builds, and whose Title says what it stands for, is laid out as the row of the plain title: the same height, and
// the mark and the menu in the same places, beside the text where the plain title has them beside it and under it where it has them under it.
// It is so in the narrowest window of the applications, at 100 %, 150 %, 200 % and 225 % of the text, for a short title, one that takes a line
// and one that wraps, with and without the line of the state under it. A title that rolls has a counter, which sets its digits all as wide,
// so that it is the row of the plain title where the digits of the font are all as wide too.
func TestARowWhoseTitleAWidgetBuildsIsLaidOutAsTheRowOfThePlainTitle(t *testing.T) {
	type token struct{ plugin, version string }
	// The widget of a tool rolls a version that is a short token, as the title of a tool does where it rolls (a plugin and a version of
	// six ems at the most), and breaks at the space between them; a label breaks inside a word as well.
	tokens := map[titleMaker][]token{
		titleLabel:  {{"go", "1.2"}, {"nodejs", "22.11.0"}, {"dotnet-sdk", "10.0.100"}, {"Extraordinarilylongnameofaplugin", "22.11.0-lts-krypton"}},
		titleRolled: {{"go", "1.2"}, {"nodejs", "22.11.0"}, {"dotnet-sdk", "10.0.100"}},
	}
	for _, maker := range []titleMaker{titleLabel, titleRolled} {
		for _, scale := range []float32{1, 1.5, 2, 2.25} {
			if maker == titleRolled && !tabularAt(Type(BodyLarge), scale) {
				continue
			}
			for _, c := range tokens[maker] {
				for _, subtitle := range []string{"Installed", ""} {
					plain := placesOf(drawnAtScale(t, 360, scale, toolRowOf(titlePlain, c.plugin, c.version, subtitle, true)))
					widget := placesOf(drawnAtScale(t, 360, scale, toolRowOf(maker, c.plugin, c.version, subtitle, true)))
					if widget != plain {
						t.Errorf("widget %d, %s %s, subtitle %q at %v: the row is %+v, and with the plain title %+v", maker, c.plugin, c.version, subtitle, scale, widget, plain)
					}
				}
			}
		}
	}
}

// The test above would not see the room lost if the widgets and the plain title were laid out alike whatever the room: a widget that stands
// for no text asks for six ems, which in the narrowest window, at 200 % of the text, puts the control of a short title under the text, where
// the plain title has it beside the text.
func TestAWidgetThatStandsForNoTitleTakesSixEmsAndPutsTheControlUnderAShortTitle(t *testing.T) {
	const scale = 2
	plain := placesOf(drawnAtScale(t, 360, scale, toolRowOf(titlePlain, "go", "1.2", "Installed", true)))
	if plain.menu.X < plain.row.X+plain.row.W/2 || plain.mark.Y > plain.row.Y+plain.row.H/2 {
		t.Fatalf("the plain title has its mark and its menu beside it: %+v", plain)
	}
	for _, maker := range []titleMaker{titleLabel, titleRolled} {
		alone := placesOf(drawnAtScale(t, 360, scale, toolRowOf(maker, "go", "1.2", "Installed", false)))
		if alone.mark.Y <= plain.mark.Y || alone.row.H <= plain.row.H {
			t.Errorf("widget %d that stands for no title: the row is %+v, and with the plain title %+v: the control is not under the text", maker, alone, plain)
		}
	}
}

// textBasis is the room of the text that the item says. A widget that stands for the title that Title says, and one for the subtitle that
// Subtitle says, ask for what the plain text asks for, whatever the text, and the style of the title; where a widget stands for no text,
// the room is six ems of the style. The widgets are not built here, and need not be.
func TestTheRoomThatAnItemAsksForItsTextIsThatOfTheTextThatItSays(t *testing.T) {
	h := drawnAtScale(t, 360, 1, func(c Ctx) {
		ui.Column().Children(func() { Label(c, "x", Type(BodyLarge), c.Colors().OnSurface) })
	})
	k := Ctx{Env: h.env}
	widget := func(func() Color) {}
	long := "Extraordinarilylongnameofaplugin 22.11.0-lts-krypton"
	emphasized := Emph(TitleLarge)
	for _, scale := range []float32{1, 1.5, 2} {
		h.env.SetTheme(NewTheme(testSeed, false, false, scale))
		room := textRoom * Type(BodyLarge).Size * scale
		plain := func(spec ListItemSpec) float32 { return textBasis(k, spec) }
		if short := plain(ListItemSpec{Title: "go 1.2"}); short >= room || plain(ListItemSpec{Title: long}) < room {
			t.Fatalf("at %v the plain titles ask for %v and %v dp, which a room of %v dp does not tell apart", scale, short, plain(ListItemSpec{Title: long}), room)
		}
		for _, c := range []struct {
			name string
			spec ListItemSpec
			want float32
		}{
			{"a widget for a short title", ListItemSpec{Title: "go 1.2", TitleWidget: widget}, plain(ListItemSpec{Title: "go 1.2"})},
			{"a widget for a long title", ListItemSpec{Title: long, TitleWidget: widget}, plain(ListItemSpec{Title: long})},
			{"a widget for a title in another style", ListItemSpec{Title: "go 1.2", TitleStyle: &emphasized, TitleWidget: widget}, plain(ListItemSpec{Title: "go 1.2", TitleStyle: &emphasized})},
			{"a widget for a title and one for a subtitle", ListItemSpec{Title: "go 1.2", Subtitle: "Installed", TitleWidget: widget, SubtitleWidget: widget}, plain(ListItemSpec{Title: "go 1.2", Subtitle: "Installed"})},
			{"a widget for a title, beside a plain subtitle", ListItemSpec{Title: "go 1.2", Subtitle: "Installed", TitleWidget: widget}, plain(ListItemSpec{Title: "go 1.2", Subtitle: "Installed"})},
			{"a widget that stands for no title", ListItemSpec{TitleWidget: widget}, room},
			{"a widget that stands for no title, beside a subtitle", ListItemSpec{Subtitle: "Installed", TitleWidget: widget}, room},
			{"a widget that stands for no subtitle", ListItemSpec{Title: "go 1.2", SubtitleWidget: widget}, room},
			{"a widget that stands for no title, in another style", ListItemSpec{TitleStyle: &emphasized, TitleWidget: widget}, textRoom * emphasized.Size * scale},
		} {
			if got := textBasis(k, c.spec); got != c.want {
				t.Errorf("at %v, %s asks for %v dp, want %v", scale, c.name, got, c.want)
			}
		}
	}
}
