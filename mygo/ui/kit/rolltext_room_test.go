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

// The title of a row of a list that rolls its version (a plugin and a version, `nodejs 22.11.0`) is not one text of the kit but two that a row puts side by side: the
// label of the whole title, which is cut after the plugin by the room that it is given, and RollText beside it, which draws the version. It is the title that a row of
// the tools of a project builds (ListItemSpec.TitleWidget), and the title of any row whose version rolls, and it is meant to be what the plain title of the row is:
// the same words in the same places, so that a row that goes from one to the other, as the text grows past the largest that rolls or the version past the room for a
// token, is not seen to move, and a row is not a line higher for rolling.
//
// What the two share is the room of the label. It is the width of the plugin and of a space, no more: the label ends there, the space is the one that is between the
// plugin and the version in the plain title, and the version starts where the label ends, which is where the plain title draws it. A room of a dp more, which a label
// that might be cut at the width of a rounding seems to ask for, moves the version a dp to the right of where the plain title has it, and has the row go on a second line
// a dp before the plain title does; a room of a dp less cuts the last letter of the plugin. No label was found cut at the width of a rounding in five of the families of
// fonts of a desktop of Linux (Ubuntu Sans, DejaVu Sans, Liberation Sans, FreeSans and IPAGothic) at the sizes of the text from 80 % to 300 %, 5 % apart, so that nothing
// asks for more than the plugin and a space.
//
// These tests hold the title to the plain title over the widths that a row has in a window from the narrowest that the application opens in to a wide one and at the
// sizes of the text that the application has, one dp at a time, and show that they see a room that is a dp too wide or a dp too narrow. They leave a title to the font
// where the font does not set it whole as it sets its parts, the room and the places of RollText (needFontToSetTitleByParts): a font that kerns a pair of the digits, or
// has digits that are not all as wide, or sets a text at a width that is not the sum of those of its characters, gives a title that rolls that is not the plain title by
// the font and not by its room, which is what is held here.

import (
	"fmt"
	"math"
	"slices"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// titleOfRoll is a plugin and a version of the tools that the pages show, and the consumers' own: short tokens of one place, of a few and of three parts.
type titleOfRoll struct{ sdk, version string }

func (r titleOfRoll) String() string { return r.sdk + " " + r.version }

// titlesOfRoll are the titles that the tests of the pages and the screens of the phone say, and the two that were found to be a line higher than the plain title where
// the room had a dp to spare (`21`, `22.11.0`).
var titlesOfRoll = []titleOfRoll{
	{"nodejs", "21"}, {"nodejs", "22.11.0"}, {"nodejs", "22.21.0"}, {"nodejs", "24"}, {"java", "21"}, {"maven", "3.9.16"}, {"golang", "1.28.1"}, {"deno", "2"},
}

// roomOfPlugin is the room of the label of a title: the width of the plugin and of a space, and slack beyond them.
func roomOfPlugin(k Ctx, sdk string, style TextStyle, slack float32) float32 {
	scale := k.TextScale()
	plugin, _ := k.Measure(sdk, style, scale, 0)
	apart, _ := k.Measure("a a", style, scale, 0)
	joined, _ := k.Measure("aa", style, scale, 0)
	return plugin + (apart - joined) + slack
}

// placesOfVersion is the width of the places that RollText gives the characters of a version: every digit as wide as the widest, and the others as wide as they are.
func placesOfVersion(k Ctx, version string, style TextStyle) float32 {
	scale := k.TextScale()
	var widest, places float32
	for digit := '0'; digit <= '9'; digit++ {
		width, _ := k.Measure(string(digit), style, scale, 0)
		widest = max(widest, width)
	}
	for _, character := range version {
		if character >= '0' && character <= '9' {
			places += widest
			continue
		}
		width, _ := k.Measure(string(character), style, scale, 0)
		places += width
	}
	return places
}

// rollingTitleOf is the title of a row that rolls its version, built as the title of the row of a tool is: the label of the whole title, one line of it, ended by an ellipsis
// that is a space and as wide as the room that it is given, which holds the plugin, the space and slack beyond them; and the version, which rolls, beside it.
func rollingTitleOf(k Ctx, sdk string, version func() string, style TextStyle, foreground func() Color, slack float32) {
	whole := func() string { return sdk + " " + version() }
	room := func() float32 { return roomOfPlugin(k, sdk, style, slack) }
	ui.Row().Style(s.Wrap(true), s.Gap(0), s.GapY(0), s.Align(s.Center), s.MinWidth(0), s.MaxWidth(s.Percent(100))).Children(func() {
		Label(k, whole, style, foreground).Style(s.SingleLine(true), s.Ellipsis(" "), s.Width(room), s.NoShrink(true))
		RollText(k, version, style, ui.Untrack(foreground)).AccessHidden(true)
	})
}

// titleWindow is the window of a row of a list with the title of a plugin and a version, the row of a tool as the pages make it but for what its end offers: a mark and a
// menu beside the text, which is what makes the width that the text has less than the window.
type titleWindow struct {
	tester *ui.Tester
	env    *Env
	title  titleOfRoll
}

// newTitleWindow makes the window of the row, with the title that rolls where rolling says so, and the room of its label that slack makes wider than the plugin and a space.
func newTitleWindow(t *testing.T, title titleOfRoll, scale, slack float32, rolling bool, width float32) *titleWindow {
	t.Helper()
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, false, scale))
	env.Reg.CollectText = true
	text, state := title.String(), "Uses "+title.version
	// The version follows a signal, as the version of a tool follows the tool (a RollText that follows nothing is a watch that follows nothing).
	version := ui.NewSignal(title.version).Get
	w := &titleWindow{env: env, title: title}
	w.tester = newTester(t, env, func(k Ctx) {
		cs := k.Colors()
		ui.Column().Style(s.Padding(16)).Children(func() {
			ListGroup(k, func() []ListItemSpec {
				item := ListItemSpec{
					ID: "tool:" + title.sdk, Title: text, Subtitle: state, Name: text + ", " + state,
					Leading: func(func() Color) { Avatar(k, AvatarSpec{Name: title.sdk, Size: 40}) },
					Trailing: func() {
						ui.Row().Style(s.Wrap(true), s.Gap(4), s.GapY(4), s.Align(s.Center)).Children(func() {
							Icon(k, "succeeded", 24, cs.Primary, 1)
							IconButton(k, func() IconButtonSpec {
								return IconButtonSpec{ID: "toolMenu", Icon: "more", Tooltip: "Actions: " + title.sdk, MenuAlignEnd: true,
									Menu: []MenuItem{{Label: "Remove", Icon: "removeProject"}}}
							})
						})
					},
				}
				if rolling {
					item.TitleWidget = func(foreground func() Color) {
						rollingTitleOf(k, title.sdk, version, Type(BodyLarge), foreground, slack)
					}
				}
				return []ListItemSpec{item}
			})
		})
	}, width, 400, motionOptions(false))
	w.tester.Frame()
	return w
}

// row is the box of the row as the census reads it after a frame at the width of the window that Resize gave it.
func (w *titleWindow) row(t *testing.T, width float32) ui.Rect {
	t.Helper()
	w.tester.Resize(width, 400)
	for _, n := range w.env.Reg.Snapshot(w.tester.Frame) {
		if n.Role == RoleListItem {
			return n.Rect
		}
	}
	t.Fatalf("the window of %v shows no row: %q", w.title, w.tester.Texts())
	return ui.Rect{}
}

// titleSweep is what a sweep of the widths of a row finds of the title that rolls, against the plain title of the same row.
type titleSweep struct {
	// taller are the widths at which the row of the rolling title is not as high as the row of the plain title, and moved those at which the two pictures differ.
	taller, moved []string
	// heights are the heights that the plain row had over the widths, of which a sweep that sees anything has more than one, and checked counts the widths at which
	// the two rows were compared.
	heights []float32
	checked int
}

// The widths of a row that a sweep goes over, in dp: from a window narrower than the narrowest that the application opens in (360 dp, of which a row has what its padding
// and the page leave) up to one in which the title of the widest of the titles is on one line at the largest size of the text.
const (
	titleSweepFrom = 240
	titleSweepTo   = 480
)

// sweepTitle goes over the widths of a window one dp at a time, and tells the rows of the title that rolls, with the room of its label made slack wider than the plugin and a
// space, from the rows of the plain title: the window is resized and not made again, which is what makes a sweep of every dp cheap enough to run. With the race detector it
// compares them at the widths that sweptWidths picks, and reads the height of the plain row at every one.
func sweepTitle(t *testing.T, title titleOfRoll, scale, slack float32) titleSweep {
	t.Helper()
	rolling := newTitleWindow(t, title, scale, slack, true, titleSweepTo)
	plain := newTitleWindow(t, title, scale, 0, false, titleSweepTo)
	var found titleSweep
	var apart *titleWindow
	widths := sweptWidths(titleSweepFrom, titleSweepTo, 1, func(width int) float32 {
		if apart == nil {
			apart = newTitleWindow(t, title, scale, 0, false, titleSweepTo)
		}
		height := apart.row(t, float32(width)).H
		found.heights = append(found.heights, height)
		return height
	})
	for _, width := range widths {
		got, want := rolling.row(t, float32(width)), plain.row(t, float32(width))
		found.checked++
		if !raceDetector {
			found.heights = append(found.heights, want.H)
		}
		if got.H != want.H {
			found.taller = append(found.taller, fmt.Sprintf("%d dp (%.0f high, and %.0f for the plain row)", width, got.H, want.H))
			continue
		}
		if n := primDifferences(rolling.tester.Image(), plain.tester.Image()); n != 0 {
			found.moved = append(found.moved, fmt.Sprintf("%d dp (%d pixels)", width, n))
		}
	}
	return found
}

// needFontToSetTitleByParts skips the test where the font does not set the title whole as it sets its parts: the room of the label and the places of the version are not as wide
// together as the plain title is by a hundredth of a dp. The font kerns a pair of the digits (the `11` of some), or has digits that are not all as wide, or sets a text at a
// width that is not the sum of those of its characters at this size of the text (a rounding that a hinted font has). The title that rolls is then not the plain title by what
// the font does and not by its room, which is what these tests hold. It asks the measures and not RollText, so that a RollText that does not set its text as its places say is
// not one that a font excuses.
func needFontToSetTitleByParts(t *testing.T, title titleOfRoll, scale float32) {
	t.Helper()
	w := newTitleWindow(t, title, scale, 0, false, 360)
	k, style := Ctx{Env: w.env}, Type(BodyLarge)
	whole, _ := k.Measure(title.String(), style, scale, 0)
	parts := roomOfPlugin(k, title.sdk, style, 0) + placesOfVersion(k, title.version, style)
	if math.Abs(float64(whole-parts)) > 0.01 {
		t.Skipf("the font sets %q at %.0f %% %.3f dp wide whole and %.3f dp wide in the parts that the title that rolls is made of", title, scale*100, whole, parts)
	}
}

// The title of a row that rolls its version has as many lines as the plain title has, and is the plain title to the pixel, at every width of the window and at every size of
// the text that rolls: the row is not a line higher than the row of the plain title at a width at which the plain title fits on a line and the rolling one does not, and the
// plugin is whole (the label that is cut by its room is not cut into the last letter of the plugin) and the version is where the plain title has it.
func TestTheRollingTitleOfARowIsLaidOutAsThePlainTitleAtEveryWidth(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		t.Run(fmt.Sprintf("at %.0f %%", scale*100), func(t *testing.T) {
			for _, title := range titlesOfRoll {
				t.Run(title.String(), func(t *testing.T) {
					needFontToSetTitleByParts(t, title, scale)
					found := sweepTitle(t, title, scale, 0)
					if len(found.taller) > 0 {
						t.Errorf("the row of the rolling title is not as high as the row of the plain title at %d of %d widths, at the first of them at %s", len(found.taller), found.checked, found.taller[0])
					}
					if len(found.moved) > 0 {
						t.Errorf("the rolling title is not the picture of the plain title at %d of %d widths, at the first of them at %s", len(found.moved), found.checked, found.moved[0])
					}
					// A sweep over widths at which the plain title is on one line throughout sees no wrap that is a dp late.
					if got := slices.Max(found.heights) - slices.Min(found.heights); got < Type(BodyLarge).Line*scale/2 {
						t.Errorf("the plain row is %v to %v high over the widths from %d to %d dp, and the sweep would not see a title that wraps a dp late", slices.Min(found.heights), slices.Max(found.heights), titleSweepFrom, titleSweepTo)
					}
				})
			}
		})
	}
}

// The sweep sees what it is there for: a room that is a dp wider than the plugin and a space, which a label that might be cut at the width of a rounding seems to ask for,
// puts the row of a title a line above the plain row at the widths that are a dp past those at which the plain title wraps, and puts the version a dp from where the plain
// title has it; and a room that is a dp narrower cuts the last letter of the plugin, which the picture of the title tells from the plain one at every width.
func TestTheSweepOfTheRollingTitlesSeesARoomThatIsADpOff(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		t.Run(fmt.Sprintf("at %.0f %%", scale*100), func(t *testing.T) {
			for _, slack := range []float32{1, -1} {
				var higher, moved, widths int
				// Three titles are enough to see a room that is off: it is the same for all of them but for the plugin.
				for _, title := range titlesOfRoll[:3] {
					needFontToSetTitleByParts(t, title, scale)
					found := sweepTitle(t, title, scale, slack)
					higher += len(found.taller)
					moved += len(found.moved)
					widths += found.checked
				}
				if slack > 0 && higher == 0 {
					t.Errorf("a room a dp too wide: no width of the sweep has the row of a title a line higher than the plain row, in %d widths", widths)
				}
				if slack > 0 && moved == 0 {
					t.Errorf("a room a dp too wide: no width of the sweep has the version of a title away from where the plain title has it, in %d widths", widths)
				}
				if slack < 0 && moved < widths/2 {
					t.Errorf("a room a dp too narrow: the picture of the title tells from the plain title at %d of %d widths, and a plugin that is cut is at every one of them", moved, widths)
				}
				t.Logf("a room %+.0f dp off puts the row off at %d of %d widths, and the picture off at %d more", slack, higher, widths, moved)
			}
		})
	}
}
