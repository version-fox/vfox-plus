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
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/i18n"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// The numbers in the line of the dock (`Downloading 42% · 1 more running · 2 queued`) are counters: they roll as the number changes, and the line is said whole to
// whatever reads it (docs/en/dev/design-system.md#the-tasks-and-the-dock).

// waiting is a queue whose dock shows the first of n tasks that wait, and says that the others wait: `Queued · n-1 queued`. A task that waits holds nothing awake, so the
// window of such a dock rests once its entrance and its tail are over.
func waiting(n int) *fakeQueue {
	var tasks []pages.TaskInfo
	for i := range n {
		tasks = append(tasks, task(10+i, pages.Queued, fmt.Sprintf("Install tool%d@1", i), "", -1))
	}
	return newQueue(tasks...)
}

// dropLast takes the newest task off the queue, as a task does that starts elsewhere or is cancelled.
func dropLast(q *fakeQueue) {
	q.update(func(tasks []pages.TaskInfo) []pages.TaskInfo { return tasks[:len(tasks)-1] })
}

// countsWindow draws the dock of queue, at the width of a phone, in a theme that asks for less motion where still says so.
func countsWindow(t *testing.T, text pages.Text, queue *fakeQueue, still bool) (*ui.Tester, *kit.Env) {
	t.Helper()
	loadIcons(t)
	env := kit.NewEnv(kit.NewTheme(testSeed, false, still, 1))
	env.Reg.CollectText = true
	tt := ui.NewTester(func() {
		env.Window(func() {
			pages.TaskDock(kit.Ctx{Env: env}, text, pages.Queue[pages.TaskInfo](queue), func() bool { return true }, pages.DockInset{Top: 8, Side: 16})
		})
	}, 412, 600)
	t.Cleanup(func() {
		checkReactive(t, tt)
		tt.Close()
	})
	return tt, env
}

// counter is the box of the number that the window draws as a counter, which reads number, where the registry puts it.
func counter(t *testing.T, tt *ui.Tester, env *kit.Env, number string) *kit.Node {
	t.Helper()
	for _, n := range env.Reg.Snapshot(tt.Frame) {
		if n.Role == kit.RoleText && n.Visible() && n.Text == number && n.Rect.W > 0 && n.Rect.H > 0 {
			return n
		}
	}
	t.Fatalf("the window has no counter that reads %q: %s", number, showing(tt))
	return nil
}

// around is the box of a node in whole pixels, a pixel wider all round.
func around(n *kit.Node) image.Rectangle {
	r := n.Rect
	return image.Rect(int(r.X)-1, int(r.Y)-1, int(math.Ceil(float64(r.X+r.W)))+1, int(math.Ceil(float64(r.Y+r.H)))+1)
}

// pictureOf is a picture of the window that later frames leave as it is.
func pictureOf(tt *ui.Tester) *image.RGBA {
	img := tt.Image()
	out := image.NewRGBA(img.Bounds())
	copy(out.Pix, img.Pix)
	return out
}

// inkTop is the first row of the box of a picture that has ink on the ground that its corner shows, or the row under the box.
func inkTop(img *image.RGBA, box image.Rectangle, tol int) int {
	ground := img.RGBAAt(box.Min.X, box.Min.Y)
	far := func(a, b uint8) bool { return int(a)-int(b) > tol || int(b)-int(a) > tol }
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if c := img.RGBAAt(x, y); far(c.R, ground.R) || far(c.G, ground.G) || far(c.B, ground.B) {
				return y
			}
		}
	}
	return box.Max.Y
}

// The number of the tasks that wait rolls where it changes, and does not jump: in the frame that shows the new number the old digit is where it was; then the old one goes up
// and out as the new one comes in from below; and after the spring has settled the picture is that of a window that always said the new number, which then asks for no frame.
func TestTheCountOfTheTasksThatWaitRollsInTheDockAndTheDockRests(t *testing.T) {
	text := textIn(t, i18n.English)
	rest := func(n int) (*image.RGBA, image.Rectangle) {
		tt, env := countsWindow(t, text, waiting(n), false)
		tt.Advance(4 * time.Second)
		counted := counter(t, tt, env, fmt.Sprint(n-1))
		return pictureOf(tt), around(counted)
	}
	three, box := rest(4)
	two, box2 := rest(3)
	if box != box2 {
		t.Fatalf("the number is at %v when it is 3 and at %v when it is 2: a digit has the width of the widest, so that the line does not move as it changes", box, box2)
	}

	queue := waiting(4)
	tt, env := countsWindow(t, text, queue, false)
	tt.Advance(4 * time.Second)
	if !shows(tt, "Queued · 3 queued") {
		t.Fatalf("the dock does not say the line whole: %s", showing(tt))
	}
	spring := env.Theme().Motion.FastSpatial
	settle := kit.RollDuration(1, spring)
	dropLast(queue)

	const tol = 24
	var movedBoth, last int
	for i := 1; time.Duration(i)*16*time.Millisecond < settle+200*time.Millisecond; i++ {
		tt.Frame()
		img := pictureOf(tt)
		fromThree, fromTwo := pixDiffer(img, three, box, tol), pixDiffer(img, two, box, tol)
		switch {
		case i == 1:
			// The frame that shows the new number: the old digit is a frame into its spring, so it has left its place by a pixel or
			// two and the number is not yet the new one. (How many pixels two digits, or a digit and itself a pixel higher, differ
			// by is what their shapes are, which the text stack chooses.)
			if was, is := inkTop(three, box, tol), inkTop(img, box, tol); is > was+2 || is < was-2 || fromTwo < 20 {
				t.Errorf("frame 1: the old digit starts at row %d and was at %d, and the number differs from the new one by %d pixels: the old digit should be near where it was", is, was, fromTwo)
			}
		case fromThree > 20 && fromTwo > 20:
			movedBoth++
		}
		last = fromTwo
	}
	if movedBoth < 6 {
		t.Errorf("the number was between the two digits in %d frames, want at least 6: the digits do not roll", movedBoth)
	}
	if last > 4 {
		t.Errorf("the number differs from the new one by %d pixels once the spring has settled", last)
	}
	for range 40 {
		tt.Frame()
		if left := pixDiffer(pictureOf(tt), two, box, tol); left > 4 {
			t.Fatalf("the number moves again after it has settled: %d pixels differ from the new one", left)
		}
	}
	// The line says the new number, whole, while the counter is the picture of it.
	if !shows(tt, "Queued · 2 queued") || shows(tt, "Queued · 3 queued") {
		t.Errorf("the dock does not say the new count whole: %s", showing(tt))
	}
	tt.Advance(partsAfter(kit.DesktopTail))
	frames := tt.Stats().Frames
	tt.Advance(3 * time.Second)
	if drawn := tt.Stats().Frames - frames; drawn != 0 || tt.FrameRequested() {
		t.Errorf("the dock draws %d frames (requested %v) in the 3 s after the roll and the tail: a counter at rest asks for none", drawn, tt.FrameRequested())
	}
}

// A number that goes up rolls the other way, and one that changes while it rolls goes on from what shows, so that a burst of tasks that begin and end does not stack its rolls.
func TestTheCountOfTheDockRollsUpAndGoesOnFromWhatShows(t *testing.T) {
	text := textIn(t, i18n.English)
	queue := waiting(3)
	tt, env := countsWindow(t, text, queue, false)
	tt.Advance(4 * time.Second)
	at := around(counter(t, tt, env, "2"))
	before := pictureOf(tt)
	four, _ := countsWindow(t, text, waiting(5), false)
	four.Advance(4 * time.Second)
	end := pictureOf(four)
	// It goes up: the digit that comes is below the old one, and for a moment the box has parts of both, so that it is neither the old number nor the new.
	queue.update(func(tasks []pages.TaskInfo) []pages.TaskInfo {
		return append(tasks, task(20, pages.Queued, "Install more@1", "", -1), task(21, pages.Queued, "Install more@2", "", -1))
	})
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if old, now := pixDiffer(pictureOf(tt), before, at, 24), pixDiffer(pictureOf(tt), end, at, 24); old < 10 || now < 10 {
		t.Errorf("three frames after the number changed from 2 to 4 it differs from the old one by %d pixels and from the new one by %d: it does not roll up", old, now)
	}
	// It changes again while it rolls: it ends at the last number, once, and rests.
	dropLast(queue)
	tt.Advance(2 * time.Second)
	if !shows(tt, "Queued · 3 queued") {
		t.Fatalf("the dock does not say the last count: %s", showing(tt))
	}
	changed := pictureOf(tt)
	again, _ := countsWindow(t, text, waiting(4), false)
	again.Advance(4 * time.Second)
	if differ := pixDiffer(changed, pictureOf(again), at, 24); differ > 4 {
		t.Errorf("the number that changed twice while it rolled differs from the one that was always 3 by %d pixels", differ)
	}
}

// The line is said whole to what reads it, in each language, and its parts come and go at once: the words of the others that run come before those of the others that wait,
// where the language puts the number inside its sentence the counter is inside it, and a count of 0 is not said.
func TestTheLineOfTheDockIsSaidWholeAndItsCountsComeAndGoAtOnce(t *testing.T) {
	queue := newQueue(task(4, pages.Running, "Install nodejs@24.11.0", "Ubuntu", 0.42))
	tt, env := countsWindow(t, textIn(t, i18n.English), queue, false)
	tt.Advance(time.Second)
	if !shows(tt, "Downloading 42%") || tt.HasText("queued") || tt.HasText("more running") {
		t.Fatalf("a task that runs alone says more than how far it has come: %s", showing(tt))
	}

	queue.update(func(tasks []pages.TaskInfo) []pages.TaskInfo {
		return append(tasks, task(5, pages.Queued, "Install deno@2", "", -1), task(6, pages.Queued, "Install bun@1.3", "", -1))
	})
	tt.Frame()
	if !shows(tt, "Downloading 42% · 2 queued") {
		t.Fatalf("the part of those that wait does not come at once: %s", showing(tt))
	}
	queue.update(func(tasks []pages.TaskInfo) []pages.TaskInfo {
		return append(tasks, task(7, pages.Running, "Install go@1.24", "", -1))
	})
	tt.Frame()
	tt.Advance(time.Second)
	// Two run, so one is the other's: the line ends with the count of those that run and that of those that wait, whichever of the two the dock shows.
	if !endsWith(tt, " · 1 more running · 2 queued") {
		t.Fatalf("the dock does not say how many others run and wait, whole: %s", showing(tt))
	}
	one, two := counter(t, tt, env, "1"), counter(t, tt, env, "2")
	if one.Rect.X >= two.Rect.X || math.Abs(float64(one.Rect.Y-two.Rect.Y)) > 0.5 {
		t.Errorf("the count of those that run is at %v and that of those that wait at %v: they stand in a line, in that order", one.Rect, two.Rect)
	}

	queue.update(func(tasks []pages.TaskInfo) []pages.TaskInfo { return tasks[:len(tasks)-1] })
	tt.Frame()
	tt.Advance(time.Second)
	if tt.HasText("more running") {
		t.Errorf("the dock goes on saying how many others run where none does: %s", showing(tt))
	}

	// In Chinese the number is inside the sentence, and the line is said as the language says it.
	queue.update(func(tasks []pages.TaskInfo) []pages.TaskInfo {
		return append(tasks, task(8, pages.Running, "Install java@21", "", -1))
	})
	zh, zhEnv := countsWindow(t, textIn(t, i18n.SimplifiedChinese), queue, false)
	zh.Advance(time.Second)
	if !zh.HasText("个运行中") || !zh.HasText("个排队") {
		t.Fatalf("the words around the numbers are not those of the language: %s", showing(zh))
	}
	ones, twos := counter(t, zh, zhEnv, "1"), counter(t, zh, zhEnv, "2")
	if ones.Rect.X >= twos.Rect.X {
		t.Errorf("in Chinese the count of those that run is at %v and that of those that wait at %v: they stand in a line, in that order", ones.Rect, twos.Rect)
	}
	if !endsWith(zh, " · 另有 1 个运行中 · 还有 2 个排队") {
		t.Errorf("the line is not said whole in Chinese: %s", showing(zh))
	}
}

// endsWith reports whether a text of the window ends with suffix.
func endsWith(tt *ui.Tester, suffix string) bool {
	return slices.ContainsFunc(tt.Texts(), func(text string) bool { return strings.HasSuffix(text, suffix) })
}

// Where nothing moves the number changes at once, in the frame that shows it, and the dock asks for nothing after it.
func TestWithLessMotionTheCountOfTheDockChangesAtOnce(t *testing.T) {
	text := textIn(t, i18n.English)
	rest := func(n int) (*image.RGBA, image.Rectangle) {
		tt, env := countsWindow(t, text, waiting(n), true)
		tt.Advance(2 * time.Second)
		return pictureOf(tt), around(counter(t, tt, env, fmt.Sprint(n-1)))
	}
	_, box := rest(4)
	two, _ := rest(3)

	queue := waiting(4)
	tt, _ := countsWindow(t, text, queue, true)
	tt.Advance(2 * time.Second)
	dropLast(queue)
	tt.Frame()
	if differ := pixDiffer(pictureOf(tt), two, box, 24); differ > 4 {
		t.Errorf("with less motion the number differs from the new one by %d pixels in the frame that shows it", differ)
	}
	frames := tt.Stats().Frames
	tt.Advance(2 * time.Second)
	if drawn := tt.Stats().Frames - frames; drawn > 1 || tt.FrameRequested() {
		t.Errorf("with less motion the dock draws %d frames (requested %v) after the number changed", drawn, tt.FrameRequested())
	}
}

// grouped is n as the line of the dock writes it, with the separators of its groups of three digits (`1,234`).
func grouped(n int) string {
	digits := strconv.Itoa(n)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return digits
}

// dockCount is a place of the line of the dock that says a number: how many other tasks run beside the one that the dock shows (tasksDockRunning), and how many wait
// (tasksDockQueued). The line is made of the words before the number, the number and the words after it, each a text of its own for the census, as every line that
// kit.Counted makes is, and it is named by the whole line.
type dockCount struct {
	// key is the key of the line in the translations.
	key string
	// queue is the tasks of a dock whose line says that n others are of the kind. The dock shows the same task whatever n is, so that what comes before the number and what
	// comes after it stays where it is as the number changes.
	queue func(n int) []pages.TaskInfo
	// line is what the dock says, whole, where n others are of the kind.
	line func(language i18n.SupportedLanguage, n int) string
	// awake says that the window of such a dock draws frames by itself where the springs move: a task that runs draws its progress on a clock of its own, and a task that
	// waits holds nothing awake.
	awake bool
}

// dockCounts are the two places of the line of the dock that say a number.
var dockCounts = map[string]dockCount{
	"tasksDockRunning": {
		key: "tasksDockRunning",
		// The dock shows the newest of the tasks that run, and the others that run are older.
		queue: func(n int) []pages.TaskInfo {
			tasks := []pages.TaskInfo{task(1_000_000, pages.Running, "Install nodejs@24.11.0", "Ubuntu", 0.42)}
			for i := range n {
				tasks = append(tasks, task(1+i, pages.Running, fmt.Sprintf("Install tool%d@1", i), "", -1))
			}
			return tasks
		},
		line: func(language i18n.SupportedLanguage, n int) string {
			if language == i18n.SimplifiedChinese {
				return "下载中 42% · 另有 " + grouped(n) + " 个运行中"
			}
			return "Downloading 42% · " + grouped(n) + " more running"
		},
		awake: true,
	},
	"tasksDockQueued": {
		key: "tasksDockQueued",
		// Where none runs the dock shows the first of the tasks that wait, which is next to run, and the others wait behind it.
		queue: func(n int) []pages.TaskInfo {
			tasks := []pages.TaskInfo{task(10, pages.Queued, "Install nodejs@24.11.0", "Ubuntu", -1)}
			for i := range n {
				tasks = append(tasks, task(11+i, pages.Queued, fmt.Sprintf("Install tool%d@1", i), "", -1))
			}
			return tasks
		},
		line: func(language i18n.SupportedLanguage, n int) string {
			if language == i18n.SimplifiedChinese {
				return "排队中 · 还有 " + grouped(n) + " 个排队"
			}
			return "Queued · " + grouped(n) + " queued"
		},
	},
}

// check changes the number of others of the kind from from to to, and follows the dock frame by frame: the line says the new number whole from the first frame that shows
// it; the counter, which has the separators that the line has, rolls over several frames, and is in its place at once where the theme asks for less motion; the picture
// after it is that of a dock that always said the new number; no layer and no timer is made; and the dock draws no more frames at rest than it drew before, which are
// none where nothing else in it moves.
func (c dockCount) check(t *testing.T, from, to int, still bool) {
	t.Helper()
	text := textIn(t, i18n.English)
	rest := func(n int) (*image.RGBA, image.Rectangle) {
		tt, env := countsWindow(t, text, newQueue(c.queue(n)...), still)
		tt.Advance(4 * time.Second)
		return pictureOf(tt), around(counter(t, tt, env, grouped(n)))
	}
	was, boxWas := rest(from)
	now, boxNow := rest(to)
	// A number that loses a place or gains one is as wide as the longer of the two while it rolls, so that the box is the one that holds both.
	box := boxWas.Union(boxNow)

	queue := newQueue(c.queue(from)...)
	tt, env := countsWindow(t, text, queue, still)
	tt.Advance(4 * time.Second)
	tt.Advance(partsAfter(kit.DesktopTail))
	says := func(n int) {
		t.Helper()
		if !shows(tt, c.line(i18n.English, n)) {
			t.Fatalf("the dock does not say %q, whole: %s", c.line(i18n.English, n), showing(tt))
		}
		counter(t, tt, env, grouped(n))
	}
	idle := func() int {
		frames := tt.Stats().Frames
		tt.Advance(3 * time.Second)
		return tt.Stats().Frames - frames
	}
	says(from)
	before := idle()
	if (still || !c.awake) && (before != 0 || tt.FrameRequested()) {
		t.Fatalf("the dock draws %d frames (requested %v) in 3 s before the number changes: it asks for none at rest", before, tt.FrameRequested())
	}
	layers, timers := tt.Stats().Layers, tt.Timers()

	queue.update(func([]pages.TaskInfo) []pages.TaskInfo { return c.queue(to) })
	const tol = 24
	moved, moving := 0, 0
	for i := 1; i <= 90; i++ {
		tt.Frame()
		if tt.Animating() {
			moving++
		}
		img := pictureOf(tt)
		fromWas, fromNow := pixDiffer(img, was, box, tol), pixDiffer(img, now, box, tol)
		switch {
		case i == 1 && still:
			if fromNow > 4 {
				t.Errorf("with less motion the number differs from the new one by %d pixels in the frame that shows it", fromNow)
			}
		case i == 1:
			// The frame that shows the new number is a frame into the roll: the counter has not jumped to its place.
			if fromNow < 20 {
				t.Errorf("frame 1: the number differs from the new one by %d pixels: it has jumped to its place", fromNow)
			}
		}
		if i == 1 && (!shows(tt, c.line(i18n.English, to)) || shows(tt, c.line(i18n.English, from))) {
			t.Fatalf("the dock does not say the new count, whole, in the frame that shows it: %s", showing(tt))
		}
		if fromWas > 20 && fromNow > 20 {
			moved++
		}
	}
	switch {
	case still && (moving != 0 || moved != 0):
		t.Errorf("with less motion the number moved in %d frames, and was between the two in %d", moving, moved)
	case !still && moved < 6:
		t.Errorf("the number was between the old and the new in %d frames, want at least 6: the digits do not roll", moved)
	}
	if left := pixDiffer(pictureOf(tt), now, box, tol); left > 4 {
		t.Errorf("the number differs from that of a dock that always said it by %d pixels once it has rolled", left)
	}
	says(to)

	tt.Advance(partsAfter(kit.DesktopTail))
	if after := idle(); after > before+1 || (still || !c.awake) && (after != 0 || tt.FrameRequested()) {
		t.Errorf("the dock draws %d frames (requested %v) in 3 s after the number rolled, where it drew %d before it changed", after, tt.FrameRequested(), before)
	}
	if made := tt.Stats().Layers - layers; made != 0 {
		t.Errorf("%d layers were made as the number rolled, and the roll moves poses only", made)
	}
	if got := tt.Timers(); got != timers {
		t.Errorf("the dock holds %d timers after the number rolled, and held %d before", got, timers)
	}
}

// run holds the place to what the docs say of a counted line: it says its number with the separators of its language where the number is a thousand and more, in each
// language, and it rolls the number as it changes by one digit, as it loses a place and its separator, and as it gains them.
func (c dockCount) run(t *testing.T) {
	t.Helper()
	for _, language := range []i18n.SupportedLanguage{i18n.English, i18n.SimplifiedChinese} {
		for _, n := range []int{3, 1000, 12345} {
			tt, env := countsWindow(t, textIn(t, language), newQueue(c.queue(n)...), true)
			tt.Advance(2 * time.Second)
			if !shows(tt, c.line(language, n)) {
				t.Errorf("%s: the dock does not say %q, whole: %s", language, c.line(language, n), showing(tt))
			}
			// The counter reads the number as the line does, with its separators, and is not a text that holds the whole line.
			counter(t, tt, env, grouped(n))
		}
	}
	for _, change := range []struct{ from, to int }{{3, 2}, {1000, 999}, {999, 1000}} {
		for _, still := range []bool{false, true} {
			motion := "moving"
			if still {
				motion = "still"
			}
			t.Run(fmt.Sprintf("%d to %d, %s", change.from, change.to, motion), func(t *testing.T) { c.check(t, change.from, change.to, still) })
		}
	}
}

// The number of the other tasks that run, in the line of the dock (tasksDockRunning), is a counter of the line that kit.Counted makes: it rolls as the number changes, with
// the separators of a thousand and more, and the dock rests as it did, whatever else it draws by itself while a task runs.
func TestTheLineOfTheDockRollsTheNumberOfTheOtherTasksThatRun(t *testing.T) {
	dockCounts["tasksDockRunning"].run(t)
}

// The number of the tasks that wait behind the one that the dock shows (tasksDockQueued) is the same, and a dock of tasks that wait rests altogether.
func TestTheLineOfTheDockRollsTheNumberOfTheTasksThatWait(t *testing.T) {
	dockCounts["tasksDockQueued"].run(t)
}
