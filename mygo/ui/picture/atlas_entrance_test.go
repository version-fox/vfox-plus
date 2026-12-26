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

// The entrance of the map: the window stops drawing about 1.7 s after a page is shown, whatever the picture does, so that the pages
// of the files that the application unmaps two seconds after its first frame (docs/en/dev/memory.md#ambient-motion-and-the-memory)
// are not faulted back for a picture that nobody touches. The water of the map flows in over 1.4 s (arrival), the clock of the map
// (kit.Awake) holds its energy for the first 1.15 s of that and lets go of it quickly in the last 250 ms, what touches the map while
// the burst goes on is the page arriving and joins the entrance, and what a person touches after it, or holds on beyond it, has the
// full tail of the desktop (2 s) follow.

import (
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

const (
	// entranceEnds is when a page that was just shown has drawn its last frame, if nothing touches it: the entrance of the map
	// (1.4 s) and a few frames more.
	entranceEnds = 1700 * time.Millisecond
	// testerFrame is the frame with which Tester.Advance ends, which moves the clock of the window on by 16 ms more than it was
	// asked to.
	testerFrame = 16 * time.Millisecond
	// lookEvery is the time between two looks at whether the map painted, and the precision of the times that the tests give.
	lookEvery = 50 * time.Millisecond
)

// paintingsEvery lets span of the clock of the window pass, look by look (each is as long as lookEvery says, with the frame that the
// Tester ends it with in it), and lists when, from where it began, the map painted in the look that ended then. before is called
// at the beginning of each look, with the time that has passed.
func (h *atlasHarness) paintingsEvery(span time.Duration, before func(passed time.Duration)) []time.Duration {
	var found []time.Duration
	for passed := time.Duration(0); passed < span; {
		if before != nil {
			before(passed)
		}
		painted := h.paintings.Load()
		h.tester.Advance(lookEvery - testerFrame)
		passed += lookEvery
		if h.paintings.Load() != painted {
			found = append(found, passed)
		}
	}
	return found
}

// last is the last of the times.
func last(times []time.Duration) time.Duration {
	if len(times) == 0 {
		return 0
	}
	return times[len(times)-1]
}

// centre is the middle of the map in the window.
func (h *atlasHarness) centre() mui.Point {
	box := h.box()
	return mui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2}
}

// A map that nothing touches draws its last frame as its entrance ends, and none after 1.7 s: the pointer is not over it, no key was
// pressed, nothing installs. The entrance is the page's and not a touch of a person, so it has no tail of its own (the tail of the
// touches, 2 s, is kept for them: TestTheMapKeepsItsFullTailAfterAPointerThatMovedOverIt), and what the map draws in the 1.4 s (its
// water flowing in, its clouds, its fireflies, its islands afloat) is done by then.
func TestTheMapDrawsNoFrameAfterItsEntranceEndsWhenNothingTouchesIt(t *testing.T) {
	for _, c := range []struct {
		name          string
		m             scene.Map
		width, height int
		dark          bool
	}{
		{"map", resting(), 1000, 400, false},
		{"map in the dark", resting(), 1000, 400, true},
		{"narrow map", resting(), 360, 600, false},
		{"crowded map", rested(officialMap()), 1000, 900, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := drawAtlasWith(t, c.width, c.height, c.dark, false, c.m, 0)
			shown := h.paintingsEvery(entranceEnds+10*time.Second, nil)
			if len(shown) == 0 {
				t.Fatal("the map was never painted")
			}
			t.Logf("%d paintings in %v, the last at %v", len(shown), entranceEnds+10*time.Second, last(shown))
			if last(shown) > entranceEnds {
				t.Errorf("the map was painted at %v, after the %v that its entrance takes", last(shown), entranceEnds)
			}
			// It draws while it appears: the water flows in, and it is not painted once and left. A crowded map on the processor lets
			// go as the burst of its entrance ends, and its release is the part of the entrance that it does not draw.
			if first := shown[0]; first > 100*time.Millisecond {
				t.Errorf("the map was first painted at %v", first)
			}
			if got := last(shown); got < kit.EntranceBurst-kit.EntranceRelease-2*lookEvery {
				t.Errorf("the map stopped at %v, short of the %v of the burst of its entrance", got, kit.EntranceBurst-kit.EntranceRelease)
			}
		})
	}
}

// What touches the map while the burst of its entrance goes on is the page arriving, and joins the entrance, which it does not make
// longer: a pointer that passes over the map, the keyboard that comes to it and a press that sends a ring out over its water. The
// map is drawn through the burst, as it flows in, and draws no frame after 1.7 s.
func TestWhatTouchesTheMapAsItAppearsJoinsItsEntrance(t *testing.T) {
	for _, c := range []struct {
		name string
		// touch is what touches the map, at the time that is given from the first frame, and what ends it.
		touch func(h *atlasHarness, passed time.Duration)
	}{
		{"a pointer that passes over it", func(h *atlasHarness, passed time.Duration) {
			switch passed {
			case 300 * time.Millisecond:
				h.tester.MoveTo(h.centre())
			case 900 * time.Millisecond:
				h.tester.MoveTo(mui.Point{X: -10, Y: -10})
			}
		}},
		{"the keyboard", func(h *atlasHarness, passed time.Duration) {
			if passed == 500*time.Millisecond {
				h.tester.Key(0, mui.KeyTab)
			}
		}},
		{"a press", func(h *atlasHarness, passed time.Duration) {
			switch passed {
			case 500 * time.Millisecond:
				h.tester.Press(h.centre(), 0)
			case 600 * time.Millisecond:
				h.tester.Release(h.centre())
			case 700 * time.Millisecond:
				h.tester.MoveTo(mui.Point{X: -10, Y: -10})
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := drawAtlasWith(t, 1000, 400, false, false, resting(), 0)
			shown := h.paintingsEvery(entranceEnds+10*time.Second, func(passed time.Duration) { c.touch(h, passed) })
			t.Logf("%d paintings, the last at %v", len(shown), last(shown))
			if last(shown) > entranceEnds {
				t.Errorf("the map was painted at %v, after the %v that its entrance takes", last(shown), entranceEnds)
			}
		})
	}
}

// The first position of a pointer that comes after the entrance is over is a touch: it came by a motion, or a finger came down, and
// it holds the water for as long as it is over the map and for the tail after it leaves.
func TestAPointerThatComesAfterTheEntranceTouchesTheMapAtOnce(t *testing.T) {
	h := drawAtlasWith(t, 1000, 400, false, false, resting(), 0)
	h.paintingsEvery(entranceEnds+3*time.Second, nil)
	if got := h.paintingsEvery(2*time.Second, nil); len(got) != 0 {
		t.Fatalf("the map was painted %d times in 2 s at rest", len(got))
	}
	h.tester.MoveTo(h.centre())
	under := h.paintingsEvery(3*time.Second, nil)
	if want := int(3 * time.Second / lookEvery); len(under) < want-2 {
		t.Errorf("the map was painted in %d of the %d looks of 3 s under a pointer that came", len(under), want)
	}
	h.tester.MoveTo(mui.Point{X: -10, Y: -10})
	tail := h.paintingsEvery(kit.DesktopTail+3*time.Second, nil)
	if got := last(tail); got < kit.DesktopTail-lookEvery || got > kit.DesktopTail+250*time.Millisecond {
		t.Errorf("the map was last painted %v after the pointer left, and its tail is %v", got, kit.DesktopTail)
	}
}

// A pointer that moves over the map is a touch of a person, and it has the whole tail of the clock after it, as it did before the
// entrance was cut short, whether it moves as the map appears or after: the map is drawn while the pointer moves, goes on with its
// motion easing down across the 2 s of the desktop, and is drawn no more once they are over.
func TestTheMapKeepsItsFullTailAfterAPointerThatMovedOverIt(t *testing.T) {
	for _, c := range []struct {
		name string
		// at is when the pointer begins to move over the map, from the first frame.
		at time.Duration
	}{
		{"as the map appears", 400 * time.Millisecond},
		{"after the entrance", 4 * time.Second},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := drawAtlasWith(t, 1000, 400, false, false, resting(), 0)
			h.paintingsEvery(c.at, nil)
			box := h.box()
			// The pointer moves over the land, as a person's does, for a second.
			moved := h.paintingsEvery(time.Second, func(passed time.Duration) {
				step := float32(passed / lookEvery)
				h.tester.MoveTo(mui.Point{X: box.X + box.W*(0.25+0.03*step), Y: box.Y + box.H*0.45})
			})
			if want := int(time.Second / lookEvery); len(moved) < want-2 {
				t.Errorf("the map was painted in %d of the %d looks of the second that the pointer moved over it", len(moved), want)
			}
			// It leaves, and the tail begins.
			h.tester.MoveTo(mui.Point{X: -10, Y: -10})
			tail := h.paintingsEvery(kit.DesktopTail+3*time.Second, nil)
			t.Logf("a pointer that left: %d paintings, the last %v after it left", len(tail), last(tail))
			if got := last(tail); got < kit.DesktopTail-lookEvery {
				t.Errorf("the map was last painted %v after the pointer left, short of the %v of its tail", got, kit.DesktopTail)
			} else if got > kit.DesktopTail+250*time.Millisecond {
				t.Errorf("the map was painted %v after the pointer left, past the %v of its tail", got, kit.DesktopTail)
			}
			// It is drawn through the tail, with no gap of more than a few frames, as the energy eases down.
			var widest time.Duration
			for i := 1; i < len(tail); i++ {
				widest = max(widest, tail[i]-tail[i-1])
			}
			if widest > 2*lookEvery {
				t.Errorf("the tail of the map has a gap of %v between two paintings", widest)
			}
		})
	}
}

// drawChangingAtlas is drawAtlasWith for a map that follows a signal, as the map of the overview follows what the application
// knows, which tells its clock that the map changed.
func drawChangingAtlas(t *testing.T, m scene.Map) (*atlasHarness, *mui.Signal[scene.Map]) {
	t.Helper()
	h := &atlasHarness{}
	maps := mui.NewSignalFunc(m, nil)
	h.spec = picture.AtlasSpec{
		ID: "atlas", Bands: [3]string{"Projects", "Versions", "Plugins"}, Global: "Global", Description: "Map of this computer",
	}
	h.paintings = picture.Paintings(t)
	h.drawing = draw(t, 1000, 400, false, false, func(k kit.Ctx) {
		picture.Atlas(k, func() picture.AtlasSpec {
			spec := h.spec
			spec.Map = maps.Get()
			return spec
		})
	})
	return h, maps
}

// A map that follows what the application knows has the state of its first frame and the changes that come as the page loads what it
// shows (a node that appears, a version that is set) in its entrance, which they do not make longer: it ends 1.7 s after the page was
// shown. A change after it wakes the map for the tail of a touch.
func TestAChangeOfTheMapAsItAppearsJoinsItsEntranceAndOneAfterItHasTheTail(t *testing.T) {
	smaller := resting()
	smaller.Nodes = smaller.Nodes[:len(smaller.Nodes)-1]
	for _, c := range []struct {
		name string
		// at is when the map changes, from the first frame.
		at time.Duration
		// ends is the span, from the change, within which the last painting falls.
		from, to time.Duration
	}{
		{"as it appears", 500 * time.Millisecond, 0, entranceEnds - 500*time.Millisecond},
		{"later in its entrance", 1100 * time.Millisecond, 0, entranceEnds - 1100*time.Millisecond},
		{"after the entrance", 4 * time.Second, kit.DesktopTail - 500*time.Millisecond, kit.DesktopTail + 500*time.Millisecond},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, maps := drawChangingAtlas(t, resting())
			h.paintingsEvery(c.at, nil)
			maps.Set(smaller)
			h.tester.Frame()
			after := h.paintingsEvery(kit.DesktopTail+6*time.Second, nil)
			got := last(after)
			t.Logf("changed at %v: the last painting %v after it", c.at, got)
			if got < c.from || got > c.to {
				t.Errorf("the last painting came %v after the change, which should be within %v and %v", got, c.from, c.to)
			}
		})
	}
}
