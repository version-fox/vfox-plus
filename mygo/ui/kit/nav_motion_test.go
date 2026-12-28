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

// The motion of the navigation (nav_motion.go): the badge of a destination pops in and out and rolls its digits, and the icon of a
// destination that becomes selected bounces. The tests read what the window draws, since a live pose is not in the registry of the
// widgets (a part that moves is where the layout put it): the extent of the red of the pill, and of the ink of the glyph.

import (
	"image"
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// badged is a window with a navigation bar or a rail of three destinations, whose first has a badge of the count that the test sets,
// and whose selection it sets as well.
type badged struct {
	*tested
	count    *ui.Signal[int]
	selected *ui.Signal[int]
	rail     bool
	// where are the destinations, which are asked for once: the registry steps the clock of the window by a frame as it is read.
	where map[string]ui.Rect
	// label is the box that the label of the first destination is drawn in, in px, with 2 px about it: where Windows smooths its fonts
	// with ClearType the edges of the letters are coloured, and red where the ink is dark, which is not the pill of the badge.
	label image.Rectangle
}

func newBadged(t *testing.T, rail, reduced bool, count int) *badged {
	t.Helper()
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, reduced, 1))
	h := &badged{count: ui.NewSignal(count), selected: ui.NewSignal(0), rail: rail}
	destinations := func() []NavDestination {
		return []NavDestination{
			{Icon: "check", Label: "Home", Badge: h.count.Get(), BadgeName: "new"},
			{Icon: "add", Label: "Plugins"},
			{Icon: "more", Label: "Settings"},
		}
	}
	tester := newTester(t, env, func(k Ctx) {
		if rail {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				NavRail(k, func() NavRailSpec {
					return NavRailSpec{ID: "rail", Destinations: destinations(), Selected: h.selected.Get(), OnSelect: h.selected.Set, OnExpandedChange: func(bool) {}}
				})
			})
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.End)).Children(func() {
			NavBar(k, func() NavBarSpec {
				return NavBarSpec{ID: "bar", Destinations: destinations(), Selected: h.selected.Get(), OnSelect: h.selected.Set}
			})
		})
	}, 360, 300, motionOptions(reduced))
	h.tested = &tested{t: t, env: env, tester: tester}
	tester.Frame()
	tester.Advance(time.Second)
	h.where = map[string]ui.Rect{}
	for _, name := range []string{"Home", "Plugins", "Settings"} {
		h.where[name] = h.rectOf(RoleButton, name)
	}
	for _, n := range h.nodes() {
		if n.Role == RoleText && n.Text == "Home" {
			h.label = image.Rect(int(n.Rect.X)-2, int(n.Rect.Y)-2, int(math.Ceil(float64(n.Rect.X+n.Rect.W)))+2, int(math.Ceil(float64(n.Rect.Y+n.Rect.H)))+2)
		}
	}
	return h
}

// destination is where the destination is, in px of the picture.
func (h *badged) destination(name string) ui.Rect { return h.where[name] }

// pill is the box that the red of the pill of the badge covers in the picture, in px, and whether there is any: the pixels that are red
// by more than half as much as the pill is, which are those that it covers by more than half, since the edge of a pill that is a
// fraction of a pixel larger than it was is drawn in a mix of its colour and what is under it. What is not red, such as the dark of
// the icon and the label, is not the pill; and the box of the label is not looked in at all, since where the system smooths its fonts
// with ClearType (Windows) the edges of its letters are coloured, and some of them as red as the pill is.
func (h *badged) pill() (image.Rectangle, bool) {
	red := h.env.theme.Peek().Colors.Error
	redness := func(c s.Color) float32 { return float32(c.R) - float32(max(c.G, c.B)) }
	img := h.tester.Image()
	where := h.destination("Home")
	var box image.Rectangle
	found := false
	for y := max(int(where.Y), 0); y < min(int(where.Y+where.H), img.Bounds().Max.Y); y++ {
		for x := max(int(where.X), 0); x < min(int(where.X+where.W), img.Bounds().Max.X); x++ {
			if image.Pt(x, y).In(h.label) || redness(pixelAt(img, x, y)) < redness(red)/2 {
				continue
			}
			p := image.Rect(x, y, x+1, y+1)
			if !found {
				box, found = p, true
			} else {
				box = box.Union(p)
			}
		}
	}
	return box, found
}

// pillWidth is how wide the pill is drawn, in px, 0 where there is none. It is the width and not the height that is read: the digits
// that roll over the pill cover the rows at its top and bottom, whose red is only the few pixels about its middle, and the pill is no
// lower where they do; the digits are never as wide as it is, since they have room of 4 dp on each side.
func (h *badged) pillWidth() float32 {
	box, ok := h.pill()
	if !ok {
		return 0
	}
	return float32(box.Dx())
}

// glyph is the box that the ink of the icon of the destination covers in the picture, in px, and whether there is any: the pixels
// that are as near the colour of the icon of a destination that is selected as they are far from what is under it.
func (h *badged) glyph(name string) (image.Rectangle, bool) {
	ink := h.env.theme.Peek().Colors.OnSecondaryContainer
	img := h.tester.Image()
	where := h.destination(name)
	centre := ui.Point{X: where.X + where.W/2, Y: where.Y + 6 + 4 + 12}
	if h.rail {
		centre = ui.Point{X: where.X + where.W/2, Y: where.Y + 4 + 16}
	}
	var box image.Rectangle
	found := false
	for y := int(centre.Y) - 14; y < int(centre.Y)+14; y++ {
		for x := int(centre.X) - 14; x < int(centre.X)+14; x++ {
			if colourGap(pixelAt(img, x, y), ink) > 40 {
				continue
			}
			p := image.Rect(x, y, x+1, y+1)
			if !found {
				box, found = p, true
			} else {
				box = box.Union(p)
			}
		}
	}
	return box, found
}

func TestTheBadgeOfADestinationPopsInOnTheFastSpatialSpring(t *testing.T) {
	for _, rail := range []bool{false, true} {
		h := newBadged(t, rail, false, 0)
		if got := h.pillWidth(); got != 0 {
			t.Fatalf("rail %v: a destination without a count has a badge %v px wide", rail, got)
		}
		rest := newBadged(t, rail, true, 3)
		full := rest.pillWidth()
		if full < 10 {
			t.Fatalf("rail %v: a badge of 3 is %v px wide at rest", rail, full)
		}
		h.count.Set(3)
		var widths []float32
		primSteps(h.tester, 40, func() { widths = append(widths, h.pillWidth()) })
		most := float32(0)
		for _, v := range widths {
			most = max(most, v)
		}
		if widths[0] > full*0.5 {
			t.Errorf("rail %v: the pill is %.0f of %.0f px in the first frame: it pops in", rail, widths[0], full)
		}
		if most < full*1.02 || most > full*1.2 {
			t.Errorf("rail %v: the pill goes to %.1f of %.0f px, where the fast spatial spring goes 9.5%% past: %v", rail, most, full, widths)
		}
		if last := widths[len(widths)-1]; last != full {
			t.Errorf("rail %v: the pill ends %.0f px wide, where one at rest is %.0f", rail, last, full)
		}
		// It is the spring: the pill is where the spring is, a frame or two behind the clock, to the pixel of its size.
		scales := make([]float64, len(widths))
		for i, v := range widths {
			scales[i] = float64(v / full)
		}
		fast := h.env.theme.Peek().Motion.FastSpatial
		if fit := primSpringFit(scales[:20], 0, 1, fast); fit > 0.15 {
			t.Errorf("rail %v: the pill is %.2f of its size from the fast spatial spring: %v", rail, fit, widths)
		}
		h.tester.Advance(time.Second)
		primRests(t, h.tester, "a badge that has popped in")
	}
}

func TestTheBadgeOfADestinationPopsOutAndGoesWhenItHasShrunkAway(t *testing.T) {
	for _, rail := range []bool{false, true} {
		h := newBadged(t, rail, false, 3)
		full := h.pillWidth()
		h.count.Set(0)
		var widths []float32
		var said []bool
		primSteps(h.tester, 40, func() {
			widths = append(widths, h.pillWidth())
			_, ok := h.tester.Find("3")
			said = append(said, ok)
		})
		if widths[0] < full*0.5 {
			t.Errorf("rail %v: the pill is %.0f of %.0f px in the first frame after the count went: it goes on the spring, and is not at once gone", rail, widths[0], full)
		}
		if !said[1] {
			t.Errorf("rail %v: the badge does not keep its count while it pops out: it says 3 no more in the second frame", rail)
		}
		if _, ok := h.tester.Find("0"); ok {
			t.Errorf("rail %v: the badge says 0 while it pops out", rail)
		}
		if last := widths[len(widths)-1]; last != 0 || said[len(said)-1] {
			t.Errorf("rail %v: the badge is still there at the end: %.0f px wide, saying 3: %v", rail, last, said[len(said)-1])
		}
		for _, v := range widths {
			if v > full*1.2 {
				t.Errorf("rail %v: the pill grows to %.0f px on its way out, from %.0f", rail, v, full)
				break
			}
		}
		// It is gone from the tree, which asks for no more frames.
		primRests(t, h.tester, "a badge that has gone")
		if _, ok := h.tester.Find("3"); ok {
			t.Errorf("rail %v: the count is in the tree after the badge went", rail)
		}
		// And it comes again, from nothing.
		h.count.Set(5)
		h.tester.Frame()
		if v := h.pillWidth(); v > full*0.5 {
			t.Errorf("rail %v: the badge that comes again is %.0f px wide in its first frame", rail, v)
		}
	}
}

// A badge that is popping out when its count comes again takes over from where it is, and stays.
func TestABadgeThatComesBackWhileItPopsOutStays(t *testing.T) {
	h := newBadged(t, false, false, 3)
	full := h.pillWidth()
	h.count.Set(0)
	primSteps(h.tester, 4, func() {})
	h.count.Set(2)
	primSteps(h.tester, 40, func() {})
	if got := h.pillWidth(); got != full {
		t.Errorf("the badge that came back is %.0f px wide, where it is %.0f at rest", got, full)
	}
	if _, ok := h.tester.Find("2"); !ok {
		t.Error("the badge that came back does not say 2")
	}
	primRests(t, h.tester, "a badge that came back")
}

// A badge that is there as the destination is made does not pop in, and one that changes its count rolls it and does not pop.
func TestABadgeThatIsThereAtFirstDoesNotPopAndOneThatChangesRolls(t *testing.T) {
	for _, rail := range []bool{false, true} {
		h := newBadged(t, rail, false, 3)
		full := h.pillWidth()
		before := h.tester.Image()
		two := newBadged(t, rail, true, 2)
		after := two.tester.Image()
		where := h.destination("Home")
		region := func(img *image.RGBA) []byte {
			var out []byte
			for y := int(where.Y); y < int(where.Y+where.H); y++ {
				for x := int(where.X); x < int(where.X+where.W); x++ {
					c := img.RGBAAt(x, y)
					out = append(out, c.R, c.G, c.B)
				}
			}
			return out
		}
		same := func(a, b []byte) bool { return string(a) == string(b) }
		start, end := region(before), region(after)
		if same(start, end) {
			t.Fatalf("rail %v: a badge of 3 and one of 2 look the same", rail)
		}
		h.count.Set(2)
		var between int
		primSteps(h.tester, 40, func() {
			if v := h.pillWidth(); v != full {
				t.Errorf("rail %v: the pill is %.0f px wide, from %.0f, as the count changes: a count that changes rolls and does not pop", rail, v, full)
			}
			if now := region(h.tester.Image()); !same(now, start) && !same(now, end) {
				between++
			}
		})
		if between < 2 {
			t.Errorf("rail %v: the digits were in neither of their two places in %d frames: they roll", rail, between)
		}
		if !same(region(h.tester.Image()), end) {
			t.Errorf("rail %v: the badge that rolled to 2 does not look as one of 2 does", rail)
		}
		primRests(t, h.tester, "a badge that rolled")
	}
}

// Where nothing moves, the badge is there, rolled and gone at once.
func TestTheBadgeOfADestinationChangesAtOnceWhereNothingMoves(t *testing.T) {
	for _, rail := range []bool{false, true} {
		h := newBadged(t, rail, true, 0)
		h.count.Set(3)
		h.tester.Frame()
		h.tester.Frame()
		full := newBadged(t, rail, true, 3).pillWidth()
		if got := h.pillWidth(); got != full {
			t.Errorf("rail %v: the badge is %.0f px wide two frames after its count came, where nothing moves, and %.0f at rest", rail, got, full)
		}
		h.count.Set(2)
		h.tester.Frame()
		h.tester.Frame()
		if _, ok := h.tester.Find("2"); !ok {
			t.Errorf("rail %v: the count does not say 2 at once", rail)
		}
		h.count.Set(0)
		h.tester.Frame()
		h.tester.Frame()
		if got := h.pillWidth(); got != 0 {
			t.Errorf("rail %v: the badge is %.0f px wide two frames after its count went, where nothing moves", rail, got)
		}
		if _, ok := h.tester.Find("2"); ok {
			t.Errorf("rail %v: the count is still in the tree", rail)
		}
		primRests(t, h.tester, "a badge that moves nothing")
	}
}

// The pill is no layer, and its digits are not scaled: nothing in a pop makes a layer.
func TestTheBadgeOfADestinationPopsWithoutALayer(t *testing.T) {
	h := newBadged(t, false, false, 0)
	layers := h.tester.Stats().Layers
	h.count.Set(3)
	primSteps(h.tester, 30, func() {})
	h.count.Set(0)
	primSteps(h.tester, 30, func() {})
	if got := h.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("a badge popping in and out made %d layers", got)
	}
}

// The icon of a destination that becomes selected bounces: it starts at NavBounceFrom of its size and settles in it, and the badge
// that is on the icon does not.
func TestTheIconOfADestinationBouncesAsItBecomesSelected(t *testing.T) {
	for _, rail := range []bool{false, true} {
		h := newBadged(t, rail, false, 0)
		h.selected.Set(1)
		var widths []float32
		primSteps(h.tester, 40, func() {
			box, ok := h.glyph("Plugins")
			if !ok {
				widths = append(widths, 0)
				return
			}
			widths = append(widths, float32(box.Dx()))
		})
		rest := widths[len(widths)-1]
		if rest < 8 {
			t.Fatalf("rail %v: the icon of the destination that is selected is %v px wide at rest: %v", rail, rest, widths)
		}
		if widths[0] > rest*0.85 {
			t.Errorf("rail %v: the icon is %.0f of %.0f px wide in the first frame after the destination was chosen: it bounces from %.1f of its size: %v", rail, widths[0], rest, NavBounceFrom, widths)
		}
		for _, w := range widths {
			if w > rest*1.25 {
				t.Errorf("rail %v: the icon goes to %.0f px of %.0f: it does not go past its size by more than a pixel or two (the edge of the ink is read to the pixel, and the spring goes 3%% past): %v", rail, w, rest, widths)
				break
			}
		}
		primRests(t, h.tester, "an icon that has bounced")
	}
}

// The bounce is the scale of the icon and the spring that the web interface has too: it goes from NavBounceFrom to 1 on the fast
// spatial spring, which takes it past 1 by about 3 %.
func TestTheBounceOfAnIconIsTheFastSpatialSpringFromNavBounceFrom(t *testing.T) {
	env := testEnv(t, false)
	selected := ui.NewSignal(false)
	var scale *ui.Animated
	tester := newTester(t, env, func(k Ctx) {
		ui.Box().Style(s.Width(40), s.Height(40))
		scale = iconBounce(k, selected.Get)
	}, 100, 100, motionOptions(false))
	tester.Frame()
	if got := scale.Peek(); got != 1 {
		t.Fatalf("the icon of a destination is %.2f of its size as it is made, selected or not", got)
	}
	selected.Set(true)
	var values []float64
	primSteps(tester, 40, func() { values = append(values, float64(scale.Peek())) })
	if values[0] > NavBounceFrom+0.1 {
		t.Errorf("the icon is %.2f of its size in the first frame: it starts at %.2f", values[0], NavBounceFrom)
	}
	most := 0.0
	for _, v := range values {
		most = max(most, v)
	}
	if most < 1.01 || most > 1.05 {
		t.Errorf("the icon goes to %.3f of its size, where the fast spatial spring goes a few per cent past it: %v", most, values)
	}
	if got := values[len(values)-1]; got < 0.999 || got > 1.001 {
		t.Errorf("the icon ends at %.3f of its size", got)
	}
	if fit := primSpringFit(values[:20], NavBounceFrom, 1, env.theme.Peek().Motion.FastSpatial); fit > 0.06 {
		t.Errorf("the icon is %.3f of its size from the fast spatial spring: %v", fit, values)
	}
	// It bounces for the destination that becomes selected, and not for the one that stops being it, nor for one that is chosen again.
	selected.Set(false)
	primSteps(tester, 10, func() {
		if got := scale.Peek(); got != 1 {
			t.Errorf("the icon of a destination that is left moves: %.3f", got)
		}
	})
	selected.Set(true)
	primSteps(tester, 2, func() {})
	if got := scale.Peek(); got > 0.95 {
		t.Errorf("the icon of a destination that is chosen again does not bounce: %.3f of its size", got)
	}
}

// A destination that is selected as it is made does not bounce, nor does one where nothing moves.
func TestTheIconOfADestinationThatIsSelectedFirstOrWhereNothingMovesDoesNotBounce(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		env := testEnv(t, false)
		env.SetTheme(NewTheme(testSeed, false, reduced, 1))
		selected := ui.NewSignal(true)
		var scale *ui.Animated
		tester := newTester(t, env, func(k Ctx) {
			ui.Box().Style(s.Width(40), s.Height(40))
			scale = iconBounce(k, selected.Get)
		}, 100, 100, motionOptions(reduced))
		tester.Frame()
		if got := scale.Peek(); got != 1 {
			t.Errorf("reduced %v: the icon of the destination that is selected as it is made is %.2f of its size", reduced, got)
		}
		selected.Set(false)
		tester.Frame()
		selected.Set(true)
		tester.Frame()
		if got := scale.Peek(); reduced && got != 1 {
			t.Errorf("reduced %v: the icon bounces where nothing moves: %.3f", reduced, got)
		}
		if got := scale.Peek(); !reduced && got == 1 {
			t.Errorf("reduced %v: the icon does not bounce as it becomes selected", reduced)
		}
	}
}

// The badge is not scaled by the bounce of its icon: the pill is as high in each frame of it as it is at rest.
func TestTheBadgeIsNotScaledByTheBounceOfItsIcon(t *testing.T) {
	h := newBadged(t, false, false, 3)
	h.selected.Set(1)
	h.tester.Advance(time.Second)
	full := h.pillWidth()
	h.selected.Set(0)
	primSteps(h.tester, 30, func() {
		if got := h.pillWidth(); got != full {
			t.Errorf("the pill is %.0f px wide as the destination that holds it becomes selected, from %.0f", got, full)
		}
	})
}
