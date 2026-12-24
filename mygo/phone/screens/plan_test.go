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

func TestThePlanSaysWhatItDidOnceTheTasksEndAndTakesItBack(t *testing.T) {
	planPoll = 10 * time.Millisecond
	t.Cleanup(func() { planPoll = 2 * time.Second })
	f := availNewComputer(t)
	f.inventory = pluginRegistry()
	f.plan = planOfTheComputer()
	f.run = remote.PlanRun{ID: "run-1", Plan: f.plan, Tasks: []remote.Task{{ID: 1}, {ID: 2}}}
	f.tasks = []remote.Task{{ID: 1, Status: remote.TaskSucceeded}, {ID: 2, Status: remote.TaskFailed}, {ID: 5, Status: remote.TaskSucceeded}}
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
	// Of the run, one task succeeded: the one of another run does not count.
	availWaitText(t, tt, "1 command done.")
	if err := tt.Click("Undo"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if calls := f.recorded(); len(calls) > 0 && strings.HasSuffix(calls[len(calls)-1].Path, "/api/plan/undo") {
			if calls[len(calls)-1].Body != `{"id":"run-1"}` {
				t.Errorf("the undo sent %q", calls[len(calls)-1].Body)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("the computer recorded %+v; want the undo of the run", f.recorded())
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
