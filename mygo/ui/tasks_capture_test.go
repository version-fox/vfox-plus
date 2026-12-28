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

// The tasks page and the dock, drawn to PNG, which is how their motion is looked at (docs/en/dev/design-system.md#the-tasks-and-the-dock).
// The test writes nothing, and is skipped, unless TASKS_OUT names a directory: it is a camera, not a check.
//
//	TASKS_OUT=/tmp/opencode/motion/tasks/work go test ./ui -run TestCaptureTheTasks -count=1
//
// TASKS_DARK=1 draws the dark theme and TASKS_SEED=0xFF1E88E5 another colour; TASKS_WIDTH sets the width of the window in dp.

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// capturing is what a capture of the tasks has: the application of a scene of the tasks, and the directory that the pictures go to.
type capturing struct {
	*taskScene
	out string
}

// newCapturing makes the scene that a capture draws: the application, in the theme and the width that the environment says.
func newCapturing(t *testing.T) *capturing {
	t.Helper()
	out := os.Getenv("TASKS_OUT")
	if out == "" {
		t.Skip("TASKS_OUT names the directory that the pictures are written to")
	}
	preferences := settings.DefaultSettings()
	if os.Getenv("TASKS_DARK") != "" {
		preferences.Theme = settings.ThemeDark
	}
	if seed := os.Getenv("TASKS_SEED"); seed != "" {
		n, err := strconv.ParseUint(seed, 0, 32)
		if err != nil {
			t.Fatal(err)
		}
		preferences.UseSystemColor, preferences.SeedColor = false, uint32(n)
	}
	width := 1280
	if w := os.Getenv("TASKS_WIDTH"); w != "" {
		n, err := strconv.Atoi(w)
		if err != nil {
			t.Fatal(err)
		}
		width = n
	}
	return &capturing{taskScene: newTaskScene(t, width, preferences), out: out}
}

// settled brings the tasks of a capture to rest: the first has succeeded, the second failed, the third runs at 42 % and the others wait.
func (c *capturing) settled() {
	c.t.Helper()
	c.run("maven")
	c.end("maven", 0, "")
	c.run("java")
	c.end("java", 1, "Error: version 21.0.9 of java is not in the list of the plugin")
	c.run("nodejs")
	c.run("python")
	c.run("golang")
	c.downloading("nodejs", 42)
	c.settle()
}

// save writes the part of the window at rect, or all of it, as name.png in the directory of the capture.
func (c *capturing) save(name string, rect *image.Rectangle) {
	c.t.Helper()
	img := c.tester.Image()
	var shown image.Image = img
	if rect != nil {
		shown = img.SubImage(*rect)
	}
	if err := os.MkdirAll(c.out, 0o750); err != nil {
		c.t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(c.out, name+".png")) //nolint:gosec // The directory is the choice of whoever looks at the pages.
	if err != nil {
		c.t.Fatal(err)
	}
	defer file.Close() //nolint:errcheck // A picture that was not written is noticed by whoever looks for it.
	if err := png.Encode(file, shown); err != nil {
		c.t.Fatal(err)
	}
}

// frames draws the window for the milliseconds that are given, from where it is, and saves the part of it at rect at each of them.
func (c *capturing) frames(name string, rect *image.Rectangle, at ...int) {
	c.t.Helper()
	was := 0
	for _, ms := range at {
		c.runMain()
		c.tester.Advance(time.Duration(ms-was) * time.Millisecond)
		was = ms
		c.save(fmt.Sprintf("%s-%04d", name, ms), rect)
	}
}

// The tasks page, the dock under another page and the failure in the dock, at rest.
func TestCaptureTheTasks(t *testing.T) {
	c := newCapturing(t)
	c.still()
	c.settled()
	c.openTasks()
	c.save("tasks-rest", nil)
	// The output of the failed task, and of the one that runs, open.
	c.buttonNear("Install java@21.0.9", "Show output")
	c.save("tasks-failed-open", nil)
	c.buttonNear("Install java@21.0.9", "Hide output")
	c.app.shell.destination.Set(destProjects)
	c.settle()
	c.save("dock-running", nil)
}

// The rows and the dock as a task ends, frame by frame: the row of an installation that succeeds, the same where it fails, and the dock for both, from the frame
// that shows the end to two seconds after it.
func TestCaptureTheTaskEnds(t *testing.T) {
	c := newCapturing(t)
	c.moves()
	rowAt := func(sdk string) image.Rectangle {
		for _, n := range c.nodes() {
			if titleNode := rowTitleIn([]*kit.Node{n}, sdk); titleNode != nil {
				y := int(n.Rect.Y)
				return image.Rect(96, y-20, min(c.tester.Image().Bounds().Dx(), 760), y+100)
			}
		}
		c.t.Fatalf("no row of %s", sdk)
		return image.Rectangle{}
	}
	steps := []int{0, 64, 128, 192, 288, 480, 800, 1300, 1500, 2000}

	c.run("nodejs")
	c.openTasks()
	c.downloading("nodejs", 42)
	c.settle()
	row := rowAt("nodejs")
	c.save("end-ok-before", &row)
	c.end("nodejs", 0, "")
	c.frames("end-ok", &row, steps...)

	c.run("java")
	c.runMain()
	c.settle()
	c.downloading("java", 61)
	c.settle()
	row = rowAt("java")
	c.save("end-failed-before", &row)
	c.end("java", 1, "Error: version 21.0.9 of java is not in the list of the plugin")
	c.frames("end-failed", &row, 0, 48, 96, 144, 192, 288, 480, 800, 1300, 2000)
}

// The dock as a task ends.
func TestCaptureTheDockEnds(t *testing.T) {
	c := newCapturing(t)
	c.moves()
	c.app.shell.destination.Set(destProjects)
	c.settle()
	bottom := image.Rect(60, 640, c.tester.Image().Bounds().Dx(), 800)
	c.run("nodejs")
	c.runMain()
	c.frames("dock-in", &bottom, 16, 48, 96, 160, 260, 400)
	c.downloading("nodejs", 42)
	c.settle()
	c.save("dock-before-ok", &bottom)
	c.end("nodejs", 0, "")
	c.frames("dock-ok", &bottom, 0, 64, 128, 192, 288, 480, 800, 1300, 1500, 1700, 2000)

	c.run("java")
	c.runMain()
	c.settle()
	c.downloading("java", 61)
	c.settle()
	c.end("java", 1, "Error: version 21.0.9 of java is not in the list of the plugin")
	c.frames("dock-failed", &bottom, 0, 48, 96, 144, 192, 288, 480, 800)
}
