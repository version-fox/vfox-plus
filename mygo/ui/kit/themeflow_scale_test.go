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

package kit

// The size of the text is the same in the frames of a flow of colours, where the theme is another one in each of them: what follows the scale, the cut of a line that says a number, the box of
// its number and the room that the title of an item asks for beside its control, follows a memo of the scale and not the theme (Ctx.TextScale), so that it is not worked out again, nor is a text
// measured again, in each frame of a flow.

import (
	"runtime"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// measuring is which functions of the kit asked for a text to be measured while run ran, and how many objects each measure made: the stacks of the allocations that pass through textAttrs, which
// every measure of the kit makes its attributes with. testsupport.Allocations names the innermost frame alone, which is the toolkit's for a measure.
func measuring(run func()) map[string]int {
	was := runtime.MemProfileRate
	runtime.MemProfileRate = 1
	defer func() { runtime.MemProfileRate = was }()
	read := func() map[[32]uintptr]int64 {
		runtime.GC()
		n, _ := runtime.MemProfile(nil, true)
		for {
			records := make([]runtime.MemProfileRecord, n+64)
			var ok bool
			if n, ok = runtime.MemProfile(records, true); ok {
				stacks := make(map[[32]uintptr]int64, n)
				for _, r := range records[:n] {
					stacks[r.Stack0] += r.AllocObjects
				}
				return stacks
			}
		}
	}
	before := read()
	run()
	found := map[string]int{}
	for stack, objects := range read() {
		made := objects - before[stack]
		if made <= 0 {
			continue
		}
		record := runtime.MemProfileRecord{Stack0: stack}
		frames, asked := runtime.CallersFrames(record.Stack()), false
		for {
			frame, more := frames.Next()
			if asked && strings.Contains(frame.Function, "/ui/kit.") {
				found[frame.Function] += int(made)
				break
			}
			asked = asked || strings.HasSuffix(frame.Function, "/ui/kit.textAttrs")
			if !more {
				break
			}
		}
	}
	return found
}

// scalePage is a page whose parts follow the scale of the text: a line that says a number, a button that does, and an item that has a control beside a title that is longer than the room that
// the control leaves it. calls counts how often each of the three asks for its number, which is once for each time that it cuts its line.
func scalePage(count func() int, calls *[3]int) func(k Ctx) {
	ask := func(i int) func() int {
		return func() int {
			calls[i]++
			return count()
		}
	}
	return func(k Ctx) {
		cs := k.Colors()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(cs.Surface), s.Padding(16), s.Gap(8)).Children(func() {
			Counted(k, func() string { return "12 versions" }, ask(0), Type(BodyMedium), cs.OnSurface)
			ui.Row().Children(func() {
				Button(k, func() ButtonSpec { return ButtonSpec{ID: "plan", Label: "Plan (12)", Count: ask(1)} })
			})
			ListItem(k, ListItemSpec{
				ID: "queued", Position: PosSingle, Title: "12 more tasks wait in the queue behind this one", TitleCount: ask(2),
				Trailing: func() { Icon(k, "chevronRight", 24, cs.OnSurfaceVariant, 0) },
			})
		})
	}
}

// What follows the scale of the text is not worked out again in the frames of a flow of colours, whose scale is the same, and is as the scale changes; and it is the same picture, in the colours
// that the flow ends in, as a window that has them from the start.
func TestWhatFollowsTheScaleOfTheTextIsNotWorkedOutAgainInTheFramesOfAFlowOfColours(t *testing.T) {
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, false, 1))
	var calls [3]int
	count := ui.NewSignal(12)
	tester := newTester(t, env, scalePage(count.Get, &calls), 360, 300, motionOptions(false))
	tester.Advance(time.Second)

	// Another theme, in colours that are none of those of the window, and the same size of text: its colours flow to it over the frames that follow.
	env.SetTheme(NewTheme(flowSeed, false, false, 1))
	primSteps(tester, 2, func() {})
	before := calls
	measured := measuring(func() { primSteps(tester, 10, func() {}) })
	if env.Theme() == env.Chosen() {
		t.Fatal("the flow was over before the frames that were counted")
	}
	if calls != before {
		t.Errorf("in ten frames of a flow the line asked for its number %d times, the button %d and the title of the item %d, where their text and the scale are the same", calls[0]-before[0], calls[1]-before[1], calls[2]-before[2])
	}
	if len(measured) != 0 {
		t.Errorf("in ten frames of a flow, whose size of text is the same, texts were measured again, by the objects that each made: %v", measured)
	}

	// A change of the size of the text is another matter: they cut their lines and measure their texts again, and the window ends as one that has the theme from the start. It is also the check
	// that measuring sees the measures that are made.
	tester.Advance(3 * time.Second)
	before = calls
	if measured := measuring(func() {
		env.SetTheme(NewTheme(flowSeed, false, false, 1.5))
		primSteps(tester, 3, func() {})
	}); len(measured) == 0 {
		t.Error("no text was measured again as the size of the text changed")
	}
	for i, name := range []string{"the line", "the button", "the title of the item"} {
		if calls[i] == before[i] {
			t.Errorf("%s did not cut its line again as the size of the text changed", name)
		}
	}
	tester.Advance(3 * time.Second)
	var fresh [3]int
	plain := testEnv(t, false)
	plain.SetTheme(NewTheme(flowSeed, false, false, 1.5))
	other := newTester(t, plain, scalePage(count.Get, &fresh), 360, 300, motionOptions(false))
	other.Advance(3 * time.Second)
	if got := primDifferences(tester.Image(), other.Image()); got != 0 {
		t.Errorf("a window whose theme flowed is not the picture of one that had it from the start, which %d pixels tell from it", got)
	}
}

// The memo of the scale is of the window: a Ctx of an environment that has none, or whose window has closed, reads the size of the text of the theme.
func TestTheScaleOfTheTextOfAnEnvironmentWithNoWindowIsThatOfItsTheme(t *testing.T) {
	env := testEnv(t, false)
	k := Ctx{Env: env}
	env.SetTheme(NewTheme(testSeed, false, false, 1.25))
	if got := k.TextScale(); got != 1.25 {
		t.Fatalf("an environment with no window says its text is %v times the usual, want 1.25", got)
	}
	var calls [3]int
	count := ui.NewSignal(12)
	tester := ui.NewTesterWith(view(env, scalePage(count.Get, &calls)), 360, 300, motionOptions(false))
	tester.Advance(time.Second)
	if got := k.TextScale(); got != 1.25 {
		t.Errorf("in a window the environment says its text is %v times the usual, want 1.25", got)
	}
	checkReactive(t, tester)
	tester.Close()
	env.SetTheme(NewTheme(testSeed, false, false, 2))
	if got := k.TextScale(); got != 2 {
		t.Errorf("after its window closed the environment says its text is %v times the usual, want 2", got)
	}
	if found := tester.DisposedMemos(); len(found) > 0 {
		t.Errorf("memos that the window took with it are read: %q", found)
	}
}
