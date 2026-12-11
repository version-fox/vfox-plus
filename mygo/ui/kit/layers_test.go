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
	"image"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// stepBetween is how many times as light the lighter of two colours is as the darker, with the 0.05 that WCAG adds to both
// (the contrast of the census): 1 for the same colour.
func stepBetween(a, b s.Color) float64 {
	return contrast([3]float64{float64(a.R), float64(a.G), float64(a.B)}, [3]float64{float64(b.R), float64(b.G), float64(b.B)})
}

// colourAt is the colour of the pixel of the image at a point of the window, in dp.
func colourAt(img *image.RGBA, scale, x, y float32) s.Color {
	c := img.RGBAAt(int(x*scale), int(y*scale))
	return s.RGB(c.R, c.G, c.B)
}

// The surfaces of the phone app, which has one pane, are as they were: the steps are small. The desktop takes larger ones, so
// that its panes stand out of the window and its items out of the panes.
func TestTheSurfacesStandApartByMoreOnTheDesktopThanByDefault(t *testing.T) {
	for _, dark := range []bool{false, true} {
		theme := NewTheme(testSeed, dark, false, 1)
		cs := theme.Colors
		if theme.Layers != (Layers{Window: cs.Surface, Pane: cs.SurfaceContainerLow, Item: cs.SurfaceContainer}) {
			t.Errorf("dark %t: the default layers are %+v", dark, theme.Layers)
		}
		small := min(stepBetween(theme.Layers.Window, theme.Layers.Pane), stepBetween(theme.Layers.Pane, theme.Layers.Item))
		theme.StandApart()
		window, pane, item := theme.Layers.Window, theme.Layers.Pane, theme.Layers.Item
		if got := theme.UI().Background; got != window {
			t.Errorf("dark %t: the window is drawn %v, want %v", dark, got, window)
		}
		wide := min(stepBetween(window, pane), stepBetween(pane, item))
		// A step of 1.05 is what a person can hardly tell from none: the panes are held to twice it.
		if small > 1.09 || wide < 1.10 {
			t.Errorf("dark %t: the layers are %.3f apart by default and %.3f once they stand apart: window %v, pane %v, item %v",
				dark, small, wide, window, pane, item)
		}
		// What stands on an item, a field and a tonal button, is not lost in it.
		if stepBetween(item, cs.SurfaceContainerHighest) < 1.04 {
			t.Errorf("dark %t: a field is %.3f apart from the item that it is on", dark, stepBetween(item, cs.SurfaceContainerHighest))
		}
	}
}

// A pane and an item are of the colours of the theme, and an item of a tone is in the container of its role.
func TestAPaneAndTheItemsOnItAreOfTheLayersOfTheTheme(t *testing.T) {
	for _, dark := range []bool{false, true} {
		env := testEnv(t, dark)
		theme := NewTheme(testSeed, dark, false, 1)
		theme.StandApart()
		env.SetTheme(theme)
		cs := theme.Colors
		tones := []struct {
			tone Tone
			want s.Color
		}{{ToneNeutral, theme.Layers.Item}, {ToneError, cs.ErrorContainer}}
		tester := newTester(t, env, func(c Ctx) {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				Pane(c, func() {
					ListGroup(c, []ListItemSpec{
						{ID: "a", Title: "neutral"},
						{ID: "b", Title: "error", Tone: ToneError},
					}).Style(s.Margin(0, 24, 0, 24))
				}).Style(s.Margin(16))
			})
		}, 400, 400, motionOptions(true))
		tester.Frame()
		tester.Advance(time.Second)
		nodes := env.Reg.Snapshot(tester.Frame)
		img := tester.Image()
		scale := float32(img.Bounds().Dx()) / 400
		if got := colourAt(img, scale, 24, 100); got != theme.Layers.Pane {
			t.Errorf("dark %t: the pane is %v, want %v", dark, got, theme.Layers.Pane)
		}
		if got := colourAt(img, scale, 4, 200); got != theme.Layers.Window {
			t.Errorf("dark %t: the window is %v, want %v", dark, got, theme.Layers.Window)
		}
		for i, c := range tones {
			var row *Node
			for _, n := range nodes {
				if n.Role == RoleListItem && n.Name == []string{"neutral", "error"}[i] {
					row = n
				}
			}
			if row == nil || row.Rect.W == 0 {
				t.Fatalf("dark %t: no row %d on screen", dark, i)
			}
			if got := colourAt(img, scale, row.Rect.X+8, row.Rect.Y+row.Rect.H/2); got != c.want {
				t.Errorf("dark %t: the row of tone %d is %v, want %v", dark, c.tone, got, c.want)
			}
		}
	}
}

// The title of a section is larger than that of a group and in the emphasized weight, and says that it is a heading.
func TestASectionHeaderIsLargerThanAGroupHeader(t *testing.T) {
	h := newTested(t, 400, 300, func(c Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), c.Background(c.Colors().Surface)).Children(func() {
			SectionHeader(c, "Needs attention", func() {})
			GroupHeader(c, "A group", nil)
		})
	})
	h.tester.Frame()
	section, group := h.textNode("Needs attention"), h.textNode("A group")
	if want := Emph(TitleLarge); section.Size != want.Size || section.Weight != want.Weight || !section.Heading {
		t.Errorf("a section is %.0f, weight %d, heading %t, want %.0f, weight %d, a heading", section.Size, section.Weight, section.Heading, want.Size, want.Weight)
	}
	if section.Size <= group.Size || section.Weight <= group.Weight && section.Color == group.Color {
		t.Errorf("a section (%.0f, %d) does not lead over a group (%.0f, %d)", section.Size, section.Weight, group.Size, group.Weight)
	}
}

// textNode is the text that was drawn.
func (h *tested) textNode(text string) *Node {
	h.t.Helper()
	for _, n := range h.nodes() {
		if n.Role == RoleText && n.Text == text {
			return n
		}
	}
	h.t.Fatalf("no text %q on screen (%q)", text, h.tester.Texts())
	return nil
}

// An avatar with the badge of a severity has it in the colour role of the severity: the colour of the error, or of the tertiary
// role, is on it, and is not on one without a badge.
func TestTheBadgeOfAnAvatarIsInTheColourOfItsSeverity(t *testing.T) {
	for _, dark := range []bool{false, true} {
		env := testEnv(t, dark)
		cs := env.Theme().Colors
		for _, c := range []struct {
			severity Severity
			colour   s.Color
		}{{SeverityError, cs.Error}, {SeverityWarning, cs.Tertiary}, {SeverityNotice, cs.OnSurfaceVariant}} {
			count := func(severity Severity) int {
				tester := newTester(t, env, func(cx Ctx) {
					ground := cx.Colors().Surface
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), cx.Background(ground), s.Padding(24)).Children(func() {
						Avatar(cx, AvatarSpec{Name: "java", Size: 40, Status: severity, Ground: ground})
					})
				}, 120, 120, motionOptions(true))
				tester.Frame()
				tester.Advance(time.Second)
				img := tester.Image()
				n := 0
				for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
					for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
						if p := img.RGBAAt(x, y); p.R == c.colour.R && p.G == c.colour.G && p.B == c.colour.B {
							n++
						}
					}
				}
				return n
			}
			if with, without := count(c.severity), count(SeverityNone); with < 40 || without != 0 {
				t.Errorf("dark %t: the colour %v of severity %d is on %d pixels of the avatar with its badge and %d of one without", dark, c.colour, c.severity, with, without)
			}
		}
	}
}
