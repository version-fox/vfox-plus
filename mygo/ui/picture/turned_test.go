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
	"slices"
	"sync/atomic"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// shapes is how many shapes the frames that draw draws transformed: those that cost the processor
// many times as much as the shapes that stand.
func shapes(count *atomic.Int64, draw func()) int64 {
	before := count.Load()
	draw()
	return count.Load() - before
}

// On the processor, where a transformed shape costs many times as much as one that stands, the map
// that a drag turns is drawn with fewer of them, so that its frames come as fast as the pointer
// moves, and has them all again once it has come to rest.
func TestAMapThatTurnsOnTheProcessorIsDrawnWithFewerTurnedShapes(t *testing.T) {
	for _, shown := range []struct {
		name string
		m    scene.Map
		// most is the share of the transformed shapes of a map at rest that a frame of it being turned has.
		most float64
	}{{"example", exampleMap(), 0.2}, {"official", officialMap(), 0.2}} {
		t.Run(shown.name, func(t *testing.T) {
			count := picture.TurnedShapes(t)
			// With reduced motion the springs come to their targets at once, and each move draws a frame.
			h := drawAtlas(t, 1000, 420, false, true, shown.m)
			box := h.box()
			x, y := box.X+box.W-6, box.Y+6

			// A press that is let go where it was is a click: the map is as it was.
			still := shapes(count, h.repaint)
			h.tester.Press(mui.Point{X: x, Y: y}, 0)
			h.tester.Release(mui.Point{X: x, Y: y})
			h.advance(time.Second)
			if got := shapes(count, h.repaint); got != still {
				t.Errorf("a click changes the shapes of a frame from %d to %d", still, got)
			}

			h.tester.Press(mui.Point{X: x, Y: y}, 0)
			var turning []int64
			for range 6 {
				x -= 15
				turning = append(turning, shapes(count, func() { h.tester.MoveTo(mui.Point{X: x, Y: y}) }))
			}
			h.tester.Release(mui.Point{X: x, Y: y})
			h.advance(2 * time.Second)
			// The same view, at rest.
			rest := shapes(count, h.repaint)
			if again := shapes(count, h.repaint); again != rest {
				t.Fatalf("a frame of the map at rest draws %d transformed shapes, and the next %d", rest, again)
			}
			if rest < 100 {
				t.Fatalf("the map at rest, turned, draws %d transformed shapes: too few to tell", rest)
			}
			for i, got := range turning {
				if float64(got) > shown.most*float64(rest) {
					t.Errorf("move %d of the drag: a frame has %d transformed shapes, of the %d of one at rest (at most %.0f %%)", i+1, got, rest, shown.most*100)
				}
			}
			t.Logf("%s: %d transformed shapes in a frame at rest, %v while it turns", shown.name, rest, turning)

			// Turned again and let go, it comes back to the same.
			h.tester.Press(mui.Point{X: x, Y: y}, 0)
			h.tester.MoveTo(mui.Point{X: x + 30, Y: y})
			h.tester.Release(mui.Point{X: x + 30, Y: y})
			h.advance(2 * time.Second)
			if again := shapes(count, h.repaint); again <= turning[0] {
				t.Errorf("a frame at rest, after the next drag, draws %d transformed shapes", again)
			}
		})
	}
}

// perFrame is how many shapes the frames that run draws transformed, on average, and how many frames it draws.
func (h *atlasHarness) perFrame(count *atomic.Int64, run func()) (shapes float64, frames int64) {
	before, painted := count.Load(), h.paintings.Load()
	run()
	frames = h.paintings.Load() - painted
	return float64(count.Load()-before) / float64(max(frames, 1)), frames
}

// The map that is let go goes on turning on its spring, and is drawn with fewer shapes until the spring has come to rest: its
// shapes are back once it has, and do not come and go as the spring swings across the place where it ends.
func TestTheMapHasItsShapesBackOnceItsSpringHasComeToRest(t *testing.T) {
	count := picture.TurnedShapes(t)
	// The water of the map rests once it has flowed in, as it does without the pointer on it.
	h := drawAtlas(t, 1000, 420, false, false, rested(officialMap()))
	h.advance(10 * time.Second)
	box := h.box()
	x, y := box.X+box.W-6, box.Y+6
	h.tester.Press(mui.Point{X: x, Y: y}, 0)
	for range 5 {
		x -= 25
		h.tester.MoveTo(mui.Point{X: x, Y: y})
		h.advance(16 * time.Millisecond)
	}
	h.tester.Release(mui.Point{X: x, Y: y})
	// The transformed shapes of each frame that the spring draws, until it has come to rest: a frame at a time, as an
	// Advance of 16 ms draws two.
	var frames []float64
	for range 400 {
		if got, drawn := h.perFrame(count, h.tester.Frame); drawn > 0 {
			frames = append(frames, got)
		}
	}
	if len(frames) < 10 {
		t.Fatalf("the spring draws %d frames", len(frames))
	}
	rest := frames[len(frames)-1]
	if rest < 500 {
		t.Fatalf("the map at rest, turned, draws %.0f transformed shapes in a frame: its contour lines and the bars of its rivers are not back", rest)
	}
	back := slices.IndexFunc(frames, func(got float64) bool { return got > 0.2*rest })
	if back < 3 {
		t.Fatalf("the first %d of the %d frames of the spring are light: %.0f", back, len(frames), frames[:min(len(frames), 8)])
	}
	for i, got := range frames[back:] {
		if got < 0.9*rest {
			t.Errorf("frame %d of the spring, %d after the first that is not light, draws %.0f transformed shapes, of the %.0f of one at rest: it is light again", back+i, i, got, rest)
		}
	}
}

// poolPicture draws a pool of the ground in black on white, as a map draws it, and returns what it drew and how many of
// its shapes were transformed.
func poolPicture(t *testing.T, light bool, yaw, pitch float64) (image.Image, int64) {
	t.Helper()
	count := picture.TurnedShapes(t)
	tester := newTester(t, func() {
		mui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(0xff, 0xff, 0xff))).Draw(func(p *mui.Painter, _ mui.Rect) {
			picture.Pool(p, light, yaw, pitch, 60, 100, 70, 0.9, 0.55, s.RGB(0, 0, 0))
		})
	}, 200, 140)
	tester.Frame()
	return tester.Image(), count.Load()
}

// While the map turns, the pool of a node is a polygon that is filled in rows, which stand where the ellipse that it
// is otherwise is a transformed shape: it covers the same ground, with no more than the pixels of its edge as they are.
func TestAPoolThatTheMapDrawsWhileItTurnsIsTheSamePoolWithNoTransformedShape(t *testing.T) {
	for _, view := range []struct{ yaw, pitch float64 }{{0, 0.62}, {0.35, 0.62}, {-0.8, 0.5}, {0.9, 0.95}} {
		full, turned := poolPicture(t, false, view.yaw, view.pitch)
		light, lightTurned := poolPicture(t, true, view.yaw, view.pitch)
		if turned == 0 || lightTurned != 0 {
			t.Errorf("view %v: the pool is %d transformed shapes, and %d while the map turns", view, turned, lightTurned)
		}
		area, apart := 0.0, 0
		lightArea := 0.0
		bounds := full.Bounds()
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				a, _, _, _ := full.At(x, y).RGBA()
				b, _, _, _ := light.At(x, y).RGBA()
				area += 1 - float64(a)/0xffff
				lightArea += 1 - float64(b)/0xffff
				if d := int(a) - int(b); d > 0x4000 || d < -0x4000 {
					apart++
				}
			}
		}
		if area < 1000 {
			t.Fatalf("view %v: the pool covers %.0f pixels: too few to tell", view, area)
		}
		if lightArea < 0.97*area || lightArea > 1.03*area {
			t.Errorf("view %v: the pool covers %.0f pixels, and %.0f while the map turns", view, area, lightArea)
		}
		// The pixels of the edge, which are more or less covered by one and by the other.
		if float64(apart) > 0.06*area {
			t.Errorf("view %v: %d pixels of the pool differ much from those of the one that is drawn while the map turns, of %.0f", view, apart, area)
		}
	}
}
