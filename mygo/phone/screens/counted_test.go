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

package screens

// The number of versions of a plugin, in its row of the toolchain, and the number of the tools that a project misses, in its row of the
// projects, roll as a version is installed while the tab is watched (docs/en/dev/design-system.md#the-primitives-of-motion), and the row is said
// whole.

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
)

func TestTheNumberOfVersionsOfARowOfTheToolchainRollsAsOneIsInstalled(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		name := "moving"
		if reduced {
			name = "still"
		}
		t.Run(name, func(t *testing.T) {
			fake := projectFake(t)
			root := sdkRoot(t, fake)
			root.App().SelectTab(app.TabToolchain)
			tt := newTesterWith(t, root, 360, 800, ui.TesterOptions{ReduceMotion: reduced, Preferences: ui.Preferences{TextScale: 1, ReduceMotion: reduced}})
			sdkWaitText(t, tt, "2 versions")
			sdkSettle(tt)
			if tt.Animating() || tt.FrameRequested() {
				t.Fatalf("the tab is not at rest before the change")
			}
			// A version of nodejs is installed on the computer, and the phone reads the plugins again.
			fake.mu.Lock()
			fake.Inventory.Installed.Value[0].Versions = append(fake.Inventory.Installed.Value[0].Versions, "18.20.4")
			fake.mu.Unlock()
			root.service.Refresh()
			sdkWaitText(t, tt, "3 versions")
			rolled := false
			for range 40 {
				tt.Frame()
				rolled = rolled || tt.Animating() || tt.FrameRequested()
			}
			if reduced && rolled {
				t.Errorf("the number rolled where the system asks for less motion")
			}
			if !reduced && !rolled {
				t.Errorf("the number of versions changed and did not roll")
			}
			sdkSettle(tt)
			if !sdkHasText(tt, "3 versions") || !sdkHasText(tt, "3") {
				t.Errorf("the row does not say 3 versions as a number and its words once the number rolled: %q", tt.Texts())
			}
			if tt.Animating() || tt.FrameRequested() {
				t.Errorf("the tab asks for frames after the number rolled")
			}
			frames := tt.Stats().Frames
			tt.Advance(time.Minute)
			if got := tt.Stats().Frames - frames; got != 0 {
				t.Errorf("%d frames were drawn at rest", got)
			}
		})
	}
}

// inkOf is the colour that the text in box is drawn in: the pixel of the window in box that is the furthest from the one at its corner,
// which is the ground, as a stroke has it at its core.
func inkOf(tt *ui.Tester, box ui.Rect) color.RGBA {
	img := tt.Image()
	r := image.Rect(int(box.X), int(box.Y), int(box.X+box.W)+1, int(box.Y+box.H)+1).Intersect(img.Bounds())
	diff := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}
	ground := img.RGBAAt(r.Min.X, r.Min.Y)
	best, far := ground, 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			p := img.RGBAAt(x, y)
			if d := diff(p.R, ground.R) + diff(p.G, ground.G) + diff(p.B, ground.B); d > far {
				best, far = p, d
			}
		}
	}
	return best
}

// sameInk reports whether two colours are within 24 of one another in each channel.
func sameInk(a, b color.RGBA) bool {
	d := func(x, y uint8) bool { return x < y+24 && y < x+24 }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B)
}

func TestTheNumberOfToolsThatAProjectMissesRollsAsOneIsInstalled(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		name := "moving"
		if reduced {
			name = "still"
		}
		t.Run(name, func(t *testing.T) {
			fake := projectFake(t)
			root := sdkRoot(t, fake)
			root.App().SelectTab(app.TabProjects)
			tt := newTesterWith(t, root, 360, 800, ui.TesterOptions{ReduceMotion: reduced, Preferences: ui.Preferences{TextScale: 1, ReduceMotion: reduced}})
			sdkWaitText(t, tt, "3 missing")
			sdkSettle(tt)
			if tt.Animating() || tt.FrameRequested() {
				t.Fatalf("the tab is not at rest before the change")
			}
			// A tool of the project is installed on the computer, and the phone reads the projects again.
			setMissing := func(n int) {
				fake.mu.Lock()
				fake.Projects.Projects[0].Missing = n
				fake.mu.Unlock()
				root.service.RefreshProjects()
			}
			setMissing(2)
			sdkWaitText(t, tt, "2 missing")
			rolled := false
			for range 40 {
				tt.Frame()
				rolled = rolled || tt.Animating() || tt.FrameRequested()
			}
			if reduced && rolled {
				t.Errorf("the number rolled where the system asks for less motion")
			}
			if !reduced && !rolled {
				t.Errorf("the number of the tools that the project misses changed and did not roll")
			}
			sdkSettle(tt)
			if !sdkHasText(tt, "2 missing") || !sdkHasText(tt, "2") {
				t.Fatalf("the row does not say 2 missing as a number and its words once the number rolled: %q", tt.Texts())
			}
			// The number is drawn in the colour of a problem, as its words are and as the line of the project beside it that could not be read is,
			// and not in that of the path above them.
			number, _ := tt.Find("2")
			words, _ := tt.Find(" missing")
			problem, _ := tt.Find("permission denied")
			path, _ := tt.Find("/home/me/app")
			ink := inkOf(tt, number)
			if want := inkOf(tt, words); !sameInk(ink, want) {
				t.Errorf("the number is drawn in %v, and its words in %v", ink, want)
			}
			if want := inkOf(tt, problem); !sameInk(ink, want) {
				t.Errorf("the number is drawn in %v, and a problem in %v", ink, want)
			}
			if other := inkOf(tt, path); sameInk(ink, other) {
				t.Errorf("the number is drawn in %v, the colour of the path of the project, and not in that of a problem", ink)
			}
			if tt.Animating() || tt.FrameRequested() {
				t.Errorf("the tab asks for frames after the number rolled")
			}
			frames := tt.Stats().Frames
			tt.Advance(time.Minute)
			if got := tt.Stats().Frames - frames; got != 0 {
				t.Errorf("%d frames were drawn at rest", got)
			}
			// Where nothing is missing any more the line says how many tools the file names, as a text.
			setMissing(0)
			sdkWaitText(t, tt, "4 tools")
			sdkSettle(tt)
			if sdkHasText(tt, "2 missing") || sdkHasText(tt, "0 missing") {
				t.Errorf("the row still says what it misses: %q", tt.Texts())
			}
		})
	}
}
