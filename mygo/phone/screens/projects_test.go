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

import (
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// projectFake is a computer with four projects: app, whose tools are fine, can be
// installed, have a candidate or lack their plugin; web, a development container with
// no .vfox.toml; broken, which cannot be read; and new, which vfox has not answered
// about yet.
func projectFake(t *testing.T) *sdkFake {
	t.Helper()
	fake := newSDKFake(t)
	fake.Inventory = remote.Inventory{
		Vfox: remote.VfoxStatus{Availability: remote.AvailabilityReady, Version: "1.1.0"},
		Installed: remote.Section[[]remote.InstalledSdk]{Value: []remote.InstalledSdk{
			{Name: "nodejs", Versions: []string{"22.21.0", "20.19.5"}, Current: "22.21.0", HasCurrent: true},
			{Name: "golang", Versions: []string{"1.26.2"}, Current: "1.26.2", HasCurrent: true},
			{Name: "java", Versions: []string{"21.0.8-tem"}},
			{Name: "ruby"},
		}},
		Complete: true,
	}
	fake.Projects = &remote.Projects{
		Projects: []remote.Project{
			{Path: "/home/me/app", Name: "app", Source: remote.ProjectAdded, File: true, Missing: 3, Tools: []remote.ProjectTool{
				{Sdk: "nodejs", Required: "22", Current: "22.21.0", Plugin: true},
				{Sdk: "golang", Required: "1.28.1", Plugin: true},
				{Sdk: "java", Required: "21", Plugin: true, Candidates: []string{"21.0.8-tem", "21.0.7-tem"}},
				{Sdk: "bun", Required: "1.3"},
			}},
			{Path: "/workspaces/web", Name: "web", Source: remote.ProjectContainer},
			{Path: "/home/me/broken", Name: "broken", Source: remote.ProjectAdded, Error: "permission denied"},
			{Path: "/home/me/new", Name: "new", Source: remote.ProjectAdded, Loading: true},
		},
		Suggestions: []string{"/workspaces/docs"},
	}
	return fake
}

// projectWindow returns the window of a phone paired with fake, on the projects tab.
func projectWindow(t *testing.T, fake *sdkFake) (*Root, *ui.Tester) {
	t.Helper()
	root := sdkRoot(t, fake)
	root.App().SelectTab(app.TabProjects)
	return root, sdkWindow(t, root)
}

// projectOpen opens the page of the project in path.
func projectOpen(t *testing.T, root *Root, tt *ui.Tester, path string) {
	t.Helper()
	if !root.App().Push(app.Page{Kind: app.PageProject, Name: path}) {
		t.Fatalf("the page of the project %s was refused", path)
	}
	sdkSettle(tt)
}

// projectRequests returns the bodies of the posts to path.
func projectRequests(t *testing.T, fake *sdkFake, path string) []string {
	t.Helper()
	var out []string
	for _, call := range fake.Requests(http.MethodPost, path) {
		out = append(out, call.Body)
	}
	return out
}

func TestTheProjectsTabListsHowEachProjectStands(t *testing.T) {
	fake := projectFake(t)
	_, tt := projectWindow(t, fake)
	sdkWaitText(t, tt, "3 missing")
	for _, want := range []string{
		"Projects", "Add project", "app", "/home/me/app", "web", "Dev container", "No .vfox.toml", "permission denied",
		"Loading…", "Found in development containers", "docs", "/workspaces/docs", "Add",
	} {
		if !sdkHasText(tt, want) {
			t.Errorf("the tab has no %q; the frame shows %q", want, tt.Texts())
		}
	}
	sdkShot(t, tt, "projects-list")
}

func TestProjectStates(t *testing.T) {
	tasksInEnglish(t)
	tools := func(n int) []remote.ProjectTool { return make([]remote.ProjectTool, n) }
	for _, tc := range []struct {
		project remote.Project
		want    string
		bad     bool
	}{
		{remote.Project{Error: "gone", Loading: true}, "gone", true},
		{remote.Project{Loading: true}, "Loading…", false},
		{remote.Project{}, "No .vfox.toml", false},
		{remote.Project{File: true, Missing: 2, Tools: tools(3)}, "2 missing", true},
		{remote.Project{File: true, Tools: tools(1)}, "1 tool", false},
		{remote.Project{File: true, Tools: tools(2)}, "2 tools", false},
		{remote.Project{File: true}, "0 tools", false},
	} {
		if got, bad := projectState(tc.project); got != tc.want || bad != tc.bad {
			t.Errorf("the state of %+v is %q (bad %v), want %q (bad %v)", tc.project, got, bad, tc.want, tc.bad)
		}
	}
}

func TestAProjectRowOpensItsPage(t *testing.T) {
	fake := projectFake(t)
	root, tt := projectWindow(t, fake)
	sdkWaitText(t, tt, "3 missing")
	if err := tt.Click("app"); err != nil {
		t.Fatalf("Click(app): %v", err)
	}
	sdkSettle(tt)
	want := app.Page{Kind: app.PageProject, Name: "/home/me/app"}
	if top, ok := root.App().Top(); !ok || top != want {
		t.Errorf("the page is %v (%v), want %v", top, ok, want)
	}
}

// A project in a group has the name of the group after its name, as the desktop and the web interface have it; a project in no group
// has none, so that the group's name is said once for the one project in it.
func TestAProjectInAGroupShowsTheNameOfItsGroup(t *testing.T) {
	fake := projectFake(t)
	fake.Projects = &remote.Projects{Projects: []remote.Project{
		{Path: "/home/me/app", Name: "app", Source: remote.ProjectAdded, File: true, Group: "Frontend"},
		{Path: "/home/me/api", Name: "api", Source: remote.ProjectAdded, File: true},
	}}
	_, tt := projectWindow(t, fake)
	sdkWaitText(t, tt, "api")
	if !sdkHasText(tt, "Frontend") {
		t.Fatalf("the row of app in the group Frontend has no tag of it; the frame shows %q", tt.Texts())
	}
	count := 0
	for _, text := range tt.Texts() {
		if text == "Frontend" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("the group Frontend is said %d times, want once (for app alone): %q", count, tt.Texts())
	}
	sdkShot(t, tt, "projects-group")
}

func TestASuggestedFolderIsAdded(t *testing.T) {
	fake := projectFake(t)
	_, tt := projectWindow(t, fake)
	sdkWaitText(t, tt, "/workspaces/docs")
	if err := tt.Click("Add"); err != nil {
		t.Fatalf("Click(Add): %v; the frame shows %q", err, tt.Texts())
	}
	sdkWait(t, tt, "the folder is not added", func() bool { return len(fake.Requests("POST", "/api/projects")) == 1 })
	if got := projectRequests(t, fake, "/api/projects")[0]; got != `{"path":"/workspaces/docs"}` {
		t.Errorf("the phone added %s", got)
	}
	// The folder is a project now, and not a suggestion.
	sdkWait(t, tt, "the suggestion stays", func() bool { return !sdkHasText(tt, "Found in development containers") })
}

func TestWithoutProjectsTheTabSaysWhatTheyAreAndAddsOne(t *testing.T) {
	fake := projectFake(t)
	fake.Projects = &remote.Projects{}
	_, tt := projectWindow(t, fake)
	sdkWaitText(t, tt, "No projects yet")
	if !sdkHasText(tt, "Add the folder of a project to see the versions that its .vfox.toml asks for.") {
		t.Errorf("the empty tab does not say what projects are; the frame shows %q", tt.Texts())
	}
	sdkShot(t, tt, "projects-empty-no-suggestions")
	// With nothing to suggest, the dialog says where folders are added.
	if err := tt.Click("Add project"); err != nil {
		t.Fatalf("Click(Add project): %v", err)
	}
	sdkSettle(tt)
	const where = "Add project folders on the computer; the folders of development containers appear here."
	if !sdkHasText(tt, where) {
		t.Errorf("the dialog does not say where folders are added; the frame shows %q", tt.Texts())
	}
	sdkShot(t, tt, "projects-add-dialog-empty")
}

func TestTheDialogAddsASuggestedFolderAndCloses(t *testing.T) {
	fake := projectFake(t)
	fake.Projects = &remote.Projects{Suggestions: []string{"/workspaces/docs", "/workspaces/api"}}
	root, tt := projectWindow(t, fake)
	sdkWaitText(t, tt, "No projects yet")
	if err := tt.Click("Add project"); err != nil {
		t.Fatalf("Click(Add project): %v", err)
	}
	sdkSettle(tt)
	// The dialog lists the suggestions, which the tab behind it lists too.
	inDialog, inTab := 0, 0
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleListItem && n.Name == "/workspaces/api" {
			if n.Modal {
				inDialog++
			} else {
				inTab++
			}
		}
	}
	if inDialog != 1 || inTab != 1 {
		t.Fatalf("the dialog does not list the suggestions; the frame shows %q", tt.Texts())
	}
	sdkShot(t, tt, "projects-add-dialog")
	// The buttons of the tab are covered, so the click reaches the first button of the
	// dialog.
	if err := tt.Click("Add"); err != nil {
		t.Fatalf("Click(Add): %v", err)
	}
	sdkWait(t, tt, "the folder is not added", func() bool { return len(fake.Requests("POST", "/api/projects")) == 1 })
	if got := projectRequests(t, fake, "/api/projects")[0]; got != `{"path":"/workspaces/docs"}` {
		t.Errorf("the dialog added %s", got)
	}
	sdkSettle(tt)
	if sdkHasText(tt, "Close") {
		t.Errorf("the dialog stays after the folder was added; the frame shows %q", tt.Texts())
	}
}

func TestAnOlderComputerSaysThatItMustBeUpdated(t *testing.T) {
	fake := projectFake(t)
	fake.Projects = nil
	root, tt := projectWindow(t, fake)
	const old = "Update vfox+ on the computer to see its projects here."
	sdkWaitText(t, tt, old)
	if sdkHasText(tt, "Add project") {
		t.Errorf("a computer without projects offers to add one; the frame shows %q", tt.Texts())
	}
	projectOpen(t, root, tt, "/home/me/app")
	sdkWaitText(t, tt, old)
}

func TestTheProjectPageSaysHowVfoxAnswersEachTool(t *testing.T) {
	fake := projectFake(t)
	root, tt := projectWindow(t, fake)
	projectOpen(t, root, tt, "/home/me/app")
	sdkWaitText(t, tt, "nodejs 22")
	for _, want := range []string{
		"app", "/home/me/app", "nodejs 22", "Uses 22.21.0", "golang 1.28.1", "Not installed", "java 21",
		"Installed: 21.0.8-tem, 21.0.7-tem", "Use 21.0.8-tem", "bun 1.3", "Plugin not added", "Install missing (2)", "Add tool",
	} {
		if !sdkHasText(tt, want) {
			t.Errorf("the page has no %q; the frame shows %q", want, tt.Texts())
		}
	}
	sdkShot(t, tt, "project-page")

	// A tool of a plugin that is added opens it; one without does not.
	if err := tt.Click("bun 1.3"); err == nil {
		sdkSettle(tt)
		if pages := root.App().Pages(); len(pages) != 1 {
			t.Errorf("a plugin that is not added was opened: %v", pages)
		}
	}
	if err := tt.Click("nodejs 22"); err != nil {
		t.Fatalf("Click(nodejs 22): %v", err)
	}
	sdkSettle(tt)
	if top, _ := root.App().Top(); top != (app.Page{Kind: app.PageSDK, Name: "nodejs"}) {
		t.Errorf("the page is %v, want that of nodejs", top)
	}
}

// A .vfox.toml may name anything, and vfox takes a version into the paths of its
// folders (version-fox/vfox#899): the computer says which tools it may not be
// asked for, and the page offers nothing that installs them.
func TestAToolThatTheComputerRefusesSaysWhyAndIsNotInstalled(t *testing.T) {
	fake := projectFake(t)
	fake.Projects = &remote.Projects{Projects: []remote.Project{
		{Path: "/home/me/bad", Name: "bad", Source: remote.ProjectAdded, File: true, Missing: 2, Tools: []remote.ProjectTool{
			{Sdk: "gradle", Required: "x?/../../../../Documents", Refused: remote.RefusedPath},
			{Sdk: "nodejs", Required: "-x", Plugin: true, Refused: remote.RefusedName},
		}},
	}}
	root, tt := projectWindow(t, fake)
	projectOpen(t, root, tt, "/home/me/bad")
	sdkWaitText(t, tt, "nodejs -x")
	for _, want := range []string{
		"gradle x?/../../../../Documents", "Refused: with a path as a name or version, vfox could delete other folders",
		"Refused: vfox takes no such plugin name or version",
	} {
		if !sdkHasText(tt, want) {
			t.Errorf("the page has no %q; the frame shows %q", want, tt.Texts())
		}
	}
	if sdkHasText(tt, "Install") || sdkHasText(tt, "Install missing (2)") || sdkHasText(tt, "Install missing (1)") {
		t.Errorf("an installation is offered: %q", tt.Texts())
	}
	sdkShot(t, tt, "project-refused")
}

// A computer from before it said which tools it refuses leaves `refused` out of every tool, and a
// .vfox.toml may name anything: the phone offers no installation of a version that is a path, and
// sends none, whatever the computer answers.
func TestAToolWhoseVersionIsAPathIsNotInstalledThoughTheComputerDoesNotRefuseIt(t *testing.T) {
	fake := projectFake(t)
	fake.Projects = &remote.Projects{Projects: []remote.Project{
		{Path: "/home/me/bad", Name: "bad", Source: remote.ProjectAdded, File: true, Missing: 1, Tools: []remote.ProjectTool{
			{Sdk: "testsdk", Required: "x/../../../../Documents", Plugin: true},
		}},
	}}
	root, tt := projectWindow(t, fake)
	projectOpen(t, root, tt, "/home/me/bad")
	sdkWaitText(t, tt, "testsdk x/../../../../Documents")
	const why = "Refused: with a path as a name or version, vfox could delete other folders"
	if !sdkHasText(tt, why) {
		t.Errorf("the page does not say why the tool is not installed; the frame shows %q", tt.Texts())
	}
	for _, offered := range []string{"Install", "Install missing (1)"} {
		if sdkHasText(tt, offered) || tt.Click(offered) == nil {
			t.Errorf("the page offers %q for a version that is a path", offered)
		}
	}
	// The overview lists the project that misses a version, and offers no installation either.
	root.App().Pop()
	root.App().SelectTab(app.TabOverview)
	sdkWaitText(t, tt, "bad: 1 version is missing")
	sdkSettle(tt)
	if sdkHasText(tt, "Install") || tt.Click("Install") == nil {
		t.Errorf("the overview offers to install a version that is a path; the frame shows %q", tt.Texts())
	}
	sdkSettle(tt)
	// The phone renews its session when it opens (#179), which asks for no installation.
	var posts []sdkCall
	for _, post := range fake.Requests(http.MethodPost, "/api/") {
		if post.Path != "/api/session/renew" {
			posts = append(posts, post)
		}
	}
	if len(posts) != 0 {
		t.Errorf("the phone asked the computer for %+v", posts)
	}
}

// Asked to install what a project misses, a computer that does not refuse a version that is a path
// installs it with the others, for it takes the tools from the project: the phone then asks for the
// tools that may be installed one by one, by their own buttons, and not for the project.
func TestAProjectWithAToolThatIsAPathIsInstalledToolByToolWhereTheComputerDoesNotRefuseIt(t *testing.T) {
	fake := projectFake(t)
	fake.Projects = &remote.Projects{Projects: []remote.Project{
		{Path: "/home/me/mixed", Name: "mixed", Source: remote.ProjectAdded, File: true, Missing: 2, Tools: []remote.ProjectTool{
			{Sdk: "golang", Required: "1.28.1", Plugin: true},
			{Sdk: "testsdk", Required: "x/../../../../Documents", Plugin: true},
		}},
	}}
	root, tt := projectWindow(t, fake)
	projectOpen(t, root, tt, "/home/me/mixed")
	sdkWaitText(t, tt, "golang 1.28.1")
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, "Install missing") {
			t.Errorf("the page asks the computer to install what the project misses (%q); the frame shows %q", text, tt.Texts())
		}
	}
	if !sdkHasText(tt, "Refused: with a path as a name or version, vfox could delete other folders") {
		t.Errorf("the page does not say why the tool is not installed; the frame shows %q", tt.Texts())
	}
	// The one button of the page installs the tool that may be installed.
	if err := tt.Click("Install"); err != nil {
		t.Fatalf("Click(Install): %v; the frame shows %q", err, tt.Texts())
	}
	sdkWait(t, tt, "the tool is not installed", func() bool { return len(sdkTaskRequests(t, fake)) == 1 })
	want := remote.TaskRequest{Operation: remote.RequestInstall, Sdk: "golang", Version: "1.28.1"}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v", got, want)
	}
	sdkSettle(tt)
	if posts := fake.Requests(http.MethodPost, "/api/projects/install"); len(posts) != 0 {
		t.Errorf("the phone asked the computer to install what the project misses: %+v", posts)
	}
	if got := len(sdkTaskRequests(t, fake)); got != 1 {
		t.Errorf("%d tasks, want the one of golang", got)
	}
}

func TestToolStatesInChinese(t *testing.T) {
	i18n.SetLanguage(i18n.Chinese)
	t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
	for want, tool := range map[string]remote.ProjectTool{
		"使用 22.21.0":       {Current: "22.21.0", Plugin: true},
		"插件未添加":            {},
		"已装：21.0.8、21.0.7": {Plugin: true, Candidates: []string{"21.0.8", "21.0.7"}},
		"未安装":              {Plugin: true},
		"已拒绝：名称或版本是路径时，vfox 可能删除其他文件夹": {Required: "x/../../..", Refused: remote.RefusedPath},
		"已拒绝：vfox 不接受这样的插件名或版本":        {Required: "20 || 22", Plugin: true, Refused: remote.RefusedName},
	} {
		if got := toolState(tool); got != want {
			t.Errorf("the state of %+v is %q, want %q", tool, got, want)
		}
	}
}

func TestInstallingAToolAndTheMissingOnes(t *testing.T) {
	fake := projectFake(t)
	root, tt := projectWindow(t, fake)
	projectOpen(t, root, tt, "/home/me/app")
	sdkWaitText(t, tt, "Install missing (2)")
	// The first button that installs one tool is the one of golang.
	if err := tt.Click("Install"); err != nil {
		t.Fatalf("Click(Install): %v", err)
	}
	sdkWait(t, tt, "the tool is not installed", func() bool { return len(sdkTaskRequests(t, fake)) == 1 })
	want := remote.TaskRequest{Operation: remote.RequestInstall, Sdk: "golang", Version: "1.28.1"}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v", got, want)
	}
	// While it is installed, the tool shows the progress, and the button installs the
	// other one.
	sdkWait(t, tt, "the dock does not show the task", func() bool { return sdkHasText(tt, "Install golang@1.28.1") })
	sdkSettle(tt)
	if err := tt.Click("Install missing (2)"); err != nil {
		t.Fatalf("Click(Install missing (2)): %v", err)
	}
	sdkWait(t, tt, "the missing versions are not installed", func() bool {
		return len(fake.Requests("POST", "/api/projects/install")) == 1
	})
	if got := projectRequests(t, fake, "/api/projects/install")[0]; got != `{"path":"/home/me/app"}` {
		t.Errorf("the phone installed %s", got)
	}
	// With both installing, there is nothing left to ask for.
	sdkWait(t, tt, "the dock does not count the tasks", func() bool { return sdkHasText(tt, "Queued · 2 queued") })
	sdkSettle(tt)
	if err := tt.Click("Install missing (2)"); err == nil {
		sdkSettle(tt)
		if n := len(fake.Requests("POST", "/api/projects/install")); n != 1 {
			t.Errorf("%d installations, want the first one only: the button is disabled while all of them run", n)
		}
	}
	if sdkHasText(tt, "Install") {
		t.Errorf("a tool that is installed already offers to install it; the frame shows %q", tt.Texts())
	}
}

func TestUsingACandidateInTheProject(t *testing.T) {
	fake := projectFake(t)
	root, tt := projectWindow(t, fake)
	projectOpen(t, root, tt, "/home/me/app")
	sdkWaitText(t, tt, "Use 21.0.8-tem")
	if err := tt.Click("Use 21.0.8-tem"); err != nil {
		t.Fatalf("Click(Use 21.0.8-tem): %v", err)
	}
	sdkWait(t, tt, "the use is not queued", func() bool { return len(sdkTaskRequests(t, fake)) == 1 })
	want := remote.TaskRequest{
		Operation: remote.RequestUse, Sdk: "java", Version: "21.0.8-tem", Scope: remote.ScopeProject, Path: "/home/me/app",
	}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v", got, want)
	}
}

// TestAnOlderCandidateIsUsedFromTheMenu checks that every installed version that
// the version of a tool stands for can be used, the older ones from the menu.
func TestAnOlderCandidateIsUsedFromTheMenu(t *testing.T) {
	fake := projectFake(t)
	root, tt := projectWindow(t, fake)
	projectOpen(t, root, tt, "/home/me/app")
	sdkWaitText(t, tt, "Use 21.0.8-tem")
	if err := tt.Click("More versions: java"); err != nil {
		t.Fatalf("Click(More versions: java): %v", err)
	}
	sdkSettle(tt)
	if err := tt.Click("Use 21.0.7-tem"); err != nil {
		t.Fatalf("Click(Use 21.0.7-tem): %v", err)
	}
	sdkWait(t, tt, "the use is not queued", func() bool { return len(sdkTaskRequests(t, fake)) == 1 })
	want := remote.TaskRequest{
		Operation: remote.RequestUse, Sdk: "java", Version: "21.0.7-tem", Scope: remote.ScopeProject, Path: "/home/me/app",
	}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v", got, want)
	}
}

func TestAToolIsRemovedFromTheProject(t *testing.T) {
	fake := projectFake(t)
	root, tt := projectWindow(t, fake)
	projectOpen(t, root, tt, "/home/me/app")
	sdkWaitText(t, tt, "nodejs 22")
	if err := tt.Click("Actions: nodejs"); err != nil {
		t.Fatalf("Click(Actions: nodejs): %v", err)
	}
	sdkSettle(tt)
	sdkShot(t, tt, "project-tool-menu")
	if err := tt.Click("Remove from project"); err != nil {
		t.Fatalf("Click(Remove from project): %v", err)
	}
	sdkWait(t, tt, "the removal is not queued", func() bool { return len(sdkTaskRequests(t, fake)) == 1 })
	want := remote.TaskRequest{Operation: remote.RequestUnuse, Sdk: "nodejs", Scope: remote.ScopeProject, Path: "/home/me/app"}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v", got, want)
	}
	// A version that was in effect is offered back: Undo uses it again, as the file wrote it.
	sdkWaitText(t, tt, "Removed nodejs from app")
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("Click(Undo): %v", err)
	}
	sdkWait(t, tt, "the undo is not queued", func() bool { return len(sdkTaskRequests(t, fake)) == 2 })
	want = remote.TaskRequest{Operation: remote.RequestUse, Sdk: "nodejs", Version: "22", Scope: remote.ScopeProject, Path: "/home/me/app"}
	if got := sdkTaskRequests(t, fake)[1]; got != want {
		t.Errorf("the undo is %+v, want %+v", got, want)
	}
}

// A tool whose version is not installed could not be put back, so it is removed only after a question.
func TestAToolThatIsNotInstalledIsRemovedOnlyWhenConfirmed(t *testing.T) {
	fake := projectFake(t)
	root, tt := projectWindow(t, fake)
	projectOpen(t, root, tt, "/home/me/app")
	sdkWaitText(t, tt, "golang 1.28.1")
	if err := tt.Click("Actions: golang"); err != nil {
		t.Fatalf("Click(Actions: golang): %v", err)
	}
	sdkSettle(tt)
	if err := tt.Click("Remove from project"); err != nil {
		t.Fatalf("Click(Remove from project): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Remove golang from the project?")
	sdkWaitText(t, tt, "It is not installed here, so this could not be undone.")
	if got := sdkTaskRequests(t, fake); len(got) != 0 {
		t.Fatalf("the tool was removed before the question was answered: %+v", got)
	}
	sdkShot(t, tt, "project-tool-remove-confirm")
	press(t, root, tt, "", "Remove from project")
	sdkWait(t, tt, "the removal is not queued", func() bool { return len(sdkTaskRequests(t, fake)) == 1 })
	want := remote.TaskRequest{Operation: remote.RequestUnuse, Sdk: "golang", Scope: remote.ScopeProject, Path: "/home/me/app"}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v", got, want)
	}
}

// A tool that a version file asks for is not vfox's to remove, and says where it comes from; one whose version is missing
// says which version the terminals use instead.
func TestAToolOfAVersionFileAndAFallbackAreSaid(t *testing.T) {
	fake := projectFake(t)
	fake.Projects.Projects[0].Tools[0] = remote.ProjectTool{Sdk: "nodejs", Required: "22", Current: "22.21.0", Plugin: true, Legacy: true}
	fake.Projects.Projects[0].Tools[1] = remote.ProjectTool{Sdk: "golang", Required: "1.28.1", Plugin: true, Fallback: "1.26.2"}
	root, tt := projectWindow(t, fake)
	projectOpen(t, root, tt, "/home/me/app")
	sdkWaitText(t, tt, "nodejs 22")
	for _, text := range []string{"From a version file such as .nvmrc", "Terminals use 1.26.2 instead"} {
		if !slices.ContainsFunc(tt.Texts(), func(got string) bool { return strings.Contains(got, text) }) {
			t.Errorf("the page does not say %q; the frame shows %q", text, tt.Texts())
		}
	}
	if buttons(root, tt, "Actions: nodejs") != 0 || buttons(root, tt, "Actions: golang") != 1 {
		t.Errorf("a tool of a version file offers to be removed, or another one does not; the frame shows %q", tt.Texts())
	}
	sdkShot(t, tt, "project-version-file")
}

// TestTheToolsOfAProjectStayInANarrowWindowWithLargeText checks that what a tool
// offers, and its menu, stay in a narrow window with text twice as large.
func TestTheToolsOfAProjectStayInANarrowWindowWithLargeText(t *testing.T) {
	const width = 360
	fake := projectFake(t)
	root := sdkRoot(t, fake)
	root.App().SelectTab(app.TabProjects)
	tt := newTesterWith(t, root, width, 2000, ui.TesterOptions{Preferences: ui.Preferences{TextScale: 2}})
	projectOpen(t, root, tt, "/home/me/app")
	sdkWaitText(t, tt, "Use 21.0.8-tem")
	sdkSettle(tt)
	sdkShot(t, tt, "project-page-narrow-200")
	for _, name := range []string{"Actions: nodejs", "Actions: golang", "Actions: java", "More versions: java", "Use 21.0.8-tem", "Install", "Add tool"} {
		r, ok := tt.Find(name)
		if !ok {
			t.Errorf("there is no %q; the frame shows %q", name, tt.Texts())
			continue
		}
		if r.X < 0 || r.X+r.W > width {
			t.Errorf("%q is drawn from %v to %v, outside of the window of %d", name, r.X, r.X+r.W, width)
		}
	}
}

func TestTheOtherStatesOfAProject(t *testing.T) {
	fake := projectFake(t)
	root, tt := projectWindow(t, fake)
	for path, want := range map[string][]string{
		"/workspaces/web": {"web", "Dev container", "No .vfox.toml yet", "Add tool"},
		"/home/me/broken": {"broken", "The folder cannot be read", "permission denied", "Remove from list"},
		"/home/me/new":    {"new", "Loading…"},
		"/home/me/gone":   {"The computer no longer has this."},
	} {
		projectOpen(t, root, tt, path)
		sdkWaitText(t, tt, want[0])
		for _, text := range want {
			if !sdkHasText(tt, text) {
				t.Errorf("the page of %s has no %q; the frame shows %q", path, text, tt.Texts())
			}
		}
		sdkShot(t, tt, "project-"+path[len(path)-3:])
		root.App().Pop()
		sdkSettle(tt)
	}
	// A project of a development container is not removed from the list, and has no menu.
	projectOpen(t, root, tt, "/workspaces/web")
	if err := tt.Click("Actions"); err == nil {
		t.Error("the project of a container has a menu")
	}
}

// Removing a project asks nothing: it is done, a snack bar says so, and its Undo has the computer add the folder again, which it takes
// for a while after the removal, and which goes where the removal was made.
func TestAnAddedProjectIsRemovedAtOnceAndPutBackByUndo(t *testing.T) {
	fake := projectFake(t)
	root, tt := projectWindow(t, fake)
	projectOpen(t, root, tt, "/home/me/app")
	sdkWaitText(t, tt, "nodejs 22")
	if err := tt.Click("Actions"); err != nil {
		t.Fatalf("Click(Actions): %v", err)
	}
	sdkSettle(tt)
	if err := tt.Click("Remove from list"); err != nil {
		t.Fatalf("Click(Remove from list): %v", err)
	}
	sdkWait(t, tt, "the project to be removed", func() bool { return len(fake.Requests(http.MethodDelete, "/api/projects")) == 1 })
	if got := fake.Requests(http.MethodDelete, "/api/projects")[0].Path; got != "/api/projects?path=%2Fhome%2Fme%2Fapp" {
		t.Errorf("the phone removed %s", got)
	}
	// No question was asked: the page closed, and the snack bar has the way back.
	sdkWaitText(t, tt, "Removed app")
	sdkShot(t, tt, "project-removed")
	if sdkHasText(tt, "The files stay.") || !sdkHasText(tt, "Undo") {
		t.Errorf("the phone asked before it removed the project, or offers no undo; the frame shows %q", tt.Texts())
	}
	if pages := root.App().Pages(); len(pages) != 0 {
		t.Errorf("the page of the removed project stays: %v", pages)
	}
	sdkWait(t, tt, "the project to leave the list", func() bool { return !sdkHasText(tt, "3 missing") })
	if n := len(fake.Requests(http.MethodPost, "/api/projects")); n != 0 {
		t.Fatalf("%d projects were added before the undo", n)
	}
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
	}
	sdkWait(t, tt, "the project to be added again", func() bool { return len(fake.Requests(http.MethodPost, "/api/projects")) == 1 })
	if call := fake.Requests(http.MethodPost, "/api/projects")[0]; !strings.Contains(call.Body, `"path":"/home/me/app"`) {
		t.Errorf("the undo added %s", call.Body)
	}
}

func TestAddingAToolUsesAnInstalledVersionInTheProject(t *testing.T) {
	fake := projectFake(t)
	root, tt := projectWindow(t, fake)
	projectOpen(t, root, tt, "/home/me/app")
	sdkWaitText(t, tt, "Add tool")
	if err := tt.Click("Add tool"); err != nil {
		t.Fatalf("Click(Add tool): %v", err)
	}
	sdkSettle(tt)
	// Every installed plugin is named by the project, so the first is chosen, with its
	// version in use.
	for _, want := range []string{"Plugin", "Version", "nodejs", "22.21.0"} {
		if !sdkHasText(tt, want) {
			t.Errorf("the dialog has no %q; the frame shows %q", want, tt.Texts())
		}
	}
	sdkShot(t, tt, "project-add-tool")
	// The dropdown of the plugins offers those with a version installed: not ruby.
	if err := tt.Click("nodejs"); err != nil {
		t.Fatalf("Click(nodejs): %v", err)
	}
	sdkSettle(tt)
	if sdkHasText(tt, "ruby") {
		t.Errorf("a plugin without a version is offered; the frame shows %q", tt.Texts())
	}
	if err := tt.Click("golang"); err != nil {
		t.Fatalf("Click(golang): %v", err)
	}
	sdkSettle(tt)
	// The button of the dialog is the last "Add tool": the page's comes before it.
	sdkClickBeside(t, tt, "Cancel")
	sdkWait(t, tt, "the use is not queued", func() bool { return len(sdkTaskRequests(t, fake)) == 1 })
	want := remote.TaskRequest{
		Operation: remote.RequestUse, Sdk: "golang", Version: "1.26.2", Scope: remote.ScopeProject, Path: "/home/me/app",
	}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v", got, want)
	}
}

func TestAddingAToolWithoutAnInstalledVersionSaysWhereToInstallOne(t *testing.T) {
	fake := projectFake(t)
	fake.Inventory.Installed.Value = []remote.InstalledSdk{{Name: "ruby"}}
	root, tt := projectWindow(t, fake)
	projectOpen(t, root, tt, "/workspaces/web")
	sdkWaitText(t, tt, "Add tool")
	if err := tt.Click("Add tool"); err != nil {
		t.Fatalf("Click(Add tool): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Install a version in Toolchain first.")
}

func TestTheFormOfAToolSettlesOnWhatIsInstalled(t *testing.T) {
	installed := []remote.InstalledSdk{
		{Name: "nodejs", Versions: []string{"20", "22"}, Current: "22", HasCurrent: true},
		{Name: "java", Versions: []string{"17", "21"}},
	}
	project := remote.Project{Tools: []remote.ProjectTool{{Sdk: "nodejs"}}}
	form := &addToolForm{sdk: ui.NewSignal(""), version: ui.NewSignal("")}
	form.settle(installed, project)
	if form.sdk.Peek() != "java" || form.version.Peek() != "17" {
		t.Errorf("the form chose %s@%s, want the plugin that the project does not name, and its first version", form.sdk.Peek(), form.version.Peek())
	}
	form.sdk.Set("nodejs")
	form.version.Set("")
	form.settle(installed, project)
	if form.version.Peek() != "22" {
		t.Errorf("the form chose %q, want the version in use", form.version.Peek())
	}
	form.version.Set("20")
	form.settle(installed, project)
	if form.version.Peek() != "20" {
		t.Errorf("the form changed the chosen version to %q", form.version.Peek())
	}
	form.sdk.Set("gone")
	form.settle(installed[:1], project)
	if form.sdk.Peek() != "nodejs" || form.version.Peek() != "20" {
		t.Errorf("the form chose %s@%s after its plugin went, want nodejs", form.sdk.Peek(), form.version.Peek())
	}
}

// A folder of any system is a page: the history keeps it while the window reads it.
func TestTheFolderOfAProjectSurvivesTheHistory(t *testing.T) {
	fake := projectFake(t)
	paths := []string{`C:\Users\me\my app`, "/home/me/with space/#%?&", "/srv/项目", "/a/../b", "/a//b/."}
	fake.Projects = &remote.Projects{}
	for _, p := range paths {
		fake.Projects.Projects = append(fake.Projects.Projects, remote.Project{Path: p, Name: folderName(p), Source: remote.ProjectAdded})
	}
	root, tt := projectWindow(t, fake)
	for _, path := range paths {
		projectOpen(t, root, tt, path)
		sdkWaitText(t, tt, path)
		for range 3 {
			tt.Frame()
		}
		if pages := root.App().Pages(); len(pages) != 1 || pages[0].Name != path {
			t.Fatalf("the pages are %v after the frames, want the project %q", pages, path)
		}
		root.App().Pop()
		sdkSettle(tt)
	}
}

func TestFolderNames(t *testing.T) {
	for path, want := range map[string]string{
		"/home/me/app": "app", "/home/me/app/": "app", `C:\work\app`: "app", `C:\work\app\`: "app", "/": "/", `C:\`: "C:",
		"app": "app", "": "",
	} {
		if got := folderName(path); got != want {
			t.Errorf("the name of %q is %q, want %q", path, got, want)
		}
	}
}

// The row of a tool shows the task of the environment that the phone shows that the pages
// say it follows (pages.Tool.Follows): a use of the plugin in the project, or the
// installation of the version that the project asks for.
func TestOnlyAUseOfThePluginInTheProjectSwitchesATool(t *testing.T) {
	tasks := []remote.Task{
		{ID: 1, Operation: remote.OperationUse, Sdk: "go", Path: "/work/app", Status: remote.TaskSucceeded},
		{ID: 2, Operation: remote.OperationInstall, Sdk: "go", Version: "1.23", Status: remote.TaskRunning},
		{ID: 3, Operation: remote.OperationUse, Sdk: "go", Path: "/work/web", Status: remote.TaskRunning},
		{ID: 4, Operation: remote.OperationUse, Sdk: "go", Path: "/work/app", Status: remote.TaskRunning, Environment: "wsl:Ubuntu"},
		{ID: 5, Operation: remote.OperationUse, Sdk: "java", Path: "/work/app", Status: remote.TaskQueued},
		{ID: 6, Operation: remote.OperationInstallUse, Sdk: "deno", Version: "2", Status: remote.TaskQueued},
	}
	golang := pages.Tool{Sdk: "go", Required: "1.24"}
	if task, ok := toolTask(tasks, remote.LocalEnvironment, "/work/app", golang); ok {
		t.Errorf("a task that ended, the installation of another version, another project or another environment switches go: %+v", task)
	}
	if task, ok := toolTask(tasks, remote.LocalEnvironment, "/work/web", golang); !ok || task.ID != 3 {
		t.Errorf("the use of go in the other project is %+v (%v), want task 3", task, ok)
	}
	if task, ok := toolTask(tasks, "wsl:Ubuntu", "/work/app", golang); !ok || task.ID != 4 {
		t.Errorf("the use of go in the distribution is %+v (%v), want task 4", task, ok)
	}
	if task, ok := toolTask(tasks, remote.LocalEnvironment, "/work/app", pages.Tool{Sdk: "java", Required: "21"}); !ok || task.ID != 5 {
		t.Errorf("the use of java is %+v (%v), want the one that waits", task, ok)
	}
	if task, ok := toolTask(tasks, remote.LocalEnvironment, "/work/app", pages.Tool{Sdk: "deno", Required: "2"}); !ok || task.ID != 6 {
		t.Errorf("the installation of deno 2 is %+v (%v), want the one that waits to install and use it", task, ok)
	}
}

func TestOnlyAnInstallationOfThePluginAndVersionInTheEnvironmentInstallsATool(t *testing.T) {
	tasks := []remote.Task{
		{ID: 1, Operation: remote.OperationInstall, Sdk: "go", Version: "1", Status: remote.TaskSucceeded},
		{ID: 2, Operation: remote.OperationUninstall, Sdk: "go", Version: "1", Status: remote.TaskRunning},
		{ID: 3, Operation: remote.OperationInstall, Sdk: "go", Version: "2", Status: remote.TaskRunning},
		{ID: 4, Operation: remote.OperationInstall, Sdk: "go", Version: "1", Status: remote.TaskRunning, Environment: "wsl:Ubuntu"},
		{ID: 5, Operation: remote.OperationInstallUse, Sdk: "go", Version: "3", Status: remote.TaskQueued},
	}
	if _, ok := installingTask(tasks, remote.LocalEnvironment, "go", "1"); ok {
		t.Error("a task that ended, an uninstallation, another version or another environment installs go 1")
	}
	if task, ok := installingTask(tasks, "wsl:Ubuntu", "go", "1"); !ok || task.ID != 4 {
		t.Errorf("the installation of go 1 in the distribution is %+v (%v), want task 4", task, ok)
	}
	if task, ok := installingTask(tasks, remote.LocalEnvironment, "go", "3"); !ok || task.ID != 5 {
		t.Errorf("the installation of go 3 is %+v (%v), want the one that waits to install and use it", task, ok)
	}
	if !slices.ContainsFunc(tasks, func(task remote.Task) bool { return task.ID == 1 }) {
		t.Error("the tasks changed")
	}
}

// The system's back closes the dialog of the projects tab, and leaves the tab; the
// next back goes to the overview.
func TestTheSystemsBackClosesTheDialogAndLeavesTheTab(t *testing.T) {
	fake := projectFake(t)
	root, tt := projectWindow(t, fake)
	sdkWaitText(t, tt, "3 missing")
	if err := tt.Click("Add project"); err != nil {
		t.Fatalf("Click(Add project): %v", err)
	}
	sdkSettle(tt)
	if !sdkHasText(tt, "Close") {
		t.Fatalf("the dialog is not open; the frame shows %q", tt.Texts())
	}
	systemBack(root, tt)
	sdkSettle(tt)
	if sdkHasText(tt, "Close") {
		t.Errorf("the dialog is still open after the back; the frame shows %q", tt.Texts())
	}
	if tab := root.App().Tab(); tab != app.TabProjects {
		t.Errorf("tab %v after the back that closed the dialog, want the projects tab", tab)
	}
	systemBack(root, tt)
	sdkSettle(tt)
	if tab := root.App().Tab(); tab != app.TabOverview {
		t.Errorf("tab %v after the next back, want the overview tab", tab)
	}
}

func TestTheRefreshOfAProjectReadsTheProjectsAgain(t *testing.T) {
	fake := projectFake(t)
	root, tt := projectWindow(t, fake)
	projectOpen(t, root, tt, "/home/me/app")
	sdkWaitText(t, tt, "nodejs 22")
	before := len(fake.Requests("GET", "/api/projects"))
	fake.mu.Lock()
	fake.Projects.Projects[0].Tools = []remote.ProjectTool{{Sdk: "deno", Required: "2", Plugin: true}}
	fake.mu.Unlock()
	if err := tt.Click("Refresh"); err != nil {
		t.Fatalf("Click(Refresh): %v", err)
	}
	sdkWaitText(t, tt, "deno 2")
	if got := len(fake.Requests("GET", "/api/projects")); got <= before {
		t.Errorf("%d reads of the projects after the refresh, want more than %d", got, before)
	}
}

// The decisions of the pages read a tool of a project as the computer says it, with the
// refusal that it says, and with none where it says none, as a computer from before it
// said so does: the pages refuse a path then all the same (pages.Tool.Refusal).
func TestThePagesReadTheToolsOfTheComputerAsItSaysThem(t *testing.T) {
	tool := remote.ProjectTool{
		Sdk: "java", Required: "21", Current: "21.0.8", Plugin: true, Candidates: []string{"21.0.8-tem"}, Fallback: "17", Legacy: true,
	}
	want := pages.Tool{
		Sdk: "java", Required: "21", Current: "21.0.8", Plugin: true, Candidates: []string{"21.0.8-tem"}, Fallback: "17", Legacy: true,
	}
	if got := pageTool(tool); !reflect.DeepEqual(got, want) {
		t.Errorf("the pages read %+v as %+v, want %+v", tool, got, want)
	}
	for refused, want := range map[string]pages.Refusal{remote.RefusedPath: pages.RefusedPath, remote.RefusedName: pages.RefusedName, "": ""} {
		if got := pageTool(remote.ProjectTool{Sdk: "nodejs", Required: "22", Refused: refused}).Refused; got != want {
			t.Errorf("the pages read the refusal %q as %q, want %q", refused, got, want)
		}
	}
	unsaid := pageTool(remote.ProjectTool{Sdk: "gradle", Required: "x?/../../../../Documents"})
	if unsaid.Refused != "" || unsaid.Refusal() != pages.RefusedPath {
		t.Errorf("the pages read a path that the computer does not refuse as %+v, refused %q", unsaid, unsaid.Refusal())
	}
	project := pageProject(remote.Project{Path: "/work/app", Name: "app", File: true, Tools: []remote.ProjectTool{tool}})
	if project.Path != "/work/app" || len(project.Tools) != 1 || !reflect.DeepEqual(project.Tools[0], want) {
		t.Errorf("the pages read the project as %+v", project)
	}
}

// The actions of the shared pages go, on the phone, to the computer and the environment that it showed when the
// person pressed, which the backend of the pages reads from the service and names in its calls: nowhere once the
// phone shows another environment, and to the environment where they were begun.
func TestTheActionsOfThePagesGoWhereThePhoneShowedThem(t *testing.T) {
	fake := projectFake(t)
	root, tt := projectWindow(t, fake)
	sdkWaitText(t, tt, "/home/me/app")
	backend := root.backend()
	if got := appPlace(backend.Here()); got != root.service.Place() {
		t.Fatalf("the pages are of %+v, and the phone shows %+v", got, root.service.Place())
	}
	tool := pages.Tool{Sdk: "golang", Required: "1.28.1"}
	project := pages.Project{Path: "/home/me/app", Tools: []pages.Tool{tool}}
	before := pages.Begin(backend)
	root.service.SelectEnvironment("wsl:Ubuntu")
	if err := before.InstallTool(t.Context(), tool); !errors.Is(err, app.ErrPlaceChanged) {
		t.Errorf("an installation begun on the computer, while the phone shows a distribution: %v, want ErrPlaceChanged", err)
	}
	if err := before.InstallMissing(t.Context(), project); !errors.Is(err, app.ErrPlaceChanged) {
		t.Errorf("what the project misses, begun on the computer, while the phone shows a distribution: %v, want ErrPlaceChanged", err)
	}
	after := pages.Begin(backend)
	if got := after.Place().Environment; got != "wsl:Ubuntu" {
		t.Fatalf("an action begun in the distribution is of %q", got)
	}
	// The computer of the test has no distribution, and answers 404: what matters is where the calls go.
	_ = after.InstallTool(t.Context(), tool)
	_ = after.InstallMissing(t.Context(), project)
	for path, want := range map[string]int{
		"/api/tasks": 0, "/api/projects/install": 0,
		"/api/environments/wsl:Ubuntu/tasks": 1, "/api/environments/wsl:Ubuntu/projects/install": 1,
	} {
		if got := len(fake.Requests(http.MethodPost, path)); got != want {
			t.Errorf("%d requests went to %s, want %d", got, path, want)
		}
	}
}

// A project with a version file such as .tool-versions and no .vfox.toml lists its tools, on the overview, in the list of the
// projects and on its page, where they are not offered to be removed.
func TestAProjectWithAVersionFileOnlyListsItsTools(t *testing.T) {
	fake := projectFake(t)
	fake.Projects.Projects = []remote.Project{{
		Path: "/home/me/asdf", Name: "asdf", Source: remote.ProjectAdded, Missing: 1,
		Tools: []remote.ProjectTool{
			{Sdk: "nodejs", Required: "22.21.0", Current: "22.21.0", Plugin: true, Legacy: true},
			{Sdk: "golang", Required: "1.28.1", Plugin: true, Legacy: true},
		},
	}}
	fake.desk.ask("projects")
	root, tt := projectWindow(t, fake)
	sdkWaitText(t, tt, "1 missing")
	if hasText(tt, "No .vfox.toml") {
		t.Errorf("the list says that there is no file though there are tools; the frame shows %q", tt.Texts())
	}
	root.App().SelectTab(app.TabOverview)
	sdkSettle(tt)
	// The tools in use name the project with its versions, the missing one first.
	sdkWait(t, tt, "the overview does not list the project", func() bool {
		return slices.ContainsFunc(tt.Texts(), func(text string) bool {
			return strings.Contains(text, "nodejs") && strings.Contains(text, "22.21.0") && strings.Contains(text, "✕")
		})
	})
	root.App().SelectTab(app.TabProjects)
	projectOpen(t, root, tt, "/home/me/asdf")
	sdkWaitText(t, tt, "nodejs 22.21.0")
	if hasText(tt, "No .vfox.toml yet") {
		t.Errorf("the page says that there is no file though there are tools; the frame shows %q", tt.Texts())
	}
	if buttons(root, tt, "Actions: nodejs") != 0 || buttons(root, tt, "Actions: golang") != 0 {
		t.Errorf("a tool of a version file is offered to be removed; the frame shows %q", tt.Texts())
	}
	sdkShot(t, tt, "project-version-file-only")
}
