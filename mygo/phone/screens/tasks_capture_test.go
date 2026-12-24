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

// The list of the tasks and the dock of the phone, drawn to PNG, which is how their motion is looked at: the rows and the dock at rest, as a task begins, and frame by
// frame after one ends, well and badly. The tests write nothing, and are skipped, unless TASKS_OUT names a directory: they are a camera, not a check.
//
//	TASKS_OUT=/tmp/opencode/motion/tasks/work go test ./phone/screens -run TestCaptureThePhone -count=1
//
// TASKS_DARK=1 draws the dark theme. The windows are the 360 by 800 dp of a phone, at the size of text that the system has.

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// ms is the moments of a strip, given in milliseconds.
func ms(moments ...int) []time.Duration {
	out := make([]time.Duration, len(moments))
	for i, moment := range moments {
		out[i] = time.Duration(moment) * time.Millisecond
	}
	return out
}

// The moments, in ms after the frame that shows what changed, that the strips of the camera are taken at.
var (
	captureEnds   = ms(0, 64, 128, 192, 288, 480, 800, 1300, 1500, 2000)
	captureFails  = ms(0, 48, 96, 144, 192, 288, 480, 800, 1300, 2000)
	captureDockIn = ms(0, 32, 80, 144, 240, 380)
)

// tcOut is the directory that the camera writes to; the test is skipped without one.
func tcOut(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("TASKS_OUT")
	if dir == "" {
		t.Skip("TASKS_OUT names the directory that the pictures are written to")
	}
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // The directory is the choice of whoever looks at the pages.
		t.Fatal(err)
	}
	return dir
}

// tcOptions are the options of the window of the camera: the theme that the environment asks for.
func tcOptions() ui.TesterOptions {
	return ui.TesterOptions{Dark: os.Getenv("TASKS_DARK") != "", Preferences: ui.Preferences{TextScale: 1}}
}

// tcSave writes the part of the window that crop says, the whole of it for an empty rectangle, as name.png.
func tcSave(t *testing.T, dir string, tt *ui.Tester, name string, crop image.Rectangle) {
	t.Helper()
	img := tt.Image()
	if crop.Empty() {
		crop = img.Bounds()
	}
	crop = crop.Intersect(img.Bounds())
	out := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
	draw.Draw(out, out.Bounds(), img, crop.Min, draw.Src)
	file, err := os.Create(filepath.Join(dir, name+".png")) //nolint:gosec // Likewise.
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if err := png.Encode(file, out); err != nil {
		t.Fatal(err)
	}
}

// tcStrip takes a picture at each of the moments, counted from the frame that shows now, in order: the picture of moment 0 is that frame. It steps the window one
// frame, tmFrame, at a time, through the registry (tmNodes), which has every widget draw itself in the frame, as one that is awake does, and reads the picture of
// each frame: the window draws what changed in a frame onto the picture of the one before it, so a frame whose picture is not read is lost to the pictures after it.
func tcStrip(t *testing.T, dir string, root *Root, tt *ui.Tester, name string, crop func() image.Rectangle, moments []time.Duration) {
	t.Helper()
	var at time.Duration
	for _, moment := range moments {
		for at < moment {
			tmNodes(root, tt)
			_ = tt.Image()
			at += tmFrame
		}
		tcSave(t, dir, tt, name+"-"+strconv.Itoa(int(moment/time.Millisecond)), crop())
	}
}

// tcShows draws frames until the window says text, which is when the computer's new tasks have reached it: the phone reads them on another goroutine, so the frames
// that pass before are not the end of a task. The moments of a strip are counted from the frame that shows it.
func tcShows(t *testing.T, root *Root, tt *ui.Tester, text string) {
	t.Helper()
	tmUntil(t, root, tt, text, func(nodes []*kit.Node) bool {
		return slices.ContainsFunc(nodes, func(n *kit.Node) bool { return n.Role == kit.RoleText && strings.Contains(n.Text, text) })
	})
}

// tcList is the list of the tasks of a computer that has tasks, in the window of the camera.
func tcList(t *testing.T, tasks ...remote.Task) (*tsFake, *Root, *ui.Tester) {
	t.Helper()
	f := tsNewFake(t)
	f.tsSetTasks(tasks...)
	root := tsRoot(t, f)
	root.App().SetSession(root.seen)
	if !root.App().Push(app.Page{Kind: app.PageTasks}) {
		t.Fatal("the list of tasks was refused")
	}
	tt := newTesterWith(t, root, 360, 800, tcOptions())
	tsWaitText(t, tt, "Install "+tasks[0].Sdk+"@"+tasks[0].Version)
	tsSettle(tt)
	return f, root, tt
}

// tcSet gives the computer these tasks, and has the phone read them.
func tcSet(f *tsFake, root *Root, tasks ...remote.Task) {
	f.tsSetTasks(tasks...)
	root.Service().Refresh()
}

// The rows of the tasks at rest, and a row that failed opened to its message.
func TestCaptureThePhoneTasks(t *testing.T) {
	dir := tcOut(t)
	running := tmTask(6, "nodejs", remote.TaskRunning, 0.42)
	failed := tmTask(3, "java", remote.TaskFailed, -1)
	failed.ErrorMessage = "version 21.0.9 of java is not in the list of the plugin"
	_, _, tt := tcList(t, running, tmTask(5, "python", remote.TaskQueued, -1), tmTask(4, "golang", remote.TaskQueued, -1), failed,
		tmTask(2, "maven", remote.TaskSucceeded, -1))
	tt.Advance(tmAfter)
	tcSave(t, dir, tt, "phone-tasks-rest", image.Rectangle{})
	if err := tt.Click("Install java@1.java"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tcSave(t, dir, tt, "phone-tasks-failed-open", image.Rectangle{})
}

// A row as its task ends: well (the check rings, the stages fill, the wave goes flat and the row folds away) and badly (it shakes once, the wave turns red and the row
// shows what vfox said). The list goes on below the first rows of the page, where the ended task goes to as the others come before it, so that the pictures are of the
// top of the list, the same part for every moment.
func TestCaptureThePhoneTaskEnds(t *testing.T) {
	dir := tcOut(t)
	top := func() image.Rectangle { return image.Rect(0, 60, 360, 420) }

	nodejs := tmTask(6, "nodejs", remote.TaskRunning, 0.42)
	f, root, tt := tcList(t, nodejs, tmTask(5, "python", remote.TaskQueued, -1))
	tt.Advance(time.Second)
	tcSave(t, dir, tt, "phone-end-ok-before", top())
	nodejs.Status = remote.TaskSucceeded
	tcSet(f, root, nodejs, tmTask(5, "python", remote.TaskQueued, -1))
	tcShows(t, root, tt, "Done")
	tcStrip(t, dir, root, tt, "phone-end-ok", top, captureEnds)

	java := tmTask(7, "java", remote.TaskRunning, 0.61)
	f, root, tt = tcList(t, java, tmTask(5, "python", remote.TaskQueued, -1))
	tt.Advance(time.Second)
	tcSave(t, dir, tt, "phone-end-failed-before", top())
	java.Status, java.ErrorMessage = remote.TaskFailed, "version 21.0.9 of java is not in the list of the plugin"
	tcSet(f, root, java, tmTask(5, "python", remote.TaskQueued, -1))
	tcShows(t, root, tt, "Failed")
	tcStrip(t, dir, root, tt, "phone-end-failed", top, captureFails)
}

// The dock as a task begins, runs, and ends well, and the same for one that fails.
func TestCaptureThePhoneDock(t *testing.T) {
	dir := tcOut(t)
	bottom := func() image.Rectangle { return image.Rect(0, 520, 360, 800) }
	window := func(tasks ...remote.Task) (*sdkFake, *Root, *ui.Tester) {
		fake := newSDKFake(t)
		fake.Inventory = sdkInventoryFixture()
		fake.Tasks = tasks
		root := sdkRoot(t, fake)
		root.App().SelectTab(app.TabToolchain)
		tt := newTesterWith(t, root, 360, 800, tcOptions())
		sdkWaitText(t, tt, "2 versions")
		sdkSettle(tt)
		return fake, root, tt
	}

	running := tmTask(6, "nodejs", remote.TaskRunning, 0.42)
	fake, root, tt := window()
	tmTasks(root, fake, running, tmTask(5, "python", remote.TaskQueued, -1), tmTask(4, "golang", remote.TaskQueued, -1))
	tcShows(t, root, tt, "Downloading")
	tcStrip(t, dir, root, tt, "phone-dock-in", bottom, captureDockIn)
	tt.Advance(2 * time.Second)
	tcSave(t, dir, tt, "phone-dock-running", bottom())
	running.Status = remote.TaskSucceeded
	tmTasks(root, fake, running)
	tcShows(t, root, tt, "Done")
	tcStrip(t, dir, root, tt, "phone-dock-ok", bottom, captureEnds)

	java := tmTask(7, "java", remote.TaskRunning, 0.61)
	fake, root, tt = window()
	tmTasks(root, fake, java)
	tt.Advance(2 * time.Second)
	java.Status, java.ErrorMessage = remote.TaskFailed, "version 21.0.9 of java is not in the list of the plugin"
	tmTasks(root, fake, java)
	tcShows(t, root, tt, "java@1.java failed")
	tcStrip(t, dir, root, tt, "phone-dock-failed", bottom, captureFails)
}
