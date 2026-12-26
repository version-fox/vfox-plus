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

//go:build e2e

package picture_test

// The build of the end-to-end scenarios counts the frames that each picture draws, and says how many in the description that
// the automation tree has of it ("frames: 12"), so that a scenario can check that a picture at rest asks for no frame
// (the count stands still for three seconds) and that one that is touched does (it grows under the pointer). These tests run
// with the tag of that build: go test -tags e2e ./ui/picture.

import (
	"strconv"
	"strings"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// told is the number of frames that the description of the picture of the window says, and whether there is such a description.
func told(d *drawing) (int, bool) {
	for _, a := range d.tester.AccessAll() {
		if count, ok := strings.CutPrefix(a.Description, picture.FramesPrefix); ok {
			n, err := strconv.Atoi(count)
			if err != nil {
				d.t.Fatalf("the count of the frames is no number: %q", a.Description)
			}
			return n, true
		}
	}
	return 0, false
}

// settled is the count that the description says once the window has run the function that tells it: the one that a frame posts
// runs after the frame, so that a picture that draws still says the count of the frame before, and one at rest says its last.
func settled(d *drawing) int {
	d.t.Helper()
	d.tester.Advance(0)
	n, ok := told(d)
	if !ok {
		d.t.Fatalf("no element tells how many frames it drew: %+v", d.tester.AccessAll())
	}
	return n
}

func TestThePicturesTellHowManyFramesTheyDrew(t *testing.T) {
	for _, p := range awakePictures() {
		t.Run(p.name, func(t *testing.T) {
			s := p.show(t, false, 0)
			s.elapse(kit.EntranceBurst + kit.DesktopTail + slack)
			if got, drawn := settled(s.drawing), int(s.drawn.Load()); got != drawn || got < 40 {
				t.Errorf("the picture says that it drew %d frames, and it drew %d", got, drawn)
			}
		})
	}
}

// What a scenario checks: a picture at rest says the same for as long as it likes, and does not wake itself by saying it; and
// it counts the frames that it draws when the pointer is over it.
func TestThePicturesAtRestCountNoMoreFramesAndTheOnesTouchedCount(t *testing.T) {
	for _, p := range awakePictures() {
		t.Run(p.name, func(t *testing.T) {
			s := p.show(t, false, 0)
			s.elapse(kit.EntranceBurst + kit.DesktopTail + slack)
			rest := settled(s.drawing)
			drawn := s.drawn.Load()
			s.elapse(3 * time.Second)
			if got := settled(s.drawing); got != rest || s.drawn.Load() != drawn {
				t.Errorf("a picture at rest counts frames: %d, then %d (drew %d more)", rest, got, s.drawn.Load()-drawn)
			}
			// Saying it must not wake the picture, or it would never rest: after a long time it says the same.
			s.elapse(30 * time.Second)
			if got := settled(s.drawing); got != rest {
				t.Errorf("a picture at rest went on counting: %d, then %d", rest, got)
			}
			s.tester.MoveTo(mui.Point{X: inside.X, Y: inside.Y})
			s.elapse(time.Second)
			if got := settled(s.drawing); got < rest+20 {
				t.Errorf("a picture under the pointer counted %d frames in a second, from %d", got-rest, rest)
			}
		})
	}
}
