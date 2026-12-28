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

// What an undo leaves as it is, and the projects of one name in a group, as the window says them: in its own language, and so that
// the person can tell which is which.

package ui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The undo of a change of the version of a group puts back the projects whose version before was read, and leaves as they are
// those whose was not, which a window in Chinese says in Chinese: with the name of each project that it left, and not with the
// sentence of the state.
func TestTheUndoOfAChangeOfTheVersionOfAGroupSaysWhichProjectsItLeftAsTheyAreInTheLanguageOfTheWindow(t *testing.T) {
	for _, c := range []struct {
		language   settings.LanguagePreference
		used, left string
	}{
		{settings.LanguageEnglish, "nodejs@22.21.0 is used in 2 projects.", "Not undone for beta: what was used before was not read"},
		{settings.LanguageSimplifiedChinese, "2 个项目已使用 nodejs@22.21.0。", "未撤销 beta：之前用的版本没有读到"},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			ta, model, folders := groupApp(t, []string{"alpha", "beta"}, []string{"web", "alpha", "beta"})
			// The file of beta cannot be read as the version is used, so that what it asked for before is not known: putting back
			// "nothing" there would unuse a version that may be the person's.
			if err := os.WriteFile(filepath.Join(folders["beta"], ".vfox.toml"), []byte("[tools\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			ta.inLanguage(c.language)
			ta.app.useInGroup(model, "web", "nodejs", "22.21.0")
			ta.until("the version to be used in both projects", func() bool { return ta.text(c.used) })
			ta.undoBeside(c.used)
			ta.until("what the undo left as it is", func() bool { return ta.text(c.left) })
			// What alpha asked for before was read: nothing, which is put back. Beta is not touched, and the rest of the undo is on
			// the page of the tasks all the same.
			ta.until("the project that was read to be put back", func() bool { return len(ta.runner.Calls("unuse")) == 1 })
			unused := ta.runner.Calls("unuse")
			if len(unused) != 1 || unused[0].WorkingDirectory != folders["alpha"] {
				t.Errorf("only alpha is put back: %+v", unused)
			}
			if ta.app.shell.destination.Peek() != destTasks {
				t.Errorf("the page that is shown is %v, not that of the tasks that the undo queued", ta.app.shell.destination.Peek())
			}
			// What is said stays, as the tasks that follow do not push it out.
			ta.settle()
			ta.mustText(c.left)
		})
	}
}

// The undo of a plan puts back what it can, and says, with the commands that it did not take back and why, in the language of the
// window, what it left as it is: an installation that added more than one version, of which none is known to be the plan's, and a
// use over what was not read. The installation that it can take back is taken back, and shown on the page of the tasks.
func TestTheUndoOfAPlanSaysInTheLanguageOfTheWindowWhatItLeftAsItIsAndTakesBackTheRest(t *testing.T) {
	for _, c := range []struct {
		language settings.LanguagePreference
		left     string
	}{
		{
			settings.LanguageEnglish,
			"Not undone: vfox use --global nodejs@latest: what was there before was not read, vfox install --yes nodejs@latest: it added more than one version",
		},
		{
			settings.LanguageSimplifiedChinese,
			"未撤销：vfox use --global nodejs@latest：之前的状态没有读到、vfox install --yes nodejs@latest：它添加了不止一个版本",
		},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			// A vfox whose SDKs change as the installations run, which is what the undo of an installation stands on: Maven gets one
			// version, which is the one to take away, and `latest` of Node.js is two, of which none can be said to be the plan's.
			var maven, node atomic.Bool
			runner := projectRunner()
			runner.OnDynamic("list", func() core.ProcessOutput {
				var out strings.Builder
				out.WriteString("All installed sdk versions\n├─┬nodejs\n│ ├──24.11.1\n")
				if node.Load() {
					out.WriteString("│ ├──22.21.0\n│ ├──25.1.0\n│ └──25.1.1\n")
				} else {
					out.WriteString("│ └──22.21.0\n")
				}
				out.WriteString("└─┬maven\n")
				if maven.Load() {
					out.WriteString("  ├──3.9.16\n  └──3.9.99\n")
				} else {
					out.WriteString("  └──3.9.16\n")
				}
				return core.ProcessOutput{Stdout: out.String()}
			})
			runner.OnStart("install --yes maven@3.9.99", func() *testsupport.FakeRunningProcess {
				maven.Store(true)
				return testsupport.CompletedProcess(core.ProcessOutput{Stdout: "Install maven@3.9.99 success!\n"})
			})
			runner.OnStart("install --yes nodejs@latest", func() *testsupport.FakeRunningProcess {
				node.Store(true)
				return testsupport.CompletedProcess(core.ProcessOutput{Stdout: "Install nodejs@25.1.1 success!\n"})
			})
			ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
			ta.start()
			model := ta.app.model()
			ta.inLanguage(c.language)
			// The plan is made before the installed SDKs were read, so that what is in effect is not known, and the undo of its use
			// cannot say what to put back: it puts nothing back, for an unuse would take away a version that may be there.
			plan := state.ComputePlan(state.PlanInput{Cli: model.Cli}, []state.PlanEntry{
				{Sdk: "maven", Version: "3.9.99"},
				{Sdk: "nodejs", Version: "latest", Scope: core.UseScopeGlobal},
			})
			if got := len(plan.Commands); got != 5 {
				t.Fatalf("the plan adds two plugins, installs two versions and uses one: %d commands", got)
			}
			ta.app.applyPlan(model, plan)
			done := ta.app.T("planDone", "count", 5)
			ta.until("the plan to be done", func() bool { return ta.text(done) })
			// Away from the tasks, to see that the undo brings them back where it queued some.
			ta.app.navigate(destProjects)
			ta.settle()
			ta.undoBeside(done)
			ta.until("what the undo left as it is", func() bool { return ta.text(c.left) })
			ta.until("the installation of Maven to be taken back", func() bool { return len(ta.runner.Calls("uninstall")) == 1 })
			if calls := ta.runner.Calls("uninstall"); strings.Join(calls[0].Arguments, " ") != "uninstall maven@3.9.99" {
				t.Errorf("the version that the plan added is the one that is taken away: %+v", calls)
			}
			for _, prefix := range []string{"unuse", "remove"} {
				if calls := ta.runner.Calls(prefix); len(calls) != 0 {
					t.Errorf("nothing is %sd that was not known to be the plan's: %+v", prefix, calls)
				}
			}
			if calls := ta.runner.Calls("use"); len(calls) != 1 {
				t.Errorf("the use of the plan is the only one: %+v", calls)
			}
			if ta.app.shell.destination.Peek() != destTasks {
				t.Errorf("the page that is shown is %v, not that of the tasks that the undo queued", ta.app.shell.destination.Peek())
			}
			ta.settle()
			ta.mustText(c.left)
		})
	}
}

// An installation of a version that was there, such as `latest` of Node.js on a computer that has the latest, adds nothing, so that
// the undo of its plan takes nothing back: it says so, in the language of the window, and does not leave the press of the button
// without an answer.
func TestTheUndoOfAPlanWithNothingToTakeBackSaysSoInTheLanguageOfTheWindow(t *testing.T) {
	for _, c := range []struct {
		language settings.LanguagePreference
		nothing  string
	}{
		{settings.LanguageEnglish, "Nothing was left to undo."},
		{settings.LanguageSimplifiedChinese, "没有可撤销的内容。"},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			runner := projectRunner()
			runner.OnStart("install --yes nodejs@latest", func() *testsupport.FakeRunningProcess {
				return testsupport.CompletedProcess(core.ProcessOutput{Stdout: "nodejs@24.11.1 has already been installed.\n"})
			})
			ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
			ta.start()
			ta.inLanguage(c.language)
			model := ta.app.model()
			plan := state.ComputePlan(state.PlanInput{
				Cli: model.Cli, Installed: []core.InstalledSdk{{Name: "nodejs", Versions: []string{"24.11.1", "22.21.0"}}},
			}, []state.PlanEntry{{Sdk: "nodejs", Version: "latest"}})
			if got := len(plan.Commands); got != 1 {
				t.Fatalf("the plan installs the latest version: %d commands", got)
			}
			ta.app.applyPlan(model, plan)
			done := ta.app.T("planDone", "count", 1)
			ta.until("the plan to be done", func() bool { return ta.text(done) })
			queued := len(model.Tasks.Tasks())
			ta.undoBeside(done)
			ta.until("what the undo says", func() bool { return ta.text(c.nothing) })
			if got := len(model.Tasks.Tasks()); got != queued {
				t.Errorf("the undo queued %d tasks", got-queued)
			}
			if calls := ta.runner.Calls("uninstall"); len(calls) != 0 {
				t.Errorf("the version that was there before the plan is taken away: %+v", calls)
			}
		})
	}
}

// Each way that the state says that an undo left something as it is has its words in each language: the reasons that are the
// application's own in its language, the name that vfox does not take in vfox's, and the projects by their names, which tell two of one
// name apart. What the state joins to the list of the tasks is no second news of them.
func TestTheErrorsOfAnUndoThatLeavesThingsAsTheyAreAreSaidInTheLanguageOfTheWindow(t *testing.T) {
	invalid := errors.New(`the version "-x" is not one that vfox takes`)
	skipped := &state.UndoSkippedError{Skipped: []state.UndoSkip{
		{Line: "vfox install --yes nodejs@latest", Reason: state.UndoAmbiguous},
		{Line: "vfox use --global nodejs@22", Reason: state.UndoUnknown},
		{Line: "vfox install --yes maven@-x", Reason: state.UndoInvalid, Err: invalid},
		{Line: "vfox add java", Reason: state.UndoInvalid},
	}}
	// What UndoPlan returns: the error of each task whose name vfox does not take, which the list of the tasks says again.
	plan := errors.Join(errors.Join(invalid), skipped)
	projects := errors.Join(&state.UndoUnknownError{Folders: []string{"/work/a/app", "/work/b/app", "/work/docs"}})
	changed := errors.Join(&state.UndoChangedError{Folders: []string{"/work/a/app", "/work/b/app", "/work/docs"}})
	// Two projects of one name, of which one was not read and the other was changed since: each is told apart from the other too, as the
	// two sentences are read together, and the sentences are lines of one message.
	both := errors.Join(&state.UndoUnknownError{Folders: []string{"/work/a/app", "/work/docs"}}, &state.UndoChangedError{Folders: []string{"/work/b/app"}})
	// What was read and cannot be written back is said apart from what was not read, in a line between it and what was changed since,
	// with the names told apart over all of them.
	unwritable := errors.Join(&state.UndoUnwritableError{Folders: []string{"/work/b/app"}})
	three := errors.Join(&state.UndoChangedError{Folders: []string{"/work/docs"}}, &state.UndoUnwritableError{Folders: []string{"/work/b/app"}}, &state.UndoUnknownError{Folders: []string{"/work/a/app"}})
	cannotBeWritten := &state.UndoSkippedError{Skipped: []state.UndoSkip{{Line: "vfox use --global nodejs@22", Reason: state.UndoUnwritable}}}
	ta := defaultApp(t)
	for _, c := range []struct {
		language                               settings.LanguagePreference
		plan, projects, changed, both          string
		oneTask, oneProject, oneChangedProject string
		unwritable, three, unwritableTask      string
	}{
		{
			settings.LanguageEnglish,
			"Not undone: vfox install --yes nodejs@latest: it added more than one version, vfox use --global nodejs@22: what was there before was not read, " +
				`vfox install --yes maven@-x: the version "-x" is not one that vfox takes, vfox add java: vfox does not take the name`,
			"Not undone for app · a, app · b, docs: what was used before was not read",
			"Not undone for app · a, app · b, docs: changed since then",
			"Not undone for app · a, docs: what was used before was not read\nNot undone for app · b: changed since then",
			"Not undone: vfox use --global nodejs@22: what was there before was not read",
			"Not undone for docs: what was used before was not read",
			"Not undone for docs: changed since then",
			"Not undone for app: the version used before can't be written back",
			"Not undone for app · a: what was used before was not read\nNot undone for app · b: the version used before can't be written back\nNot undone for docs: changed since then",
			"Not undone: vfox use --global nodejs@22: the version used before can't be written back",
		},
		{
			settings.LanguageSimplifiedChinese,
			"未撤销：vfox install --yes nodejs@latest：它添加了不止一个版本、vfox use --global nodejs@22：之前的状态没有读到、" +
				`vfox install --yes maven@-x：the version "-x" is not one that vfox takes、vfox add java：vfox does not take the name`,
			"未撤销 app · a、app · b、docs：之前用的版本没有读到",
			"未撤销 app · a、app · b、docs：这期间又被改过",
			"未撤销 app · a、docs：之前用的版本没有读到\n未撤销 app · b：这期间又被改过",
			"未撤销：vfox use --global nodejs@22：之前的状态没有读到",
			"未撤销 docs：之前用的版本没有读到",
			"未撤销 docs：这期间又被改过",
			"未撤销 app：之前用的版本无法原样写回",
			"未撤销 app · a：之前用的版本没有读到\n未撤销 app · b：之前用的版本无法原样写回\n未撤销 docs：这期间又被改过",
			"未撤销：vfox use --global nodejs@22：之前用的版本无法原样写回",
		},
	} {
		ta.inLanguage(c.language)
		if got := ta.app.describeError(plan); got != c.plan {
			t.Errorf("%s: the tasks of a plan that are not taken back are said as %q, want %q", c.language, got, c.plan)
		} else if n := strings.Count(got, invalid.Error()); n != 1 {
			t.Errorf("%s: the name that vfox does not take is said %d times", c.language, n)
		}
		if got := ta.app.describeError(projects); got != c.projects {
			t.Errorf("%s: the projects that are not put back are said as %q, want %q", c.language, got, c.projects)
		}
		if got := ta.app.describeError(changed); got != c.changed {
			t.Errorf("%s: the projects that were changed since are said as %q, want %q", c.language, got, c.changed)
		}
		if got := ta.app.describeError(both); got != c.both {
			t.Errorf("%s: the projects that were not read and those that were changed since are said as %q, want %q", c.language, got, c.both)
		}
		// One task, and one project, as the lists of one are said.
		one := &state.UndoSkippedError{Skipped: skipped.Skipped[1:2]}
		if got := ta.app.describeError(one); got != c.oneTask {
			t.Errorf("%s: one task is said as %q, want %q", c.language, got, c.oneTask)
		}
		if got := ta.app.describeError(&state.UndoUnknownError{Folders: []string{"/work/docs"}}); got != c.oneProject {
			t.Errorf("%s: one project is said as %q, want %q", c.language, got, c.oneProject)
		}
		if got := ta.app.describeError(&state.UndoChangedError{Folders: []string{"/work/docs"}}); got != c.oneChangedProject {
			t.Errorf("%s: one project that was changed since is said as %q, want %q", c.language, got, c.oneChangedProject)
		}
		if got := ta.app.describeError(unwritable); got != c.unwritable {
			t.Errorf("%s: a project whose version cannot be written back is said as %q, want %q", c.language, got, c.unwritable)
		}
		if got := ta.app.describeError(three); got != c.three {
			t.Errorf("%s: the three kinds are said as %q, want %q", c.language, got, c.three)
		}
		if got := ta.app.describeError(cannotBeWritten); got != c.unwritableTask {
			t.Errorf("%s: a use whose version cannot be written back is said as %q, want %q", c.language, got, c.unwritableTask)
		}
	}
}

// A plugin or a version that vfox does not take is said in the words of the window, the same on all three interfaces, whichever
// command it stopped; and a project that the undo of a change of a group could not put back is named with why, after those that it left
// as they are for the other reasons, told apart from them where their names are alike, and in the words that the web interface says it
// in. None of them is lost to what another says.
func TestAPluginOrAVersionThatVfoxDoesNotTakeIsSaidInTheLanguageOfTheWindowBesideWhatAnUndoLeft(t *testing.T) {
	version := func(version string) error {
		return &state.InvalidVersionError{Sdk: "nodejs", Version: version, Err: errors.New("Not a valid version: " + version)}
	}
	plugin := &state.InvalidVersionError{Sdk: "Node JS", Version: "22", Err: errors.New("Not a valid plugin name: Node JS")}
	refused := func(folder string, err error) error { return &state.UndoRefusedError{Folder: folder, Err: err} }
	changed := &state.UndoChangedError{Folders: []string{"/work/b/app"}}
	unknown := &state.UndoUnknownError{Folders: []string{"/work/a/app"}}
	ta := defaultApp(t)
	// What UndoGroupUse returns is a join, of the projects that it left and of those that no command puts back.
	for _, c := range []struct {
		name             string
		err              error
		english, chinese string
	}{
		{"a version alone, as a use in a group is refused", version("22.*"), "vfox takes no version called 22.*.", "vfox 不接受名为 22.* 的版本。"},
		{"a version of a join of one", errors.Join(version("22.*")), "vfox takes no version called 22.*.", "vfox 不接受名为 22.* 的版本。"},
		{"a plugin alone", plugin, "Node JS is not the name of a plugin.", "Node JS 不是插件名称。"},
		{
			"a project that no command puts back", errors.Join(refused("/work/docs", version("22.*"))),
			"Not undone: docs: vfox takes no version called 22.*", "未撤销：docs：vfox 不接受名为 22.* 的版本",
		},
		{
			"two projects that no command puts back, told apart from each other", errors.Join(
				refused("/work/a/app", version("22.*")), refused("/work/b/app", version("24.?"))),
			"Not undone: app · a: vfox takes no version called 22.*, app · b: vfox takes no version called 24.?",
			"未撤销：app · a：vfox 不接受名为 22.* 的版本、app · b：vfox 不接受名为 24.? 的版本",
		},
		{
			"the three reasons, each a line, whichever the order of the errors, and the names told apart over all of them", errors.Join(
				refused("/work/c/app", version("22.*")), changed, unknown),
			"Not undone for app · a: what was used before was not read\nNot undone for app · b: changed since then\n" +
				"Not undone: app · c: vfox takes no version called 22.*",
			"未撤销 app · a：之前用的版本没有读到\n未撤销 app · b：这期间又被改过\n未撤销：app · c：vfox 不接受名为 22.* 的版本",
		},
		// An error that is none of these keeps the words of the state, as anything that is not known, in a line of its own.
		{
			"an error that is none of them", errors.Join(errors.New("A project directory is required for the project scope"), changed),
			"Not undone for app: changed since then\nA project directory is required for the project scope",
			"未撤销 app：这期间又被改过\nA project directory is required for the project scope",
		},
	} {
		for _, language := range []settings.LanguagePreference{settings.LanguageEnglish, settings.LanguageSimplifiedChinese} {
			want := c.english
			if language == settings.LanguageSimplifiedChinese {
				want = c.chinese
			}
			ta.inLanguage(language)
			if got := ta.app.describeError(c.err); got != want {
				t.Errorf("%s, in %s: said as %q, want %q", c.name, language, got, want)
			}
		}
	}
}

// commandsLeftAsTheyAre is the error of an undo that left n commands as they are, which a plan of many installations makes: each line
// says which command it is, and the reasons alternate, so that the first four are told apart by more than their order.
func commandsLeftAsTheyAre(n int) error {
	skipped := &state.UndoSkippedError{}
	for i := 1; i <= n; i++ {
		reason := state.UndoAmbiguous
		if i%2 == 0 {
			reason = state.UndoUnknown
		}
		skipped.Skipped = append(skipped.Skipped, state.UndoSkip{Line: "vfox install --yes sdk" + itoa(i) + "@latest", Reason: reason})
	}
	return errors.Join(skipped)
}

// The message that says what an undo left as it is lists the first four commands and counts the others, in the words of each language:
// it stays until it is closed, and a plan of many commands would make it taller than a window. Four are all listed, and nothing is
// said of the rest; one more is "1 more", and the rest of nine are five.
func TestTheMessageOfAnUndoThatLeftManyCommandsAsTheyAreListsTheFirstFourAndCountsTheRest(t *testing.T) {
	ta := defaultApp(t)
	for _, c := range []struct {
		language settings.LanguagePreference
		prefix   string
		// first are the lines of the first four, in order, and separator what joins the items of a list; more says the number of the rest.
		first     [4]string
		separator string
		more      func(n int) string
	}{
		{
			settings.LanguageEnglish, "Not undone: ",
			[4]string{
				"vfox install --yes sdk1@latest: it added more than one version", "vfox install --yes sdk2@latest: what was there before was not read",
				"vfox install --yes sdk3@latest: it added more than one version", "vfox install --yes sdk4@latest: what was there before was not read",
			},
			", ", func(n int) string { return "and " + itoa(n) + " more" },
		},
		{
			settings.LanguageSimplifiedChinese, "未撤销：",
			[4]string{
				"vfox install --yes sdk1@latest：它添加了不止一个版本", "vfox install --yes sdk2@latest：之前的状态没有读到",
				"vfox install --yes sdk3@latest：它添加了不止一个版本", "vfox install --yes sdk4@latest：之前的状态没有读到",
			},
			"、", func(n int) string { return "另有 " + itoa(n) + " 条" },
		},
	} {
		ta.inLanguage(c.language)
		list := func(n int) string { return strings.Join(c.first[:n], c.separator) }
		for _, want := range []struct {
			commands int
			said     string
		}{
			// Fewer than four are all listed, with no tail.
			{1, c.prefix + list(1)},
			{3, c.prefix + list(3)},
			// Four are the most that are listed: no tail, as nothing is left.
			{4, c.prefix + list(4)},
			// The tail is the last item of the list, joined as the others are, and it counts what is left out.
			{5, c.prefix + list(4) + c.separator + c.more(1)},
			{8, c.prefix + list(4) + c.separator + c.more(4)},
			{9, c.prefix + list(4) + c.separator + c.more(5)},
		} {
			if got := ta.app.describeError(commandsLeftAsTheyAre(want.commands)); got != want.said {
				t.Errorf("%s, %d commands: the message is %q, want %q", c.language, want.commands, got, want.said)
			}
		}
	}
}

// What the message does not list is not in it: the fifth command, and those after it, are not read to the end of a message that has to
// fit a window. The list that the state keeps is whole all the same, for the message is made of the first four and not by cutting the error.
func TestTheMessageOfAnUndoThatLeftNineCommandsAsTheyAreHasNoLineAfterTheFourth(t *testing.T) {
	ta := defaultApp(t)
	nine := commandsLeftAsTheyAre(9)
	for _, language := range []settings.LanguagePreference{settings.LanguageEnglish, settings.LanguageSimplifiedChinese} {
		ta.inLanguage(language)
		said := ta.app.describeError(nine)
		for i := 1; i <= 9; i++ {
			line := "vfox install --yes sdk" + itoa(i) + "@latest"
			if listed := strings.Contains(said, line); listed != (i <= 4) {
				t.Errorf("%s: the message %q lists %q: %t", language, said, line, listed)
			}
		}
	}
	var skipped *state.UndoSkippedError
	if !errors.As(nine, &skipped) || len(skipped.Skipped) != 9 || skipped.Skipped[4].Line != "vfox install --yes sdk5@latest" {
		t.Errorf("the error does not keep the commands that the message leaves out: %+v", skipped)
	}
}

// The menu that adds a project to a group says the folder after the name of each of two projects that are called the same, as few
// folders as tell them apart, so that the person can say which of them joins; and the one that is picked is the one that the entry
// says. A project that is in another group says so after that, as it does of any, and a project that has its name to itself says
// that name only.
func TestTwoProjectsOfOneNameAreToldApartInTheMenuThatAddsProjectsToAGroup(t *testing.T) {
	ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	model := ta.app.model()
	apps := twoProjectsCalledApp(t, model)
	docs := namedProject(t, "docs", "")
	if _, err := model.Projects.Add(docs); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"web", "api"} {
		if err := model.CreateGroup(name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := model.AddToGroup("api", apps["a"]); err != nil {
		t.Fatal(err)
	}
	ta.settle()
	ta.app.showGroup(model, "web")
	ta.settle()
	ta.click(kit.RoleButton, "Add project")
	entries := func() []string {
		var labels []string
		for _, n := range ta.nodes() {
			if n.Role == kit.RoleMenuItem {
				labels = append(labels, n.Name)
			}
		}
		slices.Sort(labels)
		return labels
	}
	if got, want := entries(), []string{"app · a (now in api)", "app · b", "docs"}; !slices.Equal(got, want) {
		t.Fatalf("the menu says %q, want %q", got, want)
	}
	ta.click(kit.RoleMenuItem, "app · b")
	ta.until("the project of the entry in the group", func() bool {
		group, _ := model.GroupNamed("web")
		return slices.Equal(group.Projects, []string{apps["b"]})
	})
	// The other is the only one of its name that is left to join, which the menu says as it says a name that is alone: its folder
	// is no longer what tells it from another that the menu offers.
	ta.settle()
	ta.click(kit.RoleButton, "Add project")
	if got, want := entries(), []string{"app (now in api)", "docs"}; !slices.Equal(got, want) {
		t.Errorf("the menu that is left says %q, want %q", got, want)
	}
}

// The button that takes a project out of a group is named by the project, to what reads the button and not the row: two projects of one
// name have the folder in it too, so that no two buttons of the dialog share a name, and the button of a project takes that one out.
func TestTheButtonsThatTakeTwoProjectsOfOneNameOutOfAGroupAreNamedApart(t *testing.T) {
	ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	model := ta.app.model()
	apps := twoProjectsCalledApp(t, model)
	docs := namedProject(t, "docs", "")
	if _, err := model.Projects.Add(docs); err != nil {
		t.Fatal(err)
	}
	if err := model.CreateGroup("web"); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{apps["a"], apps["b"], docs} {
		if _, err := model.AddToGroup("web", folder); err != nil {
			t.Fatal(err)
		}
	}
	ta.settle()
	ta.app.showGroup(model, "web")
	ta.settle()
	var leaves []string
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleButton && strings.HasPrefix(n.Name, "Remove from group") {
			leaves = append(leaves, n.Name)
		}
	}
	slices.Sort(leaves)
	if want := []string{"Remove from group app · a", "Remove from group app · b", "Remove from group docs"}; !slices.Equal(leaves, want) {
		t.Fatalf("the buttons that take the projects out are named %q, want %q", leaves, want)
	}
	ta.click(kit.RoleButton, "Remove from group app · a")
	ta.until("the project of the button out of the group", func() bool {
		group, _ := model.GroupNamed("web")
		return slices.Equal(group.Projects, []string{apps["b"], docs})
	})
}

// The messages that say what became of a project of a group, and the projects that a change of the version leaves out, name each by the
// folders that tell it from a project of its name in the same group, as they are read beside the list that has both; the name of a
// project that has it to itself in the group is the name only.
func TestTheMessagesOfAGroupThatHasTwoProjectsOfOneNameSayWhichIsMeant(t *testing.T) {
	ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	model := ta.app.model()
	apps := twoProjectsCalledApp(t, model)
	if err := model.CreateGroup("web"); err != nil {
		t.Fatal(err)
	}
	for _, parent := range []string{"a", "b"} {
		if _, err := model.AddToGroup("web", apps[parent]); err != nil {
			t.Fatal(err)
		}
	}
	// Both folders are gone, so that a change of the version leaves out both projects, one of which is as called as the other.
	for _, folder := range apps {
		if err := os.RemoveAll(folder); err != nil {
			t.Fatal(err)
		}
	}
	ta.settle()
	ta.app.useInGroup(model, "web", "nodejs", "24.11.1")
	ta.until("what the change leaves out", func() bool {
		return ta.text("Left out: app · a: The folder is missing, app · b: The folder is missing")
	})
	// One of them leaves, and the group had both: the message says which.
	ta.app.leaveGroup(model, apps["a"])
	ta.until("the leaving", func() bool { return ta.text("app · a left web.") })
	// And it joins again, among the one that is there.
	ta.app.joinGroup(model, "web", apps["a"])
	ta.until("the joining", func() bool { return ta.text("app · a joined web.") })
	// The last of its name in the group is called by its name only.
	ta.app.leaveGroup(model, apps["b"])
	ta.app.leaveGroup(model, apps["a"])
	ta.until("the leaving of the project that is alone", func() bool { return ta.text("app left web.") })
}

// twoProjectsCalledApp adds two projects that are called app, in the folders a and b of one folder, which it returns by the name of the
// folder that holds each.
func twoProjectsCalledApp(t *testing.T, model *state.EnvModel) map[string]string {
	t.Helper()
	root := t.TempDir()
	apps := map[string]string{}
	for _, parent := range []string{"a", "b"} {
		folder := filepath.Join(root, parent, "app")
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := model.Projects.Add(folder); err != nil {
			t.Fatal(err)
		}
		apps[parent] = folder
	}
	return apps
}
