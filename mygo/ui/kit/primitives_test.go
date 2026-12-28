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

// What the tests of the primitives of motion share (stagger, counter, lift, breath and reorder): a window whose clock they step a frame
// at a time, and what they look at in it, which is where something is drawn and how strongly. The pictures of a window are the
// only witness of a live pose and a live opacity, which the registry of the widgets does not hold (a part that moves is where the
// layout put it); so the tests ask the tester where a text is (Find: where it shows) and read the pixels for how strong it is.

import (
	"image"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// primFrame is how long a step of the clock is in these tests: a frame of a display of 60 Hz.
const primFrame = 16 * time.Millisecond

// primTop is where the text is drawn, in dp from the top of the window, and whether the window shows it.
func primTop(tester *ui.Tester, text string) (float32, bool) {
	box, ok := tester.Find(text)
	return box.Y, ok
}

// primInk is how strongly the text is drawn, from 0 to 1: the largest difference from the background in the box that the text is
// in, over the difference of the colour that it is drawn in at full strength (a stem of a letter covers a pixel wholly, so the
// strongest pixel of a text that is drawn at an opacity is at that opacity).
func primInk(tester *ui.Tester, text string, background, full [3]float64) float64 {
	box, ok := tester.Find(text)
	if !ok {
		return 0
	}
	img := tester.Image()
	bounds := img.Bounds()
	reach := primDistance(background, full)
	var strongest float64
	for y := max(int(box.Y), bounds.Min.Y); y < min(int(math.Ceil(float64(box.Y+box.H))), bounds.Max.Y); y++ {
		for x := max(int(box.X), bounds.Min.X); x < min(int(math.Ceil(float64(box.X+box.W))), bounds.Max.X); x++ {
			strongest = max(strongest, primDistance(background, primPixel(img, x, y))/reach)
		}
	}
	return strongest
}

func primPixel(img *image.RGBA, x, y int) [3]float64 {
	c := img.RGBAAt(x, y)
	return [3]float64{float64(c.R), float64(c.G), float64(c.B)}
}

func primDistance(a, b [3]float64) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

// primSteps steps the clock a frame at a time (16 ms, which is what Frame moves it by; Advance ends with a frame of its own and
// moves it by that much more) for n frames, and reads what the window shows after each.
func primSteps(tester *ui.Tester, n int, read func()) {
	for range n {
		tester.Frame()
		read()
	}
}

// primRests holds a window at rest: it asks for no frame, and draws none in the two seconds after, and makes no layer in them.
func primRests(t *testing.T, tester *ui.Tester, what string) {
	t.Helper()
	if tester.Animating() || tester.FrameRequested() {
		t.Errorf("%s: the window still asks for frames (animating %v, frame requested %v)", what, tester.Animating(), tester.FrameRequested())
	}
	frames, layers := tester.Stats().Frames, tester.Stats().Layers
	tester.Advance(time.Second)
	tester.Advance(time.Second)
	if got := tester.Stats().Frames - frames; got != 0 {
		t.Errorf("%s: %d frames were drawn at rest", what, got)
	}
	if got := tester.Stats().Layers - layers; got != 0 {
		t.Errorf("%s: %d layers were made at rest", what, got)
	}
}

// primFirstAfter is the index of the first of the values after which every one is within tolerance of want, -1 if the last is not:
// the frame in which a motion came to rest, as opposed to the one in which it first reached its place.
func primFirstAfter(values []float32, want, tolerance float32) int {
	first := -1
	for i, v := range values {
		if primNear(v, want, tolerance) {
			if first < 0 {
				first = i
			}
		} else {
			first = -1
		}
	}
	return first
}

// primSpringFit is how far, at most, the values that were read a frame apart are from the curve of a spring from one end to the other,
// in the units of the values: the motion is read as the spring has it if it is at most a few hundredths of the way. The first of
// the values is read up to two frames after the motion set off, and the closest of the three leads is taken.
func primSpringFit(values []float64, from, to float64, sp Spring) float64 {
	best := math.Inf(1)
	for lead := 0; lead <= 2; lead++ {
		worst := 0.0
		for f, v := range values {
			at := float64(f+lead) * primFrame.Seconds()
			worst = max(worst, math.Abs(v-(from+(to-from)*sp.Position(at))))
		}
		best = min(best, worst)
	}
	return best
}

// primNear reports whether two numbers are within tolerance of each other.
func primNear(a, b, tolerance float32) bool { return math.Abs(float64(a-b)) <= float64(tolerance) }
