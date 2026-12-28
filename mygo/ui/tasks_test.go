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

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// installCommand is the first row of the output of the task of these tests.
const installCommand = "$ vfox install --yes maven@3.9.16"

// copyOutput is the name of the button that copies the output of the task of these tests: every row of the list has the button,
// so its name says whose output it copies.
const copyOutput = "Copy output Install maven@3.9.16"

// logLine is the line n of what the task of these tests prints.
func logLine(n int) string {
	return fmt.Sprintf("line %d: Preinstalling maven@3.9.16 and unpacking the archive into the cache of vfox", n)
}

// outputApp is the application with a task that is running, whose output is open on the list of the tasks. The test prints its
// lines, as a build does while it runs.
type outputApp struct {
	*testApp
	process *testsupport.FakeRunningProcess
	task    *state.VfoxTask
}

// newOutputApp starts the application; configure changes the queue of the tasks before the task is made.
func newOutputApp(t *testing.T, configure func(queue *state.TaskQueue)) *outputApp {
	t.Helper()
	runner := testsupport.FixtureRunner()
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes maven@3.9.16", func() *testsupport.FakeRunningProcess { return process })
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	if configure != nil {
		configure(ta.app.workspace.Tasks)
	}
	ta.start()
	command, err := ta.app.model().Cli.Install("maven", "3.9.16")
	if err != nil {
		t.Fatal(err)
	}
	task := ta.app.model().Run(command)
	t.Cleanup(func() { process.Exit(0) })
	ta.openTasks()
	ta.buttonNear("Install maven@3.9.16", "Show output")
	return &outputApp{testApp: ta, process: process, task: task}
}

// print prints the lines from to to, and draws what they show.
func (o *outputApp) print(from, to int) {
	o.t.Helper()
	var text strings.Builder
	for n := from; n <= to; n++ {
		text.WriteString(logLine(n) + "\n")
	}
	o.process.WriteStdout(text.String())
	o.until("the line "+strconv.Itoa(to), func() bool {
		lines := o.task.Log()
		return len(lines) > 0 && lines[len(lines)-1] == logLine(to)
	})
	o.settle()
}

// lineNumber is the number of the line that the text is, or 0 for another text.
func lineNumber(text string) int {
	if rest, ok := strings.CutPrefix(text, "line "); ok {
		if digits, _, found := strings.Cut(rest, ":"); found {
			if number, err := strconv.Atoi(digits); err == nil {
				return number
			}
		}
	}
	return 0
}

// builtLines are the numbers of the lines of the output that the last frame built, in order: those in view, and the few above and
// below them that the list keeps ready.
func (o *outputApp) builtLines() []int {
	var numbers []int
	for _, n := range o.nodes() {
		if number := lineNumber(n.Text); n.Role == kit.RoleText && number > 0 {
			numbers = append(numbers, number)
		}
	}
	slices.Sort(numbers)
	return numbers
}

// viewedLines are the numbers of the lines that the window shows, in order.
func (o *outputApp) viewedLines() []int {
	var numbers []int
	for _, n := range o.nodes() {
		if number := lineNumber(n.Text); n.Role == kit.RoleText && number > 0 && n.Seen.H > 0 {
			numbers = append(numbers, number)
		}
	}
	slices.Sort(numbers)
	return numbers
}

// shows reports whether the window shows the line n.
func (o *outputApp) shows(n int) bool { return slices.Contains(o.viewedLines(), n) }

// topOf is where the line n is on the screen, which the window shows.
func (o *outputApp) topOf(n int) float32 {
	o.t.Helper()
	for _, node := range o.nodes() {
		if node.Role == kit.RoleText && node.Text == logLine(n) && node.Seen.H > 0 {
			return node.Rect.Y
		}
	}
	o.t.Fatalf("line %d is not on the screen; it shows %v", n, o.viewedLines())
	return 0
}

// textBytes is how much text the last frame built.
func (o *outputApp) textBytes() int {
	size := 0
	for _, n := range o.nodes() {
		if n.Role == kit.RoleText {
			size += len(n.Text)
		}
	}
	return size
}

// scrollLog scrolls the output by dy dp, as a touchpad does, with the pointer over a line of it that the window shows.
func (o *outputApp) scrollLog(dy float32) {
	o.t.Helper()
	for _, node := range o.nodes() {
		if node.Role == kit.RoleText && lineNumber(node.Text) > 0 && node.Seen.H > 0 {
			o.tester.Scroll(mui.Point{X: node.Rect.X + node.Rect.W/2, Y: node.Rect.Y + node.Rect.H/2}, 0, dy)
			o.settle()
			return
		}
	}
	o.t.Fatalf("no line of the output is on the screen (%q)", o.texts())
}

// The output of a task is a list of lines, of which the frame builds those in view: it was one text of all the lines, which every
// frame in which a line came laid out whole. A task that prints a lot keeps 2000 lines (docs/en/dev/architecture.md, Memory), 200 KB
// of text, which took hundreds of milliseconds to lay out, in each of those frames.
func TestTheFrameOfALongLogBuildsWhatIsInView(t *testing.T) {
	for _, lines := range []int{10, 500, 2000} {
		t.Run(strconv.Itoa(lines)+" lines", func(t *testing.T) {
			o := newOutputApp(t, nil)
			o.print(1, lines)
			if !o.shows(lines) {
				t.Fatalf("the log does not show its end, line %d: the window shows %v", lines, o.viewedLines())
			}
			built, size := o.builtLines(), o.textBytes()
			t.Logf("%d lines: %d of them built, %d bytes of text in the frame", lines, len(built), size)
			if len(built) > 30 {
				t.Errorf("a log of %d lines builds %d of them: %v", lines, len(built), built)
			}
			// What is laid out is the text that is built.
			if size > 16<<10 {
				t.Errorf("a log of %d lines builds %d bytes of text in a frame, of which a window shows a few lines", lines, size)
			}
			// The frame in which a line comes, which streaming makes of every one: its time is told, and is not checked, as the
			// time of a machine is not what a test can hold to.
			var took []time.Duration
			for i := 1; i <= 9; i++ {
				o.process.WriteStdout(logLine(lines+i) + "\n")
				start := time.Now()
				o.frame()
				took = append(took, time.Since(start))
			}
			slices.Sort(took)
			t.Logf("%d lines: the frame in which a line comes took %v at the median, %v to %v", lines, took[len(took)/2], took[0], took[len(took)-1])
		})
	}
}

// A line of the output that is wider than the panel and has nowhere to break, as a checksum, breaks inside it, and the line after
// it starts under it: mygo placed the lines of the list by a height that it measured at another width, and drew the next line
// over the last part of a long one.
func TestALongLineOfTheOutputIsNotDrawnOverTheNextOne(t *testing.T) {
	o := newOutputApp(t, nil)
	line := func(n int) string {
		return fmt.Sprintf("line %d:%s", n, strings.Repeat("9f86d081884c7d659a2feaa0c55ad015", 8))
	}
	var text strings.Builder
	for n := 1; n <= 4; n++ {
		text.WriteString(line(n) + "\n")
	}
	o.process.WriteStdout(text.String())
	o.until("the last line", func() bool {
		lines := o.task.Log()
		return len(lines) > 0 && lines[len(lines)-1] == line(4)
	})
	o.settle()
	rects := map[int]mui.Rect{}
	for _, n := range o.nodes() {
		if number := lineNumber(n.Text); n.Role == kit.RoleText && number > 0 && n.Seen.H > 0 {
			rects[number] = n.Rect
		}
	}
	for n := 1; n < 4; n++ {
		this, next := rects[n], rects[n+1]
		if this.H == 0 || next.H == 0 {
			t.Fatalf("the lines %d and %d are not on the screen: %v", n, n+1, rects)
		}
		if this.H < 2*kit.Type(kit.BodySmall).Line {
			t.Fatalf("the line %d takes one line of the panel, %v dp: it is not longer than the panel is wide", n, this.H)
		}
		if bottom := this.Y + this.H; bottom > next.Y+0.5 {
			t.Errorf("the line %d ends at %v, under the start of the line %d, at %v", n, bottom, n+1, next.Y)
		}
	}
}

// The button copies the output whole, and not what is in view: its text is made of the lines when it is pressed.
func TestTheButtonThatCopiesTheOutputCopiesAllOfIt(t *testing.T) {
	o := newOutputApp(t, nil)
	o.print(1, 2500)
	// The task kept the newest 2000 of them, and counted the 500 that it dropped.
	want := []string{installCommand, "500 earlier lines dropped"}
	for n := 501; n <= 2500; n++ {
		want = append(want, logLine(n))
	}
	o.button(copyOutput)
	if len(o.desktop.copied) != 1 || o.desktop.copied[0] != strings.Join(want, "\n") {
		got := strings.Join(o.desktop.copied, "|")
		t.Fatalf("copied %d bytes, want %d; it starts %q and ends %q", len(got), len(strings.Join(want, "\n")), got[:min(len(got), 120)], got[max(0, len(got)-120):])
	}
	o.mustText("Copied to the clipboard")
}

// The output follows its end while lines come, unless the user scrolled up from it, which keeps what is in view where it is, and
// scrolling back to the end follows it again.
func TestTheOutputOfATaskFollowsItsEndUntilTheUserScrollsUp(t *testing.T) {
	o := newOutputApp(t, nil)
	o.print(1, 300)
	o.print(301, 320)
	if !o.shows(320) {
		t.Fatalf("the output does not follow its end: the window shows %v", o.viewedLines())
	}
	o.scrollLog(-180)
	if o.shows(320) {
		t.Fatalf("the output still shows its end after the user scrolled up: the window shows %v", o.viewedLines())
	}
	viewed := o.viewedLines()
	watched := viewed[len(viewed)/2]
	before := o.topOf(watched)
	o.print(321, 340)
	if o.shows(340) {
		t.Errorf("the output followed its end while the user read what is above it: the window shows %v", o.viewedLines())
	}
	if after := o.topOf(watched); after != before {
		t.Errorf("line %d moved from %v to %v while lines came", watched, before, after)
	}
	// Back at the end it follows again.
	o.scrollLog(100000)
	if !o.shows(340) {
		t.Fatalf("the output does not show its end after the user scrolled back to it: the window shows %v", o.viewedLines())
	}
	o.print(341, 360)
	if !o.shows(360) {
		t.Errorf("the output does not follow its end again: the window shows %v", o.viewedLines())
	}
}

// A task keeps the newest lines and drops the oldest as new ones come. A log that was scrolled up from its end stays at the line
// that the user reads, which the lines dropped above it do not move.
func TestTheOutputOfATaskStaysAtItsLineWhileTheOldestLinesAreDropped(t *testing.T) {
	o := newOutputApp(t, func(queue *state.TaskQueue) { queue.MaxLogLines = 100 })
	o.print(1, 150)
	// The task keeps lines 51 to 150, and the list shows from the end.
	if !o.shows(150) {
		t.Fatalf("the output does not show its end: the window shows %v", o.viewedLines())
	}
	o.scrollLog(-720)
	viewed := o.viewedLines()
	watched := viewed[len(viewed)/2]
	if watched < 80 {
		t.Fatalf("line %d is too near the oldest that the task keeps for a test of what drops: the window shows %v", watched, viewed)
	}
	before := o.topOf(watched)
	// Twenty lines come, and the task drops the twenty oldest: 51 to 70.
	o.print(151, 170)
	if got := len(o.task.Log()); got != 100 {
		t.Fatalf("the task keeps %d lines, want 100", got)
	}
	if after := o.topOf(watched); after != before {
		t.Errorf("line %d moved from %v to %v while older lines were dropped", watched, before, after)
	}
}

// A task that has printed nothing says so, and the output of a task that failed says where its full log is, where the queue spilled
// it: both are rows of the list, and are copied with the lines.
func TestTheOutputOfATaskSaysWhenThereIsNoneAndWhereTheFullLogIs(t *testing.T) {
	t.Run("no output yet", func(t *testing.T) {
		o := newOutputApp(t, nil)
		o.mustText(installCommand)
		o.mustText("No output yet.")
		o.button(copyOutput)
		if len(o.desktop.copied) != 1 || o.desktop.copied[0] != installCommand+"\nNo output yet." {
			t.Errorf("copied %q", o.desktop.copied)
		}
	})

	t.Run("the full log", func(t *testing.T) {
		logs := t.TempDir()
		o := newOutputApp(t, func(queue *state.TaskQueue) {
			queue.TaskLogDir, queue.MaxLogLines, queue.KeptLogLines = logs, 20, 10
		})
		o.print(1, 30)
		o.process.Exit(1)
		o.until("the failure", func() bool { return o.task.Status() == state.TaskFailed })
		o.settle()
		path, ok := o.task.LogFile()
		if !ok {
			t.Fatal("the task of a failure keeps no full log")
		}
		// A finished task keeps its newest 10 lines of the 30, and has dropped the other 20.
		want := []string{installCommand, "20 earlier lines dropped"}
		for n := 21; n <= 30; n++ {
			want = append(want, logLine(n))
		}
		want = append(want, "Full log: "+path)
		for _, row := range []string{"20 earlier lines dropped", "Full log: " + path} {
			o.mustText(row)
		}
		o.button(copyOutput)
		if len(o.desktop.copied) != 1 || o.desktop.copied[0] != strings.Join(want, "\n") {
			t.Errorf("copied %q, want %q", o.desktop.copied, strings.Join(want, "\n"))
		}
	})
}

// A snack bar that says that a task failed stays until the person dismisses it: what the application says next, such as
// that another task is done, stacks over it.
func TestAFailureStaysInItsSnackBarUntilItIsDismissed(t *testing.T) {
	runner := testsupport.FixtureRunner().On("install --yes maven@3.9.1", core.ProcessOutput{ExitCode: 1, Stderr: "disk full"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	shows := func(part string) func() bool { return func() bool { return ta.shows(part) } }
	run := func(version string) {
		command, err := ta.app.model().Cli.Install("maven", version)
		if err != nil {
			t.Fatal(err)
		}
		ta.app.model().Run(command)
	}
	run("3.9.1")
	ta.until("the failure to be told", shows("maven@3.9.1 failed\n"))
	run("3.9.2")
	ta.until("the second task to be told", func() bool { return ta.text("Install maven@3.9.2: done") })
	ta.settle()
	if !ta.shows("maven@3.9.1 failed\n") {
		t.Errorf("the failure left its snack bar: %q", ta.texts())
	}
}

// The output of a task stays open while the list scrolls its row out of view and back, which makes the row anew.
func TestTheOutputOfATaskStaysOpenWhenItsRowScrollsAway(t *testing.T) {
	runner := testsupport.FixtureRunner()
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes maven@3.9.0", func() *testsupport.FakeRunningProcess { return process })
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	for i := range 20 {
		command, err := ta.app.model().Cli.Install("maven", "3.9."+strconv.Itoa(i))
		if err != nil {
			t.Fatal(err)
		}
		ta.app.model().Run(command)
	}
	t.Cleanup(func() { process.Exit(0) })
	ta.openTasks()
	ta.buttonNear("Install maven@3.9.0", "Show output")
	// Another one is looked at, so that the focus leaves the first row, and the list is scrolled to its end.
	ta.buttonNear("Install maven@3.9.1", "Show output")
	open := func() bool {
		_, ok := ta.inRow("Install maven@3.9.0", func(n *kit.Node) bool { return n.Role == kit.RoleButton && strings.HasPrefix(n.Name, "Hide output") })
		return ok
	}
	if !open() {
		t.Fatal("the output of the first task did not open")
	}
	ta.app.pages.tasksList.ScrollTo(0, 100000)
	ta.settle()
	ta.app.pages.tasksList.ScrollTo(0, 0)
	ta.settle()
	if !open() {
		t.Error("the output of the first task is folded again once its row came back into view")
	}
}

// Clearing the finished tasks asks nothing, and Undo puts them back with their output.
func TestClearingTheFinishedTasksIsUndone(t *testing.T) {
	runner := testsupport.FixtureRunner().On("install --yes maven@3.9.1", core.ProcessOutput{Stdout: "Installed.\n"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	command, err := ta.app.model().Cli.Install("maven", "3.9.1")
	if err != nil {
		t.Fatal(err)
	}
	task := ta.app.model().Run(command)
	ta.until("the task to end", func() bool { return !task.Status().IsActive() })
	ta.openTasks()
	ta.button("Clear finished")
	ta.mustText("1 task cleared")
	if tasks := ta.app.workspace.Tasks.Tasks(); len(tasks) != 0 {
		t.Fatalf("%d tasks are left", len(tasks))
	}
	ta.button("Undo")
	ta.until("the task back", func() bool { return ta.text("Install maven@3.9.1") })
}

// Undo of a clearing takes back its own clearing alone: where the tasks were cleared again since, as from another
// device, it says so.
func TestUndoOfAClearingThatAnotherFollowedSaysSo(t *testing.T) {
	runner := testsupport.FixtureRunner().On("install --yes maven@3.9.1", core.ProcessOutput{Stdout: "Installed.\n"}).
		On("install --yes maven@3.9.2", core.ProcessOutput{Stdout: "Installed.\n"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	run := func(version string) {
		t.Helper()
		command, err := ta.app.model().Cli.Install("maven", version)
		if err != nil {
			t.Fatal(err)
		}
		task := ta.app.model().Run(command)
		ta.until("the task to end", func() bool { return !task.Status().IsActive() })
	}
	run("3.9.1")
	ta.openTasks()
	ta.button("Clear finished")
	ta.mustText("1 task cleared")
	run("3.9.2")
	ta.app.workspace.Tasks.ClearFinished()
	ta.button("Undo")
	ta.until("why not", func() bool {
		return ta.text("The tasks were cleared again since, so they could not be put back.")
	})
	if tasks := ta.app.workspace.Tasks.Tasks(); len(tasks) != 0 {
		t.Errorf("%d tasks were put back", len(tasks))
	}
}

// On the page of the tasks, no snack bar says how a task ended, failed or not: the row of the task does.
func TestNoSnackBarSaysOnTheTasksPageHowATaskEnded(t *testing.T) {
	runner := testsupport.FixtureRunner().
		On("install --yes maven@3.9.1", core.ProcessOutput{ExitCode: 1, Stderr: "disk full"}).
		On("install --yes maven@3.9.2", core.ProcessOutput{Stdout: "Installed.\n"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openTasks()
	for _, version := range []string{"3.9.1", "3.9.2"} {
		command, err := ta.app.model().Cli.Install("maven", version)
		if err != nil {
			t.Fatal(err)
		}
		task := ta.app.model().Run(command)
		ta.until("the task to end", func() bool { return !task.Status().IsActive() })
	}
	ta.settle()
	for _, said := range []string{"maven@3.9.1 failed\n", "maven@3.9.2: done"} {
		if ta.shows(said) {
			t.Errorf("a snack bar says %q: %q", said, ta.texts())
		}
	}
	// The one who was looking at them sees the failure on its row, and it is no news once they leave.
	ta.app.navigate(destOverview)
	ta.settle()
	if ta.shows("maven@3.9.1 failed\n") {
		t.Errorf("the failure that was seen is said again: %q", ta.texts())
	}
}

// A snack bar that says how a task ended goes once the list of the tasks opens, which says it.
func TestTheSnackBarsOfTasksGoOnceTheListOfTheTasksOpens(t *testing.T) {
	runner := testsupport.FixtureRunner().On("install --yes maven@3.9.1", core.ProcessOutput{ExitCode: 1, Stderr: "disk full"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	command, err := ta.app.model().Cli.Install("maven", "3.9.1")
	if err != nil {
		t.Fatal(err)
	}
	ta.app.model().Run(command)
	ta.until("the failure to be told", func() bool { return ta.shows("maven@3.9.1 failed\n") })
	ta.openTasks()
	ta.settle()
	if ta.shows("maven@3.9.1 failed\n") {
		t.Errorf("the snack bar stays on the list of the tasks: %q", ta.texts())
	}
}
