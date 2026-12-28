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
	"runtime"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// conveyorHeld is what the heap holds with a window of a phone that shows only what build builds, after some seconds of it, in the
// way of TestOnAPhoneThePicturesTakeNoLargeMasks, which measures the pictures together with the map.
func conveyorHeld(t *testing.T, build func(k kit.Ctx)) int64 {
	t.Helper()
	for range 2 {
		runtime.GC()
		time.Sleep(50 * time.Millisecond)
	}
	d := draw(t, 411, 700, false, false, build)
	d.tester.SetScale(3)
	d.advance(2 * time.Second)
	d.tester.Frame()
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	runtime.KeepAlive(d)
	d.close()
	return int64(stats.HeapAlloc) //nolint:gosec // A heap fits.
}

// The conveyor is rich in what it draws, and on a phone it draws it without large masks: the glyph atlas of the toolkit grows
// with the masks of what is drawn with paths (it packs those of a frame in rows as tall as the tallest in each, and a frame whose
// rows do not fit in its page makes it twice as large, which it keeps), and the signs, the helper and the tile of the label of the
// parcel are the shapes that are masks. The conveyor alone, in each stage, holds about 1.1 MB over an empty window; one mask that is
// too tall, such as a tile of 44 units on the label, makes it 1.8 MB, and with the map next to it the 6 MB of
// TestOnAPhoneThePicturesTakeNoLargeMasks are in reach.
func TestTheConveyorOnAPhoneHoldsLittleMemory(t *testing.T) {
	if raceDetector {
		t.Skip("measured without the race detector, which draws many times slower")
	}
	picture.Maskless(t)
	empty := conveyorHeld(t, func(kit.Ctx) {})
	for _, stage := range stages {
		spec := conveyorSpec(stage.pipeline)
		held := conveyorHeld(t, func(k kit.Ctx) { picture.Activity(k, spec) })
		grown := held - empty
		t.Logf("%s: the conveyor holds %.1f MB more than an empty window", stage.name, float64(grown)/(1<<20))
		if grown > 3<<19 {
			t.Errorf("%s: the conveyor holds %.1f MB more than an empty window", stage.name, float64(grown)/(1<<20))
		}
	}
}
