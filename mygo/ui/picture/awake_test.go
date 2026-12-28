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

// The pictures are awake on touch (docs/en/dev/design-system.md#awake-on-touch): they move as they appear, while the pointer is over
// them, as the keyboard touches them, as their state changes and while an installation runs, for a tail after the last of that, and
// at rest they ask for no frame at all. The tests count the frames that the pictures draw, which the Tester draws a frame for each
// 16 ms to ask for, and none to ask for none.

import (
	"sync/atomic"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// The window of these tests is as wide as a page and as high as the picture and a little more, with the picture at its top.
const (
	awakeWidth  = 900
	awakeHeight = 420
	// slack is how long after the tail the tests wait for the last frame, which the Tester draws as it advances by a step.
	slack = 300 * time.Millisecond
)

// inside is a point of the picture, and outside one that is not.
var (
	inside  = mui.Point{X: 450, Y: 120}
	outside = mui.Point{X: -10, Y: -10}
)

// elapse lets span of the clock of the window pass, with a frame for each 16 ms that something asks for. The Tester ends every
// advance with a frame that moves its clock on by 16 ms more (Tester.Advance), which the steps of advance leave out of their count and
// the tails of these tests, which are counted to the 100 ms, cannot: each step here is as long as it says.
func (d *drawing) elapse(span time.Duration) {
	const step, frame = 100 * time.Millisecond, 16 * time.Millisecond
	for ; span > 0; span -= step {
		d.tester.Advance(max(min(step, span)-frame, 0))
	}
}

// frames is how many frames the pictures drew while the window advanced by span.
func frames(d *drawing, drawn *atomic.Int64, span time.Duration) int64 {
	before := drawn.Load()
	d.elapse(span)
	return drawn.Load() - before
}

// awakePicture is a picture of each kind, at rest: the modes of the installations, with an installation that ended, and the map,
// without one that installs. Each is made by build from the signals that change it: activity says which of the pipeline of the
// installations it follows, and the map which of the maps.
type awakePicture struct {
	name string
	// build makes the picture, which follows the given signals.
	build func(k kit.Ctx, pipeline *mui.Signal[scene.Pipeline], spec *mui.Signal[scene.Map], tail time.Duration)
}

// ended is what the installations that ended are.
func ended() scene.Pipeline {
	return scene.Pipeline{Ended: []scene.Parcel{parcel("succeeded", vfox.StageInstalled, 1), {Task: 1, Sdk: "java", Version: "17.0.16", Status: "succeeded"}}}
}

func awakePictures() []awakePicture {
	var all []awakePicture
	for _, mode := range picture.Modes {
		all = append(all, awakePicture{string(mode), func(k kit.Ctx, pipeline *mui.Signal[scene.Pipeline], _ *mui.Signal[scene.Map], tail time.Duration) {
			picture.Activity(k, func() picture.ActivitySpec {
				spec := modeSpec(mode, pipeline.Get())
				spec.Tail = tail
				return spec
			})
		}})
	}
	return append(all, awakePicture{"map", func(k kit.Ctx, _ *mui.Signal[scene.Pipeline], m *mui.Signal[scene.Map], tail time.Duration) {
		picture.Atlas(k, func() picture.AtlasSpec {
			return picture.AtlasSpec{ID: "atlas", Map: m.Get(), Bands: [3]string{"Projects", "Versions", "Plugins"}, Global: "Global",
				Description: "Map of this computer", Tail: tail}
		})
	}})
}

// shown is a window with the picture, and what changes it.
type shown struct {
	*drawing
	pipeline *mui.Signal[scene.Pipeline]
	maps     *mui.Signal[scene.Map]
	drawn    *atomic.Int64
}

func (p awakePicture) show(t *testing.T, reduced bool, tail time.Duration) *shown {
	t.Helper()
	s := &shown{pipeline: mui.NewSignalFunc(ended(), nil), maps: mui.NewSignalFunc(resting(), nil), drawn: picture.Drawings(t)}
	s.drawing = draw(t, awakeWidth, awakeHeight, false, reduced, func(k kit.Ctx) { p.build(k, s.pipeline, s.maps, tail) })
	return s
}

// The first frame of a picture starts it for its entrance, which is as long as the burst that the pictures name, with no tail after
// it: the window has to rest before the application unmaps the pages of its files, two seconds after its first frame
// (docs/en/dev/memory.md#the-home-page-at-the-reading-point). Then it rests, and draws no frame, for as long as nothing touches it.
func TestEveryPictureMovesAsItAppearsAndThenRests(t *testing.T) {
	for _, p := range awakePictures() {
		t.Run(p.name, func(t *testing.T) {
			s := p.show(t, false, 0)
			if got := frames(s.drawing, s.drawn, time.Second); got < 20 {
				t.Errorf("the picture drew %d frames in the second of its entrance, for a burst of %v", got, kit.EntranceBurst)
			}
			// The entrance, and no tail: the picture has drawn its last frame as the burst ends.
			s.elapse(kit.EntranceBurst - time.Second + slack)
			if got := frames(s.drawing, s.drawn, 10*time.Second); got != 0 {
				t.Errorf("the picture drew %d frames in 10 s at rest, after an entrance of %v that has no tail", got, kit.EntranceBurst)
			}
		})
	}
}

// The pointer over a picture wakes it, and holds it awake; its tail begins as the pointer leaves, and the picture rests after it.
func TestThePointerOverAPictureWakesItForTheTail(t *testing.T) {
	for _, p := range awakePictures() {
		t.Run(p.name, func(t *testing.T) {
			s := p.show(t, false, 0)
			s.elapse(kit.EntranceBurst + kit.DesktopTail + slack)
			if got := frames(s.drawing, s.drawn, 5*time.Second); got != 0 {
				t.Fatalf("the picture was not at rest: %d frames", got)
			}
			s.tester.MoveTo(inside)
			if got := frames(s.drawing, s.drawn, 5*time.Second); got < 100 {
				t.Errorf("the picture drew %d frames in 5 s under the pointer, which is about 150 at 30 a second", got)
			}
			s.tester.MoveTo(outside)
			if got := frames(s.drawing, s.drawn, time.Second); got < 20 {
				t.Errorf("the picture drew %d frames in the second after the pointer left, which is its tail", got)
			}
			s.elapse(kit.DesktopTail + slack)
			if got := frames(s.drawing, s.drawn, 10*time.Second); got != 0 {
				t.Errorf("the picture drew %d frames in 10 s after its tail", got)
			}
		})
	}
}

// A pointer that moves over the picture, and a press on it, keep it awake as well.
func TestAPressOnAPictureWakesIt(t *testing.T) {
	for _, p := range awakePictures() {
		t.Run(p.name, func(t *testing.T) {
			s := p.show(t, false, 0)
			s.elapse(kit.EntranceBurst + kit.DesktopTail + slack)
			s.tester.Press(inside, 0)
			if got := frames(s.drawing, s.drawn, 2*time.Second); got < 40 {
				t.Errorf("the picture drew %d frames in 2 s under a press", got)
			}
			s.tester.Release(inside)
			s.tester.MoveTo(outside)
			s.elapse(kit.DesktopTail + slack)
			if got := frames(s.drawing, s.drawn, 5*time.Second); got != 0 {
				t.Errorf("the picture drew %d frames after a press ended and its tail", got)
			}
		})
	}
}

// The keyboard that comes to a picture touches it, for the tail.
func TestTheKeyboardOnAPictureWakesIt(t *testing.T) {
	for _, p := range awakePictures() {
		t.Run(p.name, func(t *testing.T) {
			s := p.show(t, false, 0)
			s.elapse(kit.EntranceBurst + kit.DesktopTail + slack)
			s.tester.Key(0, mui.KeyTab)
			if got := frames(s.drawing, s.drawn, time.Second); got < 20 {
				t.Errorf("the picture drew %d frames in the second after the keyboard came to it", got)
			}
			s.elapse(kit.DesktopTail + slack)
			if got := frames(s.drawing, s.drawn, 5*time.Second); got != 0 {
				t.Errorf("the picture drew %d frames in 5 s after the tail of the keyboard", got)
			}
		})
	}
}

// A change of what the picture shows wakes it for the tail, and it rests after: an installation that ends, a map that changes.
func TestAChangeOfStateWakesAPictureForTheTail(t *testing.T) {
	for _, p := range awakePictures() {
		t.Run(p.name, func(t *testing.T) {
			s := p.show(t, false, 0)
			s.elapse(kit.EntranceBurst + kit.DesktopTail + slack)
			if got := frames(s.drawing, s.drawn, 5*time.Second); got != 0 {
				t.Fatalf("the picture was not at rest: %d frames", got)
			}
			again := ended()
			again.Ended = append([]scene.Parcel{parcel("failed", vfox.StageVerifying, 1)}, again.Ended...)
			s.pipeline.Set(again)
			smaller := resting()
			smaller.Nodes = smaller.Nodes[:len(smaller.Nodes)-1]
			s.maps.Set(smaller)
			s.tester.Frame()
			if got := frames(s.drawing, s.drawn, time.Second); got < 20 {
				t.Errorf("the picture drew %d frames in the second after its state changed", got)
			}
			s.elapse(kit.DesktopTail + slack)
			if got := frames(s.drawing, s.drawn, 10*time.Second); got != 0 {
				t.Errorf("the picture drew %d frames in 10 s after the tail of the change", got)
			}
		})
	}
}

// An installation that runs holds the picture awake, however long it runs, and the tail begins as it ends.
func TestARunningInstallationHoldsTheModesAwake(t *testing.T) {
	for _, mode := range picture.Modes {
		t.Run(string(mode), func(t *testing.T) {
			pipeline := mui.NewSignalFunc(history(), nil)
			drawn := picture.Drawings(t)
			d := draw(t, awakeWidth, awakeHeight, false, false, func(k kit.Ctx) {
				picture.Activity(k, func() picture.ActivitySpec {
					return modeSpec(mode, pipeline.Get())
				})
			})
			d.elapse(10 * time.Second)
			if got := frames(d, drawn, 10*time.Second); got < 250 {
				t.Errorf("the picture drew %d frames in 10 s while the installation ran, which is about 300 at 30 a second", got)
			}
			done := parcel("succeeded", vfox.StageInstalled, 1)
			done.Task = 9
			pipeline.Set(scene.Pipeline{Ended: append([]scene.Parcel{done}, history().Ended...)})
			d.tester.Frame()
			if got := frames(d, drawn, kit.DesktopTail-time.Second); got < 20 {
				t.Errorf("the picture drew %d frames in the first seconds of its tail", got)
			}
			d.elapse(time.Second + slack)
			if got := frames(d, drawn, 10*time.Second); got != 0 {
				t.Errorf("the picture drew %d frames in 10 s once the installation ended and its tail", got)
			}
		})
	}
}

// What ends by itself, the shake of an installation that failed, the confetti of one that succeeded and the notes of the rhythm that
// fall, is over within the tail that the event that started it began: a picture draws no frame after the tail for them.
func TestWhatEndsByItselfEndsWithinTheTail(t *testing.T) {
	endings := map[string]string{"failed": "failed", "succeeded": "succeeded", "cancelled": "cancelled"}
	for _, mode := range picture.Modes {
		for name, status := range endings {
			t.Run(string(mode)+" "+name, func(t *testing.T) {
				pipeline := mui.NewSignalFunc(history(), nil)
				drawn := picture.Drawings(t)
				d := draw(t, awakeWidth, awakeHeight, false, false, func(k kit.Ctx) {
					picture.Activity(k, func() picture.ActivitySpec {
						return modeSpec(mode, pipeline.Get())
					})
				})
				d.elapse(3 * time.Second)
				// A line of vfox, whose note falls, and then the end.
				said := *pipeline.Peek().Current
				said.Line = "Downloading... 60%"
				saying := pipeline.Peek()
				saying.Current = &said
				pipeline.Set(saying)
				d.tester.Frame()
				d.elapse(200 * time.Millisecond)
				over := said
				over.Status = status
				pipeline.Set(scene.Pipeline{Ended: append([]scene.Parcel{over}, history().Ended...)})
				d.tester.Frame()
				d.elapse(kit.DesktopTail + slack)
				if got := frames(d, drawn, 10*time.Second); got != 0 {
					t.Errorf("the picture drew %d frames after the tail of an installation that %s", got, name)
				}
			})
		}
	}
}

// With less motion no picture draws more than the frame of what touched it, whatever touches it, and nothing moves.
func TestAPictureThatMovesLessAsksForNoFrames(t *testing.T) {
	for _, p := range awakePictures() {
		t.Run(p.name, func(t *testing.T) {
			s := p.show(t, true, 0)
			s.elapse(time.Second)
			before := s.drawn.Load()
			s.tester.MoveTo(inside)
			s.tester.Key(0, mui.KeyTab)
			s.pipeline.Set(ended())
			s.elapse(5 * time.Second)
			if got := s.drawn.Load() - before; got > 8 {
				t.Errorf("the picture drew %d frames in 5 s with less motion", got)
			}
			first := s.picture("awake-reduced-" + p.name)
			s.elapse(time.Second)
			if n := differs(first, s.tester.Image()); n != 0 {
				t.Errorf("%d pixels move with less motion", n)
			}
		})
	}
}

// A window that is hidden or is not the one in use stops its pictures at once, and they go on from where they were when it is back.
func TestAHiddenOrBackgroundWindowStopsThePictures(t *testing.T) {
	for _, p := range awakePictures() {
		t.Run(p.name, func(t *testing.T) {
			s := p.show(t, false, 0)
			s.elapse(kit.EntranceBurst + kit.DesktopTail + slack)
			s.tester.MoveTo(inside)
			if got := frames(s.drawing, s.drawn, time.Second); got < 20 {
				t.Fatalf("the picture drew %d frames under the pointer", got)
			}
			// The window loses the focus, with the pointer over the picture.
			s.tester.SetWindowActive(false)
			s.tester.Frame()
			if got := frames(s.drawing, s.drawn, 5*time.Second); got > 1 {
				t.Errorf("the picture drew %d frames in 5 s in a window that is not in use", got)
			}
			s.tester.SetWindowActive(true)
			if got := frames(s.drawing, s.drawn, time.Second); got < 20 {
				t.Errorf("the picture drew %d frames in the second after the window was back", got)
			}
			// The window is hidden.
			s.tester.SetWindowHidden(true)
			s.tester.Frame()
			if got := frames(s.drawing, s.drawn, 5*time.Second); got > 1 {
				t.Errorf("the picture drew %d frames in 5 s in a window that is hidden", got)
			}
			s.tester.SetWindowHidden(false)
			if got := frames(s.drawing, s.drawn, time.Second); got < 20 {
				t.Errorf("the picture drew %d frames in the second after the window was shown", got)
			}
		})
	}
}

// The tail of a picture is that of its spec: the phone app has one of three seconds, and the picture rests after it and not before.
// The entrance has no tail after it, on the phone as on the desktop; what a touch has is the tail of its platform.
func TestThePhoneTailIsLongerThanTheDesktopTail(t *testing.T) {
	for _, p := range awakePictures() {
		t.Run(p.name, func(t *testing.T) {
			s := p.show(t, false, kit.PhoneTail)
			s.elapse(kit.EntranceBurst + slack)
			if got := frames(s.drawing, s.drawn, 10*time.Second); got != 0 {
				t.Fatalf("the picture drew %d frames in 10 s after its entrance, which has no tail", got)
			}
			s.tester.MoveTo(inside)
			s.tester.MoveTo(outside)
			// The tail of a touch is 2 s on the desktop, and 3 s here.
			s.elapse(kit.DesktopTail + slack)
			if got := frames(s.drawing, s.drawn, 500*time.Millisecond); got < 8 {
				t.Errorf("the picture drew %d frames where the tail of a desktop is over, which a phone's is not", got)
			}
			s.elapse(kit.PhoneTail - kit.DesktopTail + slack)
			if got := frames(s.drawing, s.drawn, 10*time.Second); got != 0 {
				t.Errorf("the picture drew %d frames after the tail of a phone", got)
			}
		})
	}
}

// What a picture shows at rest does not depend on how long it was awake, or on what touched it: the water of the map and the
// waves of the locks lie as they do before anything moves them, the same picture each time.
func TestAPictureAtRestIsTheSameWhateverTouchedIt(t *testing.T) {
	for _, p := range awakePictures() {
		t.Run(p.name, func(t *testing.T) {
			rest := func(touch func(s *shown)) *shown {
				s := p.show(t, false, 0)
				touch(s)
				s.elapse(2 * (kit.EntranceBurst + kit.DesktopTail))
				return s
			}
			quiet := rest(func(*shown) {})
			touched := rest(func(s *shown) {
				s.elapse(time.Second)
				s.tester.MoveTo(inside)
				s.elapse(3 * time.Second)
				s.tester.MoveTo(outside)
			})
			a, b := quiet.picture("awake-rest-quiet-"+p.name), touched.picture("awake-rest-touched-"+p.name)
			// What moves by the phase of the clock rests where the phase left it, which is not the same place; what rests at the middle
			// of its swing is. The water of the map is the first kind, and is allowed to differ.
			limit := 0
			if p.name == "map" {
				limit = a.Bounds().Dx() * a.Bounds().Dy() / 4
			}
			if n := differs(a, b); n > limit {
				t.Errorf("%d pixels of the picture at rest depend on what touched it", n)
			}
		})
	}
}
