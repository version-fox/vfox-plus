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
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// vfoxUses plays what `vfox use --project nodejs@<version>` does in the folder of a project, which the runner of the tests does not:
// from then on the file of the project asks for the version.
func vfoxUses(t *testing.T, folder, version string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte("[tools]\nnodejs = \""+version+"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A project that is taken out of the list while it is in a group is back in the group when the removal is undone: the group is part
// of what the removal took, and the person who presses Undo expects the project as it was.
func TestAProjectThatIsRemovedFromTheListIsBackInItsGroupWithTheUndo(t *testing.T) {
	ta, model, folders := groupApp(t, []string{"alpha"}, []string{"web", "alpha"})
	folder := folders["alpha"]
	ta.button("Projects")
	ta.app.removeProject(model, state.ProjectRef{Path: folder})
	ta.settle()
	ta.mustText("Removed alpha")
	if got := groupHolding(model, folder); got != "" {
		t.Fatalf("a project that is not in the list is in the group %q", got)
	}
	ta.button("Undo")
	ta.until("the project to be back in the list", func() bool { return len(model.Projects.List()) == 1 })
	ta.settle()
	if got := groupHolding(model, folder); got != "web" {
		t.Errorf("the project is back in the group %q, and was in web", got)
	}
}

// The button that takes a change of the groups back is not pressed in the moment that the change was made: the snack bars that offer
// it stay, and the project may have been moved since, here or on another device. What the press then did was to move it again,
// out of the group that the person had put it in last.
func TestTheUndoOfAChangeOfTheGroupsOfAProjectDoesNothingToAProjectThatWasMovedSince(t *testing.T) {
	const stale = "Not undone: it was changed since"

	t.Run("it left a group and joined another", func(t *testing.T) {
		ta, model, folders := groupApp(t, []string{"alpha"}, []string{"web", "alpha"}, []string{"api"})
		folder := folders["alpha"]
		ta.app.leaveGroup(model, folder)
		ta.app.joinGroup(model, "api", folder)
		ta.settle()
		ta.mustText("alpha left web.")
		ta.mustText("alpha joined api.")
		ta.undoBeside("alpha left web.")
		ta.mustText(stale)
		if got := groupHolding(model, folder); got != "api" {
			t.Errorf("the project is in %q: the undo of leaving web took it out of api, which it joined after", got)
		}
	})

	t.Run("it joined a group and joined another", func(t *testing.T) {
		ta, model, folders := groupApp(t, []string{"alpha"}, []string{"web"}, []string{"api"})
		folder := folders["alpha"]
		ta.app.joinGroup(model, "web", folder)
		ta.app.joinGroup(model, "api", folder)
		ta.settle()
		ta.mustText("alpha joined web.")
		ta.mustText("alpha moved from web to api.")
		ta.undoBeside("alpha joined web.")
		ta.mustText(stale)
		if got := groupHolding(model, folder); got != "api" {
			t.Errorf("the project is in %q: the undo of joining web took it out of api, which it joined after", got)
		}
		// The change that was made last is still undone: the project goes back to the group that it was in.
		ta.undoBeside("alpha moved from web to api.")
		if got := groupHolding(model, folder); got != "web" {
			t.Errorf("the project is in %q after the undo of the last change, and was in web before it", got)
		}
	})

	t.Run("an undo that nothing came between", func(t *testing.T) {
		ta, model, folders := groupApp(t, []string{"alpha"}, []string{"web", "alpha"})
		folder := folders["alpha"]
		ta.app.leaveGroup(model, folder)
		ta.settle()
		ta.undoBeside("alpha left web.")
		ta.until("the project back", func() bool { return groupHolding(model, folder) == "web" })
		if ta.text(stale) {
			t.Error("an undo that was asked for at once says that the project was changed since")
		}
	})
}

// An undo that the groups cannot take, as one of a group that was deleted since, says why, and does not pass for what it was not.
func TestTheUndoOfLeavingAGroupThatIsGoneSaysWhyItDoesNothing(t *testing.T) {
	ta, model, folders := groupApp(t, []string{"alpha"}, []string{"web", "alpha"})
	folder := folders["alpha"]
	ta.app.leaveGroup(model, folder)
	ta.settle()
	if _, err := model.DeleteGroup("web"); err != nil {
		t.Fatal(err)
	}
	ta.undoBeside("alpha left web.")
	ta.mustText("That group is not in the list.")
	if got := groupHolding(model, folder); got != "" {
		t.Errorf("the project is in %q, and the group is gone", got)
	}
}

// A group that was deleted is put back by the undo, as it was.
func TestTheUndoOfDeletingAGroupPutsItBackWithItsProjects(t *testing.T) {
	ta, model, folders := groupApp(t, []string{"alpha"}, []string{"web", "alpha"})
	ta.app.deleteGroup(model, "web")
	ta.settle()
	ta.mustText("Deleted group web.")
	if len(model.Groups()) != 0 {
		t.Fatalf("the group is still there: %+v", model.Groups())
	}
	ta.button("Undo")
	groups := model.Groups()
	if len(groups) != 1 || groups[0].Name != "web" || len(groups[0].Projects) != 1 || groups[0].Projects[0] != folders["alpha"] {
		t.Errorf("the group is not as it was: %+v", groups)
	}
}

// A group of the name may have been made since the group was deleted: the undo does not make a second of the name, which no page of
// the groups could tell apart, and says why it did not.
func TestTheUndoOfDeletingAGroupDoesNotMakeASecondGroupOfTheSameName(t *testing.T) {
	ta, model, _ := groupApp(t, []string{"alpha"}, []string{"web", "alpha"})
	ta.app.deleteGroup(model, "web")
	ta.settle()
	ta.mustText("Deleted group web.")
	if err := model.CreateGroup("web"); err != nil {
		t.Fatal(err)
	}
	ta.button("Undo")
	ta.mustText("Another group has this name.")
	if groups := model.Groups(); len(groups) != 1 || len(groups[0].Projects) != 0 {
		t.Errorf("the undo changed the groups: %+v", groups)
	}
}

// The undo of a change of the version of a group puts back the projects that still ask for what the change set, and leaves those that
// were changed since, by another device or by hand, which it names in the language of the window: the project that it put back is
// on the page of the tasks, and what it left as it is is said after that, where it stays. The group held no version before the change,
// and holds none again, as it still held the one that the change gave it.
func TestTheUndoOfAChangeOfTheVersionOfAGroupLeavesTheProjectsThatWereChangedSinceAndSaysWhich(t *testing.T) {
	for _, c := range []struct {
		language   settings.LanguagePreference
		used, left string
	}{
		{settings.LanguageEnglish, "nodejs@22.21.0 is used in 2 projects.", "Not undone for beta: changed since then"},
		{settings.LanguageSimplifiedChinese, "2 个项目已使用 nodejs@22.21.0。", "未撤销 beta：这期间又被改过"},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			ta, model, folders := groupApp(t, []string{"alpha", "beta"}, []string{"web", "alpha", "beta"})
			ta.inLanguage(c.language)
			ta.app.useInGroup(model, "web", "nodejs", "22.21.0")
			ta.until("the version to be used in both projects", func() bool { return ta.text(c.used) })
			// Alpha is as vfox left it. Beta was changed since, as by another device: it asks for another version by now.
			vfoxUses(t, folders["alpha"], "22.21.0")
			vfoxUses(t, folders["beta"], "24.11.1")
			// Away from the tasks, to see that the undo that put a project back brings them back.
			ta.app.navigate(destProjects)
			ta.settle()
			ta.undoBeside(c.used)
			ta.until("what the undo left as it is", func() bool { return ta.text(c.left) })
			if ta.text("Undoing…") || ta.text("正在撤销…") {
				t.Errorf("the window still says that the undo goes on beside what it did")
			}
			ta.until("the project that is put back", func() bool { return len(ta.runner.Calls("unuse")) == 1 })
			if unused := ta.runner.Calls("unuse"); unused[0].WorkingDirectory != folders["alpha"] {
				t.Errorf("only alpha is put back: %+v", unused)
			}
			if ta.app.shell.destination.Peek() != destTasks {
				t.Errorf("the page that is shown is %v, not that of the tasks that the undo queued", ta.app.shell.destination.Peek())
			}
			// What is said stays, as the tasks that follow do not push it out.
			ta.settle()
			ta.mustText(c.left)
			if group, _ := model.GroupNamed("web"); len(group.Versions) != 0 {
				t.Errorf("the group remembers %v: it held no version before the change", group.Versions)
			}
		})
	}
}

// A group holds as many projects as the person put in it, and the message stays until it is closed: each kind of them lists the
// first four and says how many more there are, as the web interface does, so that a large group does not make a message taller
// than a window.
func TestTheUndoOfAChangeOfTheVersionOfALargeGroupListsTheFirstFourOfEachKindAndSaysHowManyMore(t *testing.T) {
	for _, c := range []struct {
		language   settings.LanguagePreference
		used, left string
	}{
		{settings.LanguageEnglish, "nodejs@22.21.0 is used in 6 projects.", "Not undone for a, b, c, d, and 2 more: changed since then"},
		{settings.LanguageSimplifiedChinese, "6 个项目已使用 nodejs@22.21.0。", "未撤销 a、b、c、d、另有 2 个：这期间又被改过"},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			names := []string{"a", "b", "c", "d", "e", "f"}
			ta, model, folders := groupApp(t, names, append([]string{"web"}, names...))
			ta.inLanguage(c.language)
			ta.app.useInGroup(model, "web", "nodejs", "22.21.0")
			ta.until("the version to be used in the projects", func() bool { return ta.text(c.used) })
			// Every one was changed since: none asks for what the change set.
			for _, name := range names {
				vfoxUses(t, folders[name], "24.11.1")
			}
			ta.undoBeside(c.used)
			ta.until("what the undo left as it is", func() bool { return ta.text(c.left) })
		})
	}
}

// A project that the undo cannot put back at all is said beside those that it left as they are. What a project asked for before the
// change is read from its file, which may hold what this application does not hand to vfox (`22.*`, with a character that a shell reads
// as a glob), so that no command can be made to put it back: the undo says which project and why, in the words of the window and as
// the web interface says it, in a line of its own after the projects that were changed since. Said without it, the person would believe
// that the first was put back.
func TestTheUndoOfAChangeOfTheVersionOfAGroupSaysAVersionThatVfoxDoesNotTakeBesideTheProjectsThatWereChangedSince(t *testing.T) {
	for _, c := range []struct {
		language               settings.LanguagePreference
		used, changed, refused string
	}{
		{
			settings.LanguageEnglish, "nodejs@22.21.0 is used in 2 projects.", "Not undone for beta: changed since then",
			"Not undone: alpha: vfox takes no version called 22.*",
		},
		{
			settings.LanguageSimplifiedChinese, "2 个项目已使用 nodejs@22.21.0。", "未撤销 beta：这期间又被改过",
			"未撤销：alpha：vfox 不接受名为 22.* 的版本",
		},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			ta, model, folders := groupApp(t, []string{"alpha", "beta"}, []string{"web", "alpha", "beta"})
			// Alpha asks for a version that vfox does not take as the version of the group is used, so that the undo means to put it back.
			vfoxUses(t, folders["alpha"], "22.*")
			ta.inLanguage(c.language)
			ta.app.useInGroup(model, "web", "nodejs", "22.21.0")
			ta.until("the version to be used in both projects", func() bool { return ta.text(c.used) })
			// Alpha is as vfox left it, so that it is to be put back; beta was changed since, as by another device.
			vfoxUses(t, folders["alpha"], "22.21.0")
			vfoxUses(t, folders["beta"], "24.11.1")
			ta.undoBeside(c.used)
			ta.until("what the undo left as it is, and the version that it could not put back", func() bool {
				return ta.text(c.changed + "\n" + c.refused)
			})
			if calls := ta.runner.Calls("use --project nodejs@22.*"); len(calls) != 0 {
				t.Errorf("vfox is asked for a version that it does not take: %+v", calls)
			}
			if ta.text("Not a valid version: 22.*") {
				t.Errorf("the sentence of the client of vfox is said in a window in %s", c.language)
			}
		})
	}
}

// A project that no command puts back is named with why, in the words of the window, where it is all that the undo has to say, and the
// window in Chinese does not say the sentence of the client of vfox, which is English. The projects that could be put back are.
func TestTheUndoOfAChangeOfTheVersionOfAGroupSaysAVersionThatVfoxDoesNotTakeInTheLanguageOfTheWindow(t *testing.T) {
	for _, c := range []struct {
		language      settings.LanguagePreference
		used, refused string
	}{
		{settings.LanguageEnglish, "nodejs@22.21.0 is used in 2 projects.", "Not undone: alpha: vfox takes no version called 22.*"},
		{settings.LanguageSimplifiedChinese, "2 个项目已使用 nodejs@22.21.0。", "未撤销：alpha：vfox 不接受名为 22.* 的版本"},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			ta, model, folders := groupApp(t, []string{"alpha", "beta"}, []string{"web", "alpha", "beta"})
			vfoxUses(t, folders["alpha"], "22.*")
			ta.inLanguage(c.language)
			ta.app.useInGroup(model, "web", "nodejs", "22.21.0")
			ta.until("the version to be used in both projects", func() bool { return ta.text(c.used) })
			for _, name := range []string{"alpha", "beta"} {
				vfoxUses(t, folders[name], "22.21.0")
			}
			ta.undoBeside(c.used)
			ta.until("the version that it could not put back", func() bool { return ta.text(c.refused) })
			ta.until("the project that could be put back", func() bool { return len(ta.runner.Calls("unuse")) == 1 })
			if unused := ta.runner.Calls("unuse"); unused[0].WorkingDirectory != folders["beta"] {
				t.Errorf("only beta is put back: %+v", unused)
			}
			if ta.text("Not a valid version: 22.*") {
				t.Errorf("the sentence of the client of vfox is said in a window in %s", c.language)
			}
			// What is said stays, as the tasks that follow do not push it out.
			ta.settle()
			ta.mustText(c.refused)
		})
	}
}

// A project whose version before the change was read and cannot be written back, such as a partial version of a .tool-versions, is
// left as it is and said so, apart from what was not read; the others are put back.
func TestTheUndoOfAChangeOfTheVersionOfAGroupSaysAVersionThatCannotBeWrittenBack(t *testing.T) {
	for _, c := range []struct {
		language   settings.LanguagePreference
		used, left string
	}{
		{settings.LanguageEnglish, "nodejs@22.21.0 is used in 2 projects.", "Not undone for alpha: the version used before can't be written back"},
		{settings.LanguageSimplifiedChinese, "2 个项目已使用 nodejs@22.21.0。", "未撤销 alpha：之前用的版本无法原样写回"},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			ta, model, folders := groupApp(t, []string{"alpha", "beta"}, []string{"web", "alpha", "beta"})
			// Alpha has no project file, so that vfox reads its .tool-versions: a use turns it into one.
			if err := os.Remove(filepath.Join(folders["alpha"], ".vfox.toml")); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(folders["alpha"], ".tool-versions"), []byte("nodejs 22\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			ta.inLanguage(c.language)
			ta.app.useInGroup(model, "web", "nodejs", "22.21.0")
			ta.until("the version to be used in both projects", func() bool { return ta.text(c.used) })
			ta.undoBeside(c.used)
			ta.until("what the undo left as it is", func() bool { return ta.text(c.left) })
			ta.until("the project that could be put back", func() bool { return len(ta.runner.Calls("unuse")) == 1 })
			if unused := ta.runner.Calls("unuse"); unused[0].WorkingDirectory != folders["beta"] {
				t.Errorf("only beta is put back: %+v", unused)
			}
		})
	}
}

// The snack bars that offer the Undo of a change stay, three at most: the Undo of the first change of a group may be pressed when the
// second is on the screen, and what it put back then was the second one's work, in the projects and in the group. It leaves them all
// as they are and says that they were changed since; the Undo of the second one puts back what it did, the group too.
func TestTheUndoOfAnOlderChangeOfTheVersionOfAGroupDoesNotOverwriteANewerOne(t *testing.T) {
	for _, c := range []struct {
		language            settings.LanguagePreference
		first, second, left string
	}{
		{
			settings.LanguageEnglish, "nodejs@22.21.0 is used in 2 projects.", "nodejs@24.11.1 is used in 2 projects.",
			"Not undone for alpha, beta: changed since then",
		},
		{
			settings.LanguageSimplifiedChinese, "2 个项目已使用 nodejs@22.21.0。", "2 个项目已使用 nodejs@24.11.1。",
			"未撤销 alpha、beta：这期间又被改过",
		},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			ta, model, folders := groupApp(t, []string{"alpha", "beta"}, []string{"web", "alpha", "beta"})
			ta.inLanguage(c.language)
			for _, change := range []struct{ version, used string }{{"22.21.0", c.first}, {"24.11.1", c.second}} {
				ta.app.useInGroup(model, "web", "nodejs", change.version)
				ta.until("the version to be used in both projects", func() bool { return ta.text(change.used) })
				for _, name := range []string{"alpha", "beta"} {
					vfoxUses(t, folders[name], change.version)
				}
			}
			queued := len(model.Tasks.Tasks())
			ta.undoBeside(c.first)
			ta.until("what the undo left as it is", func() bool { return ta.text(c.left) })
			if got := len(model.Tasks.Tasks()); got != queued {
				t.Errorf("the undo of the first change queued %d tasks over the second change", got-queued)
			}
			if group, _ := model.GroupNamed("web"); group.Versions["nodejs"] != "24.11.1" {
				t.Errorf("the group remembers %v, and the second change gave it 24.11.1", group.Versions)
			}
			// The second change is undone all the same: its projects use what they used before it, and the group remembers that.
			ta.undoBeside(c.second)
			ta.until("the group to remember the version that it held before the second change", func() bool {
				group, _ := model.GroupNamed("web")
				return group.Versions["nodejs"] == "22.21.0"
			})
			ta.until("the projects to be put back on it", func() bool { return len(ta.runner.Calls("use --project nodejs@22.21.0")) == 4 })
		})
	}
}

// The undo reads the projects anew, which asks vfox and takes a while for a group: the window does not wait for it, as it does not wait
// for the change itself. A vfox that answers when the test lets it leaves the undo waiting in the middle of its reading, and the press
// of Undo has returned, nothing is queued, and the window says that the undo goes on, with no button that could be pressed a second
// time; the projects are put back once vfox answers, and the message goes.
func TestTheUndoOfAChangeOfTheVersionOfAGroupReadsTheProjectsWhileTheWindowGoesOnAndSaysSo(t *testing.T) {
	for _, c := range []struct {
		language      settings.LanguagePreference
		used, running string
		undo          string
	}{
		{settings.LanguageEnglish, "nodejs@22.21.0 is used in 2 projects.", "Undoing…", "Undo"},
		{settings.LanguageSimplifiedChinese, "2 个项目已使用 nodejs@22.21.0。", "正在撤销…", "撤销"},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			var holding atomic.Bool
			release, reading := make(chan struct{}), make(chan struct{}, 1)
			runner := projectRunner().OnRun("current --json", func(core.ProcessOptions) (core.ProcessOutput, error) {
				if holding.Load() {
					select {
					case reading <- struct{}{}:
					default:
					}
					// The limit is for a test that fails: one that does not lets go long before it.
					select {
					case <-release:
					case <-time.After(20 * time.Second):
					}
				}
				return core.ProcessOutput{Stdout: `{"sdks":[]}`}, nil
			})
			ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
			ta.start()
			model := ta.app.model()
			for _, name := range []string{"alpha", "beta"} {
				if _, err := model.Projects.Add(namedProject(t, name, "")); err != nil {
					t.Fatal(err)
				}
			}
			if err := model.CreateGroup("web"); err != nil {
				t.Fatal(err)
			}
			for _, ref := range model.Projects.List() {
				if _, err := model.AddToGroup("web", ref.Path); err != nil {
					t.Fatal(err)
				}
			}
			ta.settle()
			ta.inLanguage(c.language)
			ta.app.useInGroup(model, "web", "nodejs", "22.21.0")
			ta.until("the version to be used in both projects", func() bool { return ta.text(c.used) })
			for _, ref := range model.Projects.List() {
				vfoxUses(t, ref.Path, "22.21.0")
			}
			queued := len(model.Tasks.Tasks())
			holding.Store(true)
			t.Cleanup(func() { holding.Store(false) })
			ta.undoBeside(c.used)
			select {
			case <-reading:
			case <-time.After(20 * time.Second):
				t.Fatal("vfox was not asked about the projects")
			}
			// The press has returned while vfox has not answered: the undo did nothing yet, and the window answers and says so.
			if got := len(model.Tasks.Tasks()); got != queued {
				t.Errorf("the undo queued %d tasks before the projects were read", got-queued)
			}
			ta.mustText(c.running)
			if _, offered := ta.find(kit.RoleButton, c.undo); offered {
				t.Errorf("the undo can be pressed again while it runs")
			}
			holding.Store(false)
			close(release)
			ta.until("the projects to be put back", func() bool { return len(ta.runner.Calls("unuse")) == 2 })
			if got := len(model.Tasks.Tasks()); got != queued+2 {
				t.Errorf("the undo queued %d tasks, want 2", got-queued)
			}
			ta.until("the message that the undo goes on to go", func() bool { return !ta.text(c.running) })
		})
	}
}

// Two changes of two groups may be undone one after the other while the first still reads its projects: the message that says that an
// undo goes on stays until the last of them has answered, not only until the first has.
func TestTheMessageThatAnUndoGoesOnStaysWhileAnyUndoDoes(t *testing.T) {
	var holding atomic.Bool
	release := map[string]chan struct{}{}
	reading := make(chan string, 2)
	runner := projectRunner().OnRun("current --json", func(options core.ProcessOptions) (core.ProcessOutput, error) {
		if gate, held := release[filepath.Base(options.WorkingDirectory)]; held && holding.Load() {
			select {
			case reading <- filepath.Base(options.WorkingDirectory):
			default:
			}
			select {
			case <-gate:
			case <-time.After(20 * time.Second):
			}
		}
		return core.ProcessOutput{Stdout: `{"sdks":[]}`}, nil
	})
	release["alpha"], release["beta"] = make(chan struct{}), make(chan struct{})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	model := ta.app.model()
	folders := map[string]string{}
	for group, name := range map[string]string{"web": "alpha", "api": "beta"} {
		folders[name] = namedProject(t, name, "")
		if _, err := model.Projects.Add(folders[name]); err != nil {
			t.Fatal(err)
		}
		if err := model.CreateGroup(group); err != nil {
			t.Fatal(err)
		}
		if _, err := model.AddToGroup(group, folders[name]); err != nil {
			t.Fatal(err)
		}
	}
	ta.settle()
	used := map[string]string{}
	for _, change := range []struct{ group, name, version string }{{"web", "alpha", "22.21.0"}, {"api", "beta", "24.11.1"}} {
		used[change.name] = ta.app.T("projectGroupUsed", "sdk", "nodejs", "version", change.version, "count", 1)
		ta.app.useInGroup(model, change.group, "nodejs", change.version)
		ta.until("the version to be used in "+change.name, func() bool { return ta.text(used[change.name]) })
		vfoxUses(t, folders[change.name], change.version)
	}
	holding.Store(true)
	t.Cleanup(func() { holding.Store(false) })
	for _, name := range []string{"alpha", "beta"} {
		ta.undoBeside(used[name])
		select {
		case read := <-reading:
			if read != name {
				t.Fatalf("vfox was asked about %s, want %s", read, name)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("vfox was not asked about %s", name)
		}
	}
	close(release["beta"])
	ta.until("the project of the second undo to be put back", func() bool { return len(ta.runner.Calls("unuse")) == 1 })
	ta.settle()
	ta.mustText("Undoing…")
	close(release["alpha"])
	ta.until("the project of the first undo to be put back", func() bool { return len(ta.runner.Calls("unuse")) == 2 })
	ta.until("the message that an undo goes on to go", func() bool { return !ta.text("Undoing…") })
}

// A window that is closed while an undo goes on, and opened again, counts the undos that it is asked for from nothing: the undo of the window
// before, which answers in this one, must not take one away from the count, or the message of two undos of this window would go with the first
// of them to answer.
func TestTheUndoThatAWindowClosedSinceWasAskedForIsNotCountedInTheNextOne(t *testing.T) {
	// holding says of which folders the reading is held, until their release lets it go.
	holding, release := map[string]*atomic.Bool{}, map[string]chan struct{}{}
	reading := make(chan string, 4)
	runner := projectRunner().OnRun("current --json", func(options core.ProcessOptions) (core.ProcessOutput, error) {
		name := filepath.Base(options.WorkingDirectory)
		if gate := release[name]; gate != nil && holding[name].Load() {
			select {
			case reading <- name:
			default:
			}
			select {
			case <-gate:
			case <-time.After(20 * time.Second):
			}
		}
		return core.ProcessOutput{Stdout: `{"sdks":[]}`}, nil
	})
	names := []string{"alpha", "beta", "gamma"}
	for _, name := range names {
		holding[name], release[name] = &atomic.Bool{}, make(chan struct{})
		t.Cleanup(func() { holding[name].Store(false) })
	}
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	model := ta.app.model()
	folders := map[string]string{}
	for _, name := range names {
		folders[name] = namedProject(t, name, "")
		if _, err := model.Projects.Add(folders[name]); err != nil {
			t.Fatal(err)
		}
		if err := model.CreateGroup(name); err != nil {
			t.Fatal(err)
		}
		if _, err := model.AddToGroup(name, folders[name]); err != nil {
			t.Fatal(err)
		}
	}
	ta.settle()
	use := func(name string) string {
		said := ta.app.T("projectGroupUsed", "sdk", "nodejs", "version", "22.21.0", "count", 1)
		ta.app.useInGroup(model, name, "nodejs", "22.21.0")
		ta.until("the version to be used in "+name, func() bool { return ta.text(said) })
		vfoxUses(t, folders[name], "22.21.0")
		return said
	}
	undo := func(name, said string) {
		holding[name].Store(true)
		ta.undoBeside(said)
		// The window asks vfox about the folders of the projects of its own, those that the test let go already among them.
		for deadline := time.After(20 * time.Second); ; {
			select {
			case read := <-reading:
				if read == name {
					return
				}
			case <-deadline:
				t.Fatalf("vfox was not asked about %s", name)
			}
		}
	}
	undo("alpha", use("alpha"))
	ta.app.releaseWindow()
	ta.app.openWindow()
	// The registry of the new window collects its texts too, which the test reads.
	ta.app.env.Reg.CollectText = true
	ta.settle()
	close(release["alpha"])
	ta.until("the project of the window before to be put back", func() bool { return len(ta.runner.Calls("unuse")) == 1 })
	ta.settle()
	for _, name := range []string{"beta", "gamma"} {
		undo(name, use(name))
	}
	close(release["beta"])
	ta.until("the project of the first undo of this window to be put back", func() bool { return len(ta.runner.Calls("unuse")) == 2 })
	ta.settle()
	ta.mustText("Undoing…")
	close(release["gamma"])
	ta.until("the project of the second undo of this window to be put back", func() bool { return len(ta.runner.Calls("unuse")) == 3 })
	ta.until("the message that an undo goes on to go", func() bool { return !ta.text("Undoing…") })
}
