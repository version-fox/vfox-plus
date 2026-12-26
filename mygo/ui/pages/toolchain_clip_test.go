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

package pages_test

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// The clip that shows the fill of a wipe is asked for in each frame that the fill plays in, and is made of the spring and of nothing else:
// it allocates nothing, at any place of the spring, past its ends too (docs/en/dev/design-system.md#the-plugins-in-motion).
func TestTheClipOfAFillAllocatesNothing(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates more")
	}
	var wipe *pages.Wipe
	// The wipe is made in a window: its spring is made where the window runs.
	tt, _ := window(t, false, func(k kit.Ctx) {
		wipe = pages.NewWipe(k)
		ui.Column().Children(func() {})
	})
	tt.Frame()
	if wipe == nil {
		t.Fatal("the window made no wipe")
	}
	for _, at := range []float32{-0.2, 0, 0.35, 1, 1.1} {
		wipe.Reveal(at)
		var got float32
		if allocs := testing.AllocsPerRun(1000, func() { got = wipe.Inset().Right }); allocs != 0 {
			t.Errorf("the clip at %.2f allocates %.0f times in a frame", at, allocs)
		}
		// What is not shown of the fill is the share of the button that the spring has not crossed, and none of it is cut off past the end.
		if want := 100 * (1 - min(max(at, 0), 1)); got != want {
			t.Errorf("the clip at %.2f cuts off %.1f %% of the fill, want %.1f %%", at, got, want)
		}
	}
	if inset := wipe.Inset(); inset.Radius != pages.WipeEdge || !inset.Percent {
		t.Errorf("the edge of the fill is %+v: a share of the width, with the radius of the edge that leads it (%d dp)", inset, pages.WipeEdge)
	}
}
