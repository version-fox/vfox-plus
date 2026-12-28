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

// The computer waits for what vfox says before it works a plan out, and answers the preview and the apply of a plan with 502 where vfox
// cannot say what is installed and with 504 where it does not answer in time (docs/en/dev/remote-protocol.md, "Plan"). The phone says
// either in words, in the dialog where the person can ask again with what they typed, and where the dialog has closed, as the failure
// of any call is said; it shows no JSON, leaves nothing spinning, and the next preview and apply go through.

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// planRefusals are the answers of a computer whose vfox does not answer, as the computer writes them (mygo/pair/refusal.go), with what
// the person is told of each, in each language: the words of the phone for the code that it knows, with the values that the answer
// gives, and the words of the computer, which are English, for an answer that has no code.
var planRefusals = []struct {
	name             string
	status           int
	body             string
	english, chinese string
}{
	{
		"vfox does not answer in time", 504, `{"error":"vfox did not answer in time.","code":"timeout"}`,
		"The computer did not answer in time. If you asked for a change, it may still happen.", "电脑没有及时响应。如果你要求的是修改，它可能仍会执行。",
	},
	{
		"vfox cannot say what is installed there", 502,
		`{"error":"The environment cannot be reached: connection refused","code":"environmentUnreachable","params":{"reason":"connection refused"}}`,
		"The environment cannot be reached: connection refused", "无法连接该环境：connection refused",
	},
	{
		"vfox fails with no code of its own", 502, `{"error":"vfox failed to list the installed versions."}`,
		"vfox failed to list the installed versions.", "vfox failed to list the installed versions.",
	},
}

// said is what the person is told of the refusal in language.
func planRefusalSaid(refusal int, language i18n.Language) string {
	if language == i18n.Chinese {
		return planRefusals[refusal].chinese
	}
	return planRefusals[refusal].english
}

// planDialogWindow is the window of a phone paired with the computer f, in language, whose dialog of the plan is open over the registry
// with rust in its field. The computer answers a preview with the plan of planOfTheComputer, and an apply with a run of two tasks, unless a
// test has it refuse.
func planDialogWindow(t *testing.T, f *availComputer, language i18n.Language) (*Root, *ui.Tester) {
	t.Helper()
	f.inventory = pluginRegistry()
	f.plan = planOfTheComputer()
	f.run = remote.PlanRun{ID: "run-1", Plan: f.plan, Tasks: []remote.Task{{ID: 1}, {ID: 2}}}
	root := availRoot(t, f)
	i18n.SetLanguage(language)
	tt := newTester(t, root, 480, 900)
	pluginOpenPage(t, root, tt)
	root.openPlan([]string{"rust"})
	availWaitText(t, tt, i18n.Text("planTitle"))
	return root, tt
}

// planNothingSpins fails where something of the frame is a spinner, which a call that ended leaves none of.
func planNothingSpins(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if _, spins := tt.AccessByRole(ui.RoleProgress, ""); spins {
		t.Errorf("something still spins; the frame shows %q", tt.Texts())
	}
}

// A preview that the computer cannot answer is said in the dialog, in words and in the language of the phone, under the field that holds
// what the person typed: the dialog stays at its first step with the button that previews pressable again, there is no plan to apply,
// and the same entries are asked again and go through.
func TestAPreviewThatTheComputerCannotAnswerIsSaidInWordsAndCanBeAskedAgain(t *testing.T) {
	for i, refusal := range planRefusals {
		for _, language := range []i18n.Language{i18n.English, i18n.Chinese} {
			t.Run(refusal.name+"/"+string(language), func(t *testing.T) {
				f := availNewComputer(t)
				f.refuse("POST", "/api/plan", refusal.status, refusal.body)
				_, tt := planDialogWindow(t, f, language)
				preview, apply := i18n.Text("planPreview"), i18n.Text("planApply")
				if err := tt.Click(preview); err != nil {
					t.Fatalf("Click(%s): %v", preview, err)
				}
				availWaitText(t, tt, planRefusalSaid(i, language))
				planSaysNo(t, tt)
				planNothingSpins(t, tt)
				if info, ok := tt.AccessByRole(ui.RoleButton, preview); !ok || info.Disabled {
					t.Errorf("the button that previews cannot be pressed again: %+v, found %v", info, ok)
				}
				if _, ok := tt.AccessByRole(ui.RoleButton, apply); ok {
					t.Errorf("the dialog offers to apply a plan that was not made; the frame shows %q", tt.Texts())
				}
				if hasText(tt, i18n.Text("planCommands")) {
					t.Errorf("the dialog shows the commands of a plan that was not made; the frame shows %q", tt.Texts())
				}

				// The computer answers once vfox does, and the same entries go through, the dialog having kept them.
				f.accept("POST", "/api/plan")
				if err := tt.Click(preview); err != nil {
					t.Fatalf("Click(%s) again: %v", preview, err)
				}
				availWaitText(t, tt, i18n.Text("planCommands"))
				if calls := f.recorded(); len(calls) != 2 || calls[1].Path != "/api/plan" || calls[1].Body != calls[0].Body || calls[0].Body != `{"entries":[{"sdk":"rust"}]}` {
					t.Errorf("the computer was asked %+v, want the same entries twice", calls)
				}
				// The button that applies grows in beside the others as the preview comes (pages.Crossfade): it is there to press once it has.
				tt.Advance(time.Second)
				if info, ok := tt.AccessByRole(ui.RoleButton, apply); !ok || info.Disabled {
					t.Errorf("the plan cannot be applied: %+v, found %v; the frame shows %q", info, ok, tt.Texts())
				}
				if hasText(tt, planRefusalSaid(i, language)) {
					t.Errorf("the dialog still says that the preview failed; the frame shows %q", tt.Texts())
				}
				planNothingSpins(t, tt)
			})
		}
	}
}

// An apply that the computer cannot answer is said in words, in the language of the phone, as the failure of any call is, though the
// dialog is gone: no run is kept to say the end of, the page of the tasks does not open, nothing says that commands were queued, and
// nothing spins; and the next apply, of a plan that is previewed again, queues its commands as it would have.
func TestAnApplyThatTheComputerCannotAnswerIsSaidInWordsAndTheNextOneGoesThrough(t *testing.T) {
	for i, refusal := range planRefusals {
		for _, language := range []i18n.Language{i18n.English, i18n.Chinese} {
			t.Run(refusal.name+"/"+string(language), func(t *testing.T) {
				f := availNewComputer(t)
				root, tt := planDialogWindow(t, f, language)
				preview, apply := i18n.Text("planPreview"), i18n.Text("planApply")
				queued := i18n.Text("planQueued", "count", 2)
				if err := tt.Click(preview); err != nil {
					t.Fatalf("Click(%s): %v", preview, err)
				}
				availWaitText(t, tt, i18n.Text("planCommands"))
				// The button that applies grows in beside the others as the preview comes (pages.Crossfade): it is there to press once it has.
				tt.Advance(time.Second)
				f.refuse("POST", "/api/plan/apply", refusal.status, refusal.body)
				pages := root.App().Pages()
				if err := tt.Click(apply); err != nil {
					t.Fatalf("Click(%s): %v", apply, err)
				}
				availWaitText(t, tt, planRefusalSaid(i, language))
				tsSettle(tt)
				planSaysNo(t, tt, queued)
				planNothingSpins(t, tt)
				if len(root.planRuns) != 0 {
					t.Errorf("the window waits for the end of %+v, which was not queued", root.planRuns)
				}
				if got := root.App().Pages(); len(got) != len(pages) {
					t.Errorf("the pages are %+v, want %+v: no tasks were queued to show", got, pages)
				}
				if calls := f.recorded(); len(calls) != 2 || calls[0].Path != "/api/plan" || calls[1].Path != "/api/plan/apply" {
					t.Errorf("the computer was asked %+v, want the preview and one apply", calls)
				}

				// The computer answers once vfox does: the plan is opened again, previewed, and applied.
				f.accept("POST", "/api/plan/apply")
				root.openPlan([]string{"rust"})
				availWaitText(t, tt, i18n.Text("planTitle"))
				if err := tt.Click(preview); err != nil {
					t.Fatalf("Click(%s) again: %v", preview, err)
				}
				availWaitText(t, tt, i18n.Text("planCommands"))
				tt.Advance(time.Second)
				if err := tt.Click(apply); err != nil {
					t.Fatalf("Click(%s) again: %v", apply, err)
				}
				availWaitText(t, tt, queued)
				tsWaitUntil(t, tt, "the window to keep the run", func() bool { return len(root.planRuns) == 1 })
				planNothingSpins(t, tt)
			})
		}
	}
}
