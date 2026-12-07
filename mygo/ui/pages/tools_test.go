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

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/i18n"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// fakeRows is the computer of the rows of the tests: the tasks that work on its tools, by
// the name of their plugin, and what the buttons of the rows asked for.
type fakeRows struct {
	tasks map[string]pages.TaskInfo
	// asked are the actions of the rows, in the order of the clicks.
	asked []string
}

func (r *fakeRows) Task(folder string, tool pages.Tool) (pages.TaskInfo, bool) {
	task, ok := r.tasks[tool.Sdk]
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
	tt := window(t, false, func(k kit.Ctx) {
		ui.Column(k.Context).Padding(16).Children(func() {
			pages.ToolList(k, text, rows, "/work/app", projectTools, false)
		})
	})
	tt.SetSize(560, 900)
	tt.Frame()
	return tt
}

// The rows say how vfox answers each tool and offer what puts it right, with the names
// that the web interface gives their buttons, and their buttons go where the row says.
func TestTheRowsOfAProjectSayAndOfferWhatPutsEachToolRight(t *testing.T) {
	rows := &fakeRows{tasks: map[string]pages.TaskInfo{
		"deno": task(9, pages.Running, "Install deno@2", "", 0.42),
	}}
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

// In Chinese, the installed versions that stand for the one that is written are a list of
// the language, as in the web interface.
func TestTheRowsOfAProjectSayTheirListsInTheWayOfTheLanguage(t *testing.T) {
	tt := toolsWindow(t, textIn(t, i18n.SimplifiedChinese), &fakeRows{})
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
		tt := window(t, false, func(k kit.Ctx) {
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
