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

// The undo of a plan says what it left as it is (docs/en/dev/remote-protocol.md, "Plan"): the commands that succeeded and that it
// does not take back, since a wrong guess of what to put back would take away what the person had, each with why, in a snack bar that
// stays; where nothing at all was left to take back, that nothing was left to undo; and where the computer says that the plan was
// taken back already, that, in the words of the phone.

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// planSkips are the commands that the undo of a plan leaves as they are: an installation that added more than one version, and a use
// of a version whose version before was not read. The computer says why in English, which the phone does not show where it has words
// of its own for the reason.
func planSkips() []remote.PlanSkipped {
	return []remote.PlanSkipped{
		{Task: 2, Line: "vfox install nodejs@22", Reason: remote.PlanSkipAmbiguous, Message: "the installation added 2 versions"},
		{Task: 3, Line: "vfox use --global nodejs@22", Reason: remote.PlanSkipUnknown, Message: "no record of the version before"},
	}
}

// planSkipsSaid is what the person is told of planSkips, in each language.
var planSkipsSaid = map[i18n.Language]string{
	i18n.English: "Not undone: vfox install nodejs@22: it added more than one version, vfox use --global nodejs@22: what was there before was not read",
	i18n.Chinese: "未撤销：vfox install nodejs@22：它添加了不止一个版本、vfox use --global nodejs@22：之前的状态没有读到",
}

// planNothingLeft is what the person is told where the undo of a plan had nothing to take back and nothing to leave, in each language, in
// the words of the desktop and of the web interface (planUndoneNothing).
var planNothingLeft = map[i18n.Language]string{
	i18n.English: "Nothing was left to undo.",
	i18n.Chinese: "没有可撤销的内容。",
}

// planUndoWindows are the languages that what the undo says is held to.
var planUndoWindows = []phoneWindow{{480, 900, 1, i18n.English, false}, {480, 900, 1, i18n.Chinese, false}}

// planTakenBack is a task that takes back what a run did.
func planTakenBack() []remote.Task {
	return []remote.Task{{ID: 9, Operation: remote.OperationUse, Status: remote.TaskQueued}}
}

// planUndoWindow is the window of a phone that is paired with the computer f, in the size and the language of window, which asks the
// computer to undo the run "run-1" as the Undo of the snack bar of a plan that ended does (undoPlan), and waits for the computer to
// have the call. What the computer answers is f's.
func planUndoWindow(t *testing.T, f *availComputer, window phoneWindow) (*Root, *ui.Tester) {
	t.Helper()
	root := availRoot(t, f)
	i18n.SetLanguage(window.language)
	tt := newTesterWith(t, root, float32(window.width), float32(window.height), ui.TesterOptions{Preferences: ui.Preferences{TextScale: window.scale}})
	root.undoPlan(root.Service().Place(), "run-1")
	if got := availWaitCalls(t, tt, f); len(got) != 1 || got[0].Path != "/api/plan/undo" || got[0].Body != `{"id":"run-1"}` {
		t.Fatalf("the computer was asked %+v, want the undo of the run", got)
	}
	return root, tt
}

// planSaysNo fails where a frame says something that it does not say where the undo went as the test says it did.
func planSaysNo(t *testing.T, tt *ui.Tester, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if hasText(tt, text) {
			t.Errorf("the frame says %q, which it does not say here; it shows %q", text, tt.Texts())
		}
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, `{"`) || strings.Contains(text, `"code"`) {
			t.Errorf("the frame shows what the computer answers as it is, %q", text)
		}
	}
}

// Of the commands of a plan, some are taken back and some are not: the tasks that take back are on the page of the tasks, as they
// were, and the snack bar says which commands were left, and why, and does not say that there was nothing to restore.
func TestTheUndoOfAPlanSaysWhichCommandsItLeftAsTheyAreAndWhy(t *testing.T) {
	for _, window := range planUndoWindows {
		t.Run(string(window.language), func(t *testing.T) {
			f := availNewComputer(t)
			f.undoes(remote.PlanTasks{Tasks: planTakenBack(), Undone: []int{1, 2, 3}, Skipped: planSkips()})
			root, tt := planUndoWindow(t, f, window)
			availWaitText(t, tt, planSkipsSaid[window.language])
			if pages := root.App().Pages(); len(pages) != 1 || pages[0].Kind != app.PageTasks {
				t.Errorf("the pages are %+v, want the tasks that take the plan back", pages)
			}
			planSaysNo(t, tt, planNothingLeft[window.language])
		})
	}
}

// Where none of the commands that succeeded is taken back, the page of the tasks has nothing to show of it and is not opened, and it is
// not said that nothing was left to undo, since the commands that were left are: they are said, and that alone.
func TestTheUndoOfAPlanThatLeftEveryCommandAsItIsSaysThatAndNothingElse(t *testing.T) {
	for _, window := range planUndoWindows {
		t.Run(string(window.language), func(t *testing.T) {
			f := availNewComputer(t)
			f.undoes(remote.PlanTasks{Tasks: []remote.Task{}, Undone: []int{1, 2, 3}, Skipped: planSkips()})
			root, tt := planUndoWindow(t, f, window)
			availWaitText(t, tt, planSkipsSaid[window.language])
			tsSettle(tt)
			if pages := root.App().Pages(); len(pages) != 0 {
				t.Errorf("the pages are %+v, want none: no task takes anything back", pages)
			}
			planSaysNo(t, tt, planNothingLeft[window.language])
		})
	}
}

// Where the computer took nothing back and left nothing, nothing was left to undo, which is said, and no page of tasks opens,
// nor is anything said of commands that were left.
func TestTheUndoOfAPlanWithNothingToTakeBackNorToLeaveSaysThatNothingWasLeftToUndo(t *testing.T) {
	for _, window := range planUndoWindows {
		t.Run(string(window.language), func(t *testing.T) {
			f := availNewComputer(t)
			f.undoes(remote.PlanTasks{Tasks: []remote.Task{}, Undone: []int{1}})
			root, tt := planUndoWindow(t, f, window)
			availWaitText(t, tt, planNothingLeft[window.language])
			tsSettle(tt)
			if pages := root.App().Pages(); len(pages) != 0 {
				t.Errorf("the pages are %+v, want none", pages)
			}
			for _, text := range tt.Texts() {
				if strings.HasPrefix(text, "Not undone") || strings.HasPrefix(text, "未撤销") {
					t.Errorf("the frame says that commands were left, %q, where none was", text)
				}
			}
			planSaysNo(t, tt)
		})
	}
}

// A computer from before the undo told of what it left says the tasks only, which is what it said: with none, nothing was left to undo.
func TestTheUndoOfAPlanOfAnOlderComputerSaysTheTasksOnly(t *testing.T) {
	f := availNewComputer(t)
	f.undoes(remote.PlanTasks{Tasks: []remote.Task{}})
	root, tt := planUndoWindow(t, f, planUndoWindows[0])
	availWaitText(t, tt, planNothingLeft[i18n.English])
	if pages := root.App().Pages(); len(pages) != 0 {
		t.Errorf("the pages are %+v, want none", pages)
	}
}

// The reason that a command was left is said in the words of the phone where it has them, in either language, and in vfox's own
// where the name is one that vfox does not take, or the reason is one that a newer computer adds: on one line, as it stands in a list.
func TestTheReasonThatTheUndoLeftACommandIsSaidInTheWordsOfThePhoneOrOfVfox(t *testing.T) {
	cases := []struct {
		name        string
		skip        remote.PlanSkipped
		english, zh string
	}{
		{
			"what was there before was not read", remote.PlanSkipped{Line: "vfox use nodejs@22", Reason: remote.PlanSkipUnknown, Message: "in English"},
			"vfox use nodejs@22: what was there before was not read", "vfox use nodejs@22：之前的状态没有读到",
		},
		{
			"what was there before cannot be written back", remote.PlanSkipped{Line: "vfox use nodejs@22", Reason: remote.PlanSkipUnwritable, Message: "in English"},
			"vfox use nodejs@22: the version used before can't be written back", "vfox use nodejs@22：之前用的版本无法原样写回",
		},
		{
			"more than one version", remote.PlanSkipped{Line: "vfox install nodejs@22", Reason: remote.PlanSkipAmbiguous, Message: "in English"},
			"vfox install nodejs@22: it added more than one version", "vfox install nodejs@22：它添加了不止一个版本",
		},
		{
			"a name that vfox does not take, in its words", remote.PlanSkipped{Line: "vfox install nodejs@x", Reason: remote.PlanSkipInvalid, Message: "invalid version\n  name \"x\" \n"},
			"vfox install nodejs@x: invalid version name \"x\"", "vfox install nodejs@x：invalid version name \"x\"",
		},
		{
			"a name that vfox does not take, with no words", remote.PlanSkipped{Line: "vfox install nodejs@x", Reason: remote.PlanSkipInvalid},
			"vfox install nodejs@x: what was there before was not read", "vfox install nodejs@x：之前的状态没有读到",
		},
		{
			"a reason of a newer computer", remote.PlanSkipped{Line: "vfox use go@1.23", Reason: "locked", Message: "the SDK is in use"},
			"vfox use go@1.23: the SDK is in use", "vfox use go@1.23：the SDK is in use",
		},
		{
			"a reason of a newer computer, with no words", remote.PlanSkipped{Line: "vfox use go@1.23", Reason: "locked"},
			"vfox use go@1.23: what was there before was not read", "vfox use go@1.23：之前的状态没有读到",
		},
	}
	for _, language := range []i18n.Language{i18n.English, i18n.Chinese} {
		t.Run(string(language), func(t *testing.T) {
			i18n.SetLanguage(language)
			t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
			for _, c := range cases {
				want := c.english
				if language == i18n.Chinese {
					want = c.zh
				}
				prefix, separator := "Not undone: ", ", "
				if language == i18n.Chinese {
					prefix, separator = "未撤销：", "、"
				}
				if got := planSkippedText([]remote.PlanSkipped{c.skip}); got != prefix+want {
					t.Errorf("%s: the person is told %q, want %q", c.name, got, prefix+want)
				}
				// Each is one item of the list, which the separator of the language joins.
				if got, twice := planSkippedText([]remote.PlanSkipped{c.skip, c.skip}), prefix+want+separator+want; got != twice {
					t.Errorf("%s: two of them are told as %q, want %q", c.name, got, twice)
				}
			}
		})
	}
}

// What the person is told of the commands that were left has to be seen: it stays until it is dismissed, and what comes after it, such as
// how a task that takes the rest back ended, does not push it out.
func TestTheSnackThatSaysWhatWasNotUndoneStaysWhereWhatComesAfterItDoesNotPushItOut(t *testing.T) {
	f := availNewComputer(t)
	f.undoes(remote.PlanTasks{Tasks: planTakenBack(), Undone: []int{1, 2, 3}, Skipped: planSkips()})
	root, tt := planUndoWindow(t, f, planUndoWindows[0])
	said := planSkipsSaid[i18n.English]
	availWaitText(t, tt, said)
	root.env.ShowSnackbar(kit.Snack{Text: "Update nodejs ended."})
	availWaitText(t, tt, "Update nodejs ended.")
	tt.Advance(5 * time.Second)
	if !hasText(tt, said) {
		t.Errorf("the bar that says what was left is gone five seconds on; the frame shows %q", tt.Texts())
	}
	if hasText(tt, "Update nodejs ended.") {
		t.Errorf("the bar that only says something is still there five seconds on; the frame shows %q", tt.Texts())
	}
	closedByHand(t, tt, planUndoWindows[0], said)
}

// The computer says that the plan was taken back already, with 409: the person is told so in the words of the phone, in either
// language and whatever the computer wrote, with no page of tasks and nothing said of there being nothing to undo. The refusal is said by its
// code, whatever its status is: sayRefusal says the refusals that the computer answers with 400, and the notice of any other
// failure that has a code says it too (failureText).
func TestAPlanThatWasTakenBackAlreadyIsSaidSoInTheWordsOfThePhone(t *testing.T) {
	said := map[i18n.Language]string{i18n.English: "This plan was taken back already.", i18n.Chinese: "这个计划已经撤销过了。"}
	for _, window := range planUndoWindows {
		t.Run(string(window.language), func(t *testing.T) {
			f := availNewComputer(t)
			// What the computer writes is its own English, which differs from the words of the phone, so that the code is what is said.
			f.refuse("POST", "/api/plan/undo", 409, `{"error":"taken back","code":"planUndone"}`)
			root, tt := planUndoWindow(t, f, window)
			availWaitText(t, tt, said[window.language])
			tsSettle(tt)
			if pages := root.App().Pages(); len(pages) != 0 {
				t.Errorf("the pages are %+v, want none", pages)
			}
			if hasText(tt, "taken back") {
				t.Errorf("the frame says what the computer wrote, not the words of the phone; it shows %q", tt.Texts())
			}
			planSaysNo(t, tt, planNothingLeft[window.language])
		})
	}
}

// What the person is told of the commands that were left fits the narrowest window at the largest text, in either language: the bar is
// drawn whole, inside the window, with the lead of what it says in it, where it lists the commands that a plan is likely to leave, one of
// which is said in vfox's own words, and where it names four of nine and counts the rest, which is the most that it says
// (plan_undo_more_test.go). The census does not see a bar that rises out of the top of the window, so its place is held to as well. The
// texts of the page under the bar are what it covers, as a bar does, and are not held to.
func TestTheSnackThatSaysWhatWasNotUndoneFitsTheNarrowestWindowAtLargeText(t *testing.T) {
	chinese := phoneWindow{360, 780, 2, i18n.Chinese, false}
	for _, window := range censusWindows(narrowestWindow, chinese) {
		for _, n := range []int{4, 9} {
			t.Run(fmt.Sprintf("%s/%d", window.language, n), func(t *testing.T) {
				skips := planManySkips(n)
				f := availNewComputer(t)
				f.undoes(remote.PlanTasks{Tasks: []remote.Task{}, Undone: []int{1, 2, 3, 4, 5, 6, 7, 8, 9}, Skipped: skips})
				root, tt := planUndoWindow(t, f, window)
				want := planSkippedText(skips)
				availWaitText(t, tt, want)
				// The bar rises into its place on a spring, which is at rest within a second.
				tt.Advance(time.Second)
				size := ui.Rect{W: float32(window.width), H: float32(window.height)}
				box, ok := tt.Find(want)
				if !ok {
					t.Fatalf("the frame does not show %q; it shows %q", want, tt.Texts())
				}
				if box.X < 0 || box.Y < 0 || box.X+box.W > size.W || box.Y+box.H > size.H {
					t.Errorf("the text is %.1f by %.1f dp at %.1f,%.1f, which is not inside the window of %.0f by %.0f dp", box.W, box.H, box.X, box.Y, size.W, size.H)
				}
				census := kit.TakeCensus(nodes(root, tt), size, tt.Image())
				if census.Overflow {
					t.Errorf("something is drawn across an edge of the window: %q", census.Overflowing)
				}
				if len(census.Cut) > 0 {
					t.Errorf("a text is cut short: %q", census.Cut)
				}
				if len(census.Outside) > 0 {
					t.Errorf("texts are drawn beyond what they belong to: %q", census.Outside)
				}
			})
		}
	}
}

// A use that the computer leaves as it is because what it set was changed since is said in the words of the phone, in either language,
// and not in the English of the computer's message.
func TestTheUndoOfAPlanSaysThatAUseThatWasChangedSinceIsLeft(t *testing.T) {
	want := map[i18n.Language]string{
		i18n.English: "Not undone: vfox use --global nodejs@22: it was changed since",
		i18n.Chinese: "未撤销：vfox use --global nodejs@22：这期间它又被改过",
	}
	for _, window := range planUndoWindows {
		t.Run(string(window.language), func(t *testing.T) {
			f := availNewComputer(t)
			f.undoes(remote.PlanTasks{Tasks: []remote.Task{}, Undone: []int{3}, Skipped: []remote.PlanSkipped{
				{Task: 3, Line: "vfox use --global nodejs@22", Reason: remote.PlanSkipChanged, Message: "it was changed since"},
			}})
			_, tt := planUndoWindow(t, f, window)
			availWaitText(t, tt, want[window.language])
		})
	}
}

// Why a use that the computer could not check, and a version that a use may still point at, are left is said in the words of the
// phone, in either language, and not in those of the computer's message.
func TestTheUndoOfAPlanSaysThatAVersionThatIsStillInUseStays(t *testing.T) {
	want := map[i18n.Language]string{
		i18n.English: "Not undone: vfox use --global nodejs@22: it could not be checked, vfox install --yes nodejs@22: it is still in use",
		i18n.Chinese: "未撤销：vfox use --global nodejs@22：无法核对、vfox install --yes nodejs@22：它还在被使用",
	}
	for _, window := range planUndoWindows {
		t.Run(string(window.language), func(t *testing.T) {
			f := availNewComputer(t)
			f.undoes(remote.PlanTasks{Tasks: []remote.Task{}, Undone: []int{3, 2}, Skipped: []remote.PlanSkipped{
				{Task: 3, Line: "vfox use --global nodejs@22", Reason: "unread", Message: "the computer's words"},
				{Task: 2, Line: "vfox install --yes nodejs@22", Reason: "inUse", Message: "the computer's words"},
			}})
			_, tt := planUndoWindow(t, f, window)
			availWaitText(t, tt, want[window.language])
		})
	}
}
