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
	"image"
	"testing"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// red is the red of a pixel of a picture, from 0 to 255.
func red(img image.Image, x, y int) int {
	r, _, _, _ := img.At(x, y).RGBA()
	return int(r >> 8)
}

// cloudOn draws a cloud of the half length hx and the half breadth hy in the colour col, a alpha strong in the middle of each of its discs, on a
// ground of the colour ground, in a window of 400 by 240 dp, and returns the picture.
func cloudOn(t *testing.T, hx, hy float32, ground, col s.Color, a float32) image.Image {
	t.Helper()
	d := draw(t, 400, 240, false, true, func(k kit.Ctx) {
		mui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *mui.Painter, r mui.Rect) {
			p.Fill(r, ground, 0)
			picture.Cloud(p, r.W/2, r.H/2, hx, hy, col, a)
		})
	})
	return d.tester.Image()
}

// paper is the ground that the clouds of the tests lie on, a light one like the land of the map, of which the red is paperRed.
var paper = s.RGB(250, 238, 226)

const paperRed = 250

// roughness is how steep the steepest step between two neighbouring pixels of a picture of a cloud on paper is, and how steeply the step
// changes (the second difference), in levels of the red, and how far under the paper the darkest pixel is.
func roughness(img image.Image) (step, second, darkest int) {
	b := img.Bounds()
	// apart is how far two levels are from one another.
	apart := func(a, b int) int { return max(a-b, b-a) }
	for y := b.Min.Y + 1; y < b.Max.Y-1; y++ {
		for x := b.Min.X + 1; x < b.Max.X-1; x++ {
			v := red(img, x, y)
			darkest = max(darkest, paperRed-v)
			step = max(step, apart(v, red(img, x+1, y)), apart(v, red(img, x, y+1)))
			second = max(second, apart(red(img, x-1, y)+red(img, x+1, y), 2*v), apart(red(img, x, y-1)+red(img, x, y+1), 2*v))
		}
	}
	return step, second, darkest
}

// The clouds that the tests draw: a wide one, a small one and one that the view from the end of the land makes upright.
var testClouds = []struct {
	name   string
	hx, hy float32
}{{"wide", 120, 30}, {"small", 60, 16}, {"upright", 24, 70}}

// The shade of a cloud has no stairs. A layer that is a step darker than the one under it shows as an edge, and a few of them one over
// the other as a stair of blotches, which is what the shadows of the clouds were (three layers of 2.2 % of black on each of three
// parts of a cloud), and which read as dirt on the land: that stair has steps of eleven or twelve levels of the colour between two pixels
// and second differences of as many. A soft disc goes from its middle to nothing without an edge, so that the steepest step
// of the shade of a cloud is three levels, its second difference four at the most, and the middle of it is as dark as the shadows are meant
// to be: a shade, not a band.
func TestTheShadeOfACloudHasNoStairs(t *testing.T) {
	for _, c := range testClouds {
		t.Run(c.name, func(t *testing.T) {
			step, second, darkest := roughness(cloudOn(t, c.hx, c.hy, paper, s.RGB(0, 0, 0), 0.075))
			t.Logf("%s: the steepest step between two pixels is %d levels, the steepest change of the step %d, the darkest pixel %d levels under the ground", c.name, step, second, darkest)
			if step > 4 || second > 6 {
				t.Errorf("the shade of a cloud has a step of %d levels between two pixels and a change of %d in the step, which show as edges", step, second)
			}
			if darkest < 12 || darkest > 40 {
				t.Errorf("the middle of a cloud is %d levels under the ground, where a shade is between 12 and 40", darkest)
			}
		})
	}
}

// The measure of the stairs finds them: the layers that the shadows of the clouds were drawn in, which are drawn here as they were, have
// steps of eleven or twelve levels and changes of the step of as many, where the test of the shade lets a cloud have four and six.
func TestTheMeasureOfTheStairsFindsTheLayersThatTheCloudsWereDrawnIn(t *testing.T) {
	// The parts of a cloud as they were: where each is from the middle of the cloud and how large, as parts of its half width and half depth.
	parts := [3]struct{ x, y, w, h float32 }{{0, 0, 1, 1}, {-0.62, 0.2, 0.55, 0.7}, {0.58, -0.22, 0.6, 0.75}}
	for _, c := range testClouds {
		t.Run(c.name, func(t *testing.T) {
			d := draw(t, 400, 240, false, true, func(k kit.Ctx) {
				mui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *mui.Painter, r mui.Rect) {
					p.Fill(r, paper, 0)
					for _, part := range parts {
						for k := range 3 {
							scale := 1 - 0.56*float32(k)/3
							w, h := c.hx*part.w*scale, c.hy*part.h*scale
							p.Fill(mui.Rect{X: r.W/2 + c.hx*part.x - w, Y: r.H/2 + c.hy*part.y - h, W: 2 * w, H: 2 * h}, s.RGB(0, 0, 0).Alpha(0.022), h)
						}
					}
				})
			})
			step, second, _ := roughness(d.tester.Image())
			t.Logf("%s: the layers have a step of %d levels and a change of the step of %d", c.name, step, second)
			if step <= 2*4 || second <= 6+4 {
				t.Errorf("the layers have a step of %d levels and a change of the step of %d, which the measure should find well above its limits of 4 and 6", step, second)
			}
		})
	}
}

// A cloud lies along the longer side of the ellipse that it shows: along the width of the land from the side, and from the end of the land,
// where the view makes the ellipse upright, along its height. It is nothing outside the reach of its discs.
func TestACloudLiesAlongTheLongerSideOfItsEllipse(t *testing.T) {
	reach := func(hx, hy float32) (w, h int) {
		img := cloudOn(t, hx, hy, paper, s.RGB(0, 0, 0), 0.075)
		b := img.Bounds()
		box := image.Rectangle{Min: b.Max, Max: b.Min}
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if paperRed-red(img, x, y) > 1 {
					box = box.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		return box.Dx(), box.Dy()
	}
	w, h := reach(120, 30)
	if w < 2*h {
		t.Errorf("a cloud of 120 by 30 dp reaches %d wide and %d high: it should lie along its width", w, h)
	}
	if w > 2*(120+30) || h > 2*(30*2) {
		t.Errorf("a cloud of 120 by 30 dp reaches %d wide and %d high, beyond its discs", w, h)
	}
	w, h = reach(24, 70)
	if h < 2*w {
		t.Errorf("a cloud of 24 by 70 dp reaches %d wide and %d high: it should lie along its height", w, h)
	}
}

// A cloud that a view nearly level with the land makes very thin is one cloud, and not a string of dots: the shade along it has no gap
// where the discs of its chain part, whatever the aspect of its ellipse, up to a length that is nine times its breadth.
func TestAThinCloudIsOneCloudAndNotAStringOfDiscs(t *testing.T) {
	for _, c := range []struct {
		name   string
		hx, hy float32
	}{{"three to one", 120, 40}, {"six to one", 150, 25}, {"nine to one", 150, 17}} {
		t.Run(c.name, func(t *testing.T) {
			img := cloudOn(t, c.hx, c.hy, paper, s.RGB(50, 34, 18), 0.075)
			// The darkest of each column that the chain spans, from the third to the third before the last disc.
			darkest, least := 0, 255
			from, to := int(200-0.5*c.hx), int(200+0.5*c.hx)
			for x := from; x <= to; x++ {
				column := 0
				for y := range 240 {
					column = max(column, paperRed-red(img, x, y))
				}
				darkest, least = max(darkest, column), min(least, column)
			}
			t.Logf("%s: the darkest of the columns of the middle of the cloud is %d levels, the lightest of them %d", c.name, darkest, least)
			if least*2 < darkest {
				t.Errorf("the shade of the middle of a cloud of %v by %v dp is %d levels where it is lightest and %d where it is darkest: the discs part", c.hx, c.hy, least, darkest)
			}
		})
	}
}

// A patch of light lightens the ground that a shadow darkens.
func TestTheLightOfACloudLightensWhatItsShadowDarkens(t *testing.T) {
	ground := s.RGB(120, 110, 100)
	shadow := red(cloudOn(t, 90, 24, ground, s.RGB(0, 0, 0), 0.075), 200, 120)
	light := red(cloudOn(t, 90, 24, ground, s.RGB(255, 255, 255), 0.07), 200, 120)
	if shadow >= 120 {
		t.Errorf("the middle of a shadow is %d, not darker than the ground, 120", shadow)
	}
	if light <= 120 {
		t.Errorf("the middle of a patch of light is %d, not lighter than the ground, 120", light)
	}
}

// A calm map, a crowded one on the processor, has no cloud over its land: its frames take 27 ms there already, and its clouds, which would
// cross its land for the 1.15 s of its entrance only, would take 1.5 ms of each (twenty-one gradients). The map that is not calm has
// them, in the light theme as in the dark, wherever on its land they are.
func TestACalmMapHasNoCloudsOverItsLand(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		ground := s.RGB(236, 224, 212)
		if dark {
			name, ground = "dark", s.RGB(70, 66, 74)
		}
		t.Run(name, func(t *testing.T) {
			shot := func(clouds, calm bool, phase float64) image.Image {
				d := draw(t, 400, 240, dark, true, func(k kit.Ctx) {
					mui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *mui.Painter, r mui.Rect) {
						p.Fill(r, ground, 0)
						if clouds {
							picture.CloudsOfAMap(p, r, calm, dark, phase)
						}
					})
				})
				return d.tester.Image()
			}
			drawn := 0
			for phase := 0.0; phase < 60; phase += 7.5 {
				bare := shot(false, false, phase)
				if n := differing(shot(true, true, phase), bare, anywhere, 1); n != 0 {
					t.Errorf("a calm map has clouds at the phase %v: %d pixels of its land differ from the land without", phase, n)
				}
				drawn = max(drawn, differing(shot(true, false, phase), bare, anywhere, 1))
			}
			t.Logf("a map that is not calm shows its clouds over %d pixels of its land at the most, a calm one over none", drawn)
			if drawn < 400 {
				t.Errorf("a map that is not calm shows its clouds over %d pixels of its land at the most, where it should show a few hundred of them", drawn)
			}
		})
	}
}
