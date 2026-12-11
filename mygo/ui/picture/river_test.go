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

package picture_test

import (
	"slices"
	"testing"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// No river comes near the size of a node, however wide the window is, and the rivers of a
// crowded map that rest are lines: wide rivers ran into one another and competed with the
// nodes that they join.
func TestTheRiversStayNarrowerThanTheNodes(t *testing.T) {
	for _, m := range []struct {
		name string
		m    scene.Map
	}{{"example", exampleMap()}, {"official", officialMap()}} {
		for _, width := range []float32{360, 400, 700, 1032, 2400} {
			height := float32(0)
			if m.name == "example" {
				height = 380
				if width < 600 {
					height = 320
				}
			}
			widest, resting, node := picture.Rivers(picture.AtlasSpec{Map: m.m}, width, height)
			if len(widest) == 0 {
				t.Fatalf("%s at %g: no rivers", m.name, width)
			}
			for i, w := range widest {
				most := node * 0.45
				if resting[i] {
					most = 2.5
				}
				if w > most || w <= 0.5 {
					t.Errorf("%s at %g: a river is %.1f dp wide, want over 0.5 and at most %.1f (resting: %t, a node is %g)", m.name, width, w, most, resting[i], node)
				}
			}
			if m.name == "official" && !slices.Contains(resting, true) {
				t.Errorf("%s at %g: no river rests on a crowded map", m.name, width)
			}
		}
	}
}

// A long river that is narrow in its middle, as one that runs sideways across a crowded map
// is, is whole: its water does not break into dots.
func TestALongNarrowRiverIsNotDotted(t *testing.T) {
	const x0, x1, y = 20, 920, 40
	white, ink := s.RGB(0xff, 0xff, 0xff), s.RGB(0, 0, 0)
	tester := newTester(t, func() {
		mui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(white)).Draw(func(p *mui.Painter, _ mui.Rect) {
			picture.Ribbon(p, x0, x1, y, 10, 3, ink)
		})
	}, 960, 80)
	tester.Frame()
	img := tester.Image()
	scale := float32(img.Bounds().Dx()) / 960
	water := func(x, y float32) bool {
		r, _, _, _ := img.At(int(x*scale), int(y*scale)).RGBA()
		return r < 0x6000
	}
	gaps := 0
	for x := float32(x0 + 10); x < x1-10; x++ {
		if !water(x, y) {
			gaps++
		}
		// The banks of the narrowest part, in the middle, which a string of discs
		// that are too far apart leaves scalloped.
		if x > 440 && x < 500 && !water(x, y+1) {
			gaps++
		}
	}
	if gaps > 0 {
		t.Errorf("%d places of the river are not water", gaps)
	}
}
