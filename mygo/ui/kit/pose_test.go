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

// The parts of the motions that move one element together (Pose). mygo gives an element one live pose and one live opacity, and a
// card that comes in by an entrance and lifts as the pointer is over it has two motions: what is drawn is the two together.

import (
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Translations and turns of the poses add, scales multiply, and a pose that has no scale (a scale of 0, which is none) does not scale.
func TestThePosesOfAnElementAddTheirTranslationsAndMultiplyTheirScales(t *testing.T) {
	pose := func(p s.Transform) func() s.Transform { return func() s.Transform { return p } }
	got := summed([]func() s.Transform{
		pose(s.Transform{X: 1, Y: 2, Rotate: 0.25}),
		pose(s.Transform{X: 3, Y: -5, Scale: 2}),
		pose(s.Transform{Scale: 3, Rotate: 0.5}),
		pose(s.Transform{}),
	})
	if want := (s.Transform{X: 4, Y: -3, Rotate: 0.75, Scale: 6}); got != want {
		t.Errorf("four poses make %+v, want %+v", got, want)
	}
	if got := summed([]func() s.Transform{pose(s.Transform{Y: 7})}); got != (s.Transform{Y: 7}) {
		t.Errorf("a pose that has no scale makes %+v, want a rise of 7 and no scale", got)
	}
	if got := summed(nil); got != (s.Transform{}) {
		t.Errorf("no pose makes %+v, want none", got)
	}
}

// poseCard is a window with one card, which has the motions that the arguments say: the entrance of the first item of a group, and the lift
// as the pointer is over it, given to it together by Pose, or none.
func poseCard(t *testing.T, entrance, lifts bool) (*ui.Tester, [3]float64, [3]float64) {
	t.Helper()
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, false, 1))
	env.Reg.CollectText = true
	tester := newTester(t, env, func(k Ctx) {
		cs := k.Colors()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(40), k.Background(cs.Surface)).Children(func() {
			card := ui.Row().Style(s.Width(160), s.Height(80), s.Align(s.Center), s.Justify(s.Center), s.Radius(12), k.Background(cs.SurfaceContainerHigh))
			card.Children(func() { Label(k, "card", Type(BodyLarge), cs.OnSurface) })
			var parts []Part
			if entrance {
				parts = append(parts, Entrance(k, 0))
			}
			if lifts {
				hovered := ui.NewSignal(false)
				card.OnHover(func(on bool) { hovered.Set(on) })
				lift := NewLift(k, func() bool { return hovered.Get() || card.FocusVisible() })
				card.Style(lift.Shadow(k, 1))
				parts = append(parts, lift.Part())
			}
			Pose(card, parts...)
		})
	}, 300, 240, motionOptions(false))
	return tester, primRoleRGB(env, func(cs *Scheme) Color { return cs.Surface }), primRoleRGB(env, func(cs *Scheme) Color { return cs.OnSurface })
}

// A card that comes in and lifts is where the two put it, and as strong as its entrance makes it: in each frame, its place is the sum of
// where the entrance alone and the lift alone put it, and its opacity is that of the entrance, which the lift does not change. The
// opacity is read from the fill of the card (cardFill), which is the same colour in the two windows where it is the same opacity, and not from the
// letters: where the system smooths its fonts with ClearType (Windows) the strongest pixel of a letter is another where a card is a fraction of a pixel
// higher, as the lift makes it, and what the letters add up to is another once the card is drawn in place, and not on a layer.
func TestACardThatComesInAndLiftsIsWhereBothPutItAndAsStrongAsItsEntrance(t *testing.T) {
	over, away := ui.Point{X: 120, Y: 80}, ui.Point{X: 280, Y: 220}
	run := func(entrance, lifts bool, pointer ui.Point) (rest float64, tops, inks []float64, fills [][3]float64) {
		tester, background, ink := poseCard(t, entrance, lifts)
		if !entrance {
			y, _ := primTop(tester, "card")
			rest = float64(y)
		}
		read := func() {
			y, ok := primTop(tester, "card")
			if !ok {
				t.Fatal("the window does not show the card")
			}
			tops = append(tops, float64(y))
			inks = append(inks, primInk(tester, "card", background, ink))
			fills = append(fills, cardFill(tester))
		}
		// The pointer comes over the card (or somewhere else) in the first frame, and the motions set off in it together.
		tester.MoveTo(pointer)
		read()
		primSteps(tester, 45, read)
		primRests(t, tester, "the card that came in and lifted")
		return rest, tops, inks, fills
	}
	_, entering, _, enteringFill := run(true, false, away)
	rest, lifting, _, _ := run(false, true, over)
	_, both, bothInk, bothFill := run(true, true, over)
	var together int
	for f := range both {
		// The entrance is below its place by what it has not come, the lift above it by what it has risen: both are on the card.
		below, above := entering[f]-rest, rest-lifting[f]
		if below > 1 && above > 0.3 {
			together++
		}
		if want := entering[f] + lifting[f] - rest; math.Abs(both[f]-want) > 0.05 {
			t.Errorf("frame %d: the card is at %.3f, the entrance alone has it at %.3f and the lift alone at %.3f, which makes %.3f", f, both[f], entering[f], lifting[f], want)
		}
		// The colour of the fill is that of the same opacity: 2 levels of the 8 bits that a channel has are the rounding of the three.
		if gap := primDistance(bothFill[f], enteringFill[f]); gap > 2 {
			t.Errorf("frame %d: the fill of the card is %v, with its entrance alone it is %v: the lift changes no opacity", f, bothFill[f], enteringFill[f])
		}
	}
	if together < 3 {
		t.Errorf("the entrance and the lift are on the card together in %d frames, which is too few to tell that they add", together)
	}
	if end := both[len(both)-1]; math.Abs(end-(rest-LiftRise)) > 0.01 {
		t.Errorf("the card ends at %.3f, in its place %.3f lifted by %d", end, rest, LiftRise)
	}
	if got := bothInk[len(bothInk)-1]; got < 0.98 {
		t.Errorf("the card ends at a strength of %.3f, want it whole", got)
	}
}

// cardFill is the colour of the fill of the card, read 68 dp to the left of the middle of its text, which is 12 dp inside its edge, at the height of
// the text: where there is neither a letter nor a corner of the card (it is 160 dp wide, and its corners 12 dp), whatever the system makes of the letters.
func cardFill(tester *ui.Tester) [3]float64 {
	box, ok := tester.Find("card")
	if !ok {
		return [3]float64{}
	}
	return primPixel(tester.Image(), int(box.X+box.W/2)-68, int(box.Y+box.H/2))
}

// An element that is given no part, or parts that move nothing (a zero Part, an entrance of an item that takes no part), is drawn
// as an element that was never given Pose: the same picture, and no layer.
func TestAnElementWithNoPartThatMovesIsDrawnAsOneWithoutPose(t *testing.T) {
	picture := func(parts func(k Ctx) []Part, given bool) (pixels []byte, layers int) {
		loadTestIcons(t)
		env := NewEnv(NewTheme(testSeed, false, false, 1))
		env.Reg.CollectText = true
		tester := newTester(t, env, func(k Ctx) {
			cs := k.Colors()
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(40), k.Background(cs.Surface)).Children(func() {
				card := ui.Row().Style(s.Width(160), s.Height(80), s.Align(s.Center), s.Justify(s.Center), s.Radius(12), k.Background(cs.SurfaceContainerHigh))
				card.Children(func() { Label(k, "card", Type(BodyLarge), cs.OnSurface) })
				if given {
					Pose(card, parts(k)...)
				}
			})
		}, 300, 240, motionOptions(false))
		tester.Advance(time.Second)
		return append([]byte(nil), tester.Image().Pix...), tester.Stats().Layers
	}
	plain, plainLayers := picture(nil, false)
	for name, parts := range map[string]func(k Ctx) []Part{
		"no part":                        func(Ctx) []Part { return nil },
		"zero parts":                     func(Ctx) []Part { return []Part{{}, {}} },
		"an entrance that takes no part": func(k Ctx) []Part { return []Part{Entrance(k, StaggerMax), Entrance(k, -1)} },
	} {
		got, layers := picture(parts, true)
		if len(got) != len(plain) {
			t.Fatalf("%s: the picture has %d bytes, want %d", name, len(got), len(plain))
		}
		differing := 0
		for i := range got {
			if got[i] != plain[i] {
				differing++
			}
		}
		if differing != 0 {
			t.Errorf("%s: %d bytes of the picture differ from the card that was not given Pose", name, differing)
		}
		if layers != plainLayers {
			t.Errorf("%s: %d layers were made, %d without Pose", name, layers, plainLayers)
		}
	}
}
