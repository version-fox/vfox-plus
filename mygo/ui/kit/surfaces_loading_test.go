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
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// indicating is a window with a wavy progress that has no value and a loading indicator, which come with it.
type indicating struct{ *tested }

func newIndicating(t *testing.T, reduced bool) *indicating {
	t.Helper()
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, reduced, 1))
	tester := newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Padding(20), s.Gap(20), s.Align(s.Start)).Children(func() {
			WavyProgress(k, WavySpec{ID: "wave", Indeterminate: true}).Style(s.Width(240))
			LoadingIndicator(k, LoadingSpec{ID: "load", Size: 64})
		})
	}, 300, 200, motionOptions(reduced))
	return &indicating{&tested{t: t, env: env, tester: tester}}
}

// inked is how many pixels of the box are of the colour, and how high, from the first row of them to the last, they reach.
func (h *indicating) inked(box ui.Rect, want s.Color) (count, height int) {
	img := h.tester.Image()
	first, last := -1, -1
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		for x := int(box.X); x < int(box.X+box.W); x++ {
			if colourGap(pixelAt(img, x, y), want) <= 40 {
				count++
				if first < 0 {
					first = y
				}
				last = y
			}
		}
	}
	if first < 0 {
		return 0, 0
	}
	return count, last - first + 1
}

// The waves of a progress indicator swell from flat as it comes, on an effects spring, and the shape of a loading indicator grows
// from LoadingEntrance of its size on a spatial spring: what is new is not there at its full size in its first frame. Where the
// desktop asks for less motion they are at their size at once.
func TestTheIndicatorsEaseInAsTheyCome(t *testing.T) {
	h := newIndicating(t, false)
	primary := h.env.theme.Peek().Colors.Primary
	wave := ui.Rect{X: 20, Y: 20, W: 240, H: 20}
	loader := ui.Rect{X: 20, Y: 60, W: 64, H: 64}
	h.tester.Frame()
	var heights, areas []int
	for range 12 {
		h.tester.Advance(16 * time.Millisecond)
		_, height := h.inked(wave, primary)
		heights = append(heights, height)
		area, _ := h.inked(loader, primary)
		areas = append(areas, area)
	}
	h.tester.Advance(2 * time.Second)
	_, rest := h.inked(wave, primary)
	restArea, _ := h.inked(loader, primary)
	if heights[0] >= rest-1 {
		t.Errorf("the waves are %d dp high in the first frames, where they swell to %d: %v", heights[0], rest, heights)
	}
	if rest < 8 {
		t.Errorf("the waves are %d dp high at rest, where the stroke is %d and the amplitude %d on either side", rest, int(wavyStroke), int(wavyAmplitude))
	}
	if areas[0] > restArea*3/4 {
		t.Errorf("the loading indicator is %d pixels in the first frames, where its shape is %d at rest: it grows from %.1f of its size: %v", areas[0], restArea, LoadingEntrance, areas)
	}

	still := newIndicating(t, true)
	still.tester.Frame()
	still.tester.Advance(16 * time.Millisecond)
	first, _ := still.inked(loader, primary)
	still.tester.Advance(time.Second)
	if later, _ := still.inked(loader, primary); first == 0 || later != first {
		t.Errorf("the loading indicator is %d pixels in the first frames where nothing moves, and %d a second after", first, later)
	}
}
