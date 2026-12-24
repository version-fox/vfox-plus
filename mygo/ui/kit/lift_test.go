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

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// lifted is a window with a card that rises as the pointer comes over it (LiftOnHover), on a window of its own colour, so that the
// shadow under the card can be told from the window by how much darker it is.
type lifted struct {
	tester *ui.Tester
	// card is where the card is at rest, restTop where its text is then, and window the sum of the three colours of the window.
	card    ui.Rect
	restTop float32
	window  float64
}

func newLifted(t *testing.T, reduced, quiet bool) *lifted {
	t.Helper()
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, reduced, 1))
	env.Reg.CollectText = true
	l := &lifted{}
	l.tester = newTester(t, env, func(k Ctx) {
		cs := k.Colors()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(40), k.Background(cs.Surface)).Children(func() {
			card := ui.Row().Style(s.Width(160), s.Height(80), s.Align(s.Center), s.Justify(s.Center), s.Radius(12), k.Background(cs.SurfaceContainerHigh))
			card.Children(func() { Label(k, "card", Type(BodyLarge), cs.OnSurface) })
			LiftOnHover(k, card, 1)
		})
	}, 300, 240, motionOptions(quiet))
	// The card is where the padding of the column puts it, and the window is the colour of a corner where nothing is.
	l.card = ui.Rect{X: 40, Y: 40, W: 160, H: 80}
	l.window = primBrightness(l.tester.Image(), 4, 4)
	l.restTop = l.textTop()
	return l
}

// primBrightness is the sum of the three colours of the pixel at a point of a picture.
func primBrightness(img *image.RGBA, x, y int) float64 {
	c := img.RGBAAt(x, y)
	return float64(c.R) + float64(c.G) + float64(c.B)
}

// textTop is where the top of the text of the card is drawn, in dp.
func (l *lifted) textTop() float32 {
	box, _ := l.tester.Find("card")
	return box.Y
}

// rise is how far the card is over its place, in dp: the text is in the middle of the card and goes where the card goes.
func (l *lifted) rise() float64 { return float64(l.restTop - l.textTop()) }

// shade is how dark the shadow under the card is: the mean, along the middle half of the bottom edge of the card as it is now, of how
// much darker than the window the pixels are, summed over the 24 dp under the edge (a row that the band covers in part counts in
// part), from 0 (none) up.
func (l *lifted) shade() float64 {
	img := l.tester.Image()
	from := float64(l.card.Y+l.card.H) - l.rise() + 1
	to := from + 24
	var sum float64
	for y := int(math.Floor(from)); y < int(math.Ceil(to)); y++ {
		weight := math.Min(float64(y+1), to) - math.Max(float64(y), from)
		for x := int(l.card.X + l.card.W/4); x < int(l.card.X+3*l.card.W/4); x++ {
			sum += weight * (l.window - primBrightness(img, x, y)) / l.window
		}
	}
	return sum / float64(int(l.card.W/2))
}

// over and away are a point on the card and one off it.
func (l *lifted) over() ui.Point { return ui.Point{X: l.card.X + l.card.W/2, Y: l.card.Y + l.card.H/2} }
func (l *lifted) away() ui.Point { return ui.Point{X: 280, Y: 220} }

// move moves the pointer, and reads the rise of the card and its shadow in the frame that it ends with and in the frames after it, up
// to the frame count.
func (l *lifted) move(to ui.Point, frames int) (rises, shades []float64) {
	l.tester.MoveTo(to)
	read := func() {
		rises = append(rises, l.rise())
		shades = append(shades, l.shade())
	}
	read()
	primSteps(l.tester, frames, read)
	return rises, shades
}

// The card rises LiftRise dp and its shadow grows as the pointer comes over it, and goes back as it leaves: the rise is the curve of the
// fast spatial spring, which overshoots as far as it does and no further, and the shadow that of the fast effects spring, which does not
// overshoot; and the window is at rest, with no layer made, once they have come to rest.
func TestTheCardRisesAndItsShadowGrowsOnItsSpringsAsThePointerComesOverIt(t *testing.T) {
	l := newLifted(t, false, false)
	tester := l.tester
	layers := tester.Stats().Layers
	tester.Frame()
	shade := l.shade()
	if shade <= 0 || l.rise() != 0 {
		t.Fatalf("the card is %v dp over its place and has a shadow of %v at rest, want 0 and some", l.rise(), shade)
	}
	primRests(t, tester, "the card at rest")

	rises, shades := l.move(l.over(), 60)
	past := LiftRise * primOvershoot(Expressive.FastSpatial)
	if got := primSpringFit(rises, 0, LiftRise, Expressive.FastSpatial); got > 0.05 {
		t.Errorf("the card is %.3f dp from the curve of its spring on its way up: %.3f", got, rises)
	}
	peak := 0.0
	for f, rise := range rises {
		peak = max(peak, rise)
		if rise > LiftRise+past+0.02 || rise < -0.01 {
			t.Errorf("frame %d: the card is %.3f dp over its place; it rises %d dp and its spring goes %.3f past", f, rise, LiftRise, past)
		}
	}
	if peak < LiftRise+0.8*past {
		t.Errorf("the card rose %.3f dp at the most, its spring goes %.3f past %d dp", peak, past, LiftRise)
	}
	if got := rises[0]; got < 0 || got > 0.5*LiftRise {
		t.Errorf("a frame after the pointer came over it the card is %.3f dp over its place", got)
	}
	if got := rises[len(rises)-1]; math.Abs(got-LiftRise) > 0.01 {
		t.Errorf("the card ends %.3f dp over its place, want %d", got, LiftRise)
	}
	lifted := shades[len(shades)-1]
	if lifted < shade*1.5 {
		t.Errorf("the shadow of the card is %.3f lifted and %.3f at rest, it should grow by %d levels", lifted, shade, LiftLevels)
	}
	// The shadow grows to its size: the band that it is read in moves with the edge of the card, so it is read to a few per cent (the
	// numbers of the spring that it follows are held to its curve by TestTheLiftFollowsItsSprings).
	for f := range shades {
		if shades[f] > lifted*1.04 || f > 0 && shades[f] < shades[f-1]-0.04*lifted {
			t.Errorf("frame %d: the shadow is %.3f after %.3f, and ends at %.3f: it grows one way, to its size", f, shades[f], shades[max(f-1, 0)], lifted)
		}
	}
	primRests(t, tester, "the card is lifted")

	// The pointer goes: it comes back to its place and no further than its spring goes past it, and the shadow to its size.
	rises, shades = l.move(l.away(), 60)
	if got := primSpringFit(rises, LiftRise, 0, Expressive.FastSpatial); got > 0.05 {
		t.Errorf("the card is %.3f dp from the curve of its spring on its way back: %.3f", got, rises)
	}
	for f := range rises {
		if rises[f] < -past-0.02 || rises[f] > LiftRise+0.01 {
			t.Errorf("frame %d, back: the card is %.3f dp over its place", f, rises[f])
		}
		if shades[f] < shade-0.04*lifted || f > 0 && shades[f] > shades[f-1]+0.04*lifted {
			t.Errorf("frame %d, back: the shadow is %.3f after %.3f: it shrinks one way, to its size at rest, %.3f", f, shades[f], shades[max(f-1, 0)], shade)
		}
	}
	if got := rises[len(rises)-1]; math.Abs(got) > 0.01 {
		t.Errorf("the card ends %.3f dp over its place after the pointer left, want 0", got)
	}
	if got := shades[len(shades)-1]; math.Abs(got-shade) > 0.02*lifted {
		t.Errorf("the shadow ends %.3f after the pointer left, was %.3f at rest", got, shade)
	}
	primRests(t, tester, "the card is back")
	if got := tester.Stats().Layers - layers; got != 0 {
		t.Errorf("the lift made %d layers, and none may be made", got)
	}
}

// A card that the pointer leaves on its way up does not jump: it goes on from where it is, at the speed that it had, and comes back.
func TestTheCardThatIsLeftOnItsWayUpGoesOnFromWhereItIs(t *testing.T) {
	l := newLifted(t, false, false)
	tester := l.tester
	tester.Frame()
	tester.MoveTo(l.over())
	for range 3 {
		tester.Frame()
	}
	mid := l.rise()
	if mid < 0.3 || mid > LiftRise-0.3 {
		t.Fatalf("the card is %.3f dp over its place four frames after, which is not on its way up", mid)
	}
	tester.MoveTo(l.away())
	// The fastest that its spring goes in a frame, in dp, with the room that the turn of the way it goes needs.
	fastest := 0.0
	for at := 0.0; at < 1; at += 0.0005 {
		fastest = max(fastest, math.Abs(Expressive.FastSpatial.Position(at+primFrame.Seconds())-Expressive.FastSpatial.Position(at)))
	}
	bound := LiftRise*fastest*1.25 + 0.02
	prev := l.rise()
	if math.Abs(prev-mid) > bound {
		t.Errorf("the card jumps from %.3f to %.3f dp as the pointer leaves it, at most %.3f is a frame of its spring", mid, prev, bound)
	}
	for f := range 60 {
		tester.Frame()
		rise := l.rise()
		if math.Abs(rise-prev) > bound {
			t.Fatalf("frame %d: the card jumps from %.3f to %.3f dp, at most %.3f is a frame of its spring", f, prev, rise, bound)
		}
		prev = rise
	}
	if math.Abs(prev) > 0.01 {
		t.Errorf("the card ends %.3f dp over its place", prev)
	}
	primRests(t, tester, "the card is back")
}

// Where the theme moves nothing, or the desktop asks for less motion, the card is at its height with its shadow grown in the frame that
// the pointer comes over it, and in its place with its shadow as it was in the frame that it leaves, and asks for nothing.
func TestTheCardIsLiftedAtOnceWhereNothingMoves(t *testing.T) {
	for name, l := range map[string]*lifted{
		"a theme that moves nothing":   newLifted(t, true, false),
		"a desktop that asks for less": newLifted(t, false, true),
	} {
		tester := l.tester
		layers := tester.Stats().Layers
		tester.Frame()
		shade := l.shade()
		tester.MoveTo(l.over())
		if got := l.rise(); math.Abs(got-LiftRise) > 0.01 {
			t.Errorf("%s: the card is %.3f dp over its place in the first frame, want %d", name, got, LiftRise)
		}
		lifted := l.shade()
		if lifted < shade*1.5 {
			t.Errorf("%s: the shadow is %.3f in the first frame, %.3f at rest", name, lifted, shade)
		}
		tester.Frame()
		primRests(t, tester, name+", lifted")
		tester.MoveTo(l.away())
		if got := l.rise(); math.Abs(got) > 0.01 {
			t.Errorf("%s: the card is %.3f dp over its place in the first frame after the pointer left, want 0", name, got)
		}
		if got := l.shade(); math.Abs(got-shade) > 0.02*lifted {
			t.Errorf("%s: the shadow is %.3f in the first frame after the pointer left, was %.3f", name, got, shade)
		}
		tester.Frame()
		primRests(t, tester, name+", back")
		if got := tester.Stats().Layers - layers; got != 0 {
			t.Errorf("%s: the lift made %d layers", name, got)
		}
	}
}

// The two values that the lift moves, the rise and the level of the shadow, are on the curves of their springs, as the pictures of the
// card show them to a few per cent: the fast spatial spring for the rise, with its overshoot, and the fast effects spring for the shadow, with
// none, going up while the pointer is over the element and down when it leaves.
func TestTheLiftFollowsItsSprings(t *testing.T) {
	env := NewEnv(NewTheme(testSeed, false, false, 1))
	var lift *Lifting
	over := ui.NewSignal(false)
	tester := newTester(t, env, func(k Ctx) {
		lift = NewLift(k, over.Get)
		ui.Box().Style(s.Width(100), s.Height(50), lift.Shadow(k, 1))
	}, 200, 100, motionOptions(false))
	tester.Frame()
	if lift.rise.Peek() != 0 || lift.level.Peek() != 0 {
		t.Fatalf("the lift starts at %v and %v, want 0 and 0", lift.rise.Peek(), lift.level.Peek())
	}
	read := func(frames int) (rises, levels []float64) {
		for range frames {
			tester.Frame()
			rises, levels = append(rises, float64(lift.rise.Peek())), append(levels, float64(lift.level.Peek()))
		}
		return rises, levels
	}
	over.Set(true)
	rises, levels := read(45)
	if got := primSpringFit(rises, 0, -LiftRise, Expressive.FastSpatial); got > 0.01 {
		t.Errorf("the rise is %.4f dp from the curve of the fast spatial spring: %.3f", got, rises)
	}
	if got := primSpringFit(levels, 0, 1, Expressive.FastEffects); got > 0.01 {
		t.Errorf("the shadow is %.4f from the curve of the fast effects spring: %.3f", got, levels)
	}
	lowest, highest := 0.0, 0.0
	for _, rise := range rises {
		lowest = min(lowest, rise)
	}
	for _, level := range levels {
		highest = max(highest, level)
	}
	// The rise goes past its height by what its spring goes, and the shadow does not go past its level.
	if want := -LiftRise * (1 + primOvershoot(Expressive.FastSpatial)); math.Abs(lowest-want) > 0.02 {
		t.Errorf("the rise goes to %.3f, its spring goes to %.3f", lowest, want)
	}
	if highest > 1+1e-6 {
		t.Errorf("the shadow goes to %.6f of its growth, an effects spring does not overshoot", highest)
	}
	if rises[len(rises)-1] != -LiftRise || levels[len(levels)-1] != 1 {
		t.Errorf("the lift ends at %v and %v, want %d and 1", rises[len(rises)-1], levels[len(levels)-1], -LiftRise)
	}
	over.Set(false)
	rises, levels = read(45)
	if got := primSpringFit(rises, -LiftRise, 0, Expressive.FastSpatial); got > 0.01 {
		t.Errorf("the rise is %.4f dp from the curve of its spring on its way back: %.3f", got, rises)
	}
	if got := primSpringFit(levels, 1, 0, Expressive.FastEffects); got > 0.01 {
		t.Errorf("the shadow is %.4f from the curve of its spring on its way back: %.3f", got, levels)
	}
	if rises[len(rises)-1] != 0 || levels[len(levels)-1] != 0 {
		t.Errorf("the lift ends at %v and %v, want 0 and 0", rises[len(rises)-1], levels[len(levels)-1])
	}
	primRests(t, tester, "the lift is back")
}
