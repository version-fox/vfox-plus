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
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// inLanguage has the window speak language, which it does from the next frame.
func (ta *testApp) inLanguage(language settings.LanguagePreference) {
	ta.t.Helper()
	ta.updateSettings(func(s *settings.AppSettings) { s.Language = language })
	ta.frame()
}

// What is wrong with a project of a group is looked at again whenever a project joins the group while its dialog is open, and not
// only when the number of the groups changes, which a project that joins leaves as it is: the note of a folder that is missing
// comes with the project.
func TestAProjectThatJoinsAGroupWhoseDialogIsOpenIsLookedAtAtOnce(t *testing.T) {
	ta, model, folders := groupApp(t, []string{"alpha", "beta"}, []string{"web", "alpha"})
	ta.app.showGroup(model, "web")
	ta.settle()
	ta.mustText(folders["alpha"])
	// The folder of the other project is gone before it joins, so that there is something wrong with it to find.
	if err := os.RemoveAll(folders["beta"]); err != nil {
		t.Fatal(err)
	}
	if _, err := model.AddToGroup("web", folders["beta"]); err != nil {
		t.Fatal(err)
	}
	note := ta.app.T("projectGroupMissing") + " " + folders["beta"]
	ta.until("the note of the folder that is missing", func() bool { return ta.text(note) })
	if ta.text(ta.app.T("projectGroupMissing") + " " + folders["alpha"]) {
		t.Errorf("the project whose folder is there has the note: %q", ta.texts())
	}
}

// The buttons of the rows of the dialog of a group are alike, so the tooltip of each says what it does and its name which row it is
// of: assistive technology reads the name, and a row that is not told apart from the others is not one that a person can act on.
func TestTheButtonsOfTheRowsOfAGroupAreNamedByTheRow(t *testing.T) {
	ta, model, _ := groupApp(t, []string{"alpha", "beta"}, []string{"web", "alpha", "beta"})
	ta.updateSettings(func(s *settings.AppSettings) {
		groups := settings.CloneGroups(s.Groups)
		groups[0].Versions = map[string]string{"nodejs": "24.11.1", "maven": "3.9.16"}
		s.Groups = groups
	})
	ta.app.showGroup(model, "web")
	ta.settle()
	ta.mustBeNamedApart("Remove from group", "Remove from group alpha", "Remove from group beta")
	ta.mustBeNamedApart("Use again in every project", "Use again in every project maven", "Use again in every project nodejs")
}

// The group that a dialog holds may be gone while the dialog is open, as another device deletes or renames it: all that the dialog
// could do to it would be refused, so it closes, and says why. A rename that its own button makes is no reason to close.
func TestTheDialogOfAGroupThatIsGoneClosesAndSaysSo(t *testing.T) {
	const gone = "That group is not in the list."

	t.Run("another device deletes it", func(t *testing.T) {
		ta, model, _ := groupApp(t, []string{"alpha"}, []string{"web", "alpha"})
		ta.app.showGroup(model, "web")
		ta.settle()
		ta.mustButton("Rename")
		if _, err := model.DeleteGroup("web"); err != nil {
			t.Fatal(err)
		}
		ta.until("the dialog to close", func() bool { return !ta.app.env.HasDialog() })
		ta.settle()
		ta.mustText(gone)
	})

	t.Run("another device renames it", func(t *testing.T) {
		ta, model, _ := groupApp(t, []string{"alpha"}, []string{"web", "alpha"})
		ta.app.showGroup(model, "web")
		ta.settle()
		if err := model.RenameGroup("web", "site"); err != nil {
			t.Fatal(err)
		}
		ta.until("the dialog to close", func() bool { return !ta.app.env.HasDialog() })
		ta.settle()
		ta.mustText(gone)
	})

	t.Run("its own button renames it", func(t *testing.T) {
		ta, model, _ := groupApp(t, []string{"alpha"}, []string{"web", "alpha"})
		ta.app.showGroup(model, "web")
		ta.settle()
		ta.button("Rename")
		field, ok := ta.find(kit.RoleTextField, "Name")
		if !ok {
			t.Fatalf("no field for the name: %q", ta.texts())
		}
		// The dialog of the name is over the dialog of the group, which has a button of the same name: Enter sends the name.
		ta.fill(field, "site", true)
		ta.until("the group renamed", func() bool { _, there := model.GroupNamed("site"); return there })
		ta.settle()
		if !ta.app.env.HasDialog() {
			t.Fatalf("the dialog of the group closed as the group was renamed: %q", ta.texts())
		}
		ta.mustText("site")
		if ta.text(gone) {
			t.Errorf("a group that was renamed is said to be gone: %q", ta.texts())
		}
	})

	t.Run("its own button deletes it", func(t *testing.T) {
		ta, model, _ := groupApp(t, []string{"alpha"}, []string{"web", "alpha"})
		ta.app.showGroup(model, "web")
		ta.settle()
		ta.button("Delete group")
		ta.until("the group deleted", func() bool { _, there := model.GroupNamed("web"); return !there })
		ta.settle()
		ta.mustText("Deleted group web.")
		if ta.text(gone) {
			t.Errorf("a group that the dialog deleted is said to be gone: %q", ta.texts())
		}
	})
}

// The reasons that a group cannot be changed are said in the words of the window, as the other interfaces say them, and not as the
// state says them in English: the window is Chinese for a person who chose it.
func TestTheReasonsThatAGroupCannotBeChangedAreSaidInTheLanguageOfTheWindow(t *testing.T) {
	ta := defaultApp(t)
	for _, c := range []struct {
		language settings.LanguagePreference
		want     map[error]string
	}{
		{settings.LanguageEnglish, map[error]string{
			state.ErrNoGroup:        "That group is not in the list.",
			state.ErrGroupNameTaken: "Another group has this name.",
			state.ErrGroupNameLong:  "The name of the group is too long.",
			state.ErrGroupNameEmpty: "Give the group a name.",
		}},
		{settings.LanguageSimplifiedChinese, map[error]string{
			state.ErrNoGroup:        "列表中没有这个分组。",
			state.ErrGroupNameTaken: "已有另一个分组使用这个名称。",
			state.ErrGroupNameLong:  "分组名称太长。",
			state.ErrGroupNameEmpty: "请给分组起个名字。",
		}},
	} {
		ta.inLanguage(c.language)
		for reason, want := range c.want {
			if got := ta.app.describeError(reason); got != want {
				t.Errorf("%s: %q is said as %q, want %q", c.language, reason, got, want)
			}
			// The state wraps what it refuses with, so that the reason is found inside what it says.
			if got := ta.app.describeError(fmt.Errorf("renaming: %w", reason)); got != want {
				t.Errorf("%s: %q, wrapped, is said as %q, want %q", c.language, reason, got, want)
			}
		}
	}
}

// The field of the name of a group says why a name cannot be one in the words that the computer refuses it in to the other
// interfaces (refusalGroupName*), as the person types and when they make the group, in the language of the window.
func TestTheFieldOfTheNameOfAGroupSaysWhyANameCannotBeOneInTheWordsOfTheRefusals(t *testing.T) {
	for _, c := range []struct {
		language           settings.LanguagePreference
		empty, long, taken string
	}{
		{settings.LanguageEnglish, "Give the group a name.", "The name of the group is too long.", "Another group has this name."},
		{settings.LanguageSimplifiedChinese, "请给分组起个名字。", "分组名称太长。", "已有另一个分组使用这个名称。"},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			ta, model, _ := groupApp(t, []string{"alpha"}, []string{"web", "alpha"})
			ta.inLanguage(c.language)
			ta.app.askGroupName(model, "", nil)
			ta.settle()
			ta.button(ta.app.T("projectGroupCreate"))
			ta.mustText(c.empty)
			field := func() *kit.Node {
				n, _ := ta.find(kit.RoleTextField, ta.app.T("projectGroupNameLabel"))
				return n
			}
			ta.fill(field(), "web", false)
			ta.mustText(c.taken)
			ta.fill(field(), strings.Repeat("x", state.MaxGroupName+1), false)
			ta.mustText(c.long)
		})
	}
}

// The notices that count the projects of a group agree with the number: one project, and two, in the words of each language.
func TestTheNoticesOfAGroupAgreeWithTheNumberOfItsProjects(t *testing.T) {
	ta := defaultApp(t)
	for _, c := range []struct {
		language settings.LanguagePreference
		count    int
		using    string
		used     string
	}{
		{settings.LanguageEnglish, 1, "Using nodejs@24 in 1 project.", "nodejs@24 is used in 1 project."},
		{settings.LanguageEnglish, 2, "Using nodejs@24 in 2 projects.", "nodejs@24 is used in 2 projects."},
		{settings.LanguageSimplifiedChinese, 1, "正在 1 个项目中使用 nodejs@24。", "1 个项目已使用 nodejs@24。"},
		{settings.LanguageSimplifiedChinese, 3, "正在 3 个项目中使用 nodejs@24。", "3 个项目已使用 nodejs@24。"},
	} {
		ta.inLanguage(c.language)
		if got := ta.app.T("projectGroupUsing", "sdk", "nodejs", "version", "24", "count", c.count); got != c.using {
			t.Errorf("%s, %d: %q, want %q", c.language, c.count, got, c.using)
		}
		if got := ta.app.T("projectGroupUsed", "sdk", "nodejs", "version", "24", "count", c.count); got != c.used {
			t.Errorf("%s, %d: %q, want %q", c.language, c.count, got, c.used)
		}
	}
}

// What a group says it holds, and the projects that it leaves out, are lists, which the language writes with its own separator.
func TestTheListsOfAGroupFollowTheSeparatorOfTheLanguage(t *testing.T) {
	group := settings.ProjectGroup{
		Name: "web", Projects: []string{"/work/a", "/work/b"}, Versions: map[string]string{"nodejs": "22.21.0", "maven": "3.9.16"},
	}
	ta, model, folders := groupApp(t, []string{"alpha", "beta"}, []string{"web", "alpha", "beta"})
	// Both folders are gone when the group is used, so that the projects that it leaves out are two.
	for _, name := range []string{"alpha", "beta"} {
		if err := os.RemoveAll(folders[name]); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		language settings.LanguagePreference
		summary  string
		left     string
	}{
		{settings.LanguageEnglish, "2 projects · maven 3.9.16, nodejs 22.21.0", "Left out: alpha: The folder is missing, beta: The folder is missing"},
		{settings.LanguageSimplifiedChinese, "2 个项目 · maven 3.9.16、nodejs 22.21.0", "已跳过：alpha：文件夹不存在、beta：文件夹不存在"},
	} {
		ta.inLanguage(c.language)
		if got := ta.app.groupSummary(group); got != c.summary {
			t.Errorf("%s: the summary of the group is %q, want %q", c.language, got, c.summary)
		}
		ta.app.useInGroup(model, "web", "nodejs", "24.11.1")
		ta.until("what the group leaves out", func() bool { return ta.text(c.left) })
	}
}
