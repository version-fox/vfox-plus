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
	"strconv"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// rollGolden are the places that Roll gives for the fast springs of the expressive motion, which the web interface gives too: the same
// table is in mygo/web/src/motion.test.ts, and the two files are changed together or not at all.
var rollGolden = []struct {
	from, to string
	seconds  float64
	places   []RollPlace
}{
	{"41", "42", 0, []RollPlace{{'4', '4', 1, 1}, {'1', '2', 0, 0}}},
	{"41", "42", 0.016, []RollPlace{{'4', '4', 1, 1}, {'1', '2', 0.084724644799, 0.259203623581}}},
	{"41", "42", 0.05, []RollPlace{{'4', '4', 1, 1}, {'1', '2', 0.527367499516, 0.812798411160}}},
	{"41", "42", 0.12, []RollPlace{{'4', '4', 1, 1}, {'1', '2', 1.078341652592, 0.994853235214}}},
	{"99", "100", 0.03, []RollPlace{{0, '1', 0, 0}, {'9', '0', 0.009441951029, 0.038780732771}, {'9', '0', 0.249185950382, 0.551677463124}}},
	{"99", "100", 0.07, []RollPlace{{0, '1', 0.125944206688, 0.349223695623}, {'9', '0', 0.457979573895, 0.764455278689}, {'9', '0', 0.775383467259, 0.928961968787}}},
	{"99", "100", 0.2, []RollPlace{{0, '1', 1.090635925475, 0.999011846997}, {'9', '0', 1.063162533449, 0.999756566271}, {'9', '0', 1.030977267074, 0.999941054590}}},
	{"100", "9", 0.1, []RollPlace{{'1', 0, 0.527367499516, 0.812798411160}, {'0', 0, 0.826900548382, 0.944777784636}, {'0', '9', 1.011090734725, 0.984933593235}}},
	{"7", "12", 0.045, []RollPlace{{0, '1', 0.125944206688, 0.349223695623}, {'7', '2', 0.457979573895, 0.764455278689}}},
}

// The places of a number that rolls are aligned from the right, whatever the numbers are long, the places that do not change are at
// their ends from the start, and the others set off one RollStep after the place to their right, each on the two springs: the travel on the
// spatial one, with its overshoot, and the fade on the effects one, which has none.
func TestRollPlacesSetOffOneAfterAnotherFromTheRightOnTheirSprings(t *testing.T) {
	spatial, effects := Expressive.FastSpatial, Expressive.FastEffects
	places := Roll("1234", "1299", 0.2, spatial, effects)
	for i, want := range []rune{'1', '2'} {
		if p := places[i]; p.Old != want || p.New != want || p.Travel != 1 || p.Fade != 1 {
			t.Errorf("place %d does not change, and is %+v at 0.2 s", i, p)
		}
	}
	for _, c := range []struct {
		from, to string
		// right is the place from the right whose spring is read, and old and new what it shows.
		right    int
		old, new rune
	}{
		{"41", "42", 0, '1', '2'},
		{"99", "100", 0, '9', '0'},
		{"99", "100", 1, '9', '0'},
		{"99", "100", 2, 0, '1'},
		{"100", "9", 2, '1', 0},
		{"100", "9", 1, '0', 0},
		{"7", "12", 1, 0, '1'},
	} {
		for ms := -20; ms <= 700; ms += 7 {
			seconds := float64(ms) / 1000
			all := Roll(c.from, c.to, seconds, spatial, effects)
			p := all[len(all)-1-c.right]
			if p.Old != c.old || p.New != c.new {
				t.Fatalf("%s to %s, place %d from the right: %q and %q, want %q and %q", c.from, c.to, c.right, p.Old, p.New, c.old, c.new)
			}
			since := seconds - float64(c.right)*RollStep.Seconds()
			if since <= 0 {
				if p.Travel != 0 || p.Fade != 0 {
					t.Fatalf("%s to %s, place %d from the right, %d ms: %+v, a place that did not set off is at 0", c.from, c.to, c.right, ms, p)
				}
				continue
			}
			if math.Abs(p.Travel-spatial.Position(since)) > 1e-12 || math.Abs(p.Fade-effects.Position(since)) > 1e-12 {
				t.Fatalf("%s to %s, place %d from the right, %d ms: %+v, want the springs at %v: %v and %v", c.from, c.to, c.right, ms, p, since, spatial.Position(since), effects.Position(since))
			}
		}
	}
	// A place that does not change never moves: not as the number rolls, and not before it.
	for ms := -20; ms <= 700; ms += 7 {
		if p := Roll("41", "42", float64(ms)/1000, spatial, effects)[0]; p.Travel != 1 || p.Fade != 1 || p.Old != '4' || p.New != '4' {
			t.Fatalf("the place of 4 is %+v at %d ms", p, ms)
		}
	}
}

// The travel goes past its place by as much as its spring does and no more, the fade not at all, and both end at 1 when the roll has
// lasted for RollDuration.
func TestRollOvershootsByNoMoreThanItsSpringAndEndsAtItsPlace(t *testing.T) {
	spatial, effects := Expressive.FastSpatial, Expressive.FastEffects
	past := primOvershoot(spatial)
	for _, c := range [][2]string{{"41", "42"}, {"99", "100"}, {"100", "9"}, {"0", "88888"}} {
		places := max(len(c[0]), len(c[1]))
		furthest, fade := 0.0, 0.0
		for ms := 0; ms < 1500; ms++ {
			for _, p := range Roll(c[0], c[1], float64(ms)/1000, spatial, effects) {
				furthest, fade = max(furthest, p.Travel), max(fade, p.Fade)
				if p.Travel < 0 || p.Fade < 0 {
					t.Fatalf("%v: %+v goes the wrong way", c, p)
				}
			}
		}
		if furthest > 1+past+1e-9 || furthest < 1+0.99*past {
			t.Errorf("%v: the travel goes to %v, its spring goes to %v", c, furthest, 1+past)
		}
		if fade > 1+1e-9 {
			t.Errorf("%v: the fade goes to %v, an effects spring does not overshoot", c, fade)
		}
		end := RollDuration(places, spatial).Seconds()
		for _, p := range Roll(c[0], c[1], end, spatial, effects) {
			if math.Abs(p.Travel-1) > 0.002 || math.Abs(p.Fade-1) > 0.002 {
				t.Errorf("%v: %+v at the end of the roll, %v s: not at its place", c, p, end)
			}
		}
		// Not before the last place has set off: its spring has not come to rest one step earlier than the duration says.
		if p := Roll(c[0], c[1], end-0.05, spatial, effects)[0]; places > 1 && c[0] != c[1] && p.Old != p.New && math.Abs(p.Travel-1) < 1e-9 && math.Abs(p.Fade-1) < 1e-9 {
			t.Errorf("%v: the leftmost place is at its end 50 ms before the roll has lasted", c)
		}
	}
	if got, want := RollDuration(1, spatial), spatial.SettleTime(); got != want {
		t.Errorf("a roll of one place lasts %v, its spring settles in %v", got, want)
	}
	if got, want := RollDuration(4, spatial), spatial.SettleTime()+3*RollStep; got != want {
		t.Errorf("a roll of four places lasts %v, want %v", got, want)
	}
	if got, want := RollDuration(0, spatial), spatial.SettleTime(); got != want {
		t.Errorf("a roll of no places lasts %v, want %v", got, want)
	}
	if RollStep != 25*time.Millisecond {
		t.Errorf("the places set off %v apart, the design system says 25 ms", RollStep)
	}
}

// The numbers are the same on the desktop and on the web, and a picture that rolls a number in every frame allocates nothing in it.
func TestRollGivesTheNumbersThatTheWebInterfaceGivesAndAllocatesNothingInSteadyState(t *testing.T) {
	for _, g := range rollGolden {
		got := Roll(g.from, g.to, g.seconds, Expressive.FastSpatial, Expressive.FastEffects)
		if len(got) != len(g.places) {
			t.Errorf("%s to %s at %v s: %d places, want %d", g.from, g.to, g.seconds, len(got), len(g.places))
			continue
		}
		for i, want := range g.places {
			p := got[i]
			if p.Old != want.Old || p.New != want.New || math.Abs(p.Travel-want.Travel) > 1e-9 || math.Abs(p.Fade-want.Fade) > 1e-9 {
				t.Errorf("%s to %s at %v s, place %d: %+v, want %+v", g.from, g.to, g.seconds, i, p, want)
			}
		}
	}
	from, to := []rune("99"), []rune("100")
	places := make([]RollPlace, 0, 8)
	seconds := 0.0
	if allocs := testing.AllocsPerRun(100, func() {
		seconds += 0.016
		places = AppendRoll(places, from, to, seconds, Expressive.FastSpatial, Expressive.FastEffects)
	}); allocs != 0 {
		t.Errorf("AppendRoll allocates %v times per frame, none is allowed", allocs)
	}
}

// counterWindow is a window with a counter in it, which the tests read as pictures: the counter in a row with nothing else, so that
// all that is drawn in its box is the number.
type counterWindow struct {
	tester *ui.Tester
	set    func(int)
	// box is where the counter is when it shows its first number, and window the sum of the three colours of the window.
	box    ui.Rect
	window float64
}

// newCounterWindow makes the window, which shows the number first, in a theme that moves what it moves or, where reduced says so, that
// moves nothing; where quiet is set the desktop asks for less motion. census says that the registry collects the texts of the window,
// as the census of the screens does, and not that it does, which is what a running window does.
func newCounterWindow(t *testing.T, first int, reduced, quiet, census bool) *counterWindow {
	t.Helper()
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, reduced, 1))
	env.Reg.CollectText = census
	n := ui.NewSignal(first)
	w := &counterWindow{set: n.Set}
	w.tester = newTester(t, env, func(k Ctx) {
		cs := k.Colors()
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(14, 16), k.Background(cs.Surface)).Children(func() {
			Counter(k, n.Get, Type(DisplaySmall), cs.OnSurface)
		})
	}, 200, 72, motionOptions(quiet))
	w.window = primBrightness(w.tester.Image(), 4, 4)
	w.box, _ = w.tester.Find(strconv.Itoa(first))
	return w
}

// picture is a copy of what the window draws in the region.
func (w *counterWindow) picture(region ui.Rect) *image.RGBA {
	img := w.tester.Image()
	at := image.Rect(int(region.X), int(region.Y), int(region.X+region.W), int(region.Y+region.H))
	out := image.NewRGBA(image.Rect(0, 0, at.Dx(), at.Dy()))
	for y := range at.Dy() {
		for x := range at.Dx() {
			out.SetRGBA(x, y, img.RGBAAt(at.Min.X+x, at.Min.Y+y))
		}
	}
	return out
}

// numberRegion is the region of the window that a number of two places fills, which the counter does as it rests.
func (w *counterWindow) numberRegion() ui.Rect { return w.box }

// primDifferences is how many pixels of the two pictures are not the same.
func primDifferences(a, b *image.RGBA) int {
	if a.Bounds() != b.Bounds() {
		return a.Bounds().Dx()*a.Bounds().Dy() + 1
	}
	n := 0
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			n++
		}
	}
	return n
}

// counterResting is what a counter shows where it rests on a number of two places: the picture of the region of a window that never rolled.
func counterResting(t *testing.T, value int) *image.RGBA {
	t.Helper()
	w := newCounterWindow(t, value, false, false, false)
	return w.picture(w.numberRegion())
}

// profile is how much ink a picture of a cell has in each of its rows, from 0 to 1 a pixel, summed along the row.
func (w *counterWindow) profile(img *image.RGBA, from, to int) []float64 {
	rows := make([]float64, img.Bounds().Dy())
	for y := range rows {
		for x := from; x < to; x++ {
			rows[y] += (w.window - primBrightness(img, x, y)) / w.window
		}
	}
	return rows
}

// primProfileAt is the value of a profile at a row that need not be whole, 0 outside the cell.
func primProfileAt(profile []float64, y float64) float64 {
	if y < 0 || y > float64(len(profile)-1) {
		return 0
	}
	lo := int(math.Floor(y))
	hi := min(lo+1, len(profile)-1)
	return profile[lo] + (profile[hi]-profile[lo])*(y-float64(lo))
}

// counterRolled is the profile that the roll of one place should have, from the profiles of its characters at rest: the old one moved by
// its travel along the way and as strong as it is not faded, the new one moved by what it has yet to travel and as strong as it is faded in,
// both cut off at the edges of the cell. up says that the digits travel upwards.
func counterRolled(old, now []float64, p RollPlace, up bool) []float64 {
	height := float64(len(old))
	way := 1.0
	if !up {
		way = -1
	}
	out := make([]float64, len(old))
	for y := range out {
		out[y] = (1-p.Fade)*primProfileAt(old, float64(y)+way*p.Travel*height) + p.Fade*primProfileAt(now, float64(y)-way*(1-p.Travel)*height)
	}
	return out
}

// counterNear is how far a profile is from a model of it, to a pixel of snapping: text puts its baseline on a whole pixel, so the least of
// the distances from the model moved by up to a pixel either way is taken.
func counterNear(got, model []float64) float64 {
	best := math.Inf(1)
	moved := make([]float64, len(model))
	for _, d := range []float64{-1, -0.5, 0, 0.5, 1} {
		for y := range moved {
			moved[y] = primProfileAt(model, float64(y)+d)
		}
		best = min(best, primProfileDistance(got, moved))
	}
	return best
}

// primProfileDistance is the difference of two profiles: the sum of the differences of their rows.
func primProfileDistance(a, b []float64) float64 {
	sum := 0.0
	for i := range a {
		sum += math.Abs(a[i] - b[i])
	}
	return sum
}

// A number whose last place changes rolls that place in each frame, as the roll that Roll gives says: the old digit goes up and fades
// out while the new one comes up from below and settles, within a cell that cuts them off, and a number that goes down rolls the other way.
// The place before it does not move at all; the first frame is the old number as it was and the last is the new one, to the pixel;
// and the window asks for no frame after the last and has made no layer.
func TestTheCounterRollsItsDigitsAsRollSaysOnTheirSprings(t *testing.T) {
	for _, c := range []struct {
		from, to int
		up       bool
	}{{41, 42, true}, {42, 41, false}} {
		before, after := counterResting(t, c.from), counterResting(t, c.to)
		w := newCounterWindow(t, c.from, false, false, true)
		tester := w.tester
		layers := tester.Stats().Layers
		region := w.numberRegion()
		cell := int(region.W) / 2

		// The frame in which the number changes is drawn with it that way: the first picture is the old number.
		w.set(c.to)
		pictures := []*image.RGBA{w.picture(region)}
		const frames = 40
		primSteps(tester, frames, func() { pictures = append(pictures, w.picture(region)) })
		if got := primDifferences(pictures[0], before); got != 0 {
			t.Errorf("%d to %d: the first picture differs from the old number in %d pixels", c.from, c.to, got)
		}
		if got := primDifferences(pictures[len(pictures)-1], after); got != 0 {
			t.Errorf("%d to %d: the last picture differs from the new number in %d pixels", c.from, c.to, got)
		}
		old, now := w.profile(before, cell, 2*cell), w.profile(after, cell, 2*cell)
		mass := 0.0
		for _, v := range old {
			mass += v
		}
		spatial, effects := Expressive.FastSpatial, Expressive.FastEffects
		// The pictures are the roll: the place that changes follows the model that Roll gives to a frame of the lead of the roll, the one before
		// it does not move in any, and the model of the other way is far from them.
		var settled int
		best, wrong := math.Inf(1), 0.0
		for lead := 0; lead <= 1; lead++ {
			total, against := 0.0, 0.0
			for f, picture := range pictures {
				seconds := float64(f+lead-1) * primFrame.Seconds()
				place := Roll(strconv.Itoa(c.from), strconv.Itoa(c.to), max(seconds, 0), spatial, effects)[1]
				got := w.profile(picture, cell, 2*cell)
				total += counterNear(got, counterRolled(old, now, place, c.up)) / mass
				against += counterNear(got, counterRolled(old, now, place, !c.up)) / mass
			}
			if total < best {
				best, wrong = total, against
			}
		}
		perFrame := best / float64(len(pictures))
		t.Logf("%d to %d: the pictures are %.3f of a digit from the roll, and %.3f from the roll the other way, a frame on average", c.from, c.to, perFrame, wrong/float64(len(pictures)))
		if perFrame > 0.1 {
			t.Errorf("%d to %d: the pictures are %.3f of a digit from the roll, a frame on average, 0.1 at the most", c.from, c.to, perFrame)
		}
		if wrong < 3*best {
			t.Errorf("%d to %d: the pictures are as near the roll the other way (%.2f) as the right one (%.2f)", c.from, c.to, wrong, best)
		}
		for f, picture := range pictures {
			if primDifferences(primCropColumns(picture, 0, cell), primCropColumns(before, 0, cell)) != 0 {
				t.Errorf("%d to %d, frame %d: the place before the one that rolls moved", c.from, c.to, f)
			}
			if f > 0 && primDifferences(picture, pictures[f-1]) != 0 {
				settled = f
			}
		}
		// It moves in the frames that the roll lasts, and not in a frame more.
		if want := int(math.Ceil(RollDuration(1, spatial).Seconds()/primFrame.Seconds())) + 1; settled > want || settled < want/3 {
			t.Errorf("%d to %d: the last picture that changed is frame %d, the roll lasts %d", c.from, c.to, settled, want)
		}
		primRests(t, tester, "the counter has rolled")
		if got := tester.Stats().Layers - layers; got != 0 {
			t.Errorf("%d to %d: the counter made %d layers, and none may be made", c.from, c.to, got)
		}
	}
}

// primCropColumns is the columns from to of a picture.
func primCropColumns(img *image.RGBA, from, to int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, to-from, img.Bounds().Dy()))
	for y := range out.Bounds().Dy() {
		for x := range out.Bounds().Dx() {
			out.SetRGBA(x, y, img.RGBAAt(from+x, y))
		}
	}
	return out
}

// Where the theme moves nothing, or the desktop asks for less motion, the number is the new one in the frame that it changes in, to the
// pixel, and the window asks for nothing.
func TestTheCounterIsTheNumberAtOnceWhereNothingMoves(t *testing.T) {
	after := counterResting(t, 42)
	for name, w := range map[string]*counterWindow{
		"a theme that moves nothing":   newCounterWindow(t, 41, true, false, false),
		"a desktop that asks for less": newCounterWindow(t, 41, false, true, false),
	} {
		tester := w.tester
		layers := tester.Stats().Layers
		w.set(42)
		tester.Frame()
		if got := primDifferences(w.picture(w.numberRegion()), after); got != 0 {
			t.Errorf("%s: the first frame of the new number differs from it in %d pixels", name, got)
		}
		primRests(t, tester, name)
		if got := tester.Stats().Layers - layers; got != 0 {
			t.Errorf("%s: %d layers were made", name, got)
		}
	}
	// The control: where things move, the first frame of the change is not yet the new number.
	w := newCounterWindow(t, 41, false, false, false)
	w.set(42)
	w.tester.Frame()
	if got := primDifferences(w.picture(w.numberRegion()), after); got == 0 {
		t.Errorf("the number is the new one in the first frame of its change, where it rolls")
	}
}

// A number that changes while it rolls goes on from what shows, and ends on the number that it was given last, to the pixel, in the time
// of the roll that came last, and not in a frame more.
func TestTheCounterThatChangesWhileItRollsEndsOnTheLastNumber(t *testing.T) {
	final := counterResting(t, 43)
	w := newCounterWindow(t, 41, false, false, true)
	tester := w.tester
	layers := tester.Stats().Layers
	region := w.numberRegion()
	w.set(42)
	primSteps(tester, 5, func() {})
	mid := w.picture(region)
	w.set(43)
	changed := 0
	last := mid
	const frames = 50
	primSteps(tester, frames, func() {
		next := w.picture(region)
		if primDifferences(next, last) != 0 {
			changed++
		}
		last = next
	})
	if got := primDifferences(last, final); got != 0 {
		t.Errorf("the counter ends %d pixels from the number that it was given last", got)
	}
	if want := int(RollDuration(1, Expressive.FastSpatial).Seconds()/primFrame.Seconds()) + 2; changed > want {
		t.Errorf("the counter moved in %d frames after the last change, a roll lasts %d", changed, want)
	}
	primRests(t, tester, "the counter has rolled twice")
	if got := tester.Stats().Layers - layers; got != 0 {
		t.Errorf("%d layers were made", got)
	}
}

// A counter is as wide as its places: it takes the room of the longer of the two numbers while it rolls from one number to the other, and
// that of the new one when it has, and what is beside it moves with it; and it is one text, the number, for the census of the screens
// and for assistive technology, in the whole of the roll.
func TestTheCounterIsAsWideAsItsPlacesAndOneTextForTheCensus(t *testing.T) {
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, false, 1))
	env.Reg.CollectText = true
	n := ui.NewSignal(99)
	tester := newTester(t, env, func(k Ctx) {
		cs := k.Colors()
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(14, 16), s.Gap(8), k.Background(cs.Surface)).Children(func() {
			Counter(k, n.Get, Type(DisplaySmall), cs.OnSurface)
			Label(k, "items", Type(BodyLarge), cs.OnSurfaceVariant)
		})
	}, 240, 72, motionOptions(false))
	tester.Frame()
	two, _ := tester.Find("99")
	labelAt2, _ := tester.Find("items")
	if two.W != 2*two.W/2 || two.H != Type(DisplaySmall).Line {
		t.Errorf("the counter is %v wide and %v high, its style has a line of %v", two.W, two.H, Type(DisplaySmall).Line)
	}
	cellWidth := two.W / 2
	for _, c := range []struct {
		to     int
		places int
	}{{100, 3}, {99, 2}, {5, 1}, {12345, 5}} {
		n.Set(c.to)
		for f := range 40 {
			tester.Frame()
			box, ok := tester.Find(strconv.Itoa(c.to))
			if !ok {
				t.Fatalf("%d, frame %d: no counter with the number", c.to, f)
			}
			nodes := env.Reg.Snapshot(tester.Frame)
			var texts []string
			for _, node := range nodes {
				if node.Role == RoleText && node.Rect.W > 0 && node.Text != "items" {
					texts = append(texts, node.Text)
				}
			}
			if len(texts) != 1 || texts[0] != strconv.Itoa(c.to) {
				t.Fatalf("%d, frame %d: the census reads %q, want the number whole, as one text", c.to, f, texts)
			}
			// At least the places of the new number, and no more than the places of the two.
			if box.W < cellWidth*float32(c.places)-0.01 {
				t.Fatalf("%d, frame %d: the counter is %v wide, its %d places need %v", c.to, f, box.W, c.places, cellWidth*float32(c.places))
			}
		}
		box, _ := tester.Find(strconv.Itoa(c.to))
		if math.Abs(float64(box.W-cellWidth*float32(c.places))) > 0.01 {
			t.Errorf("%d: the counter ends %v wide, %d places are %v", c.to, box.W, c.places, cellWidth*float32(c.places))
		}
		label, _ := tester.Find("items")
		if want := labelAt2.X + cellWidth*float32(c.places-2); math.Abs(float64(label.X-want)) > 0.01 {
			t.Errorf("%d: the text after it is at %v, it should be at %v", c.to, label.X, want)
		}
	}
	primRests(t, tester, "the counter has rolled")
}
