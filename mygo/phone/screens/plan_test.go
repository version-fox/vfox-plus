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

// The plan on the phone: the entries that are typed or picked in the registry, the preview that the computer works out, applying
// it as one run, and what the census says of its two screens (docs/en/dev/ui-spec.md#plan-a-preview).

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// planOfTheComputer is what the computer says applying nodejs@22 and java@21 in a project would do: a plugin that is added, a
// version to install and one that is there, a version put in effect, and a program that runs first.
func planOfTheComputer() remote.Plan {
	return remote.Plan{
		Plugins:  []remote.PlanPlugin{{Name: "nodejs", Added: true, Known: true}, {Name: "java", Source: "https://github.com/version-fox/vfox-java", Known: true, Command: "vfox add java"}},
		Versions: []remote.PlanVersion{{Sdk: "nodejs", Version: "22", Command: "vfox install nodejs@22", UsedBy: []string{"/work/shop"}}, {Sdk: "java", Version: "21", Installed: true}},
		Uses: []remote.PlanUse{
			{Sdk: "nodejs", Version: "22", Scope: remote.PlanScopeGlobal, Was: "20", Command: "vfox use --global nodejs@22"},
			{Sdk: "java", Version: "21", Scope: remote.PlanScopeProject, Project: "/work/shop", Same: true, Command: "vfox use --project java@21"},
		},
		Env:       []remote.PlanEnv{{Sdk: "nodejs", Variable: "PATH"}, {Sdk: "java", Variable: "PATH"}, {Sdk: "java", Variable: "JAVA_HOME"}},
		Conflicts: []remote.PlanConflict{{Sdk: "nodejs", Kind: remote.PlanConflictSystem, Path: "/usr/bin/node"}},
		Problems:  []remote.PlanProblem{{Entry: remote.PlanEntry{Sdk: "nope"}, Unknown: true}},
		Commands:  []remote.PlanCommand{{Line: "vfox add java", Operation: "addPlugin"}, {Line: "vfox install nodejs@22", Operation: "install"}, {Line: "vfox use --global nodejs@22", Operation: "use"}},
	}
}

func TestThePlanEntriesAreReadAsOnTheDesktop(t *testing.T) {
	got := parsePlanLines("nodejs@22\n\n# no\njava@21, python  go@1.23\nmaven")
	want := []remote.PlanEntry{{Sdk: "nodejs", Version: "22"}, {Sdk: "java", Version: "21"}, {Sdk: "python"}, {Sdk: "go", Version: "1.23"}, {Sdk: "maven"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %+v, want %+v", got, want)
	}
	scoped := planScoped(parsePlanLines("nodejs@22 maven"), planUseProject+"/work/shop")
	if scoped[0].Scope != remote.PlanScopeProject || scoped[0].Project != "/work/shop" || scoped[1].Scope != "" {
		t.Errorf("scoped = %+v, want the version used in the project, and the plugin without one left", scoped)
	}
	if scoped = planScoped(parsePlanLines("nodejs@22"), planUseGlobal); scoped[0].Scope != remote.PlanScopeGlobal || scoped[0].Project != "" {
		t.Errorf("scoped = %+v, want the version used globally", scoped)
	}
}

func TestThePlanOfTheRegistryIsPreviewedAndAppliedAsOneRun(t *testing.T) {
	f := availNewComputer(t)
	f.inventory = pluginRegistry()
	f.plan = planOfTheComputer()
	f.run = remote.PlanRun{ID: "run-1", Plan: f.plan, Tasks: []remote.Task{{ID: 1, Status: remote.TaskQueued}, {ID: 2, Status: remote.TaskQueued}, {ID: 3, Status: remote.TaskQueued}}}
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	pluginOpenPage(t, root, tt)

	if err := tt.Click("Plan"); err != nil {
		t.Fatalf("Click(Plan): %v", err)
	}
	availWaitText(t, tt, "Preview a plan")
	tt.Type("nodejs@22")
	if err := tt.Click("Preview"); err != nil {
		t.Fatalf("Click(Preview): %v", err)
	}
	availWaitText(t, tt, "Commands")
	calls := availWaitCalls(t, tt, f)
	if got := calls[0]; got.Method != "POST" || got.Path != "/api/plan" || got.Body != `{"entries":[{"sdk":"nodejs","version":"22"}]}` {
		t.Errorf("the preview sent %+v", got)
	}
	for _, want := range []string{"nodejs is added; skipped", "Install nodejs@22 (asked for by shop)", "nodejs globally: 20 → 22", "java in shop: already 21", "nodejs: PATH", "java: PATH, JAVA_HOME", "nodejs is on the PATH at /usr/bin/node.", "nope: not in the registry", "vfox install nodejs@22"} {
		if !hasText(tt, want) {
			t.Errorf("the preview does not show %q; it shows %q", want, tt.Texts())
		}
	}
	if len(f.recorded()) != 1 {
		t.Errorf("the preview made %d changes, want only the question", len(f.recorded()))
	}
	availShot(t, tt, "plan-preview")

	// The button that applies grows in beside the others as the preview comes (pages.Crossfade): it is there to press once it has.
	tt.Advance(time.Second)
	if err := tt.Click("Apply"); err != nil {
		t.Fatalf("Click(Apply): %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(f.recorded()) < 2 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	calls = f.recorded()
	if len(calls) < 2 || calls[1].Path != "/api/plan/apply" || calls[1].Body != calls[0].Body {
		t.Fatalf("the calls are %+v, want the preview and the same entries applied", calls)
	}
	availWaitText(t, tt, "Queued 3 commands.")
}

// A version that the settings name already and that is not in effect, such as `22` in a project file or one that is not installed, is
// used by the plan: the preview says that it is used, and not that it changes into itself, as the desktop says it.
func TestThePlanPreviewSaysThatAVersionThatIsNotInEffectIsUsed(t *testing.T) {
	for _, c := range []struct {
		language i18n.Language
		line     string
		unwanted string
	}{
		{i18n.English, "nodejs in shop: use 22", "nodejs in shop: 22 → 22"},
		{i18n.Chinese, "nodejs 在 shop 中：使用 22", "nodejs 在 shop 中：22 → 22"},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			f := availNewComputer(t)
			f.inventory = pluginRegistry()
			f.plan = planOfTheComputer()
			f.plan.Uses = []remote.PlanUse{{Sdk: "nodejs", Version: "22", Scope: remote.PlanScopeProject, Project: "/work/shop", Was: "22", Command: "vfox use --project nodejs@22"}}
			root := availRoot(t, f)
			i18n.SetLanguage(c.language)
			tt := newTester(t, root, 480, 900)
			pluginOpenPage(t, root, tt)

			if err := tt.Click(i18n.Text("planOpen")); err != nil {
				t.Fatalf("Click(%q): %v; the frame shows %q", i18n.Text("planOpen"), err, tt.Texts())
			}
			availWaitText(t, tt, i18n.Text("planTitle"))
			tt.Type("nodejs@22")
			if err := tt.Click(i18n.Text("planPreview")); err != nil {
				t.Fatalf("Click(%q): %v; the frame shows %q", i18n.Text("planPreview"), err, tt.Texts())
			}
			availWaitText(t, tt, i18n.Text("planCommands"))
			if !hasText(tt, c.line) || hasText(tt, c.unwanted) {
				t.Errorf("the preview does not show %q; it shows %q", c.line, tt.Texts())
			}
		})
	}
}

// The preview of a plan names the projects that ask for a version joined as the list of the language is (listSeparator), as the desktop
// does: "shop, api" in English and "shop、api" in Chinese, where the comma of English would be out of place.
func TestThePlanPreviewNamesTheProjectsThatAskForAVersionAsTheListOfTheLanguageIs(t *testing.T) {
	for _, c := range []struct {
		language i18n.Language
		line     string
	}{
		{i18n.English, "Install nodejs@22 (asked for by shop, api)"},
		{i18n.Chinese, "安装 nodejs@22 （shop、api 需要）"},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			f := availNewComputer(t)
			f.inventory = pluginRegistry()
			f.plan = planOfTheComputer()
			f.plan.Versions[0].UsedBy = []string{"/work/shop", "/work/api"}
			root := availRoot(t, f)
			i18n.SetLanguage(c.language)
			tt := newTester(t, root, 480, 900)
			pluginOpenPage(t, root, tt)

			if err := tt.Click(i18n.Text("planOpen")); err != nil {
				t.Fatalf("Click(%q): %v; the frame shows %q", i18n.Text("planOpen"), err, tt.Texts())
			}
			availWaitText(t, tt, i18n.Text("planTitle"))
			tt.Type("nodejs@22")
			if err := tt.Click(i18n.Text("planPreview")); err != nil {
				t.Fatalf("Click(%q): %v; the frame shows %q", i18n.Text("planPreview"), err, tt.Texts())
			}
			availWaitText(t, tt, i18n.Text("planCommands"))
			if !hasText(tt, c.line) {
				t.Errorf("the preview does not show %q; it shows %q", c.line, tt.Texts())
			}
		})
	}
}

// planSetTasks replaces the tasks that the computer lists, as they change while the plan runs.
func (f *availComputer) planSetTasks(tasks ...remote.Task) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tasks = tasks
}

// planApplied opens the plan with rust in its field at the computer f, whose run is made of the tasks 1 and 2, previews it and
// applies it, and waits until the window keeps the run to say its end (announcePlans).
func planApplied(t *testing.T, f *availComputer) (*Root, *ui.Tester) {
	t.Helper()
	f.inventory = pluginRegistry()
	f.plan = planOfTheComputer()
	f.run = remote.PlanRun{ID: "run-1", Plan: f.plan, Tasks: []remote.Task{{ID: 1}, {ID: 2}}}
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	pluginOpenPage(t, root, tt)
	root.openPlan([]string{"rust"})
	availWaitText(t, tt, "Preview a plan")
	if err := tt.Click("Preview"); err != nil {
		t.Fatal(err)
	}
	availWaitText(t, tt, "Commands")
	// The button that applies grows in beside the others as the preview comes (pages.Crossfade): it is there to press once it has.
	tt.Advance(time.Second)
	if err := tt.Click("Apply"); err != nil {
		t.Fatal(err)
	}
	tsWaitUntil(t, tt, "the window to keep the run", func() bool { return len(root.planRuns) > 0 || planDoneShown(tt) })
	return root, tt
}

// planDoneShown reports whether a frame says that the commands of a plan are done.
func planDoneShown(tt *ui.Tester) bool {
	for _, text := range tt.Texts() {
		if strings.HasSuffix(text, "command done.") || strings.HasSuffix(text, "commands done.") {
			return true
		}
	}
	return false
}

// planWaitUndo waits for the computer to record the undo of the run, and returns what it was sent.
func planWaitUndo(t *testing.T, tt *ui.Tester, f *availComputer) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if calls := f.recorded(); len(calls) > 0 && strings.HasSuffix(calls[len(calls)-1].Path, "/api/plan/undo") {
			return calls[len(calls)-1].Body
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("the computer recorded %+v; want the undo of the run", f.recorded())
	return ""
}

func TestThePlanSaysWhatItDidOnceTheTasksEndAndTakesItBack(t *testing.T) {
	f := availNewComputer(t)
	f.tasks = []remote.Task{{ID: 1, Status: remote.TaskSucceeded}, {ID: 2, Status: remote.TaskFailed}, {ID: 5, Status: remote.TaskSucceeded}}
	_, tt := planApplied(t, f)
	// Of the run, one task succeeded: the one of another run does not count.
	availWaitText(t, tt, "1 command done.")
	if err := tt.Click("Undo"); err != nil {
		t.Fatal(err)
	}
	if got := planWaitUndo(t, tt, f); got != `{"id":"run-1"}` {
		t.Errorf("the undo sent %q", got)
	}
}

// The person who locks the phone while the plan installs, or goes to another app, is told when they come back: the app going
// to the background cancels what waits for the computer, so nothing may wait for the tasks.
func TestThePlanThatEndsWhileTheAppIsAwayIsSaidOnceWithItsUndoWhenItComesBack(t *testing.T) {
	f := availNewComputer(t)
	f.tasks = []remote.Task{{ID: 1, Status: remote.TaskRunning}, {ID: 2, Status: remote.TaskQueued}, {ID: 5, Status: remote.TaskSucceeded}}
	root, tt := planApplied(t, f)
	tsSettle(tt)
	if planDoneShown(tt) {
		t.Fatalf("the plan is said to be done while its tasks run; the frame shows %q", tt.Texts())
	}
	// The app goes to the background, which cancels the calls in flight, and its tasks end meanwhile.
	root.Service().Suspend()
	f.planSetTasks(remote.Task{ID: 1, Status: remote.TaskSucceeded}, remote.Task{ID: 2, Status: remote.TaskSucceeded}, remote.Task{ID: 5, Status: remote.TaskSucceeded})
	root.Service().Resume()
	tsWaitText(t, tt, "2 commands done.")
	if !tsHas(tt, "Undo") {
		t.Errorf("the plan that is done does not offer to take it back; the frame shows %q", tt.Texts())
	}
	if len(root.planRuns) != 0 {
		t.Errorf("the window still waits for the end of %+v, which it said", root.planRuns)
	}

	// Once: it goes with its time, and no look at the tasks says it again. The list that is read again has a task more, which
	// tells that it was read.
	tt.Advance(10 * time.Second)
	tt.Frame()
	f.planSetTasks(remote.Task{ID: 1, Status: remote.TaskSucceeded}, remote.Task{ID: 2, Status: remote.TaskSucceeded}, remote.Task{ID: 5, Status: remote.TaskSucceeded}, remote.Task{ID: 6, Status: remote.TaskSucceeded})
	root.Service().Refresh()
	tsWaitUntil(t, tt, "the window to read the tasks again", func() bool { return len(root.tasks.Peek().Tasks) == 4 })
	tsSettle(tt)
	if planDoneShown(tt) {
		t.Errorf("the end of the plan is said again; the frame shows %q", tt.Texts())
	}
}

// What the Undo of a plan that ended while the app was away sends is what the one of a plan that ended in front of the person does.
func TestTheUndoOfAPlanThatEndedWhileTheAppWasAwayTakesTheRunBack(t *testing.T) {
	f := availNewComputer(t)
	f.tasks = []remote.Task{{ID: 1, Status: remote.TaskRunning}, {ID: 2, Status: remote.TaskRunning}}
	root, tt := planApplied(t, f)
	root.Service().Suspend()
	f.planSetTasks(remote.Task{ID: 1, Status: remote.TaskSucceeded}, remote.Task{ID: 2, Status: remote.TaskFailed})
	root.Service().Resume()
	tsWaitText(t, tt, "1 command done.")
	if err := tt.Click("Undo"); err != nil {
		t.Fatal(err)
	}
	if got := planWaitUndo(t, tt, f); got != `{"id":"run-1"}` {
		t.Errorf("the undo sent %q", got)
	}
}

// A plan that none of whose tasks succeeded, as one that was cancelled, has nothing to take back, and says nothing.
func TestAPlanWhoseTasksDidNotSucceedSaysNothing(t *testing.T) {
	f := availNewComputer(t)
	f.tasks = []remote.Task{{ID: 1, Status: remote.TaskRunning}, {ID: 2, Status: remote.TaskQueued}}
	root, tt := planApplied(t, f)
	f.planSetTasks(remote.Task{ID: 1, Status: remote.TaskFailed}, remote.Task{ID: 2, Status: remote.TaskCancelled})
	root.Service().Refresh()
	tsWaitUntil(t, tt, "the window to stop waiting for the plan", func() bool { return len(root.planRuns) == 0 })
	tsSettle(tt)
	if planDoneShown(tt) {
		t.Errorf("a plan that did nothing is said to be done; the frame shows %q", tt.Texts())
	}
}

// The tasks of a plan are waited for as long as the list does not show them: it may have been read before they were queued.
func TestAPlanIsWaitedForWhileTheListDoesNotShowItsTasks(t *testing.T) {
	f := availNewComputer(t)
	f.tasks = []remote.Task{{ID: 5, Status: remote.TaskSucceeded}}
	root, tt := planApplied(t, f)
	root.Service().Refresh()
	tsSettle(tt)
	if len(root.planRuns) != 1 || planDoneShown(tt) {
		t.Fatalf("the window does not wait for the tasks that the list does not show: %+v, the frame shows %q", root.planRuns, tt.Texts())
	}
	f.planSetTasks(remote.Task{ID: 1, Status: remote.TaskSucceeded}, remote.Task{ID: 2, Status: remote.TaskSucceeded}, remote.Task{ID: 5, Status: remote.TaskSucceeded})
	root.Service().Refresh()
	tsWaitText(t, tt, "2 commands done.")
}

// The plan of an environment is not said in another, whose Undo the computer would refuse, and nor is it of another computer.
func TestThePlanOfAnotherPlaceIsNotSaid(t *testing.T) {
	f := availNewComputer(t)
	f.tasks = []remote.Task{{ID: 1, Status: remote.TaskRunning}, {ID: 2, Status: remote.TaskRunning}}
	root, tt := planApplied(t, f)
	root.Service().SelectEnvironment("other")
	f.planSetTasks(remote.Task{ID: 1, Status: remote.TaskSucceeded}, remote.Task{ID: 2, Status: remote.TaskSucceeded})
	root.Service().Refresh()
	tsWaitUntil(t, tt, "the window to forget the plan", func() bool { return len(root.planRuns) == 0 })
	tsWaitUntil(t, tt, "the window to read the tasks that ended", func() bool {
		tasks := root.tasks.Peek().Tasks
		return len(tasks) == 2 && tasks[0].Status == remote.TaskSucceeded && tasks[1].Status == remote.TaskSucceeded
	})
	tsSettle(tt)
	if planDoneShown(tt) {
		t.Errorf("the plan of another environment is said to be done; the frame shows %q", tt.Texts())
	}
}

// The run is kept for the place that it was applied at, and only there; the plan and the plugins that the registry picked for it
// are forgotten as the phone shows another environment or another computer.
func TestWhatThePlanHoldsIsForgottenWhereThePhoneShowsAnotherPlace(t *testing.T) {
	here := app.Place{Computer: 1, Environment: "local"}
	for name, there := range map[string]app.Place{
		"another environment": {Computer: 1, Environment: "docker"},
		"another computer":    {Computer: 2, Environment: "local"},
	} {
		t.Run(name, func(t *testing.T) {
			root := newRoot(t)
			root.planPlace = here
			root.planPicked.Set("rust nodejs")
			root.planRuns = []planRun{{place: here, id: "run-1", tasks: []app.TaskIdentity{app.IdentityOf(remote.Task{ID: 1})}}}
			root.followPlanPlace(here)
			if got := root.planPicked.Peek(); got != "rust nodejs" || len(root.planRuns) != 1 {
				t.Fatalf("the plan forgot %q and %+v where the phone shows the same place", got, root.planRuns)
			}
			root.followPlanPlace(there)
			if got := root.planPicked.Peek(); got != "" || len(root.planRuns) != 0 {
				t.Errorf("the plan keeps %q and %+v where the phone shows %+v", got, root.planRuns, there)
			}
		})
	}
}

// The plugins that the registry of an environment picked are not the plan of the next one, which would preview and apply them there.
func TestThePluginsPickedInOneEnvironmentAreNotInTheFieldOfThePlanOfAnother(t *testing.T) {
	f := availNewComputer(t)
	f.inventory = pluginRegistry()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	pluginOpenPage(t, root, tt)
	if err := tt.Click("Add to plan rust"); err != nil {
		t.Fatalf("Click(Add to plan rust): %v", err)
	}
	settle(tt)
	if !hasText(tt, "Plan (1)") {
		t.Fatalf("the button does not count the plugin that is picked; it shows %q", tt.Texts())
	}
	root.Service().SelectEnvironment("other")
	settle(tt)
	if got := root.planPicked.Peek(); got != "" {
		t.Errorf("picked = %q in another environment, want none", got)
	}
	if hasText(tt, "Plan (1)") {
		t.Errorf("the button counts the plugin that was picked in another environment; it shows %q", tt.Texts())
	}
}

func TestThePluginsPickedInTheRegistryAreInTheFieldOfThePlan(t *testing.T) {
	f := availNewComputer(t)
	f.inventory = pluginRegistry()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	pluginOpenPage(t, root, tt)
	if !hasText(tt, "Plan") {
		t.Fatalf("the registry has no Plan; it shows %q", tt.Texts())
	}
	if err := tt.Click("Add to plan rust"); err != nil {
		t.Fatalf("Click(Add to plan rust): %v", err)
	}
	settle(tt)
	if !hasText(tt, "Plan (1)") {
		t.Errorf("the button does not count the plugin that is picked; it shows %q", tt.Texts())
	}
	if got := root.planPicked.Peek(); got != "rust" {
		t.Errorf("picked = %q, want rust", got)
	}
	if err := tt.Click("Remove from plan rust"); err != nil {
		t.Fatalf("Click(Remove from plan rust): %v", err)
	}
	if got := root.planPicked.Peek(); got != "" {
		t.Errorf("picked = %q, want none", got)
	}
}

func TestTheCommandPaletteOffersThePlan(t *testing.T) {
	f := availNewComputer(t)
	f.inventory = pluginRegistry()
	f.inventory.Vfox = remote.VfoxStatus{Availability: remote.AvailabilityReady, Version: "1.1.0"}
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	settle(tt)
	for _, entry := range root.paletteEntries(root.service.Place(), "") {
		if entry.ID == "plan" {
			return
		}
	}
	t.Error("the palette does not offer to preview a plan")
}

// The two screens of the plan are within the budgets of the design system
// (docs/en/dev/design-system.md#budgets).
func TestThePlanIsWithinTheBudgetsOfTheCensus(t *testing.T) {
	for _, window := range censusWindows(phoneWindows...) {
		t.Run(window.String(), func(t *testing.T) {
			f := availNewComputer(t)
			f.inventory = pluginRegistry()
			f.plan = planOfTheComputer()
			root := availRoot(t, f)
			i18n.SetLanguage(window.language)
			tt := newTesterWith(t, root, float32(window.width), float32(window.height), ui.TesterOptions{
				Preferences: ui.Preferences{TextScale: window.scale, ReduceMotion: true}, Dark: window.dark,
			})
			settle(tt)
			root.openPlan([]string{"nodejs@22", "java@21"})
			settle(tt)
			takePhoneCensus(t, root, tt, window, "plan")
			press(t, root, tt, "", i18n.Text("planPreview"))
			pairWaitUntil(t, tt, "the preview", func() bool { return countText(root, tt, i18n.Text("planCommands")) > 0 })
			takePhoneCensus(t, root, tt, window, "plan-preview")
		})
	}
}
