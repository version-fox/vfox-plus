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

package ui

// The number of the row that counts the tasks that wait besides those that the overview lists (tasksMoreQueued, `10 more queued`) rolls as the line of installations changes: the
// row is one title that says its line whole, with the number in it as a counter (ListItemSpec.TitleCount), and it is named by the whole line, as the census, the end-to-end
// scenarios and assistive technology find it (docs/en/dev/design-system.md#the-primitives-of-motion).

import (
	"image"
	"math"
	"slices"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// moreQueuedApp is the overview of a line of installations, in a window of 1280 by 900 dp whose springs move unless reduced says that the desktop asks for less motion: one
// installation runs and twelve wait, so that the overview lists the first two that wait and counts the ten that are left.
func moreQueuedApp(t *testing.T, reduced bool) *testApp {
	t.Helper()
	ta := newTestApp(t, testsupport.OfficialRunner(), 1280, 900, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.officialReady()
	if !reduced {
		ta.withMotion()
	}
	ta.installMany()
	// The parts of the overview come in one after another, and the tails of what the page does as it is shown end.
	ta.tester.Advance(12 * time.Second)
	return ta
}

// saysMoreQueued checks that the row that counts the tasks that wait is named by the whole line, which is one text inside it whose Counted is number, and that the number is no text of
// its own. It returns the text.
func (ta *testApp) saysMoreQueued(line, number string) *kit.Node {
	ta.t.Helper()
	nodes := ta.nodes()
	row, ok := ta.findIn(nodes, kit.RoleListItem, line)
	if !ok {
		ta.t.Fatalf("no row of the list is named %q (on screen: %q)", line, ta.texts())
	}
	var whole []*kit.Node
	for _, n := range nodes {
		if n.Role != kit.RoleText || !n.Inside(row) {
			continue
		}
		switch n.Text {
		case line:
			whole = append(whole, n)
		case number:
			ta.t.Errorf("the number %s of %q is a text of its own, and the title is one text", number, line)
		}
	}
	if len(whole) != 1 {
		ta.t.Fatalf("%q is drawn as %d texts that say it whole, want the one (on screen: %q)", line, len(whole), ta.texts())
	}
	if whole[0].Counted != number {
		ta.t.Errorf("the text %q rolls the number %q, want %q", line, whole[0].Counted, number)
	}
	return whole[0]
}

// pictureOf is a copy of what the window shows in r, which later frames leave as it is.
func pictureOf(ta *testApp, r mui.Rect) *image.RGBA {
	img := ta.tester.Image()
	box := image.Rect(int(r.X)-1, int(r.Y)-1, int(math.Ceil(float64(r.X+r.W)))+1, int(math.Ceil(float64(r.Y+r.H)))+1).Intersect(img.Bounds())
	out := image.NewRGBA(box)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		copy(out.Pix[out.PixOffset(box.Min.X, y):out.PixOffset(box.Max.X, y)], img.Pix[img.PixOffset(box.Min.X, y):img.PixOffset(box.Max.X, y)])
	}
	return out
}

// apart counts the pixels that differ between a and b by more than 24 in some channel, where they have the same bounds.
func apart(a, b *image.RGBA) int {
	channel := func(x, y uint8) int { return int(max(x, y) - min(x, y)) }
	n := 0
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y; y++ {
		for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
			i, j := a.PixOffset(x, y), b.PixOffset(x, y)
			if channel(a.Pix[i], b.Pix[j]) > 24 || channel(a.Pix[i+1], b.Pix[j+1]) > 24 || channel(a.Pix[i+2], b.Pix[j+2]) > 24 {
				n++
			}
		}
	}
	return n
}

func TestTheNumberOfTheRowThatCountsTheTasksThatWaitRollsAsTheyChange(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		motion := "moving"
		if reduced {
			motion = "still"
		}
		t.Run(motion, func(t *testing.T) {
			ta := moreQueuedApp(t, reduced)
			for _, change := range []struct {
				name                    string
				do                      func()
				before, after, from, to string
			}{
				{
					// The newest of the tasks that wait is cancelled: the row that counts them goes from two places to one.
					name: "one that waits is cancelled",
					do: func() {
						tasks := ta.app.model().Tasks.Tasks()
						if len(tasks) == 0 || tasks[0].Status() != state.TaskQueued {
							t.Fatalf("the newest task is not one that waits: %d tasks", len(tasks))
						}
						ta.app.model().Tasks.Cancel(tasks[0])
					},
					before: "10 more queued", after: "9 more queued", from: "10", to: "9",
				},
				{
					// Another installation is started behind them: it goes from one place to two.
					name: "another is started",
					do: func() {
						command, err := ta.app.model().Cli.Install("zig", "0.18.0")
						if err != nil {
							t.Fatal(err)
						}
						ta.app.model().Run(command)
					},
					before: "9 more queued", after: "10 more queued", from: "9", to: "10",
				},
			} {
				row := ta.saysMoreQueued(change.before, change.from)
				idle := func() int {
					frames := ta.tester.Stats().Frames
					ta.tester.Advance(3 * time.Second)
					return ta.tester.Stats().Frames - frames
				}
				// A task that runs draws its progress on a clock of its own where the springs move, so that the window rests only where the desktop asks for less motion.
				before := idle()
				if reduced && (before != 0 || ta.tester.FrameRequested() || ta.tester.Timers() != 0) {
					t.Fatalf("%s: the window draws %d frames (requested %v, %d timers) in 3 s before the number changes", change.name, before, ta.tester.FrameRequested(), ta.tester.Timers())
				}
				layers, timers := ta.tester.Stats().Layers, ta.tester.Timers()
				was := pictureOf(ta, row.Rect)

				change.do()
				deadline := time.Now().Add(10 * time.Second)
				for ta.frame(); !slices.Contains(ta.tester.Texts(), change.after); ta.frame() {
					if time.Now().After(deadline) {
						t.Fatalf("%s: the row is not named %q (on screen: %q)", change.name, change.after, ta.texts())
					}
					time.Sleep(2 * time.Millisecond)
				}
				if slices.Contains(ta.tester.Texts(), change.before) {
					t.Errorf("%s: the window says %q as well as %q: the title is the whole line", change.name, change.before, change.after)
				}
				pictures, moving := []*image.RGBA{pictureOf(ta, row.Rect)}, 0
				for range 90 {
					ta.frame()
					if ta.tester.Animating() {
						moving++
					}
					pictures = append(pictures, pictureOf(ta, row.Rect))
				}
				final := pictures[len(pictures)-1]
				if apart(was, final) < 20 {
					t.Errorf("%s: the title looks as it did after the number changed (%d pixels differ)", change.name, apart(was, final))
				}
				between := 0
				for _, picture := range pictures {
					if apart(picture, was) > 10 && apart(picture, final) > 10 {
						between++
					}
				}
				switch {
				case reduced && (moving != 0 || between != 0 || apart(pictures[0], final) > 4):
					t.Errorf("%s: with less motion the number was in its place in %d of the 91 frames, moved in %d and differed from the new one by %d pixels in the first", change.name, 91-between, moving, apart(pictures[0], final))
				case !reduced && (moving < 3 || between < 3):
					t.Errorf("%s: the number changed and the window moved in %d frames, and the title was between the old and the new in %d: it should roll over several", change.name, moving, between)
				}
				ta.tester.Advance(12 * time.Second)
				ta.saysMoreQueued(change.after, change.to)

				after := idle()
				t.Logf("%s: the window moved in %d of 91 frames, and the title was between the old and the new in %d; it drew %d frames in 3 s before and %d after", change.name, moving, between, before, after)
				if after > before+2 || reduced && (after != 0 || ta.tester.FrameRequested()) {
					t.Errorf("%s: the window draws %d frames (requested %v) in 3 s after the number rolled, where it drew %d before", change.name, after, ta.tester.FrameRequested(), before)
				}
				if made := ta.tester.Stats().Layers - layers; made != 0 {
					t.Errorf("%s: %d layers were made as the number rolled, and the roll moves poses only", change.name, made)
				}
				if got := ta.tester.Timers(); got != timers {
					t.Errorf("%s: the window holds %d timers after the number rolled, and held %d before", change.name, got, timers)
				}
			}
		})
	}
}
