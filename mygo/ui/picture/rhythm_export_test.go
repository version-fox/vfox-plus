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

package picture

// What the tests of the rhythm (rhythm_test.go and the files beside it) reach of it from outside the package: where the parts of its
// stage stand, which kinds of detail it can leave out, and the pointer that they put over it.

import (
	"maps"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// RhythmKinds are the names of the kinds of detail of the rhythm, in the order of their bits.
var RhythmKinds = []string{
	"wash", "afterglow", "staff", "skyline", "caps", "reflections", "truss", "beams", "pools", "curtains", "speakers", "cards", "ladders",
	"pads", "lamps", "conductor", "baton", "rest", "notes", "motes", "sparks", "footlights", "leds",
}

// RhythmLeaveOut has the rhythm leave out the kind of detail named, until the test ends.
func RhythmLeaveOut(t testing.TB, name string) {
	t.Helper()
	i := slices.Index(RhythmKinds, name)
	if i < 0 {
		t.Fatalf("the rhythm has no kind of detail named %q", name)
	}
	rhythmOff.Store(1 << i)
	t.Cleanup(func() { rhythmOff.Store(0) })
}

// RhythmKindBits are the kinds of detail as the rhythm numbers them, to check that the names above are those that it has.
func RhythmKindBits() []uint32 {
	return []uint32{
		uint32(kindWash), uint32(kindAfterglow), uint32(kindStaff), uint32(kindSkyline), uint32(kindCaps), uint32(kindReflections),
		uint32(kindTruss), uint32(kindBeams), uint32(kindPools), uint32(kindCurtains), uint32(kindSpeakers), uint32(kindCards),
		uint32(kindLadders), uint32(kindPads), uint32(kindLamps), uint32(kindConductor), uint32(kindBaton), uint32(kindRest),
		uint32(kindNotes), uint32(kindMotes), uint32(kindSparks), uint32(kindFootlights), uint32(kindLeds),
	}
}

// RhythmStage is where the parts of the stage of the rhythm stand in a picture, in dp from its top left corner.
type RhythmStage struct {
	// Head and Foot are the top and the bottom of the stage, High how tall it is and CX the middle of the picture.
	Head, Foot, High, CX float32
	// Main is the lane that plays, Pads are its pads, and Card the size of the short lanes at its sides, Sides how many of them stand at
	// each side and Gap how far apart they stand.
	Main                 ui.Rect
	Pads                 [4]ui.Rect
	CardW, CardH, Gap    float32
	Sides, Bars, Lamps   int
	Curtain, Speaker     float32
	MaxBar               float32
	Ladder               ui.Rect
	Conductor            [2]float32
	ConductorSize        float32
	LampsAt              [2]float32
	Segments             int
	CardRect0, CardRect1 ui.Rect
}

// RhythmStageOf is where the parts of the stage stand in a picture of w by h dp whose text is scaled by text.
func RhythmStageOf(w, h, text float32) RhythmStage {
	hl := hall{painting: &painting{f: &frame{text: text}, r: ui.Rect{W: w, H: h}}}
	hl.g = hl.stageGeometry()
	hl.lane = hl.laneParts()
	g, l := hl.g, hl.lane
	stage := RhythmStage{Head: g.head, Foot: g.foot, High: g.high, CX: g.cx, Main: g.main, CardW: g.cardW, CardH: g.cardH, Gap: g.gap,
		Sides: g.sides, Bars: g.bars, Lamps: g.lamps, Curtain: g.curtain, Speaker: g.speaker, MaxBar: g.maxBar, Ladder: l.ladder,
		Conductor: [2]float32{l.conductor.x, l.conductor.y}, ConductorSize: l.size, Segments: l.segments,
		CardRect0: g.cardAt(0, 0), CardRect1: g.cardAt(1, 0)}
	copy(stage.Pads[:], l.pads[:])
	return stage
}

// SeePointer tells the rhythms of the pictures that live where the pointer is over them, in dp from their top left corner, as
// watchRhythm does for the pointer that moves over the element of a picture.
func SeePointer(x, y float32) {
	rhythms.Lock()
	keys := slices.Collect(maps.Keys(rhythms.byClock))
	rhythms.Unlock()
	for _, key := range keys {
		if wake := key.Value(); wake != nil {
			notePointer(wake, x, y)
		}
	}
}

// RhythmIcons are the icons of the stories of the rhythm, one for each: the removal that runs, and how it ended or that it waits.
func RhythmIcons() []string {
	return []string{storyIcon(storyRun), storyIcon(storyDone), storyIcon(storyFail), storyIcon(storyCancel), storyIcon(storyQueued)}
}
