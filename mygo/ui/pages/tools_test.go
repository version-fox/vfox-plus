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

package pages_test

import (
	"slices"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/i18n"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// fakeRows is the computer of the rows of the tests: the tasks that work on its tools, by
// the name of their plugin, which the rows follow as they follow the state of an application, and what the buttons of the
// rows asked for.
type fakeRows struct {
	tasks *ui.Signal[map[string]pages.TaskInfo]
	// asked are the actions of the rows, in the order of the clicks.
	asked []string
}

func newRows(tasks map[string]pages.TaskInfo) *fakeRows {
	return &fakeRows{tasks: ui.NewSignalFunc(tasks, nil)}
}

func (r *fakeRows) Task(folder string, tool pages.Tool) (pages.TaskInfo, bool) {
	task, ok := r.tasks.Get()[tool.Sdk]
	return task, ok
}

func (r *fakeRows) Cancel(task pages.TaskInfo) { r.asked = append(r.asked, "cancel "+task.Title) }
func (r *fakeRows) Install(tool pages.Tool) {
	r.asked = append(r.asked, "install "+tool.Sdk+"@"+tool.Required)
}
func (r *fakeRows) Open(tool pages.Tool) { r.asked = append(r.asked, "open "+tool.Sdk) }

func (r *fakeRows) Use(folder string, tool pages.Tool, version string) {
	r.asked = append(r.asked, "use "+tool.Sdk+"@"+version+" in "+folder)
}

func (r *fakeRows) Remove(folder string, tool pages.Tool) {
	r.asked = append(r.asked, "remove "+tool.Sdk+" from "+folder)
}

// projectTools are the tools of a project of the tests: one in effect, one that two
// installed versions stand for, one to install, one whose plugin is not added, one that is
// a path, and one that a task installs.
var projectTools = []pages.Tool{
	{Sdk: "maven", Required: "3.9.16", Current: "3.9.16", Plugin: true},
	{Sdk: "java", Required: "21", Plugin: true, Candidates: []string{"21.0.8-tem", "21.0.7-tem"}},
	{Sdk: "nodejs", Required: "24", Plugin: true},
	{Sdk: "golang", Required: "1.27.0"},
	{Sdk: "gradle", Required: "x/../../../../Documents"},
	{Sdk: "deno", Required: "2", Plugin: true},
}

// toolsWindow draws the rows of the tools of the project /work/app.
func toolsWindow(t *testing.T, text pages.Text, rows *fakeRows) *ui.Tester {
	t.Helper()
	tt, _ := window(t, false, func(k kit.Ctx) {
		ui.Column().Style(s.Padding(16)).Children(func() {
			pages.ToolList(k, text, rows, "/work/app", projectTools, false)
		})
	})
	tt.Resize(560, 900)
	tt.Frame()
	return tt
}

// The rows say how vfox answers each tool and offer what puts it right, with the names
// that the web interface gives their buttons, and their buttons go where the row says.
func TestTheRowsOfAProjectSayAndOfferWhatPutsEachToolRight(t *testing.T) {
	rows := newRows(map[string]pages.TaskInfo{
		"deno": task(9, pages.Running, "Install deno@2", "", 0.42),
	})
	tt := toolsWindow(t, textIn(t, i18n.English), rows)
	for _, want := range []string{
		"maven 3.9.16", "Uses 3.9.16", "java 21", "Installed: 21.0.8-tem, 21.0.7-tem", "Use 21.0.8-tem", "nodejs 24",
		"Not installed", "Install", "golang 1.27.0", "Plugin not added", "gradle x/../../../../Documents",
		"Refused: with a path as a name or version, vfox could delete other folders", "deno 2", "Downloading 42%",
	} {
		if !shows(tt, want) {
			t.Errorf("the rows do not say %q: %s", want, showing(tt))
		}
	}
	for _, click := range []string{"Install", "Use 21.0.8-tem", "Cancel", "maven 3.9.16"} {
		if err := tt.Click(click); err != nil {
			t.Fatalf("Click(%s): %v; the window shows %s", click, err, showing(tt))
		}
		tt.Frame()
	}
	if err := tt.Click("More versions: java"); err != nil {
		t.Fatalf("Click(More versions: java): %v; the window shows %s", err, showing(tt))
	}
	tt.Frame()
	if err := tt.Click("Use 21.0.7-tem"); err != nil {
		t.Fatalf("Click(Use 21.0.7-tem): %v; the window shows %s", err, showing(tt))
	}
	tt.Frame()
	if err := tt.Click("Actions: nodejs"); err != nil {
		t.Fatalf("Click(Actions: nodejs): %v; the window shows %s", err, showing(tt))
	}
	tt.Frame()
	if err := tt.Click("Remove from project"); err != nil {
		t.Fatalf("Click(Remove from project): %v; the window shows %s", err, showing(tt))
	}
	want := []string{
		"install nodejs@24", "use java@21.0.8-tem in /work/app", "cancel Install deno@2", "open maven",
		"use java@21.0.7-tem in /work/app", "remove nodejs from /work/app",
	}
	if !slices.Equal(rows.asked, want) {
		t.Errorf("the rows asked for %q, want %q", rows.asked, want)
	}
	// A tool of a plugin that is not added has no menu, and the row of a tool that a task works
	// on has none while it does.
	for _, name := range []string{"Actions: golang", "Actions: gradle", "Actions: deno"} {
		if _, ok := tt.Find(name); ok {
			t.Errorf("the rows offer %q: %s", name, showing(tt))
		}
	}
	for _, name := range []string{"Actions: maven", "Actions: java", "Actions: nodejs"} {
		if _, ok := tt.Find(name); !ok {
			t.Errorf("the rows do not offer %q: %s", name, showing(tt))
		}
	}
}

// A version file such as .nvmrc asks for a tool, which vfox cannot take out of the .vfox.toml: its row has no menu,
// and one that nothing can put right has nothing at its end.
func TestTheRowOfAToolOfAVersionFileCannotBeTakenOutOfTheProject(t *testing.T) {
	rows := newRows(nil)
	tt, _ := window(t, false, func(k kit.Ctx) {
		ui.Column().Style(s.Padding(16)).Children(func() {
			pages.ToolList(k, textIn(t, i18n.English), rows, "/work/app", []pages.Tool{
				{Sdk: "nodejs", Required: "22.21.0", Current: "22.21.0", Plugin: true, Legacy: true},
				{Sdk: "java", Required: "x/../y", Plugin: true, Legacy: true},
			}, false)
		})
	})
	for _, want := range []string{"nodejs 22.21.0", "Uses 22.21.0\nFrom a version file such as .nvmrc"} {
		if !shows(tt, want) {
			t.Errorf("the rows do not say %q: %s", want, showing(tt))
		}
	}
	for _, name := range []string{"Actions: nodejs", "Actions: java"} {
		if _, ok := tt.Find(name); ok {
			t.Errorf("the rows offer %q: %s", name, showing(tt))
		}
	}
}

// In Chinese, the installed versions that stand for the one that is written are a list of
// the language, as in the web interface.
func TestTheRowsOfAProjectSayTheirListsInTheWayOfTheLanguage(t *testing.T) {
	tt := toolsWindow(t, textIn(t, i18n.SimplifiedChinese), newRows(nil))
	for _, want := range []string{"已装：21.0.8-tem、21.0.7-tem", "使用 21.0.8-tem", "安装", "未安装", "插件未添加"} {
		if !shows(tt, want) {
			t.Errorf("the rows do not say %q in Chinese: %s", want, showing(tt))
		}
	}
	for _, name := range []string{"更多版本：java", "操作：nodejs"} {
		if _, ok := tt.Find(name); !ok {
			t.Errorf("the rows have no %q in Chinese: %s", name, showing(tt))
		}
	}
}

// How far a task has come, at the end of a row: the words of the dock, and a bar that
// stands still while the task waits.
func TestTheProgressOfATaskSaysItInTheWordsOfTheDock(t *testing.T) {
	text := textIn(t, i18n.English)
	for _, tc := range []struct {
		task pages.TaskInfo
		want string
	}{
		{task(1, pages.Queued, "Install deno@2", "", -1), "Queued"},
		{task(1, pages.Running, "Install deno@2", "", -1), "Running"},
		{task(1, pages.Running, "Install deno@2", "", 0.5), "Downloading 50%"},
	} {
		cancelled := 0
		tt, _ := window(t, false, func(k kit.Ctx) {
			pages.TaskProgress(k, text, tc.task, func() { cancelled++ })
		})
		tt.Frame()
		if !shows(tt, tc.want) {
			t.Errorf("the progress of %+v does not say %q: %s", tc.task, tc.want, showing(tt))
		}
		if err := tt.Click("Cancel"); err != nil || cancelled != 1 {
			t.Errorf("Click(Cancel): %v, %d cancelled", err, cancelled)
		}
	}
}

// The progress of a task that goes on follows it, where it is: the person who points at its button, or holds the focus
// on it, does not lose it as the task says how far it has come.
func TestTheProgressOfATaskFollowsTheTaskWhereItIs(t *testing.T) {
	text := textIn(t, i18n.English)
	info := ui.NewSignal(task(1, pages.Queued, "Install deno@2", "", -1))
	tt, _ := window(t, false, func(k kit.Ctx) {
		pages.TaskProgress(k, text, info.Get, func() {})
	})
	tt.Frame()
	if err := tt.Focus("Cancel"); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		task pages.TaskInfo
		want string
	}{
		{task(1, pages.Running, "Install deno@2", "", -1), "Running"},
		{task(1, pages.Running, "Install deno@2", "", 0.25), "Downloading 25%"},
		{task(1, pages.Running, "Install deno@2", "", 0.5), "Downloading 50%"},
	} {
		info.Set(step.task)
		tt.Frame()
		if !shows(tt, step.want) {
			t.Errorf("the progress of %+v does not say %q: %s", step.task, step.want, showing(tt))
		}
		if !tt.Focused("Cancel") {
			t.Errorf("the button of the progress lost the focus at %q", step.want)
		}
	}
}

// The rows of the tools follow the tasks that work on them and the tools themselves: a row whose tool a task installs
// says how far it has come, and offers what puts the tool right once it is done; the row of a tool whose plugin is added
// opens it and has its menu. A row stays as it changes: the focus on the button that cancels a task stays while the task
// goes on.
func TestTheRowsOfAProjectFollowTheirTasksAndTheirTools(t *testing.T) {
	text := textIn(t, i18n.English)
	rows := newRows(nil)
	tools := ui.NewSignalFunc([]pages.Tool{
		{Sdk: "nodejs", Required: "24", Plugin: true},
		{Sdk: "golang", Required: "1.27.0"},
	}, nil)
	tt, _ := window(t, false, func(k kit.Ctx) {
		ui.Column().Style(s.Padding(16)).Children(func() {
			pages.ToolList(k, text, rows, "/work/app", tools.Get, false)
		})
	})
	tt.Resize(560, 900)
	tt.Frame()
	// Both tools are missing, and both rows offer to install them.
	installs := func() int {
		n := 0
		for _, text := range tt.Texts() {
			if text == "Install" {
				n++
			}
		}
		return n
	}
	if installs() != 2 || !shows(tt, "Plugin not added") {
		t.Fatalf("the rows do not offer the installation of both tools, or say that golang has no plugin: %s", showing(tt))
	}
	// A task installs nodejs, and says how far it has come.
	installing := func(progress float64) {
		rows.tasks.Set(map[string]pages.TaskInfo{"nodejs": task(3, pages.Running, "Install nodejs@24", "", progress)})
		tt.Frame()
	}
	installing(-1)
	if !shows(tt, "Running") || installs() != 1 {
		t.Fatalf("the row of the tool that a task installs does not say so: %s", showing(tt))
	}
	if err := tt.Focus("Cancel"); err != nil {
		t.Fatal(err)
	}
	for _, progress := range []float64{0.1, 0.5, 0.9} {
		installing(progress)
		if !tt.Focused("Cancel") {
			t.Errorf("the button that cancels the task lost the focus at %v", progress)
		}
	}
	if !shows(tt, "Downloading 90%") {
		t.Errorf("the row does not say how far the task has come: %s", showing(tt))
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	// It is done: the version is in effect, and the row has its mark.
	rows.tasks.Set(nil)
	tools.Set([]pages.Tool{
		{Sdk: "nodejs", Required: "24", Current: "24.11.0", Plugin: true},
		{Sdk: "golang", Required: "1.27.0"},
	})
	tt.Frame()
	if shows(tt, "Downloading 90%") || installs() != 1 || !shows(tt, "Uses 24.11.0") {
		t.Errorf("the row of a tool in effect still says the task, or offers it: %s", showing(tt))
	}
	// The plugin of golang is added: its row opens it, and has its menu. Before, a click on it does nothing, which the
	// actions that the rows asked for say at the end.
	_ = tt.Click("golang 1.27.0")
	tools.Set([]pages.Tool{
		{Sdk: "nodejs", Required: "24", Current: "24.11.0", Plugin: true},
		{Sdk: "golang", Required: "1.27.0", Plugin: true},
	})
	tt.Frame()
	if err := tt.Click("golang 1.27.0"); err != nil {
		t.Errorf("the row of a tool whose plugin is added does not open it: %v; %s", err, showing(tt))
	}
	if _, ok := tt.Find("Actions: golang"); !ok {
		t.Errorf("the row of a tool whose plugin is added has no menu: %s", showing(tt))
	}
	want := []string{"cancel Install nodejs@24", "open golang"}
	if !slices.Equal(rows.asked, want) {
		t.Errorf("the rows asked for %q, want %q", rows.asked, want)
	}
}

// A file may write one plugin under two spellings, such as NodeJS and nodejs, which vfox puts under one name: each row
// still says and asks for what its own tool is.
func TestTheRowsOfOnePluginWrittenTwiceAskForTheirOwnVersions(t *testing.T) {
	rows := newRows(nil)
	tools := ui.NewSignalFunc([]pages.Tool{
		{Sdk: "nodejs", Required: "99.0.0", Plugin: true},
		{Sdk: "nodejs", Required: "98.0.0", Plugin: true},
	}, nil)
	tt, _ := window(t, false, func(k kit.Ctx) {
		ui.Column().Style(s.Padding(16)).Children(func() {
			pages.ToolList(k, textIn(t, i18n.English), rows, "/work/app", tools.Get, false)
		})
	})
	tt.Resize(560, 900)
	tt.Frame()
	if err := tt.Click("Install"); err != nil {
		t.Fatalf("%v: %s", err, showing(tt))
	}
	if want := []string{"install nodejs@99.0.0"}; !slices.Equal(rows.asked, want) {
		t.Fatalf("the first row asked for %q, want %q", rows.asked, want)
	}
	// The first version becomes a path that vfox may not be asked for: its row offers nothing, whatever the other does.
	tools.Set([]pages.Tool{
		{Sdk: "nodejs", Required: "x/../../y", Plugin: true},
		{Sdk: "nodejs", Required: "98.0.0", Plugin: true},
	})
	tt.Frame()
	installs := 0
	for _, text := range tt.Texts() {
		if text == "Install" {
			installs++
		}
	}
	if installs != 1 {
		t.Errorf("%d rows offer to install: %s", installs, showing(tt))
	}
}
