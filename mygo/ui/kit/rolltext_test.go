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
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// rollTextWindow is a window with a text that rolls in it, in a row with a label after it, which the tests read as pictures, and as the
// places that the text takes.
type rollTextWindow struct {
	tester *ui.Tester
	env    *Env
	set    func(string)
	// reader reads the pictures of the window as the tests of the counter do.
	reader *counterWindow
}

// rollTextStyle is the style that the window shows its text in.
var rollTextStyle = Type(DisplaySmall)

// newRollTextWindow makes the window, which shows the text first, in a theme that moves what it moves or, where reduced says so, that moves
// nothing; where quiet is set the desktop asks for less motion.
func newRollTextWindow(t *testing.T, first string, reduced, quiet bool) *rollTextWindow {
	t.Helper()
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, reduced, 1))
	env.Reg.CollectText = true
	text := ui.NewSignal(first)
	w := &rollTextWindow{env: env, set: text.Set}
	w.tester = newTester(t, env, func(k Ctx) {
		cs := k.Colors()
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(14, 16), s.Gap(8), k.Background(cs.Surface)).Children(func() {
			RollText(k, text.Get, rollTextStyle, cs.OnSurface)
			Label(k, "tools", Type(BodyLarge), cs.OnSurfaceVariant)
		})
	}, 360, 72, motionOptions(quiet))
	w.reader = &counterWindow{tester: w.tester, window: primBrightness(w.tester.Image(), 4, 4)}
	return w
}

// width is how wide the places of a text are together at the scale of 1, as the text puts them: each character as wide as it is, and every
// digit as wide as the widest.
func (w *rollTextWindow) width(text string) float32 {
	var sum float32
	for _, cell := range w.places(text, ui.Rect{}) {
		sum += cell.W
	}
	return sum
}

// places are the places of a text in the window one after another from the x of at, each as wide as its character.
func (w *rollTextWindow) places(text string, at ui.Rect) []ui.Rect {
	c := &counting{widths: map[rune]float32{}, layouts: map[rune]*ui.TextLayout{}}
	var out []ui.Rect
	x := at.X
	for _, ch := range text {
		cell := ui.Rect{X: x, Y: at.Y, W: c.width(Ctx{Env: w.env}, rollTextStyle, 1, ch), H: at.H}
		out = append(out, cell)
		x += cell.W
	}
	return out
}

// inside is the region of whole pixels that a place has to itself: the place without the pixel at each side, where the place beside it may
// have drawn the edge of a character that it clips.
func inside(cell ui.Rect) ui.Rect {
	from, to := math.Ceil(float64(cell.X))+1, math.Floor(float64(cell.X+cell.W))-1
	return ui.Rect{X: float32(from), Y: float32(math.Floor(float64(cell.Y))), W: float32(to - from), H: float32(math.Floor(float64(cell.H)))}
}

// middle is where the ink of a picture of a place is on average, in rows from its top.
func (w *rollTextWindow) middle(img *image.RGBA) float64 {
	var mass, sum float64
	for y, ink := range w.reader.profile(img, 0, img.Bounds().Dx()) {
		mass += ink
		sum += ink * float64(y)
	}
	if mass == 0 {
		return math.NaN()
	}
	return sum / mass
}

// lastChange is the index of the last character of two texts of the same length that is not the same in both.
func lastChange(a, b string) int {
	at := -1
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			at = i
		}
	}
	return at
}

// A text whose characters change rolls those, and no others: a version that goes from 22.11.0 to 22.12.1 rolls its last character and the one
// before the point, and the characters that stay (22.1 and the points) are not moved by one pixel in any frame. The first picture is the old
// text, the last is the new one to the pixel, the places roll between, the window asks for no frame after them and none before, and it has
// made no layer.
func TestTheTextThatRollsRollsOnlyTheCharactersThatChange(t *testing.T) {
	const old, now = "22.11.0", "22.12.1"
	before, after := newRollTextWindow(t, old, false, false), newRollTextWindow(t, now, false, false)
	w := newRollTextWindow(t, old, false, false)
	tester := w.tester
	tester.Advance(time.Second)
	primRests(t, tester, "the text has not changed")
	layers := tester.Stats().Layers

	box, ok := tester.Find(old)
	if !ok {
		t.Fatalf("the window shows no text %q: %q", old, tester.Texts())
	}
	cells := w.places(old, box)
	whole := ui.Rect{X: float32(math.Floor(float64(box.X))), Y: float32(math.Floor(float64(box.Y))), W: float32(math.Ceil(float64(box.W))) + 1, H: float32(math.Floor(float64(box.H)))}
	// The characters that stay are the first four and the point after them: 22.1 and the second point; the places that change are the fifth and
	// the last.
	stays := []ui.Rect{{X: cells[0].X, Y: box.Y, W: cells[3].X + cells[3].W - cells[0].X, H: box.H}, cells[5]}
	for i := range stays {
		stays[i] = inside(stays[i])
	}
	changes := []ui.Rect{inside(cells[4]), inside(cells[6])}

	w.set(now)
	frames := []*image.RGBA{w.reader.picture(whole)}
	moved := make([]bool, len(changes))
	const lasts = 40
	last, settled := frames[0], 0
	for f := 1; f <= lasts; f++ {
		tester.Frame()
		picture := w.reader.picture(whole)
		for _, region := range stays {
			if got := primDifferences(w.reader.picture(region), before.reader.picture(region)); got != 0 {
				t.Fatalf("frame %d: the characters that stay, %v, differ from what they were in %d pixels", f, region, got)
			}
		}
		for i, region := range changes {
			here := w.reader.picture(region)
			moved[i] = moved[i] || (primDifferences(here, before.reader.picture(region)) != 0 && primDifferences(here, after.reader.picture(region)) != 0)
		}
		if primDifferences(picture, last) != 0 {
			settled = f
		}
		last = picture
	}
	if got := primDifferences(frames[0], before.reader.picture(whole)); got != 0 {
		t.Errorf("the first picture differs from the old text in %d pixels", got)
	}
	if got := primDifferences(last, after.reader.picture(whole)); got != 0 {
		t.Errorf("the last picture differs from the new text in %d pixels", got)
	}
	for i, rolled := range moved {
		if !rolled {
			t.Errorf("the place %d that changes was never between the old character and the new one", i)
		}
	}
	// It moves in the frames that a roll of its places lasts, and not in a frame more.
	if want := int(math.Ceil(RollDuration(len(old), Expressive.FastSpatial).Seconds()/primFrame.Seconds())) + 2; settled > want || settled < want/3 {
		t.Errorf("the last picture that changed is frame %d, the roll lasts %d", settled, want)
	}
	if !told(tester, now) {
		t.Errorf("the window says %q, not the new text", tester.Texts())
	}
	primRests(t, tester, "the text has rolled")
	if got := tester.Stats().Layers - layers; got != 0 {
		t.Errorf("the text made %d layers, and none may be made", got)
	}
}

// The characters go up where the new text is beyond the old one, as the digits of a number that grows do, and down where it is before it:
// the old character goes the way that its text goes, which is read from where its ink is in the first frames of the roll, and the order is
// that of the length and then of the characters.
func TestTheTextThatRollsGoesUpWhereTheNewTextIsBeyondTheOldOneAndDownWhereItIsBefore(t *testing.T) {
	for _, c := range []struct {
		from, to string
		up       bool
	}{
		{"22.11.0", "22.12.1", true},
		{"22.12.1", "22.11.0", false},
		{"9.9.9", "9.9.10", true},
		{"9.9.10", "9.9.9", false},
		{"22.9.0", "22.10.0", true},
		{"1.10.0", "1.9.0", false},
		{"alpha", "beta", false},
		{"beta", "gamma", true},
		{"rc1", "rc2", true},
		{"", "1", true},
		{"1", "", false},
	} {
		if got := follows(c.to, c.from); got != c.up {
			t.Errorf("%q to %q goes up: %v, want %v", c.from, c.to, got, c.up)
		}
	}
	for _, c := range []struct {
		from, to string
		up       bool
	}{{"22.11.0", "22.12.1", true}, {"22.12.1", "22.11.0", false}} {
		before := newRollTextWindow(t, c.from, false, false)
		w := newRollTextWindow(t, c.from, false, false)
		box, _ := w.tester.Find(c.from)
		cells := w.places(c.from, box)
		cell := inside(cells[lastChange(c.from, c.to)])
		rest := w.middle(before.reader.picture(cell))
		w.set(c.to)
		var shifts []float64
		primSteps(w.tester, 2, func() { shifts = append(shifts, w.middle(w.reader.picture(cell))-rest) })
		// The old character is a few dp on its way in the first frame that the roll has set off in, which is the first or the second, and
		// the new one is still below the cell, or above it, where it is cut off: a row above where it was is a shift below 0.
		first := 0.0
		for _, shift := range shifts {
			if math.Abs(shift) > 0.25 {
				first = shift
				break
			}
		}
		way, sign := "up", -1.0
		if !c.up {
			way, sign = "down", 1
		}
		if first*sign < 1.5 {
			t.Errorf("%q to %q: the old character is %.2f rows from where it was in the first frame that it has moved in, and %.2f in the one before or after; it goes %s", c.from, c.to, first, shifts[0], way)
		}
	}
}

// A text is as wide as its places: it takes the room of the places of the longer of two texts while it rolls from one to the other, and that of
// the new one when it has, and what is beside it moves with it; and it is one text for the census of the screens and for assistive technology,
// the new text whole, from the frame in which it changes to the end of the roll.
func TestTheTextThatRollsIsAsWideAsItsPlacesAndOneTextForTheCensus(t *testing.T) {
	w := newRollTextWindow(t, "1.0", false, false)
	tester := w.tester
	tester.Frame()
	if box, ok := tester.Find("1.0"); !ok || math.Abs(float64(box.W-w.width("1.0"))) > 0.01 || box.H != rollTextStyle.Line {
		t.Fatalf("the text is %v wide and %v high, its places are %v wide and its style has a line of %v", box.W, box.H, w.width("1.0"), rollTextStyle.Line)
	}
	text := "1.0"
	for _, to := range []string{"10.0", "9.0", "112.10.0", "1", "22.11.0"} {
		w.set(to)
		for f := range 40 {
			tester.Frame()
			box, ok := tester.Find(to)
			if !ok {
				t.Fatalf("%q to %q, frame %d: no text with the new text for its name", text, to, f)
			}
			if _, found := tester.Find(text); found {
				t.Fatalf("%q to %q, frame %d: the old text is still the name of the text", text, to, f)
			}
			var said []string
			for _, node := range w.env.Reg.Snapshot(tester.Frame) {
				if node.Role == RoleText && node.Rect.W > 0 && node.Text != "tools" {
					said = append(said, node.Text)
				}
			}
			if len(said) != 1 || said[0] != to {
				t.Fatalf("%q to %q, frame %d: the census reads %q, want the new text whole, as one text", text, to, f, said)
			}
			// At least the places of the new text, and no more than the places of the two.
			if low, high := w.width(to), w.width(text)+w.width(to); box.W < low-0.01 || box.W > high+0.01 {
				t.Fatalf("%q to %q, frame %d: the text is %v wide, its places need %v and the places of the two %v", text, to, f, box.W, low, high)
			}
			if label, _ := tester.Find("tools"); math.Abs(float64(label.X-(box.X+box.W+8))) > 0.01 {
				t.Fatalf("%q to %q, frame %d: the text after it is at %v, it should be at %v", text, to, f, label.X, box.X+box.W+8)
			}
		}
		box, _ := tester.Find(to)
		if math.Abs(float64(box.W-w.width(to))) > 0.01 {
			t.Errorf("%q: the text ends %v wide, its places are %v", to, box.W, w.width(to))
		}
		text = to
	}
	primRests(t, tester, "the text has rolled")
}

// Where the theme moves nothing, or the desktop asks for less motion, the text is the new one in the frame that it changes in, to the pixel,
// and the window asks for nothing, and makes no layer.
func TestTheTextThatRollsIsTheNewTextAtOnceWhereNothingMoves(t *testing.T) {
	const old, now = "22.11.0", "22.12.1"
	after := newRollTextWindow(t, now, false, false)
	box, _ := after.tester.Find(now)
	region := ui.Rect{X: float32(math.Floor(float64(box.X))), Y: float32(math.Floor(float64(box.Y))), W: float32(math.Ceil(float64(box.W))) + 1, H: float32(math.Floor(float64(box.H)))}
	for name, w := range map[string]*rollTextWindow{
		"a theme that moves nothing":   newRollTextWindow(t, old, true, false),
		"a desktop that asks for less": newRollTextWindow(t, old, false, true),
	} {
		tester := w.tester
		layers := tester.Stats().Layers
		w.set(now)
		tester.Frame()
		if got := primDifferences(w.reader.picture(region), after.reader.picture(region)); got != 0 {
			t.Errorf("%s: the first frame of the new text differs from it in %d pixels", name, got)
		}
		if !told(tester, now) {
			t.Errorf("%s: the window says %q, not the new text", name, tester.Texts())
		}
		primRests(t, tester, name)
		if got := tester.Stats().Layers - layers; got != 0 {
			t.Errorf("%s: %d layers were made", name, got)
		}
	}
	// The control: where things move, the first frame of the change is not yet the new text.
	w := newRollTextWindow(t, old, false, false)
	w.set(now)
	w.tester.Frame()
	if got := primDifferences(w.reader.picture(region), after.reader.picture(region)); got == 0 {
		t.Errorf("the text is the new one in the first frame of its change, where it rolls")
	}
}

// A text that changes while it rolls goes on from what shows, and ends on the text that it was given last, to the pixel, in the time of the
// roll that came last, and not in a frame more.
func TestTheTextThatChangesWhileItRollsEndsOnTheLastText(t *testing.T) {
	const old, middle, final = "22.11.0", "22.12.1", "22.12.2"
	resting := newRollTextWindow(t, final, false, false)
	box, _ := resting.tester.Find(final)
	region := ui.Rect{X: float32(math.Floor(float64(box.X))), Y: float32(math.Floor(float64(box.Y))), W: float32(math.Ceil(float64(box.W))) + 1, H: float32(math.Floor(float64(box.H)))}
	w := newRollTextWindow(t, old, false, false)
	tester := w.tester
	layers := tester.Stats().Layers
	w.set(middle)
	primSteps(tester, 5, func() {})
	w.set(final)
	changed, last := 0, w.reader.picture(region)
	const frames = 50
	primSteps(tester, frames, func() {
		next := w.reader.picture(region)
		if primDifferences(next, last) != 0 {
			changed++
		}
		last = next
	})
	if got := primDifferences(last, resting.reader.picture(region)); got != 0 {
		t.Errorf("the text ends %d pixels from the text that it was given last", got)
	}
	if want := int(RollDuration(len(final), Expressive.FastSpatial).Seconds()/primFrame.Seconds()) + 2; changed > want {
		t.Errorf("the text moved in %d frames after the last change, a roll lasts %d", changed, want)
	}
	if !told(tester, final) || told(tester, middle) {
		t.Errorf("the window says %q, not the last text", tester.Texts())
	}
	primRests(t, tester, "the text has rolled twice")
	if got := tester.Stats().Layers - layers; got != 0 {
		t.Errorf("%d layers were made", got)
	}
}

// A text that is not there is a text without places: the window shows nothing of it, takes no room for it, and rolls the characters of the
// text that comes in as places that come in, and no more.
func TestTheTextThatRollsHasNoPlacesWhereItHasNoText(t *testing.T) {
	w := newRollTextWindow(t, "", false, false)
	tester := w.tester
	tester.Frame()
	label, _ := tester.Find("tools")
	w.set("1.0")
	primSteps(tester, 40, func() {})
	if box, ok := tester.Find("1.0"); !ok || math.Abs(float64(box.W-w.width("1.0"))) > 0.01 {
		t.Errorf("the text that came in is %v wide, its places are %v", box.W, w.width("1.0"))
	}
	if moved, _ := tester.Find("tools"); moved.X <= label.X {
		t.Errorf("the text after it did not move for the places that came in: %v and %v", label.X, moved.X)
	}
	w.set("")
	primSteps(tester, 40, func() {})
	if moved, _ := tester.Find("tools"); math.Abs(float64(moved.X-label.X)) > 0.01 {
		t.Errorf("the text after it is at %v, it was at %v where there was no text", moved.X, label.X)
	}
	primRests(t, tester, "the text has gone")
}
