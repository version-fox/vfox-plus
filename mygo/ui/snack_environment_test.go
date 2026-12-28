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
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// snackElsewhere is the distribution that the pages of these tests show besides the environment of the computer.
const snackElsewhere = "wsl:Ubuntu"

// snackApp is the application with the environment of the computer, whose vfox here plays, and a distribution, whose vfox there
// plays.
func snackApp(t *testing.T, here, there *testsupport.FakeProcessRunner) *testApp {
	t.Helper()
	ubuntu := testsupport.NewFakeEnvironment(env.Info{ID: snackElsewhere, Kind: env.KindWSL, Name: "Ubuntu", Running: true}, there, t.TempDir())
	ta := newTestAppOn(t, "linux", here, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()), ubuntu)
	ta.start()
	<-ta.app.workspace.Discover()
	ta.settle()
	return ta
}

// switchTo shows the pages of the environment of id without waiting for its vfox, as the snack bars go by their time.
func (ta *testApp) switchTo(id string) {
	ta.t.Helper()
	ta.app.selectEnvironment(id)
	ta.frame()
}

// pressBeside presses the button named action of the snack bar that says text, as undoBeside does.
func (ta *testApp) pressBeside(text, action string) {
	ta.t.Helper()
	middle := func(n *kit.Node) float32 { return n.Rect.Y + n.Rect.H/2 }
	apart := func(n, other *kit.Node) float32 { return max(middle(n)-middle(other), middle(other)-middle(n)) }
	if !ta.press(func(nodes []*kit.Node) (*kit.Node, bool) {
		var said, best *kit.Node
		for _, n := range nodes {
			if n.Role == kit.RoleText && n.Text == text {
				said = n
			}
		}
		if said == nil {
			return nil, false
		}
		for _, n := range nodes {
			if n.Role == kit.RoleButton && n.Name == action && (best == nil || apart(n, said) < apart(best, said)) {
				best = n
			}
		}
		return best, best != nil
	}) {
		ta.t.Fatalf("no snack bar says %q with the button %q: %q", text, action, ta.texts())
	}
	ta.settle()
}

// snackGroup makes the projects named in the folders of the environment of model, and the group web of them.
func snackGroup(t *testing.T, model *state.EnvModel, names []string, members ...string) map[string]string {
	t.Helper()
	folders := map[string]string{}
	for _, name := range names {
		folders[name] = namedProject(t, name, "")
		if _, err := model.Projects.Add(folders[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := model.CreateGroup("web"); err != nil {
		t.Fatal(err)
	}
	for _, member := range members {
		if _, err := model.AddToGroup("web", folders[member]); err != nil {
			t.Fatal(err)
		}
	}
	return folders
}

// registryConfig is a vfox whose plugin registry is set, and can be reset and set again.
func registryConfig() *testsupport.FakeProcessRunner {
	list := testsupport.FixtureOutput("config-list", 0)
	list.Stdout = strings.Replace(list.Stdout, "registry.address = ", "registry.address = https://plugins.example", 1)
	return testsupport.FixtureRunner().On("config --list", list).
		On("config --unset registry.address", core.ProcessOutput{}).
		On("config registry.address https://plugins.example", core.ProcessOutput{})
}

// What offers to undo or cancel something of one environment stays as the pages show another one, and says then which one it is
// of before its words; the name goes as they show that one again, and the button does what it does there, whichever they show.
func TestAnUndoOfAnotherEnvironmentIsNamedAfterItAndGoesThere(t *testing.T) {
	// offer is what an action of the environment of local offers to take back: the words and the button of its snack bar, and the
	// check of what pressing the button did.
	type offer struct {
		said, action string
		check        func()
	}
	cases := []struct {
		name string
		here func() *testsupport.FakeProcessRunner
		// holds is a command of here that waits until the case ends, behind which what the case queues waits.
		holds string
		act   func(t *testing.T, ta *testApp, local *state.EnvModel) offer
	}{
		{"a global version given up", func() *testsupport.FakeProcessRunner {
			var current atomic.Value
			return globalMaven(&current).On("use --global maven@3.9.16", core.ProcessOutput{})
		}, "", func(_ *testing.T, ta *testApp, _ *state.EnvModel) offer {
			ta.stopUsingMaven()
			return offer{"maven has no global version now", "Undo", func() {
				ta.until("the version again", func() bool { return len(ta.runner.Calls("use --global maven@3.9.16")) == 1 })
			}}
		}},
		{"a project that left its group", projectRunner, "",
			func(t *testing.T, ta *testApp, local *state.EnvModel) offer {
				folders := snackGroup(t, local, []string{"alpha"}, "alpha")
				ta.app.leaveGroup(local, folders["alpha"])
				return offer{"alpha left web.", "Undo", func() {
					ta.until("the project back in the group", func() bool { return groupHolding(local, folders["alpha"]) == "web" })
				}}
			}},
		{"a project that joined a group", projectRunner, "",
			func(t *testing.T, ta *testApp, local *state.EnvModel) offer {
				folders := snackGroup(t, local, []string{"alpha"})
				ta.app.joinGroup(local, "web", folders["alpha"])
				return offer{"alpha joined web.", "Undo", func() {
					ta.until("the project out of the group", func() bool { return groupHolding(local, folders["alpha"]) == "" })
				}}
			}},
		{"a group that was deleted", projectRunner, "",
			func(t *testing.T, ta *testApp, local *state.EnvModel) offer {
				snackGroup(t, local, []string{"alpha"}, "alpha")
				ta.app.deleteGroup(local, "web")
				return offer{"Deleted group web.", "Undo", func() {
					ta.until("the group back", func() bool { _, ok := local.GroupNamed("web"); return ok })
				}}
			}},
		{"a version that is being used in a group", projectRunner, "use --global maven@3.9.16",
			func(t *testing.T, ta *testApp, local *state.EnvModel) offer {
				snackGroup(t, local, []string{"alpha", "beta"}, "alpha", "beta")
				ta.queueFirst(local)
				ta.app.useInGroup(local, "web", "nodejs", "22.21.0")
				return offer{"Using nodejs@22.21.0 in 2 projects.", "Cancel", func() {
					ta.until("the tasks that wait to be cancelled", func() bool { return cancelled(local) == 2 })
				}}
			}},
		{"a version that was used in a group", func() *testsupport.FakeProcessRunner {
			return projectRunner().PlayProjectCurrent(projectCurrent, nil).PlayProjectUse("nodejs", map[string]string{"22.21.0": "22.21.0"})
		}, "", func(t *testing.T, ta *testApp, local *state.EnvModel) offer {
			folders := snackGroup(t, local, []string{"alpha"}, "alpha")
			ta.app.useInGroup(local, "web", "nodejs", "22.21.0")
			return offer{"nodejs@22.21.0 is used in 1 project.", "Undo", func() {
				ta.until("the use to be taken back", func() bool { return len(ta.runner.Calls("unuse --project nodejs")) == 1 })
				if calls := ta.runner.Calls("unuse --project nodejs"); calls[0].WorkingDirectory != folders["alpha"] {
					t.Errorf("the use is taken back in %q, and was made in %q", calls[0].WorkingDirectory, folders["alpha"])
				}
			}}
		}},
		{"a plan that is queued", projectRunner, "use --global maven@3.9.16",
			func(_ *testing.T, ta *testApp, local *state.EnvModel) offer {
				ta.queueFirst(local)
				ta.app.applyPlan(local, snackPlan(local))
				return offer{"Queued 1 command.", "Cancel", func() {
					ta.until("the task that waits to be cancelled", func() bool { return cancelled(local) == 1 })
				}}
			}},
		{"a plan that is done", func() *testsupport.FakeProcessRunner {
			// The undo puts back what the use found before it ran, so the current version moves only with the use.
			var used atomic.Bool
			return projectRunner().On("use --global nodejs@22.21.0", core.ProcessOutput{}).
				OnDynamic("use --global nodejs@24.11.1", func() core.ProcessOutput {
					used.Store(true)
					return core.ProcessOutput{}
				}).
				OnDynamic("current", func() core.ProcessOutput {
					if used.Load() {
						return core.ProcessOutput{Stdout: "nodejs -> 24.11.1\n"}
					}
					return core.ProcessOutput{Stdout: "nodejs -> 22.21.0\n"}
				})
		}, "", func(_ *testing.T, ta *testApp, local *state.EnvModel) offer {
			ta.app.applyPlan(local, snackPlan(local))
			return offer{"1 command done.", "Undo", func() {
				ta.until("the version that was in use again", func() bool { return len(ta.runner.Calls("use --global nodejs@22.21.0")) == 1 })
			}}
		}},
		{"notices marked as read", testsupport.OfficialRunner, "",
			func(t *testing.T, ta *testApp, local *state.EnvModel) offer {
				ta.until("the notices", func() bool { return local.Notices.Snapshot().Unread > 0 })
				unread := local.Notices.Snapshot().Unread
				ta.app.markEvery(local)
				return offer{pages.Marked(ta.app.T, true, unread), "Undo", func() {
					ta.until("the notices unread again", func() bool { return local.Notices.Snapshot().Unread == unread })
				}}
			}},
		{"a finding ignored", testsupport.SystemRunner, "",
			func(t *testing.T, ta *testApp, local *state.EnvModel) offer {
				finding := snackFinding(ta, local)
				ta.app.ignoreFinding(local, finding)
				return offer{"Ignored: java@11-system lost its folder", "Undo", func() {
					ta.until("the finding to be back", func() bool { return len(local.IgnoreRules()) == 0 })
				}}
			}},
		{"a setting reset", registryConfig, "",
			func(_ *testing.T, ta *testApp, local *state.EnvModel) offer {
				ta.app.resetConfig(local, "registry.address", "https://plugins.example", nil)
				return offer{"registry.address is back to its default", "Undo", func() {
					ta.until("the value back", func() bool { return len(ta.runner.Calls("config registry.address https://plugins.example")) == 1 })
				}}
			}},
		{"a project removed", projectRunner, "",
			func(t *testing.T, ta *testApp, local *state.EnvModel) offer {
				folder := namedProject(t, "alpha", "")
				if _, err := local.Projects.Add(folder); err != nil {
					t.Fatal(err)
				}
				ta.app.removeProject(local, state.ProjectRef{Path: folder})
				return offer{"Removed alpha", "Undo", func() {
					ta.until("the project back in the list", func() bool { return len(local.Projects.List()) == 1 })
				}}
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			here, there := c.here(), testsupport.FixtureRunner()
			respond, release := held(t, nil)
			if c.holds != "" {
				here.OnDynamic(c.holds, respond)
			}
			ta := snackApp(t, here, there)
			// What waits for the case to end is let go before the window closes, which waits for it.
			defer release()
			local := ta.app.model()
			offered := c.act(t, ta, local)
			ta.until("what is said", func() bool { return ta.text(offered.said) })
			named := "This computer: " + offered.said
			ta.switchTo(snackElsewhere)
			if !ta.text(named) || ta.text(offered.said) {
				t.Errorf("on the pages of another environment the snack bar says %q, want %q", ta.texts(), named)
			}
			ta.switchTo(env.LocalID)
			if !ta.text(offered.said) || ta.text(named) {
				t.Errorf("back on the pages of the environment of the change the snack bar says %q, want %q", ta.texts(), offered.said)
			}
			ta.switchTo(snackElsewhere)
			ta.pressBeside(named, offered.action)
			offered.check()
			for _, write := range []string{"use", "unuse", "config registry.address", "config --unset"} {
				if calls := there.Calls(write); len(calls) != 0 {
					t.Errorf("the button writes in the environment that the pages show: %v", calls)
				}
			}
		})
	}
}

// queueFirst queues a task of the environment of model, which the tasks queued after it wait for.
func (ta *testApp) queueFirst(model *state.EnvModel) {
	ta.t.Helper()
	command, err := model.Cli.Use("maven", "3.9.16", core.UseScopeGlobal, "")
	if err != nil {
		ta.t.Fatal(err)
	}
	model.Run(command)
}

// cancelled is how many tasks of the environment of model were cancelled.
func cancelled(model *state.EnvModel) int {
	count := 0
	for _, task := range model.Tasks.Tasks() {
		if task.Status() == state.TaskCancelled {
			count++
		}
	}
	return count
}

// snackPlan is a plan that uses nodejs 24.11.1 everywhere in the environment of model, where 22.21.0 is in use.
func snackPlan(model *state.EnvModel) state.Plan {
	return state.ComputePlan(state.PlanInput{
		Cli:            model.Cli,
		Installed:      []core.InstalledSdk{{Name: "nodejs", Versions: []string{"24.11.1", "22.21.0"}, Current: "22.21.0", HasCurrent: true}},
		InstalledKnown: true,
	}, []state.PlanEntry{{Sdk: "nodejs", Version: "24.11.1", Scope: core.UseScopeGlobal}})
}

// snackFinding is the finding of the environment of model that says that java lost the folder of a version.
func snackFinding(ta *testApp, model *state.EnvModel) vfox.DoctorFinding {
	ta.t.Helper()
	var finding vfox.DoctorFinding
	ta.until("the report", func() bool {
		report, _ := model.Health()
		at := slices.IndexFunc(report.Findings, func(f vfox.DoctorFinding) bool { return strings.Contains(f.Message, "11-system") })
		if at >= 0 {
			finding = report.Findings[at]
		}
		return at >= 0
	})
	return finding
}

// A snack bar that comes while the pages show another environment says which one it is of as it comes, to a screen reader too.
func TestAnUndoThatComesOnAnotherEnvironmentSaysWhichOneItIsOf(t *testing.T) {
	var current atomic.Value
	respond, release := held(t, func() { current.Store("nodejs -> 24.11.1\n") })
	here := globalMaven(&current).OnDynamic("unuse --global maven", respond)
	ta := snackApp(t, here, testsupport.FixtureRunner())
	ta.openPlugin("maven")
	ta.until("the versions", func() bool { return ta.text("3.9.16") })
	ta.button("More actions for 3.9.16")
	ta.click(kit.RoleMenuItem, "Stop using")
	ta.until("the command to run", func() bool { return len(here.Calls("unuse --global maven")) == 1 })
	ta.tester.UseScreenReader()
	ta.switchTo(snackElsewhere)
	release()
	const named = "This computer: maven has no global version now"
	ta.until("what is said", func() bool { return ta.text(named) })
	if told := ta.tester.Announcements(); !slices.Contains(told, named) {
		t.Errorf("a screen reader was told %q, want %q among it", told, named)
	}
	ta.switchTo(env.LocalID)
	ta.until("no name back there", func() bool { return ta.text("maven has no global version now") })
}

// What is said of an Undo that left something as it was names the environment while the pages show another one, as they come
// and go.
func TestWhatAnUndoLeftIsNamedWhileAnotherEnvironmentShows(t *testing.T) {
	var current atomic.Value
	ta := snackApp(t, globalMaven(&current), testsupport.FixtureRunner())
	ta.stopUsingMaven()
	current.Store("maven -> 3.8.9\nnodejs -> 24.11.1\n")
	ta.button("Undo")
	const said = "Global version of maven · Not undone: it was changed since"
	ta.until("why not", func() bool { return ta.text(said) })
	ta.switchTo(snackElsewhere)
	if !ta.text("This computer: " + said) {
		t.Errorf("on the pages of another environment it says %q", ta.texts())
	}
	ta.switchTo(env.LocalID)
	if !ta.text(said) || ta.text("This computer: "+said) {
		t.Errorf("back there it says %q", ta.texts())
	}
}

// What one environment offers to take back is not taken away by the same of another: the marks of the notices, the reset of a
// setting and the findings that are ignored are of their environment each.
func TestTheUndosOfTwoEnvironmentsStayBothAndGoEachWhereTheyAre(t *testing.T) {
	t.Run("notices marked as read", func(t *testing.T) {
		ta := snackApp(t, testsupport.OfficialRunner(), testsupport.OfficialRunner())
		local := ta.app.model()
		unread := func(model *state.EnvModel) int { return model.Notices.Snapshot().Unread }
		markOne := func(model *state.EnvModel) {
			ta.app.markNotices(model, markRead, model.Notices.Snapshot().Of(notice.StateNew)[0].ID)
		}
		ta.show(snackElsewhere)
		other := ta.app.model()
		ta.until("the notices", func() bool { return unread(local) > 0 && unread(other) > 0 })
		ta.show(env.LocalID)
		markOne(local)
		left := unread(local)
		ta.switchTo(snackElsewhere)
		markOne(other)
		otherLeft := unread(other)
		one := pages.Marked(ta.app.T, true, 1)
		ta.until("both", func() bool { return ta.text(one) && ta.text("This computer: "+one) })
		ta.pressBeside("This computer: "+one, "Undo")
		ta.until("the notice unread again", func() bool { return unread(local) == left+1 })
		ta.pressBeside(one, "Undo")
		ta.until("the notice of the distribution unread again", func() bool { return unread(other) == otherLeft+1 })
	})

	t.Run("a setting reset", func(t *testing.T) {
		ta := snackApp(t, registryConfig(), registryConfig())
		local := ta.app.model()
		ta.app.resetConfig(local, "registry.address", "https://plugins.example", nil)
		const said = "registry.address is back to its default"
		ta.until("what is said", func() bool { return ta.text(said) })
		ta.switchTo(snackElsewhere)
		other := ta.app.model()
		ta.app.resetConfig(other, "registry.address", "https://plugins.example", nil)
		ta.until("both", func() bool { return ta.text(said) && ta.text("This computer: "+said) })
	})

	t.Run("a finding ignored", func(t *testing.T) {
		ta := snackApp(t, testsupport.SystemRunner(), testsupport.SystemRunner())
		local := ta.app.model()
		ta.show(snackElsewhere)
		other := ta.app.model()
		here, finding := snackFinding(ta, local), snackFinding(ta, other)
		ta.show(env.LocalID)
		ta.app.ignoreFinding(local, here)
		ta.switchTo(snackElsewhere)
		ta.app.ignoreFinding(other, finding)
		const said = "Ignored: java@11-system lost its folder"
		ta.until("both", func() bool { return ta.text(said) && ta.text("This computer: "+said) })
		// Taking back the one of the distribution takes its own snack bar away, and leaves that of the computer.
		ta.app.stopIgnoring(other, finding)
		ta.settle()
		if ta.text(said) || !ta.text("This computer: "+said) {
			t.Errorf("after the finding of the distribution is shown again, the snack bars say %q", ta.texts())
		}
	})
}

// An undo that reads what is there says so of its environment, and those of two environments each say so of theirs until they
// have read.
func TestAnUndoThatGoesOnIsNamedAfterItsEnvironment(t *testing.T) {
	ta := snackApp(t, testsupport.FixtureRunner(), testsupport.FixtureRunner())
	// reading starts an undo of model that reads until it is let go.
	reading := func(model *state.EnvModel) (done func()) {
		read, release := held(t, nil)
		ta.app.undoInBackground(model, func() func() {
			read()
			return func() {}
		})
		return release
	}
	here := reading(ta.app.model())
	ta.frame()
	ta.mustText("Undoing…")
	ta.switchTo(snackElsewhere)
	const named = "This computer: Undoing…"
	if !ta.text(named) || ta.text("Undoing…") {
		t.Errorf("on the pages of another environment it says %q", ta.texts())
	}
	there := reading(ta.app.model())
	ta.until("both", func() bool { return ta.text("Undoing…") && ta.text(named) })
	here()
	ta.until("that of the computer to go", func() bool { return !ta.text(named) })
	ta.mustText("Undoing…")
	there()
	ta.until("that of the distribution to go", func() bool { return !ta.text("Undoing…") })
}

// A snack bar of no environment, as of the tasks that were cleared, which are those of all of them, has no name on any page.
func TestWhatIsOfNoEnvironmentHasNoNameOnAnyPage(t *testing.T) {
	ta := snackApp(t, testsupport.FixtureRunner(), testsupport.FixtureRunner())
	local := ta.app.model()
	command, err := local.Cli.Use("nodejs", "24.11.1", core.UseScopeGlobal, "")
	if err != nil {
		t.Fatal(err)
	}
	local.Run(command)
	ta.ended()
	ta.openTasks()
	ta.button("Clear finished")
	ta.until("what is said", func() bool { return ta.text("1 task cleared") })
	ta.switchTo(snackElsewhere)
	if !ta.text("1 task cleared") || ta.text("This computer: 1 task cleared") {
		t.Errorf("on the pages of another environment it says %q", ta.texts())
	}
}

// A host or a container that the pages show can be removed elsewhere, which leaves the machine with only its own environment. What
// is said of that one names it all the same, as it is not the one that is shown: what offers to undo something, what failed, and
// how a task ended.
func TestWhatIsSaidOfTheComputerIsNamedWhileTheShownEnvironmentIsGone(t *testing.T) {
	var current atomic.Value
	here := globalMaven(&current).On("update --all", core.ProcessOutput{})
	ta := newTestAppOn(t, "linux", here, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	local := ta.app.model()
	ta.updateSettings(func(s *settings.AppSettings) { s.SetSSHHost(testBuild) })
	ta.stopUsingMaven()
	ta.switchTo(testBuild.ID)
	ta.updateSettings(func(s *settings.AppSettings) { s.RemoveSSHHost(testBuild.ID) })
	if got := ta.app.model().ID(); got != testBuild.ID {
		t.Fatalf("the pages show %q, not the host that went", got)
	}
	if offered := "This computer: maven has no global version now"; !ta.text(offered) {
		t.Errorf("no snack bar says %q: %q", offered, ta.texts())
	}
	ta.app.queueTask(local, vfox.VfoxCommand{}, errors.New("boom"))
	ta.until("what failed", func() bool { return ta.text("This computer: boom") })
	task, _ := ta.app.queueTask(local, vfox.VfoxCommand{Operation: vfox.OperationUpdateAllPlugins, Arguments: []string{"update", "--all"}}, nil)
	ta.until("the end of the task", func() bool { return task.Status() == state.TaskSucceeded })
	about := ta.app.taskInfo(taskViewOf(task))
	about.Place = "This computer"
	ta.until("how the task ended", func() bool { return ta.text(about.Ended(ta.app.T)) })
}

// How a task ended on the only environment that the machine listed then is named once the pages show another one, as what stays of
// a failure may long have: the name comes and goes as the pages move.
func TestHowATaskEndedIsNamedOnceThePagesShowAnotherEnvironment(t *testing.T) {
	var current atomic.Value
	here := globalMaven(&current).On("update --all", core.ProcessOutput{}).
		On("update java", core.ProcessOutput{ExitCode: 1, Stderr: "java plugin not installed\n"})
	ta := newTestAppOn(t, "linux", here, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	local := ta.app.model()
	// ended runs command and returns what the snack bar says of how it ended, which names no environment yet.
	ended := func(command vfox.VfoxCommand, status state.TaskStatus) string {
		t.Helper()
		task, _ := ta.app.queueTask(local, command, nil)
		ta.until("the end of the task", func() bool { return task.Status() == status })
		about := ta.app.taskInfo(taskViewOf(task))
		said := about.Ended(ta.app.T)
		ta.until("how the task ended", func() bool { return ta.text(said) })
		return said
	}
	failed := ended(vfox.VfoxCommand{Operation: vfox.OperationUpdatePlugin, Sdk: "java", Arguments: []string{"update", "java"}}, state.TaskFailed)
	succeeded := ended(vfox.VfoxCommand{Operation: vfox.OperationUpdateAllPlugins, Arguments: []string{"update", "--all"}}, state.TaskSucceeded)
	ta.updateSettings(func(s *settings.AppSettings) { s.SetSSHHost(testBuild) })
	for _, shown := range []string{testBuild.ID, env.LocalID, testBuild.ID} {
		ta.switchTo(shown)
		for _, said := range []string{failed, succeeded} {
			want, not := "This computer: "+said, said
			if shown == env.LocalID {
				want, not = not, want
			}
			if !ta.text(want) || ta.text(not) {
				t.Errorf("with %s shown the snack bar does not say %q: %q", shown, want, ta.texts())
			}
		}
	}
}

// What is said of something that was asked of one environment and failed names it while the pages show another one, and no longer
// once they show it, whether it failed before they changed or after.
func TestWhatFailedInAnEnvironmentIsNamedWhileAnotherShows(t *testing.T) {
	broken := errors.New("boom")
	for _, c := range []struct {
		name string
		// there asks for it in the distribution, while the pages show the computer's own environment; otherwise in that one.
		there bool
		// fails asks for what fails in the environment of model, and returns what is said of it, and what lets it fail once the
		// pages show another one, nil for one that has failed by now.
		fails func(ta *testApp, model *state.EnvModel) (said string, late func())
	}{
		{name: "a configuration that cannot be saved", fails: func(ta *testApp, model *state.EnvModel) (string, func()) {
			gate := make(chan struct{})
			ta.app.saveConfig(model, func() error { <-gate; return broken }, nil)
			return "boom", func() { close(gate) }
		}},
		{name: "a task that cannot be queued", fails: func(ta *testApp, model *state.EnvModel) (string, func()) {
			ta.app.queueTask(model, vfox.VfoxCommand{}, broken)
			return "boom", nil
		}},
		{name: "a project that joins no group", fails: func(ta *testApp, model *state.EnvModel) (string, func()) {
			ta.app.joinGroup(model, "nope", "/nowhere")
			return ta.app.describeError(state.ErrNoGroup), nil
		}},
		{name: "a group that is not there", fails: func(ta *testApp, model *state.EnvModel) (string, func()) {
			ta.app.useInGroup(model, "nope", "maven", "3.9.16")
			return ta.app.describeError(state.ErrNoGroup), nil
		}},
		{name: "versions that cannot be moved", fails: func(ta *testApp, model *state.EnvModel) (string, func()) {
			_, err := model.Migrate("here")
			if err == nil {
				ta.t.Fatal("vfox moves the versions to a folder that is not absolute")
			}
			ta.app.migrate(model, "here", nil)
			return ta.app.describeError(err), nil
		}},
		{name: "a shell that is not found", fails: func(ta *testApp, model *state.EnvModel) (string, func()) {
			ta.app.activate(model, "nope", "Bash")
			return ta.app.T("shellActivateFailed", "shell", "Bash", "error", ta.app.describeError(state.ErrNoShell)), nil
		}},
		{name: "links that are refused", fails: func(ta *testApp, model *state.EnvModel) (string, func()) {
			ta.app.notifyLinked(model, 0, []error{broken})
			return ta.app.T("systemLinked", "count", 0) + " · boom", nil
		}},
		{name: "a terminal that cannot be opened", there: true, fails: func(ta *testApp, model *state.EnvModel) (string, func()) {
			ta.app.openTerminal(model, "maven", "3.9.16")
			return ta.app.T("versionTerminalFailed"), nil
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			ta := snackApp(t, testsupport.FixtureRunner(), testsupport.FixtureRunner())
			model, id, name, other := ta.app.model(), env.LocalID, "This computer", snackElsewhere
			if c.there {
				there, ok := ta.app.workspace.Model(snackElsewhere)
				if !ok {
					t.Fatal("no distribution")
				}
				model, id, name, other = there, snackElsewhere, "Ubuntu", env.LocalID
			}
			said, late := c.fails(ta, model)
			ta.switchTo(other)
			if late != nil {
				late()
			}
			named := name + ": " + said
			ta.until("what is said", func() bool { return ta.text(named) })
			ta.switchTo(id)
			ta.until("what is said without the name", func() bool { return ta.text(said) && !ta.text(named) })
		})
	}
}

// A link whose name vfox refuses once the pages show another environment opens no dialog, which would ask there for a link into
// the one that was left: why is said, named after that one. Where it is still shown, the dialog asks for another name.
func TestALinkRefusedOnceItsEnvironmentIsLeftIsSaidAndNotAskedAbout(t *testing.T) {
	const why = "3.38.5 is an alias of flutter@3.47.7-x64: remove the alias, or choose another name."
	const dialog = "Link flutter at a directory"
	for _, c := range []struct {
		name   string
		leaves bool
	}{{"left", true}, {"shown", false}} {
		t.Run(c.name, func(t *testing.T) {
			here := testsupport.SystemRunner()
			respond, release := held(t, nil)
			here.OnDynamic("alias list flutter", func() core.ProcessOutput {
				respond()
				return core.ProcessOutput{Stdout: "flutter@3.38.5 -> flutter@3.47.7-x64\n"}
			})
			ta := snackApp(t, here, testsupport.FixtureRunner())
			// What waits for the case to end is let go before the window closes, which waits for it.
			defer release()
			ta.openSystem()
			ta.button("Link")
			ta.until("the name to be checked", func() bool { return ta.ran("alias list flutter") })
			if !c.leaves {
				release()
				ta.until("the question", func() bool { return ta.text(dialog) && ta.text(why) })
				return
			}
			ta.switchTo(snackElsewhere)
			release()
			named := "This computer: " + why
			ta.until("why it is not linked", func() bool { return ta.text(named) })
			ta.settle()
			if ta.text(dialog) {
				t.Errorf("the dialog that links by hand opens in the distribution: %q", ta.texts())
			}
		})
	}
}
