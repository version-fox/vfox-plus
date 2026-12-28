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
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// The hooks that tell a picture where the pointer is (watchPointer, trackOrbit, watchLoom, watchLocks, watchRhythm) each have
// tests that call them by hand, so each stayed green while activity() called none of them and no picture of the desktop or the
// phone knew where the pointer was. This test goes the way of the person: it builds every picture through picture.Activity, moves
// the pointer to two places and compares what is drawn.
func TestEveryPictureLooksWhereThePointerIs(t *testing.T) {
	const width, height = 1280, 800
	states := []struct {
		name     string
		pipeline scene.Pipeline
	}{
		{"running", scene.Pipeline{Current: ptr(parcel("running", vfox.StageDownloading, 0.42))}},
		{"at rest", scene.Pipeline{Ended: []scene.Parcel{parcel("succeeded", vfox.StageInstalled, 1)}}},
	}
	for _, mode := range picture.Modes {
		for _, state := range states {
			t.Run(string(mode)+"/"+state.name, func(t *testing.T) {
				// The pointer comes in over the middle of the picture, moves to the place, and stays there while the picture
				// follows it: the same steps for both places, so that nothing but the place differs.
				shown := func(at mui.Point) image.Image {
					spec := modeSpec(mode, state.pipeline)
					d := draw(t, width, height, false, false, func(k kit.Ctx) {
						picture.Activity(k, func() picture.ActivitySpec { return spec })
					})
					d.elapse(900 * time.Millisecond)
					d.tester.MoveTo(mui.Point{X: width / 2, Y: 150})
					d.elapse(300 * time.Millisecond)
					d.tester.MoveTo(at)
					d.elapse(500 * time.Millisecond)
					return d.tester.Image()
				}
				left, right := shown(mui.Point{X: width * 0.18, Y: 200}), shown(mui.Point{X: width * 0.82, Y: 200})
				bounds := left.Bounds()
				if bounds != right.Bounds() {
					t.Fatalf("the two windows are %v and %v", bounds, right.Bounds())
				}
				differing := 0
				for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
					for x := bounds.Min.X; x < bounds.Max.X; x++ {
						if left.At(x, y) != right.At(x, y) {
							differing++
						}
					}
				}
				// What leans, looks, lights or stirs where the pointer is changes a few hundred pixels at least (the least of the
				// five, the locks, measured 0.6 % of a picture of 1280 by 302); a picture that does not know where the pointer is
				// draws the same in both.
				if least := bounds.Dx() * bounds.Dy() / 2000; differing < least {
					t.Errorf("the picture drew the pointer at %v and at %v alike, apart from %d pixels (at least %d expected): does it know where the pointer is?",
						mui.Point{X: width * 0.18, Y: 200}, mui.Point{X: width * 0.82, Y: 200}, differing, least)
				}
			})
		}
	}
}
