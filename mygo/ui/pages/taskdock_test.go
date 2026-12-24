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
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/i18n"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// fakeQueue is a queue of the tests, whose tasks say what the dock says of them. Its tasks, and the failures that the person
// saw, are signals, which the dock follows, as it follows the state of an application.
type fakeQueue struct {
	tasks *ui.Signal[[]pages.TaskInfo]
	seen  *ui.Signal[map[int]bool]
	// cancelled are the tasks that the dock cancelled, by ID; opened and dismissed count
	// the clicks that open the list of the tasks and that dismiss a failure.
	cancelled         []int
	opened, dismissed int
}

func newQueue(tasks ...pages.TaskInfo) *fakeQueue {
	return &fakeQueue{tasks: ui.NewSignalFunc(tasks, nil), seen: ui.NewSignalFunc(map[int]bool{}, nil)}
}

func (q *fakeQueue) Tasks() []pages.TaskInfo                  { return q.tasks.Get() }
func (q *fakeQueue) Task(task pages.TaskInfo) pages.Task      { return task.Task }
func (q *fakeQueue) About(task pages.TaskInfo) pages.TaskInfo { return task }
func (q *fakeQueue) Unseen(task pages.TaskInfo) bool          { return !q.seen.Get()[task.ID] }
func (q *fakeQueue) Cancel(task pages.TaskInfo)               { q.cancelled = append(q.cancelled, task.ID) }
func (q *fakeQueue) OpenTasks()                               { q.opened++ }

func (q *fakeQueue) SeeFailures() {
	q.dismissed++
	seen := maps.Clone(q.seen.Peek())
	for _, task := range q.tasks.Peek() {
		if task.Status == pages.Failed {
			seen[task.ID] = true
		}
	}
	q.seen.Set(seen)
}

// update changes the tasks of the queue, as the computer does.
func (q *fakeQueue) update(change func(tasks []pages.TaskInfo) []pages.TaskInfo) {
	q.tasks.Set(change(slices.Clone(q.tasks.Peek())))
}

// task is a task of the queue of the tests.
func task(id int, status pages.Status, title, place string, progress float64) pages.TaskInfo {
	return pages.TaskInfo{Task: pages.Task{ID: id, Status: status}, Title: title, Place: place, Progress: progress}
}

// dockWindow draws the dock of queue in a window, on a page that has it while here says
// so, and returns the window, with its environment, and what the dock says of itself: whether it shows something.
func dockWindow(t *testing.T, text pages.Text, queue *fakeQueue, transitions bool, here *ui.Signal[bool]) (*ui.Tester, *kit.Env, func() bool) {
	t.Helper()
	var shown func() bool
	tt, env := window(t, transitions, func(k kit.Ctx) {
		_, shown = pages.TaskDock(k, text, pages.Queue[pages.TaskInfo](queue), here.Get, pages.DockInset{Top: 8, Side: 16})
	})
	return tt, env, func() bool { return ui.Untrack(shown) }
}

// The dock says what runs in the words of the web interface, in both languages: the title
// of the newest task that runs with its environment, how far its download has come, and how
// many others run and wait; its buttons cancel that task and open the list.
func TestTheDockSaysWhatRunsInTheWordsOfTheWebInterface(t *testing.T) {
	queue := newQueue(
		task(3, pages.Running, "Install go@1.24", "", -1),
		task(4, pages.Running, "Install nodejs@24.11.0", "Ubuntu", 0.42),
		task(5, pages.Queued, "Install deno@2", "", -1),
		task(6, pages.Queued, "Install bun@1.3", "", -1),
	)
	here := ui.NewSignal(true)
	tt, _, shown := dockWindow(t, textIn(t, i18n.English), queue, false, here)
	tt.Frame()
	for _, want := range []string{"Install nodejs@24.11.0 · Ubuntu", "Downloading 42% · 1 more running · 2 queued", "View"} {
		if !shows(tt, want) {
			t.Errorf("the dock does not say %q: %s", want, showing(tt))
		}
	}
	if !shown() {
		t.Error("the dock says that it shows nothing")
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("Click(Cancel): %v; the window shows %s", err, showing(tt))
	}
	if !slices.Equal(queue.cancelled, []int{4}) {
		t.Errorf("the dock cancelled %v, want the task that it shows, 4", queue.cancelled)
	}
	if err := tt.Click("View"); err != nil || queue.opened != 1 {
		t.Errorf("Click(View): %v, the list of the tasks was opened %d times", err, queue.opened)
	}
	if err := tt.Click("Install nodejs@24.11.0 · Ubuntu"); err != nil || queue.opened != 2 {
		t.Errorf("a click on the dock: %v, the list of the tasks was opened %d times", err, queue.opened)
	}

	tt, _, _ = dockWindow(t, textIn(t, i18n.SimplifiedChinese), queue, false, here)
	tt.Frame()
	if want := "下载中 42% · 另有 1 个运行中 · 还有 2 个排队"; !shows(tt, want) {
		t.Errorf("the dock does not say %q in Chinese: %s", want, showing(tt))
	}
}

// A task that waits and a task that runs without saying how far it has come are said in
// the words of the dock of the web interface, which differ in Chinese from the status that
// the list of the tasks says of a task that runs (taskStatusRunning, 进行中).
func TestTheDockSaysHowATaskStands(t *testing.T) {
	english, chinese := textIn(t, i18n.English), textIn(t, i18n.SimplifiedChinese)
	for _, tc := range []struct {
		task         pages.TaskInfo
		want, wantZh string
	}{
		{task(1, pages.Queued, "", "", -1), "Queued", "排队中"},
		{task(1, pages.Queued, "", "", 0.5), "Queued", "排队中"},
		{task(1, pages.Running, "", "", -1), "Running", "运行中"},
		{task(1, pages.Running, "", "", 0), "Downloading 0%", "下载中 0%"},
		{task(1, pages.Running, "", "", 0.619), "Downloading 62%", "下载中 62%"},
	} {
		if got := tc.task.Doing(english); got != tc.want {
			t.Errorf("%+v is %q, want %q", tc.task, got, tc.want)
		}
		if got := tc.task.Doing(chinese); got != tc.wantZh {
			t.Errorf("%+v is %q in Chinese, want %q", tc.task, got, tc.wantZh)
		}
	}
}

// A failure that the person has not seen is said by its title, without its environment, and
// by what vfox said of it, or nothing where it said nothing; Dismiss takes it as seen, and the
// dock shuts.
func TestTheDockSaysAFailureUntilItIsDismissed(t *testing.T) {
	failed := task(7, pages.Failed, "Install nodejs@24.11.0", "Ubuntu", -1)
	failed.Error = "  disk full\n"
	queue := newQueue(failed, task(2, pages.Succeeded, "Install go@1.24", "", -1))
	here := ui.NewSignal(true)
	tt, _, shown := dockWindow(t, textIn(t, i18n.English), queue, false, here)
	tt.Frame()
	for _, want := range []string{"Install nodejs@24.11.0 failed", "disk full", "View"} {
		if !shows(tt, want) {
			t.Errorf("the dock does not say %q: %s", want, showing(tt))
		}
	}
	if tt.HasText("Ubuntu") || tt.HasText("Cancel") {
		t.Errorf("the failure is said with its environment, or offers Cancel: %s", showing(tt))
	}
	if err := tt.Click("Dismiss"); err != nil {
		t.Fatalf("Click(Dismiss): %v; the window shows %s", err, showing(tt))
	}
	tt.Frame()
	if queue.dismissed != 1 || shown() || tt.HasText("failed") {
		t.Errorf("after Dismiss (%d), the dock shows something: %v, %s", queue.dismissed, shown(), showing(tt))
	}

	// A failure without a message of its own says nothing under its title.
	silent := task(8, pages.Failed, "Install deno@2", "", -1)
	queue.update(func(tasks []pages.TaskInfo) []pages.TaskInfo { return append(tasks, silent) })
	tt.Frame()
	if !shows(tt, "Install deno@2 failed") {
		t.Fatalf("the dock does not say the new failure: %s", showing(tt))
	}
	for _, text := range tt.Texts() {
		if text != "Install deno@2 failed" && text != "View" && text != "Dismiss" {
			t.Errorf("the dock of a failure without a message says %q: %s", text, showing(tt))
		}
	}
}

// The dock is on a page that has it only; while it shuts, it goes on saying what it said
// last, and it says nothing once it is shut.
func TestTheDockShutsSayingWhatItSaidLast(t *testing.T) {
	queue := newQueue(task(4, pages.Running, "Install nodejs@24.11.0", "", 0.42))
	here := ui.NewSignal(false)
	tt, env, shown := dockWindow(t, textIn(t, i18n.English), queue, true, here)
	tt.Frame()
	if shown() || tt.HasText("Install nodejs@24.11.0") {
		t.Fatalf("a page without the dock shows it: %s", showing(tt))
	}
	here.Set(true)
	tt.Frame()
	tt.Advance(2 * time.Second)
	if !shown() || !shows(tt, "Downloading 42%") {
		t.Fatalf("the dock does not say what runs: %s", showing(tt))
	}
	// The task ends well: the dock does not shut at once, but stays on it for the afterglow, saying that it is done while its mark rings the check, and then
	// shuts, saying what it said meanwhile. What goes is no longer among the texts of the window that a person acts on (ui.Tester.Texts), and is
	// drawn until it is gone.
	queue.update(func(tasks []pages.TaskInfo) []pages.TaskInfo {
		tasks[0].Status = pages.Succeeded
		return tasks
	})
	tt.Frame()
	if !shown() || !shows(tt, "Done") || !shows(tt, "Install nodejs@24.11.0") {
		t.Fatalf("the dock of a task that ended well does not stay on it: shown %v, %s", shown(), showing(tt))
	}
	if tt.HasText("Cancel") || !tt.HasText("View") {
		t.Errorf("the dock of a task that ended offers Cancel, or does not offer View: %s", showing(tt))
	}
	tt.Advance(pages.Afterglow - 100*time.Millisecond)
	tt.Frame()
	if !shown() {
		t.Error("the dock shut before the afterglow was over")
	}
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if shown() {
		t.Error("the dock of a task that ended says that it shows it after the afterglow")
	}
	if drawn := drawnTexts(env, tt); !slices.Contains(drawn, "Install nodejs@24.11.0") {
		t.Errorf("the dock that shuts does not say what it said last: %q", drawn)
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if drawn := drawnTexts(env, tt); tt.HasText("Install nodejs@24.11.0") || slices.Contains(drawn, "Install nodejs@24.11.0") {
		t.Errorf("the dock that has shut says %s, %q", showing(tt), drawn)
	}
}

// A task that was cancelled has nothing to ring: the dock shuts at once, saying what it said meanwhile; and a task that ends well while another one waits
// is followed by the dock of that one at once, without an afterglow.
func TestTheDockShutsAtOnceOnATaskThatWasCancelledAndMovesOnToTheNext(t *testing.T) {
	queue := newQueue(task(4, pages.Running, "Install nodejs@24.11.0", "", 0.42))
	here := ui.NewSignal(true)
	tt, _, shown := dockWindow(t, textIn(t, i18n.English), queue, true, here)
	tt.Frame()
	tt.Advance(2 * time.Second)
	queue.update(func(tasks []pages.TaskInfo) []pages.TaskInfo {
		tasks[0].Status = pages.Cancelled
		return tasks
	})
	tt.Frame()
	if shown() {
		t.Error("the dock of a task that was cancelled stays on it")
	}

	queue = newQueue(task(4, pages.Running, "Install nodejs@24.11.0", "", 0.42), task(5, pages.Queued, "Install deno@2", "", -1))
	tt, _, shown = dockWindow(t, textIn(t, i18n.English), queue, true, here)
	tt.Frame()
	tt.Advance(2 * time.Second)
	queue.update(func(tasks []pages.TaskInfo) []pages.TaskInfo {
		tasks[0].Status = pages.Succeeded
		return tasks
	})
	tt.Frame()
	if !shown() || !shows(tt, "Install deno@2") || tt.HasText("Done") {
		t.Errorf("the dock does not move on to the task that waits: %s", showing(tt))
	}
}

// The card of the dock is one card for a task that runs, one that failed and one that succeeded, so that its mark, its stages and its wave follow the task and animate as it
// changes: the card that the person sees is the same element from the first to the last, and a card that is made new for each would show none of it.
func TestTheDockIsOneCardForATaskThatRunsFailsAndSucceeds(t *testing.T) {
	card := func(tt *ui.Tester, env *kit.Env, title string) ui.Element {
		t.Helper()
		var found []ui.Element
		for _, n := range env.Reg.Snapshot(tt.Frame) {
			if n.Role == kit.RoleButton && strings.Contains(n.Name, title) && strings.Contains(n.Name, ",") {
				found = append(found, n.El)
			}
		}
		if len(found) != 1 {
			t.Fatalf("the window has %d cards that say %q: %s", len(found), title, showing(tt))
		}
		return found[0]
	}
	queue := newQueue(task(4, pages.Running, "Install nodejs@24.11.0", "", 0.42))
	here := ui.NewSignal(true)
	tt, env, _ := dockWindow(t, textIn(t, i18n.English), queue, true, here)
	tt.Frame()
	tt.Advance(2 * time.Second)
	running := card(tt, env, "Install nodejs@24.11.0")

	queue.update(func(tasks []pages.TaskInfo) []pages.TaskInfo {
		tasks[0].Status = pages.Succeeded
		return tasks
	})
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if got := card(tt, env, "Install nodejs@24.11.0"); got != running {
		t.Error("the card of a task that succeeded is made new: its mark does not ring the check where the task changed")
	}

	// Another task runs and fails: the dock that had folded away comes again, and a task that fails while the dock shows it does not make it new either.
	queue = newQueue(task(5, pages.Running, "Install deno@2", "", 0.2))
	tt, env, _ = dockWindow(t, textIn(t, i18n.English), queue, true, here)
	tt.Frame()
	tt.Advance(2 * time.Second)
	running = card(tt, env, "Install deno@2")
	queue.update(func(tasks []pages.TaskInfo) []pages.TaskInfo {
		tasks[0].Status = pages.Failed
		tasks[0].Error = "checksum mismatch"
		return tasks
	})
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if got := card(tt, env, "Install deno@2"); got != running {
		t.Error("the card of a task that failed is made new: its mark does not shake where the task changed")
	}
}

// The card of the dock can be pressed, and shows a pointer over it as every card that can be pressed does, by a state layer. The touches that
// wake the parts of the card (the mark, the stages, the wave) listen on the element around it: the card has one handler of the pointer, which
// it draws its layer by, and one given to it would take its place.
func TestTheCardOfTheDockShowsAPointerOverItByAStateLayer(t *testing.T) {
	queue := newQueue(task(4, pages.Queued, "Install nodejs@24.11.0", "Ubuntu", -1))
	here := ui.NewSignal(true)
	tt, _, _ := dockWindow(t, textIn(t, i18n.English), queue, false, here)
	tt.Frame()
	tt.Advance(3 * time.Second)
	before := tt.Image()
	if err := tt.Hover("Install nodejs@24.11.0 · Ubuntu"); err != nil {
		t.Fatalf("Hover: %v; the window shows %s", err, showing(tt))
	}
	tt.Advance(time.Second)
	after := tt.Image()
	// Just inside the top edge of the card there is nothing but its fill, which the layer tints by about 30 levels of a channel (the card of
	// the same colour that nothing else touches); a card that lost its handler of the pointer does not change by one.
	changed := 0
	for _, y := range []int{10, 12, 14} {
		at, now := before.PixOffset(200, y), after.PixOffset(200, y)
		for i := range 3 {
			changed = max(changed, int(before.Pix[at+i])-int(after.Pix[now+i]), int(after.Pix[now+i])-int(before.Pix[at+i]))
		}
	}
	if changed < 12 {
		t.Errorf("the card of the dock changes by %d levels of a channel under a pointer: it shows no state layer", changed)
	}
}

// drawnTexts are the texts that the window draws now, those that go included.
func drawnTexts(env *kit.Env, tt *ui.Tester) []string {
	var drawn []string
	for _, n := range env.Reg.Snapshot(tt.Frame) {
		if n.Role == kit.RoleText && n.Visible() {
			drawn = append(drawn, n.Text)
		}
	}
	return drawn
}
