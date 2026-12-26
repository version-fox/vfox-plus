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
	"sync/atomic"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/state"
	layout "github.com/version-fox/vfox-plus/mygo/state/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// exampleMap is a map with a project that misses a version, and an installation.
func exampleMap() scene.Map {
	installed := []core.InstalledSdk{
		{Name: "golang", Versions: []string{"1.25.4"}, Current: "1.25.4", HasCurrent: true},
		{Name: "java", Versions: []string{"21.0.9+10-tem", "17.0.16"}, Current: "21.0.9+10-tem", HasCurrent: true},
		{Name: "nodejs", Versions: []string{"24.11.1", "22.21.1"}, Current: "24.11.1", HasCurrent: true},
		{Name: "python", Versions: []string{"3.13.9"}},
	}
	projects := []layout.Project{
		{Name: "storefront", Path: "/home/me/storefront", Tools: []state.ProjectTool{
			{Sdk: "nodejs", Required: "22.21.1", Current: "22.21.1", Plugin: true},
			{Sdk: "python", Required: "3.13.9", Current: "3.13.9", Plugin: true},
		}},
		{Name: "ledger-service", Path: "/home/me/ledger-service", Tools: []state.ProjectTool{
			{Sdk: "java", Required: "25.0.1", Plugin: true},
			{Sdk: "golang", Required: "1.25.4", Current: "1.25.4", Plugin: true},
			{Sdk: "ruby", Required: "3.4.7"},
		}},
	}
	installs := []scene.Parcel{{Task: 4, Sdk: "java", Version: "25.0.1", Status: "running"}}
	return layout.NewMap(installed, projects, installs)
}

// atlasHarness is a map in a window, with the nodes that it opened.
type atlasHarness struct {
	*drawing
	spec   picture.AtlasSpec
	opened []string
	// paintings counts how many times the map was painted: once for each frame that draws it.
	paintings *atomic.Int64
	// finder names the node that a point of the map is on, as the map is first shown in an element of the size finderFor, which
	// holds as many nodes as finderNodes: a crowded map is arranged once for each size, not for each point that is asked about.
	finder      func(x, y float32) string
	finderFor   mui.Rect
	finderNodes int
}

func drawAtlas(t *testing.T, width, height int, dark, reduced bool, m scene.Map) *atlasHarness {
	return drawAtlasWith(t, width, height, dark, reduced, m, 2*time.Second)
}

// drawAtlasWith is drawAtlas, which waits settle before it returns.
func drawAtlasWith(t *testing.T, width, height int, dark, reduced bool, m scene.Map, settle time.Duration) *atlasHarness {
	t.Helper()
	h := &atlasHarness{}
	h.spec = picture.AtlasSpec{
		ID: "atlas", Map: m, Bands: [3]string{"Projects", "Versions", "Plugins"}, Global: "Global",
		Description: "Map of this computer",
		Describe:    func(n scene.Node) string { return string(n.Kind) + " " + n.Label },
		OnOpen:      func(n scene.Node) { h.opened = append(h.opened, n.ID) },
	}
	h.paintings = picture.Paintings(t)
	h.drawing = draw(t, float32(width), float32(height), dark, reduced, func(k kit.Ctx) {
		picture.Atlas(k, h.spec)
	})
	h.advance(settle)
	return h
}

// box is where the map is.
func (h *atlasHarness) box() mui.Rect {
	h.t.Helper()
	for _, n := range h.env.Reg.Snapshot(h.tester.Frame) {
		if n.Role == kit.RoleButton && n.Name == h.spec.Description {
			return n.Rect
		}
	}
	h.t.Fatal("the map is not on the screen")
	return mui.Rect{}
}

// nodeAt names the node of the map that a point of it (x and y from the corner of the map) is on, for the map in a box. The
// first question about a size of box arranges a crowded map, which takes seconds, so the answer for the next points is the
// finder's.
func (h *atlasHarness) nodeAt(box mui.Rect, x, y float32) string {
	if h.finder == nil || h.finderFor.W != box.W || h.finderFor.H != box.H || h.finderNodes != len(h.spec.Map.Nodes) {
		h.finder, h.finderFor, h.finderNodes = picture.NodeFinder(h.spec, box.W, box.H), box, len(h.spec.Map.Nodes)
	}
	return h.finder(x, y)
}

// find is a point of the map that is on the node with id, found by moving the
// pointer over the picture.
func (h *atlasHarness) find(id string) (x, y float32) {
	h.t.Helper()
	box := h.box()
	for y = box.Y + 6; y < box.Y+box.H; y += 6 {
		for x = box.X + 6; x < box.X+box.W; x += 6 {
			if h.nodeAt(box, x-box.X, y-box.Y) == id {
				return x, y
			}
		}
	}
	h.t.Fatalf("no point of the map is on %s", id)
	return 0, 0
}

func TestTheAtlasShowsTheMap(t *testing.T) {
	for _, window := range []struct {
		name   string
		width  int
		height int
		dark   bool
	}{{"wide", 1000, 400, false}, {"dark", 760, 400, true}, {"narrow", 400, 320, false}} {
		h := drawAtlas(t, window.width, window.height, window.dark, true, exampleMap())
		h.picture("atlas-" + window.name)
		for _, n := range h.spec.Map.Nodes {
			if x, y := h.find(n.ID); x == 0 && y == 0 {
				t.Errorf("%s: %s cannot be pointed at", window.name, n.ID)
			}
		}
	}
}

func TestTheAtlasLightsAndOpensWhatIsPressed(t *testing.T) {
	h := drawAtlas(t, 900, 400, false, false, exampleMap())
	plain := h.tester.Image()
	x, y := h.find("project:/home/me/storefront")
	h.tester.MoveTo(mui.Point{X: x, Y: y})
	h.advance(time.Second)
	if differs(plain, h.picture("atlas-hover")) == 0 {
		t.Error("pointing at a project changes nothing")
	}
	h.tester.ClickAt(mui.Point{X: x, Y: y})
	h.advance(time.Second)
	if len(h.opened) != 1 || h.opened[0] != "project:/home/me/storefront" {
		t.Errorf("opened %v", h.opened)
	}
	// A press on nothing opens nothing.
	box := h.box()
	h.tester.ClickAt(mui.Point{X: box.X + box.W - 4, Y: box.Y + 4})
	h.advance(time.Second)
	if len(h.opened) != 1 {
		t.Errorf("a press on nothing opened %v", h.opened[1:])
	}
}

func TestTheAtlasTurnsAsItIsDraggedAndOpensNothing(t *testing.T) {
	h := drawAtlas(t, 900, 400, false, false, exampleMap())
	before := h.tester.Image()
	x, y := h.find("plugin:java")
	h.tester.Press(mui.Point{X: x, Y: y}, 0)
	for step := range 8 {
		h.tester.MoveTo(mui.Point{X: x + float32(step+1)*20, Y: y + float32(step+1)*3})
		h.advance(20 * time.Millisecond)
	}
	h.tester.Release(mui.Point{X: x + 160, Y: y + 24})
	h.advance(2 * time.Second)
	after := h.picture("atlas-turned")
	if differs(before, after) == 0 {
		t.Error("the map does not turn")
	}
	if len(h.opened) != 0 {
		t.Errorf("a drag opened %v", h.opened)
	}
}

func TestTheAtlasIsMovedThroughByTheKeyboard(t *testing.T) {
	h := drawAtlas(t, 900, 400, false, false, exampleMap())
	// The first node is the global one, and the map is the only element that
	// takes the focus.
	h.tester.Key(0, mui.KeyTab)
	h.advance(300 * time.Millisecond)
	h.picture("atlas-keyboard")
	h.tester.Key(0, mui.KeyEnter)
	h.advance(300 * time.Millisecond)
	h.tester.Key(0, mui.KeyUp)
	h.advance(300 * time.Millisecond)
	h.tester.Key(0, mui.KeyUp)
	h.advance(300 * time.Millisecond)
	h.tester.Key(0, mui.KeySpace)
	h.advance(300 * time.Millisecond)
	h.picture("atlas-keyboard-down")
	if len(h.opened) != 2 {
		t.Fatalf("opened %v", h.opened)
	}
	kinds := map[string]scene.NodeKind{}
	for _, n := range h.spec.Map.Nodes {
		kinds[n.ID] = n.Kind
	}
	if kinds[h.opened[1]] != scene.KindPlugin {
		t.Errorf("two steps up, to the springs, opened %s", h.opened[1])
	}
}

// resting is the example map without an installation.
func resting() scene.Map { return rested(exampleMap()) }

// rested is m without installations.
func rested(m scene.Map) scene.Map {
	for i := range m.Nodes {
		if m.Nodes[i].State == scene.StateInstalling {
			m.Nodes[i].State = scene.StateReady
		}
	}
	for i := range m.Links {
		if m.Links[i].State == scene.StateInstalling {
			m.Links[i].State = scene.StateReady
		}
	}
	return m
}

// still reports whether the picture stays the same for a second.
func (h *atlasHarness) still() bool {
	first := h.tester.Image()
	h.advance(time.Second)
	return differs(first, h.tester.Image()) == 0
}

// The water flows in as the map appears, and then rests until the pointer or the
// keyboard comes to it or a version installs.
func TestTheAtlasRestsUnlessAVersionInstalls(t *testing.T) {
	h := drawAtlasWith(t, 900, 400, false, false, resting(), 0)
	if h.still() {
		t.Error("the water does not flow as the map appears")
	}
	h.advance(10 * time.Second)
	if !h.still() {
		t.Error("the water flows on with nothing to install")
	}
	box := h.box()
	h.tester.MoveTo(mui.Point{X: box.X + box.W - 6, Y: box.Y + 6})
	h.advance(100 * time.Millisecond)
	if h.still() {
		t.Error("the water rests under the pointer")
	}
	// The water does not stop as the pointer leaves: it slows to a stop in the tail of the clock of the map (kit.DesktopTail).
	h.tester.MoveTo(mui.Point{X: -10, Y: -10})
	h.advance(time.Second)
	if h.still() {
		t.Error("the water stops as the pointer leaves, without a tail")
	}
	h.advance(kit.DesktopTail)
	if !h.still() {
		t.Error("the water flows on after the tail of the pointer")
	}
}

func TestTheAtlasFlowsWhileAVersionInstalls(t *testing.T) {
	h := drawAtlas(t, 900, 400, false, false, exampleMap())
	h.advance(10 * time.Second)
	if h.still() {
		t.Error("the installation does not flow")
	}
}

func TestTheAtlasNeverFlowsWithReducedMotion(t *testing.T) {
	h := drawAtlas(t, 900, 400, false, true, exampleMap())
	if !h.still() {
		t.Error("the water flows with reduced motion")
	}
	box := h.box()
	h.tester.MoveTo(mui.Point{X: box.X + box.W - 6, Y: box.Y + 6})
	h.advance(time.Second)
	if !h.still() {
		t.Error("the water flows under the pointer with reduced motion")
	}
}

// The map and what installs are buttons to assistive technology, where a press on them opens something: mygo 1.0 does not
// take them for buttons by what they do.
func TestThePicturesThatReactAreButtonsToAssistiveTechnology(t *testing.T) {
	activity := conveyorSpec(history())
	activity.OnClick = func() {}
	atlas := picture.AtlasSpec{ID: "atlas", Map: exampleMap(), Global: "Global", Description: "Map of this computer"}
	d := draw(t, 1000, 700, false, true, func(k kit.Ctx) {
		picture.Activity(k, activity)
		picture.Atlas(k, atlas)
	})
	d.tester.Frame()
	for _, name := range []string{activity.Description, atlas.Description} {
		if _, ok := d.tester.AccessByRole(mui.RoleButton, name); !ok {
			t.Errorf("%q is no button: %+v", name, d.tester.AccessAll())
		}
	}
}
