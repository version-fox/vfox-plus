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

// The map is awake on touch (docs/en/dev/design-system.md#awake-on-touch): while the pointer is over it, or it is pressed, or its state
// changes, the islands lean and float, the lanterns drift down the rivers, the fireflies gather round the pointer, the clouds cross the
// land, the glints flash, and a press sends a ring over the water; and at rest it is a calm chart that asks for no frame. These tests
// look at the pictures of two windows that were touched as the one thing that differs: the same timeline, the same map, the pointer in
// another place, and count the pixels that differ and where.

import (
	"image"
	"runtime/debug"
	"slices"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

const lifeWidth, lifeHeight = 900, 400

// restedMap is the map in a window that has come to rest: its entrance and its tail are over, and nothing touches it.
func restedMap(t *testing.T, dark, reduced bool, m scene.Map) *atlasHarness {
	t.Helper()
	h := drawAtlasWith(t, lifeWidth, lifeHeight, dark, reduced, m, 0)
	h.elapse(kit.EntranceBurst + kit.DesktopTail + slack)
	return h
}

// at is the point of the map at a part of its width and of its height.
func (h *atlasHarness) at(fx, fy float32) mui.Point {
	box := h.box()
	return mui.Point{X: box.X + box.W*fx, Y: box.Y + box.H*fy}
}

// differing counts the pixels of two pictures of one window that differ by more than limit in a channel, and that are where where says,
// in dp of the window.
func differing(a, b image.Image, where func(x, y float32) bool, limit int) int {
	scale := float32(a.Bounds().Dx()) / lifeWidth
	count := 0
	for y := a.Bounds().Min.Y; y < a.Bounds().Max.Y; y++ {
		for x := a.Bounds().Min.X; x < a.Bounds().Max.X; x++ {
			if !where(float32(x)/scale, float32(y)/scale) {
				continue
			}
			ar, ag, ab, _ := a.At(x, y).RGBA()
			br, bg, bb, _ := b.At(x, y).RGBA()
			if max(delta(ar, br), delta(ag, bg), delta(ab, bb)) > limit {
				count++
			}
		}
	}
	return count
}

func delta(a, b uint32) int {
	d := int(a>>8) - int(b>>8)
	if d < 0 {
		return -d
	}
	return d
}

// extent is the rectangle, in dp of the window, that the pixels that differ lie in: for what a test says as it fails.
func extent(a, b image.Image, limit int) image.Rectangle {
	scale := float32(a.Bounds().Dx()) / lifeWidth
	var box image.Rectangle
	for y := a.Bounds().Min.Y; y < a.Bounds().Max.Y; y++ {
		for x := a.Bounds().Min.X; x < a.Bounds().Max.X; x++ {
			ar, ag, ab, _ := a.At(x, y).RGBA()
			br, bg, bb, _ := b.At(x, y).RGBA()
			if max(delta(ar, br), delta(ag, bg), delta(ab, bb)) > limit {
				p := image.Pt(int(float32(x)/scale), int(float32(y)/scale))
				if box.Empty() {
					box = image.Rectangle{Min: p, Max: p.Add(image.Pt(1, 1))}
				}
				box = box.Union(image.Rectangle{Min: p, Max: p.Add(image.Pt(1, 1))})
			}
		}
	}
	return box
}

// empty is a point of the map that no node is on or near (the pointer there lights no node and its lineage), near the part of the width
// and of the height that is given.
func (h *atlasHarness) empty(fx, fy float32) mui.Point {
	h.t.Helper()
	box := h.box()
	free := func(x, y float32) bool {
		for _, d := range [][2]float32{{0, 0}, {26, 0}, {-26, 0}, {0, 20}, {0, -20}, {18, 14}, {-18, -14}, {18, -14}, {-18, 14}} {
			if h.nodeAt(box, x+d[0]-box.X, y+d[1]-box.Y) != "" {
				return false
			}
		}
		return true
	}
	cx, cy := box.X+box.W*fx, box.Y+box.H*fy
	for r := float32(0); r < 200; r += 6 {
		for _, d := range [][2]float32{{r, 0}, {-r, 0}, {0, r}, {0, -r}, {r, r}, {-r, r}, {r, -r}, {-r, -r}} {
			if free(cx+d[0], cy+d[1]) {
				return mui.Point{X: cx + d[0], Y: cy + d[1]}
			}
		}
	}
	h.t.Fatalf("no empty land near (%v, %v) of the map", fx, fy)
	return mui.Point{}
}

// within is where a point is no farther than r dp from c.
func within(c mui.Point, r float32) func(x, y float32) bool {
	return func(x, y float32) bool { return (x-c.X)*(x-c.X)+(y-c.Y)*(y-c.Y) <= r*r }
}

func anywhere(x, y float32) bool { return true }

// The pointer over the land lights it, leans the islands near it to it and gathers the fireflies round it: two windows that differ only in
// where the pointer is differ round it, and a window is the same as one that was touched in the same place.
func TestThePointerLightsTheLandAndLeansTheIslandsWhereItIs(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			shot := func(fx, fy float32) (image.Image, mui.Point) {
				h := restedMap(t, dark, false, resting())
				p := h.empty(fx, fy)
				h.tester.MoveTo(p)
				h.elapse(700 * time.Millisecond)
				return h.tester.Image(), p
			}
			a, p := shot(0.22, 0.5)
			again, _ := shot(0.22, 0.5)
			b, q := shot(0.78, 0.5)
			if same := differing(a, again, anywhere, 12); same != 0 {
				t.Fatalf("two windows that were touched in the same place differ in %d pixels: the pictures are not a function of the touch", same)
			}
			near, other := differing(a, b, within(p, 70), 12), differing(a, b, within(q, 70), 12)
			if near < 150 || other < 150 {
				t.Errorf("a pointer moved from one place to another changed %d pixels where it was and %d where it went: it lights and leans nothing", near, other)
			}
		})
	}
}

// A press sends a ring out over the water from where it was, which spreads and is gone within its span; what the press touched is still
// the touch of a pointer that stays, so that nothing else of the picture differs once the ring is gone.
func TestAPressSendsARingOverTheWaterThatSpreadsAndEnds(t *testing.T) {
	shot := func(press bool) (early, late image.Image, at mui.Point) {
		h := restedMap(t, false, false, resting())
		at = h.empty(0.62, 0.55)
		h.tester.MoveTo(at)
		h.elapse(400 * time.Millisecond)
		if press {
			h.tester.Press(at, 0)
			h.tester.Release(at)
		} else {
			// The two events of a press take a frame each (Tester.PressButton and ReleaseButton end with one), which moves the clock of
			// the window on by 16 ms each: the window that is not pressed takes the two frames too, so that the frames of the two are drawn at
			// the same times, and the pictures differ by the press and not by the phase that its lanterns, glints and clouds are at.
			h.tester.Frame()
			h.tester.Frame()
		}
		h.elapse(150 * time.Millisecond)
		early = h.tester.Image()
		h.elapse(1500 * time.Millisecond)
		return early, h.tester.Image(), at
	}
	pressedEarly, pressedLate, at := shot(true)
	plainEarly, plainLate, _ := shot(false)
	ring := func(x, y float32) bool { return within(at, 90)(x, y) && !within(at, 3)(x, y) }
	if got := differing(pressedEarly, plainEarly, ring, 12); got < 20 {
		t.Errorf("a press changed %d pixels round it in the 150 ms after it, where a ring of dots spreads", got)
	}
	// Where the ring was there is nothing of it: what differs is a lantern or a glint that the press moved a little by setting the clock
	// going (a few pixels of the picture), and not round the press.
	if got := differing(pressedLate, plainLate, within(at, 100), 12); got > 6 {
		t.Errorf("a press that ended 1.5 s ago still changes %d pixels round it, in %v: its ring did not end", got, extent(pressedLate, plainLate, 12))
	}
	if got := differing(pressedLate, plainLate, anywhere, 12); got > 60 {
		t.Errorf("a press that ended 1.5 s ago still changes %d pixels of the picture, in %v: its touch left something behind", got, extent(pressedLate, plainLate, 12))
	}
}

// withState is m with the node id in a state.
func withState(m scene.Map, id string, state scene.NodeState) scene.Map {
	m.Nodes = slices.Clone(m.Nodes)
	for i := range m.Nodes {
		if m.Nodes[i].ID == id {
			m.Nodes[i].State = state
		}
	}
	return m
}

// Each state reads at a glance while the map is awake: a plugin that is ready, one that installs and one that is missing look unlike one
// another, round the node, in the colours of their roles and in the small detail that is theirs.
func TestEachStateOfANodeLooksUnlikeTheOthersWhileTheMapIsAwake(t *testing.T) {
	const id = "plugin:nodejs"
	shots := map[scene.NodeState]image.Image{}
	var at mui.Point
	for _, state := range []scene.NodeState{scene.StateReady, scene.StateInstalling, scene.StateMissing} {
		h := restedMap(t, false, false, withState(resting(), id, state))
		x, y := h.find(id)
		at = mui.Point{X: x, Y: y}
		h.tester.MoveTo(h.at(0.1, 0.9))
		h.elapse(600 * time.Millisecond)
		shots[state] = h.tester.Image()
	}
	pairs := [][2]scene.NodeState{{scene.StateReady, scene.StateInstalling}, {scene.StateReady, scene.StateMissing}, {scene.StateInstalling, scene.StateMissing}}
	for _, pair := range pairs {
		if got := differing(shots[pair[0]], shots[pair[1]], within(at, 80), 20); got < 300 {
			t.Errorf("a node that is %s and one that is %s differ in only %d pixels round the node", pair[0], pair[1], got)
		}
	}
}

// The life of the map shows in the light theme and in the dark: an awake map is not the map at rest, by a good deal of its picture, in
// either, and the map at rest is the same whatever woke it.
func TestTheMapShowsItsLifeInTheLightThemeAndTheDark(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			h := restedMap(t, dark, false, resting())
			calm := h.tester.Image()
			h.tester.MoveTo(h.at(0.5, 0.5))
			h.elapse(700 * time.Millisecond)
			awake := h.tester.Image()
			if got := differing(calm, awake, anywhere, 8); got < 2500 {
				t.Errorf("an awake map differs from the map at rest in only %d pixels", got)
			}
			// The pointer leaves, the tail passes and the map rests: the clouds, the fireflies and the light are gone, the islands upright. What
			// lies where the clock left it (the lanterns, the glints) is not where it was, and is a small part of the picture: far less than
			// what the awake map shows more than the map at rest.
			h.tester.MoveTo(mui.Point{X: -10, Y: -10})
			h.elapse(kit.DesktopTail + slack)
			rested := differing(calm, h.tester.Image(), anywhere, 8)
			if limit := differing(calm, awake, anywhere, 8) * 3 / 4; rested > limit {
				t.Errorf("the map at rest after it was touched differs from the map at rest in %d pixels, which is not less than the %d of the awake map", rested, limit)
			}
		})
	}
}

// What the pointer, a press and a change of state set going is over within the tail: the springs of the islands, the glow of a lineage and the
// pop of a node settle, and the map asks for no frame after it.
func TestTheLifeOfTheMapSettlesWithinItsTailAndAsksForNoFrameAfterIt(t *testing.T) {
	all := awakePictures()
	p := all[len(all)-1]
	if p.name != "map" {
		t.Fatalf("the last of the pictures is %q, not the map", p.name)
	}
	s := p.show(t, false, 0)
	s.elapse(kit.EntranceBurst + kit.DesktopTail + slack)
	s.tester.MoveTo(inside)
	s.elapse(700 * time.Millisecond)
	s.tester.Press(inside, 0)
	s.tester.Release(inside)
	s.elapse(300 * time.Millisecond)
	// A node whose state changes pops, and sends a ring out.
	changed := withState(resting(), "plugin:nodejs", scene.StateMissing)
	s.maps.Set(changed)
	s.tester.Frame()
	if got := frames(s.drawing, s.drawn, 500*time.Millisecond); got < 8 {
		t.Errorf("the map drew %d frames in the half second after a state changed under the pointer", got)
	}
	s.maps.Set(withState(changed, "plugin:nodejs", scene.StateReady))
	s.tester.Frame()
	s.elapse(500 * time.Millisecond)
	s.tester.MoveTo(outside)
	if got := frames(s.drawing, s.drawn, time.Second); got < 20 {
		t.Errorf("the map drew %d frames in the second after the pointer left, which is its tail", got)
	}
	s.elapse(kit.DesktopTail + slack)
	if got := frames(s.drawing, s.drawn, 10*time.Second); got != 0 {
		t.Errorf("the map drew %d frames in 10 s after the tail of all that touched it: something of its life is still moving", got)
	}
}

// With less motion nothing of the life moves: the pointer over the land changes nothing of the picture, which is the same as at rest.
func TestTheLifeOfTheMapStandsStillWhileTheSystemAsksForLessMotion(t *testing.T) {
	h := restedMap(t, false, true, resting())
	calm := h.tester.Image()
	land := h.empty(0.5, 0.5)
	h.tester.MoveTo(land)
	h.elapse(time.Second)
	if got := differing(calm, h.tester.Image(), anywhere, 4); got != 0 {
		t.Errorf("the pointer over a map that moves less changed %d pixels of it, in %v", got, extent(calm, h.tester.Image(), 4))
	}
	h.tester.Press(land, 0)
	h.elapse(150 * time.Millisecond)
	h.tester.Release(land)
	if got := differing(calm, h.tester.Image(), anywhere, 4); got != 0 {
		t.Errorf("a press on a map that moves less changed %d pixels of it, in %v", got, extent(calm, h.tester.Image(), 4))
	}
}

// A crowded map is calm on the processor, where its frames cost most: the pointer over it neither lights the land nor leans the islands,
// which it does where the masks are cheap, as on a phone or a graphics card.
func TestTheCrowdedMapKeepsItsPointerEffectsForWhereTheyAreCheap(t *testing.T) {
	for _, cheap := range []bool{false, true} {
		name := "on the processor"
		if cheap {
			name = "with cheap masks"
		}
		t.Run(name, func(t *testing.T) {
			if cheap {
				picture.Maskless(t)
			}
			shot := func(fx, fy float32) (image.Image, mui.Point) {
				h := drawAtlasWith(t, lifeWidth, lifeHeight, false, false, rested(officialMap()), 0)
				h.elapse(kit.EntranceBurst + kit.DesktopTail + slack)
				p := h.empty(fx, fy)
				h.tester.MoveTo(p)
				h.elapse(700 * time.Millisecond)
				return h.tester.Image(), p
			}
			a, p := shot(0.25, 0.5)
			b, q := shot(0.75, 0.5)
			near, other := differing(a, b, within(p, 70), 12), differing(a, b, within(q, 70), 12)
			switch {
			case cheap && (near < 100 || other < 100):
				t.Errorf("a pointer on a crowded map with cheap masks changed %d pixels where it was and %d where it went", near, other)
			case !cheap && (near > 40 || other > 40):
				t.Errorf("a pointer on a crowded map on the processor changed %d pixels where it was and %d where it went: it should leave the map calm", near, other)
			}
		})
	}
}

// What a frame of the awake map allocates is a number that does not grow: the hashes of the names, the seeds of the rivers, the springs of
// the nodes and the paths of the islands are kept between frames, and the frames of the same state allocate the same. It is a small one:
// 246 objects for the map and 441 to 464 for the crowded map (it was 770 and 1,480 while the function that turns a short bar, which
// the map calls for each of them, was a variable that held one, so that the function that it was given was made on the heap).
//
// The frames are those of a clock that the test sets, so the same frames come in the same order each time, and so would the objects that
// they allocate, but for the collector: a collection empties the pool in which the toolkit keeps the renderer of its vector masks, and
// the next mask that it draws (an icon or a letter of a node, which the bobbing of the islands brings to a place that it has not drawn it
// at yet) builds a renderer again, seventeen objects more. The test stops the collector while it counts, and lets the islands bob for a
// few seconds first, so that the masks that the first seconds ask for are drawn before the count starts.
func TestTheFramesOfTheAwakeMapAllocateTheSameAndLessThanTheyDidBeforeItsLife(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates for itself")
	}
	for _, c := range []struct {
		name    string
		m       scene.Map
		ceiling uint64
	}{{"map", exampleMap(), 300}, {"crowded map", officialMap(), 540}} {
		t.Run(c.name, func(t *testing.T) {
			counts := picture.AllocatedDrawings(t)
			h := drawAtlasWith(t, budgetWidth, budgetHeight, false, false, c.m, 0)
			h.tester.MoveTo(mui.Point{X: budgetWidth / 2, Y: 150})
			h.advance(5 * time.Second)
			collecting := debug.SetGCPercent(-1)
			t.Cleanup(func() { debug.SetGCPercent(collecting) })
			from := len(counts())
			for guard := 0; len(counts())-from < 80 && guard < 800; guard++ {
				h.tester.Frame()
			}
			found := counts()[from:]
			if len(found) < 80 {
				t.Fatalf("the map drew %d frames", len(found))
			}
			slices.Sort(found)
			least, median, most := found[0], found[len(found)/2], found[len(found)-1]
			t.Logf("%s: a frame allocates %d to %d objects, %d at the median; the ceiling is %d", c.name, least, most, median, c.ceiling)
			if most > c.ceiling {
				t.Errorf("%s: a frame allocated %d objects, more than the %d that the map allocates", c.name, most, c.ceiling)
			}
			// The frames of a still pointer are alike: what they allocate is the toolkit's and the window's, a few objects more or fewer, and
			// a frame that draws an icon at a place that it has not drawn it at yet costs the toolkit twenty-one to twenty-three more, once.
			// So nine in ten of the frames are within eight objects of the least, and none is more than thirty-two above it.
			if typical := found[len(found)*9/10]; typical-least > 8 || most-least > 32 {
				t.Errorf("%s: the frames allocated from %d to %d objects, %d for nine in ten of them, so that something of the life allocates more at times", c.name, least, most, typical)
			}
		})
	}
}
