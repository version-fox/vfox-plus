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
	"cmp"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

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

// motionWindow draws build in a window of a size, at a text scale, in a theme that moves what it moves or, where reduced says so, that moves
// nothing, as the desktop does that asks for less motion. The test ends by checking that the window kept to the rules of mygo's signals.
func motionWindow(t *testing.T, reduced bool, scale, width, height float32, build func(k kit.Ctx)) (*ui.Tester, *kit.Env) {
	t.Helper()
	loadIcons(t)
	env := kit.NewEnv(kit.NewTheme(testSeed, false, reduced, scale))
	env.Reg.CollectText = true
	tt := ui.NewTester(func() { env.Window(func() { build(kit.Ctx{Env: env}) }) }, width, height)
	t.Cleanup(func() {
		checkReactive(t, tt)
		tt.Close()
	})
	return tt, env
}

// toolRowOf is a window with the row of one tool in it, and what a test changes of it: the tool, the task that works on it, and the language.
type toolRowOf struct {
	tt    *ui.Tester
	env   *kit.Env
	rows  *fakeRows
	tools *ui.Signal[[]pages.Tool]
	lang  *ui.Signal[i18n.SupportedLanguage]
	sdk   string
}

// toolRowSetting is where a row is drawn: how much the theme moves, the scale of the text, the size of the window in dp, and whether the rows wrap what they offer
// under their text, as they do in a narrow pane.
type toolRowSetting struct {
	reduced       bool
	scale         float32
	width, height float32
	wrap          bool
	// atOnce asks that the end of a row change at once (pages.EndsAtOnce), as the phone does.
	atOnce bool
}

// wideRow is a window that is wide enough for the end of a row beside its text, at the size of the text that the application starts with.
var wideRow = toolRowSetting{scale: 1, width: 560, height: 200}

// narrowRow is the narrowest window that the application opens in, at the largest text: what a row offers goes under its text there.
var narrowRow = toolRowSetting{scale: 2, width: 360, height: 600, wrap: true}

// phoneRow is a phone's window, at the size of the text that it starts with: the rows are not told to wrap, and the bar of a task is under the text of its row,
// and the mark of the tool beside it after the task.
var phoneRow = toolRowSetting{scale: 1, width: 360, height: 600, atOnce: true}

// newToolRow draws the row of tool, with the task running that works on it where running is not nil, and lets it come to rest.
func newToolRow(t *testing.T, setting toolRowSetting, tool pages.Tool, running *pages.TaskInfo) *toolRowOf {
	t.Helper()
	lang := ui.NewSignal(i18n.English)
	texts := map[i18n.SupportedLanguage]pages.Text{i18n.English: textIn(t, i18n.English), i18n.SimplifiedChinese: textIn(t, i18n.SimplifiedChinese)}
	text := func(key string, pairs ...any) string { return texts[lang.Get()](key, pairs...) }
	var tasks map[string]pages.TaskInfo
	if running != nil {
		tasks = map[string]pages.TaskInfo{tool.Sdk: *running}
	}
	rows := newRows(tasks)
	tools := ui.NewSignalFunc([]pages.Tool{tool}, nil)
	var options []pages.ToolOption
	if setting.atOnce {
		options = append(options, pages.EndsAtOnce())
	}
	tt, env := motionWindow(t, setting.reduced, setting.scale, setting.width, setting.height, func(k kit.Ctx) {
		ui.Column().Style(s.Padding(16)).Children(func() {
			pages.ToolList(k, text, rows, "/work/app", tools.Get, setting.wrap, options...)
		})
	})
	tt.Frame()
	tt.Advance(time.Second)
	return &toolRowOf{tt: tt, env: env, rows: rows, tools: tools, lang: lang, sdk: tool.Sdk}
}

// play draws frames of the window, one after another, and gives each the nodes that the registry collected in it, with where they were put.
func (r *toolRowOf) play(frames int, each func(frame int, nodes []*kit.Node)) {
	for i := range frames {
		each(i, r.env.Reg.Snapshot(func() { r.tt.Frame() }))
	}
}

// row is the box of the row in a frame.
func (r *toolRowOf) row(nodes []*kit.Node) ui.Rect {
	for _, n := range nodes {
		if n.Role == kit.RoleListItem && strings.HasPrefix(n.Name, r.sdk+" ") {
			return n.Rect
		}
	}
	return ui.Rect{}
}

// rests checks that the window asks for no frame, draws none in three seconds and has no timer set, as a screen that is at rest does.
func (r *toolRowOf) rests(t *testing.T, what string) {
	t.Helper()
	if r.tt.Animating() || r.tt.FrameRequested() {
		t.Errorf("%s: the window still asks for frames (animating %v, frame requested %v)", what, r.tt.Animating(), r.tt.FrameRequested())
	}
	frames := r.tt.Stats().Frames
	r.tt.Advance(3 * time.Second)
	if got := r.tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%s: %d frames were drawn in three seconds at rest", what, got)
	}
	if got := r.tt.Timers(); got != 0 {
		t.Errorf("%s: %d timers are set at rest", what, got)
	}
}

// differences counts the pixels of the region of two pictures that are not the same.
func differences(a, b *image.RGBA, region ui.Rect) int {
	n := 0
	for y := int(math.Floor(float64(region.Y))); y < int(math.Ceil(float64(region.Y+region.H))); y++ {
		for x := int(math.Floor(float64(region.X))); x < int(math.Ceil(float64(region.X+region.W))); x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				n++
			}
		}
	}
	return n
}

// placesOf are the places of a version that rolls at the scale of 1, one after another from the start of at, each as wide as its character, and every digit
// as wide as the widest, as kit.RollText has them.
func placesOf(version string, at ui.Rect) []ui.Rect {
	style := kit.Type(kit.BodyLarge)
	var digit float32
	for d := '0'; d <= '9'; d++ {
		width, _ := kit.Measure(string(d), style, 1, 0)
		digit = max(digit, width)
	}
	var places []ui.Rect
	x := at.X
	for _, r := range version {
		width := digit
		if r < '0' || r > '9' {
			width, _ = kit.Measure(string(r), style, 1, 0)
		}
		places = append(places, ui.Rect{X: x, Y: at.Y, W: width, H: at.H})
		x += width
	}
	return places
}

// inside is the region of whole pixels that a place has to itself: the place without the pixel at each side, where the place beside it may have drawn the edge of
// a character that it clips.
func inside(place ui.Rect) ui.Rect {
	from, to := math.Ceil(float64(place.X))+1, math.Floor(float64(place.X+place.W))-1
	return ui.Rect{X: float32(from), Y: float32(math.Floor(float64(place.Y))), W: float32(to - from), H: float32(math.Floor(float64(place.H)))}
}

// versionOf is a tool of the plugin nodejs that is in effect at version.
func versionOf(version string) pages.Tool {
	return pages.Tool{Sdk: "nodejs", Required: version, Current: version, Plugin: true}
}

// The version in the title of a row rolls as it changes: a version that goes from 22.11.0 to 22.12.1 rolls the character that became a 2 and the one that became
// a 1, and the characters before them and between them (22.1 and the second point) are not moved by one pixel in any frame. The first picture is the old title,
// the last is the new one to the pixel, and the window asks for no frame after it and made no layer.
func TestTheVersionOfAToolRollsOnlyThePlacesThatChange(t *testing.T) {
	const old, now = "22.11.0", "22.12.1"
	roll := newToolRow(t, wideRow, versionOf(old), nil)
	before, after := newToolRow(t, wideRow, versionOf(old), nil), newToolRow(t, wideRow, versionOf(now), nil)
	box, ok := roll.tt.Find(old)
	if !ok {
		t.Fatalf("the row shows no version %q: %q", old, roll.tt.Texts())
	}
	places := placesOf(old, box)
	var width float32
	for _, place := range places {
		width += place.W
	}
	if math.Abs(float64(width-box.W)) > 1 {
		t.Fatalf("the places of %q are %v wide together, and the version is %v wide: the test does not know where the places are", old, width, box.W)
	}
	stays := []ui.Rect{{X: places[0].X, Y: box.Y, W: places[3].X + places[3].W - places[0].X, H: box.H}, places[5]}
	for i := range stays {
		stays[i] = inside(stays[i])
	}
	changes := []ui.Rect{inside(places[4]), inside(places[6])}
	whole := ui.Rect{X: box.X - 2, Y: box.Y - 2, W: box.W + 4, H: box.H + 4}
	layers := roll.tt.Stats().Layers

	roll.tools.Set([]pages.Tool{versionOf(now)})
	moved, last := make([]bool, len(changes)), 0
	var previous *image.RGBA
	for frame := 1; frame <= 40; frame++ {
		roll.tt.Frame()
		picture := roll.tt.Image()
		for _, region := range stays {
			if got := differences(picture, before.tt.Image(), region); got != 0 {
				t.Fatalf("frame %d: the characters that stay, %v, differ from what they were in %d pixels", frame, region, got)
			}
		}
		for i, region := range changes {
			moved[i] = moved[i] || differences(picture, before.tt.Image(), region) != 0 && differences(picture, after.tt.Image(), region) != 0
		}
		if previous != nil && differences(picture, previous, whole) != 0 {
			last = frame
		}
		previous = copyOf(picture)
	}
	for i, rolled := range moved {
		if !rolled {
			t.Errorf("the place %d that changes was never between the old character and the new one", i)
		}
	}
	if last < 4 {
		t.Errorf("the version stopped changing in frame %d: it does not roll over several frames", last)
	}
	if got := differences(roll.tt.Image(), after.tt.Image(), whole); got != 0 {
		t.Errorf("the last picture differs from the new version in %d pixels", got)
	}
	if got := roll.tt.Stats().Layers - layers; got != 0 {
		t.Errorf("the version made %d layers, and none may be made", got)
	}
	roll.rests(t, "the version has rolled")
}

// copyOf is a picture that later frames do not draw over.
func copyOf(picture *image.RGBA) *image.RGBA {
	out := image.NewRGBA(picture.Bounds())
	copy(out.Pix, picture.Pix)
	return out
}

// The title of a row is one text, `nodejs 22.12.1`, whether its version rolls or not: to whatever reads the window by its texts, to assistive technology, which reads
// it once and does not read the version again apart from it, and to the pointer, which opens the plugin with a press on it. The version that follows the tool says
// the new one in the frame in which it changes, as the title does, whatever the places have rolled to.
func TestTheTitleOfAToolIsOneTextWhileItsVersionRolls(t *testing.T) {
	const old, now = "22.11.0", "22.12.1"
	roll := newToolRow(t, wideRow, versionOf(old), nil)
	if _, ok := roll.tt.AccessByRole(ui.RoleText, "nodejs "+old); !ok {
		t.Fatalf("the accessibility tree has no text that says the title: %v", roll.tt.AccessAll())
	}
	roll.tools.Set([]pages.Tool{versionOf(now)})
	roll.play(12, func(frame int, nodes []*kit.Node) {
		titles := 0
		for _, n := range nodes {
			if n.Role == kit.RoleText && strings.HasPrefix(n.Text, "nodejs") {
				titles++
				if n.Text != "nodejs "+now {
					t.Errorf("frame %d: the title says %q, and the tool is at %q", frame, n.Text, now)
				}
			}
		}
		if titles != 1 {
			t.Errorf("frame %d: %d texts say the title, want one", frame, titles)
		}
		reads := 0
		for _, a := range roll.tt.AccessAll() {
			switch a.Name {
			case "nodejs " + now:
				reads++
			case old, now:
				t.Errorf("frame %d: the accessibility tree reads the version %q apart from the title", frame, a.Name)
			}
		}
		if reads != 1 {
			t.Errorf("frame %d: the accessibility tree reads the title %d times, want once", frame, reads)
		}
	})
	if err := roll.tt.Click("nodejs " + now); err != nil {
		t.Fatalf("Click(the title): %v", err)
	}
	if want := []string{"open nodejs"}; !slices.Equal(roll.rows.asked, want) {
		t.Errorf("a press on the title asked for %q, want %q", roll.rows.asked, want)
	}
}

// Where the theme moves nothing, as the desktop asks that asks for less motion, the version is the new one in the frame in which it changes, to the pixel, and
// the window asks for no frame after it.
func TestTheVersionOfAToolIsTheNewOneAtOnceWhereNothingMoves(t *testing.T) {
	const old, now = "22.11.0", "22.12.1"
	setting := wideRow
	setting.reduced = true
	roll, after := newToolRow(t, setting, versionOf(old), nil), newToolRow(t, setting, versionOf(now), nil)
	box, ok := roll.tt.Find(old)
	if !ok {
		t.Fatalf("the row shows no version %q: %q", old, roll.tt.Texts())
	}
	layers := roll.tt.Stats().Layers
	roll.tools.Set([]pages.Tool{versionOf(now)})
	roll.tt.Frame()
	if got := differences(roll.tt.Image(), after.tt.Image(), ui.Rect{X: box.X - 2, Y: box.Y - 2, W: box.W + 4, H: box.H + 4}); got != 0 {
		t.Errorf("the version in the first frame differs from the new one in %d pixels", got)
	}
	if got := roll.tt.Stats().Layers - layers; got != 0 {
		t.Errorf("the version made %d layers, and none may be made", got)
	}
	roll.rests(t, "the version has changed")
}

// A language that is switched to while the version rolls does not stop the roll half way: the row is made again in the new language, and the version ends on the
// new one, in place, with no frame asked for after it.
func TestTheVersionOfAToolThatRollsWhileTheLanguageChangesEndsInPlace(t *testing.T) {
	const old, now = "22.11.0", "22.12.1"
	roll, after := newToolRow(t, wideRow, versionOf(old), nil), newToolRow(t, wideRow, versionOf(now), nil)
	box, ok := roll.tt.Find(old)
	if !ok {
		t.Fatalf("the row shows no version %q: %q", old, roll.tt.Texts())
	}
	roll.tools.Set([]pages.Tool{versionOf(now)})
	for range 3 {
		roll.tt.Frame()
	}
	if !roll.tt.Animating() {
		t.Fatal("the version had rolled before the language changed: the test does not change it in the middle of the roll")
	}
	roll.lang.Set(i18n.SimplifiedChinese)
	roll.tt.Frame()
	roll.tt.Advance(time.Second)
	if got := differences(roll.tt.Image(), after.tt.Image(), ui.Rect{X: box.X - 2, Y: box.Y - 2, W: box.W + 4, H: box.H + 4}); got != 0 {
		t.Errorf("the version differs from the new one in %d pixels after the language changed in the middle of the roll; the window says %q", got, roll.tt.Texts())
	}
	if _, ok := roll.tt.Find("nodejs " + now); !ok {
		t.Errorf("the title does not say the new version: %q", roll.tt.Texts())
	}
	roll.rests(t, "the language has changed")
}

// plainRowHeight is how high the row of a tool in effect is, at the end of a window, where its title is the plain text of a label, as a title that does not roll is,
// and the plugin and the version are not parts of one box: the height that a row may not be higher than, where the title has two parts.
func plainRowHeight(t *testing.T, setting toolRowSetting, version string) float32 {
	t.Helper()
	title, state := "nodejs "+version, "Uses "+version
	var env *kit.Env
	tt, env := motionWindow(t, setting.reduced, setting.scale, setting.width, setting.height, func(k kit.Ctx) {
		cs := k.Colors()
		ui.Column().Style(s.Padding(16)).Children(func() {
			kit.ListGroup(k, func() []kit.ListItemSpec {
				return []kit.ListItemSpec{{
					ID: "tool:nodejs", Title: title, Subtitle: state, Name: title + ", " + state,
					Leading: func(func() kit.Color) { kit.Avatar(k, kit.AvatarSpec{Name: "nodejs", Size: 40}) },
					Trailing: func() {
						ui.Row().Style(s.Wrap(true), s.Gap(4), s.GapY(4), s.Align(s.Center)).Children(func() {
							kit.Icon(k, "succeeded", 24, cs.Primary, 1)
							kit.IconButton(k, func() kit.IconButtonSpec {
								return kit.IconButtonSpec{ID: "toolMenu", Icon: "more", Tooltip: "Actions: nodejs", MenuAlignEnd: true,
									Menu: []kit.MenuItem{{Label: "Remove", Icon: "removeProject"}}}
							})
						})
					},
				}}
			})
		})
	})
	tt.Frame()
	for _, n := range env.Reg.Snapshot(func() { tt.Frame() }) {
		if n.Role == kit.RoleListItem {
			return n.Rect.H
		}
	}
	t.Fatalf("the plain row shows no item: %q", tt.Texts())
	return 0
}

// The title of a row is no worse off in the narrowest windows than the plain title of a list: where the text of the row is as narrow as a window lets it be (320 dp,
// which a phone has, 360 dp, which the application opens in at the least, and 412 dp), at every size of text from 100 % to 225 %, the row is not higher than the row of a
// plain title, whatever the version is: a short one, which rolls at every size, one that is as wide as the room that the text has, and one that is wider and is the plain
// text, which breaks inside a word. The list measures the title that a widget stands for as it measures the plain one (kit's textBasis), so that the widget takes no room
// that the plain title does not.
func TestTheTitleOfAToolIsNotHigherThanThePlainTitleInTheNarrowestWindow(t *testing.T) {
	for _, width := range []float32{320, 360, 412} {
		for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2, 2.25} {
			for _, version := range []string{"21", "3.9.16", "22.11.0", "22.11.0-rc.1", "22.11.0-rc.1.2.3.4"} {
				t.Run(fmt.Sprintf("%v dp/%v%%/%s", width, scale*100, version), func(t *testing.T) {
					setting := narrowRow
					setting.width, setting.scale = width, scale
					row := newToolRow(t, setting, versionOf(version), nil)
					var height float32
					row.play(1, func(_ int, nodes []*kit.Node) { height = row.row(nodes).H })
					if height == 0 {
						t.Fatalf("the window shows no row: %q", row.tt.Texts())
					}
					if plain := plainRowHeight(t, setting, version); height > plain {
						t.Errorf("the row of %q is %v high, and the row of the plain title is %v", version, height, plain)
					}
					// The title is one text, and the version is a text of its own, which rolls, where the title is built by a widget and the version is short.
					if _, ok := row.tt.Find("nodejs " + version); !ok {
						t.Errorf("the window says no title %q: %q", "nodejs "+version, row.tt.Texts())
					}
					_, apart := row.tt.Find(version)
					want := pages.Rolls(row.env, "nodejs", version)
					if settled, far := versionsFarFromTheLine[version]; far && want != settled {
						t.Fatalf("the version %q rolls: %v in the font %q at a text of %v, and it is far from the line that a version rolls at (%d ems), so it is %v in every font",
							version, want, kit.UIFamilies, scale, pages.RollEms, settled)
					}
					if apart != want {
						t.Errorf("the version %q is a text of its own: %v, want %v, which is what the font %q makes of its width at a text of %v (%d ems and less roll)",
							version, apart, want, kit.UIFamilies, scale, pages.RollEms)
					}
				})
			}
		}
	}
}

// versionsFarFromTheLine are the versions of the tests of the rows of the tools that roll, or do not, in every font that the interface may be drawn in, by whether they roll:
// they are far from the line that a version rolls at (rollEms, 6 ems): `22.11.0` is 3.3 to 3.8 ems wide in the fonts that the interface is drawn in on this desktop (Ubuntu
// Sans, DejaVu Sans, the sans-serif that the system chooses) and `22.11.0-rc.1.2.3.4` 7.7 to 8.9. The version that stands at the line, `22.11.0-rc.1` (5.3 ems in Ubuntu Sans,
// which rolls, 5.8 in the sans-serif of this desktop, which does, and 6.1 in DejaVu Sans, which does not), is the one that the width decides, and is not in the list: it is
// kept as the version that the tests are for, and is not moved away from the line, which would take from them what they hold the title to.
var versionsFarFromTheLine = map[string]bool{"21": true, "3.9.16": true, "22.11.0": true, "22.11.0-rc.1.2.3.4": false}

// A version that is long, and not a short token, is the plain title of the list; it rolls again as it is short: the row is made with the title that the version
// asks for, and a version that goes from one to the other leaves no half of the roll in the picture and asks for no frame after it.
func TestTheTitleOfAToolThatBecomesLongIsThePlainTitleAndRollsAgainAsItBecomesShort(t *testing.T) {
	const short, long, shorter = "22.11.0", "x/../../../../Documents", "22.12.1"
	roll, after := newToolRow(t, wideRow, versionOf(short), nil), newToolRow(t, wideRow, versionOf(shorter), nil)
	box, ok := roll.tt.Find(short)
	if !ok {
		t.Fatalf("the row shows no version %q: %q", short, roll.tt.Texts())
	}
	roll.tools.Set([]pages.Tool{versionOf(long)})
	roll.tt.Advance(time.Second)
	if _, ok := roll.tt.Find("nodejs " + long); !ok {
		t.Errorf("the title does not say the long version: %q", roll.tt.Texts())
	}
	if _, apart := roll.tt.Find(long); apart {
		t.Errorf("the long version is a text of its own, which rolls: %q", roll.tt.Texts())
	}
	roll.rests(t, "the version is long")
	roll.tools.Set([]pages.Tool{versionOf(shorter)})
	roll.tt.Advance(time.Second)
	if _, apart := roll.tt.Find(shorter); !apart {
		t.Errorf("the short version is not a text of its own, which rolls: %q", roll.tt.Texts())
	}
	if got := differences(roll.tt.Image(), after.tt.Image(), ui.Rect{X: box.X - 2, Y: box.Y - 2, W: box.W + 4, H: box.H + 4}); got != 0 {
		t.Errorf("the version differs from the one of a row that was made with it in %d pixels", got)
	}
	roll.rests(t, "the version is short again")
}

// endFrame is how the end of the row of a tool is in one frame: where the row is, and the boxes, as they are drawn, of the button that cancels the task, of the line
// under the bar of the task, and of what takes the place of the bar.
type endFrame struct {
	row, bar, label, offer     ui.Rect
	hasBar, hasLabel, hasOffer bool
	// access says that the accessibility tree has the bar of the task in this frame: its button, or the line that says how far the task has come.
	access bool
}

// endFrames draws frames of the window and says how the end of the row was in each, where offer picks what takes the place of the bar out of the nodes of the registry.
func (r *toolRowOf) endFrames(frames int, offer func(*kit.Node) bool) []endFrame {
	var out []endFrame
	r.play(frames, func(_ int, nodes []*kit.Node) {
		f := endFrame{row: r.row(nodes)}
		for _, n := range nodes {
			switch {
			case n.Role == kit.RoleIcon && n.Name == "cancel":
				f.bar, f.hasBar = n.El.Bounds(), true
			case n.Role == kit.RoleText && strings.HasPrefix(n.Text, "Downloading"):
				f.label, f.hasLabel = n.El.Bounds(), true
			case offer(n):
				f.offer, f.hasOffer = n.El.Bounds(), true
			}
		}
		// A bar that is going is drawn, to the eye, and is not in the accessibility tree, which a screen reader would read as a control that is gone.
		for _, a := range r.tt.AccessAll() {
			if a.Name == "Cancel" || strings.HasPrefix(a.Name, "Downloading") {
				f.access = true
			}
		}
		out = append(out, f)
	})
	return out
}

// within says that a box is inside another, to a quarter of a dp.
func within(box, outer ui.Rect) bool {
	const slack = 0.25
	return box.X >= outer.X-slack && box.Y >= outer.Y-slack && box.X+box.W <= outer.X+outer.W+slack && box.Y+box.H <= outer.Y+outer.H+slack
}

// theEnd is how a task of a tool ends: the tool, and what takes the place of the bar of the task.
type theEnd struct {
	name  string
	tool  pages.Tool
	offer func(*kit.Node) bool
}

var theEnds = []theEnd{
	{"the mark of a tool in effect", pages.Tool{Sdk: "nodejs", Required: "24", Current: "24", Plugin: true},
		func(n *kit.Node) bool { return n.Role == kit.RoleIcon && n.Name == "succeeded" }},
	{"the button that installs a tool", pages.Tool{Sdk: "nodejs", Required: "24", Plugin: true},
		func(n *kit.Node) bool { return n.Role == kit.RoleButton && n.Name == "Install" }},
}

// running is the task that installs the tool of theEnds, half way.
func running() *pages.TaskInfo {
	info := task(3, pages.Running, "Install nodejs@24", "", 0.5)
	return &info
}

// accessNamed says whether the accessibility tree has a node of the name.
func accessNamed(tt *ui.Tester, name string) bool {
	for _, a := range tt.AccessAll() {
		if a.Name == name {
			return true
		}
	}
	return false
}

// The end of a task turns the bar into what the row offers: the bar shrinks, toward the place of what takes its own, over several frames, while the mark of the
// tool or the button that installs it grows from nothing, goes a little past its size and settles. Both are poses, which make no layer; the bar goes from
// the tree of the window and from the accessibility tree, and the window asks for no frame after it. The row is as high as it was in every frame, and what goes
// does not leave the row.
func TestTheBarOfATaskShrinksWhileWhatTakesItsPlacePopsIn(t *testing.T) {
	for _, end := range theEnds {
		t.Run(end.name, func(t *testing.T) {
			row := newToolRow(t, wideRow, end.tool, running())
			start := row.endFrames(1, end.offer)[0]
			if !start.hasBar || !start.hasLabel || start.hasOffer || !start.access || !accessNamed(row.tt, "Cancel") {
				t.Fatalf("the row does not show the bar of the task and nothing else at its end: %+v; %q", start, row.tt.Texts())
			}
			layers := row.tt.Stats().Layers
			row.rows.tasks.Set(nil)
			frames := row.endFrames(40, end.offer)
			first, last := frames[0], frames[len(frames)-1]

			if !last.hasOffer || last.hasBar || last.hasLabel {
				t.Fatalf("the last frame does not show what takes the place of the bar and nothing of the bar: %+v", last)
			}
			if !first.hasBar || !first.hasLabel || !first.hasOffer {
				t.Fatalf("the first frame does not show the bar going and what takes its place coming: %+v", first)
			}
			if first.bar.W >= start.bar.W || first.offer.W >= last.offer.W {
				t.Errorf("the first frame has the bar at %v of %v and the offer at %v of %v: they do not begin to move at once", first.bar.W, start.bar.W, first.offer.W, last.offer.W)
			}
			// The bar goes down in each frame in which it is there, and over several of them; where it is within the row.
			shrinking, together := 0, 0
			for i, f := range frames {
				if f.row.H != start.row.H {
					t.Errorf("frame %d: the row is %v high, and it was %v: it jumps as the bar goes", i, f.row.H, start.row.H)
				}
				// The bar is drawn while it shrinks, and a screen reader is told of it no more from the frame in which the task ended.
				if f.access {
					t.Errorf("frame %d: the accessibility tree still has the button of the bar, or its line, as the bar shrinks", i)
				}
				if !f.hasBar {
					continue
				}
				if !within(f.bar, f.row) || !within(f.label, f.row) {
					t.Errorf("frame %d: the bar, at %v, and the line under it, at %v, are not inside the row, at %v", i, f.bar, f.label, f.row)
				}
				if i > 0 && frames[i-1].hasBar {
					if f.bar.W > frames[i-1].bar.W {
						t.Errorf("frame %d: the bar grows, from %v to %v", i, frames[i-1].bar.W, f.bar.W)
					}
					if f.bar.W < frames[i-1].bar.W {
						shrinking++
					}
				}
				if f.hasOffer && f.offer.W < last.offer.W {
					together++
				}
			}
			if shrinking < 3 || together < 3 {
				t.Errorf("the bar shrank in %d frames, and in %d of them what takes its place was still growing: they do not move together over several frames", shrinking, together)
			}
			// What comes grows over several frames, goes past its size, and settles at it.
			peak, growing := float32(0), 0
			for i, f := range frames {
				peak = max(peak, f.offer.W)
				if i > 0 && f.offer.W > frames[i-1].offer.W {
					growing++
				}
			}
			if peak < last.offer.W*1.02 || growing < 3 {
				t.Errorf("what takes the place of the bar was widest at %v, and settles at %v, after growing in %d frames: it does not pop in with an overshoot", peak, last.offer.W, growing)
			}
			gone := slices.IndexFunc(frames, func(f endFrame) bool { return !f.hasBar })
			t.Logf("the bar is gone after %d frames, shrinking in %d of them; what takes its place grows in %d frames, to %.1f dp, %.0f%% past its size of %.1f dp",
				gone, shrinking, growing, peak, 100*(peak/last.offer.W-1), last.offer.W)
			if _, ok := row.tt.Find("Cancel"); ok {
				t.Errorf("the window still has the button that cancels the task: %q", row.tt.Texts())
			}
			if accessNamed(row.tt, "Cancel") {
				t.Errorf("the accessibility tree still has the button that cancels the task")
			}
			if got := row.tt.Stats().Layers - layers; got != 0 {
				t.Errorf("the end of the task made %d layers, and none may be made", got)
			}
			row.rests(t, "the task has ended")
		})
	}
}

// Where the end of a row is under its text while the task works and beside it after, as in the narrowest window at the largest text (the pane is told to wrap),
// and on a phone (the pane asks that the end changes at once), the bar is gone in the frame in which the task is: it would be drawn where its box was, and the box
// moves. The row is as high as it ends in the first frame and in every one after it, and not higher than it was with the bar, and what takes the place of the bar
// pops in where it is to stay.
func TestTheBarOfATaskGoesAtOnceWhereTheEndOfARowIsUnderItsText(t *testing.T) {
	for _, setting := range []struct {
		name string
		toolRowSetting
	}{{"in the narrowest window", narrowRow}, {"on a phone", phoneRow}} {
		for _, end := range theEnds {
			t.Run(setting.name+"/"+end.name, func(t *testing.T) {
				row := newToolRow(t, setting.toolRowSetting, end.tool, running())
				start := row.endFrames(1, end.offer)[0]
				row.rows.tasks.Set(nil)
				frames := row.endFrames(40, end.offer)
				last := frames[len(frames)-1]
				if last.row.H == 0 || last.row.H > start.row.H {
					t.Fatalf("the row ends %v high, and it was %v high with the bar", last.row.H, start.row.H)
				}
				peak := float32(0)
				for i, f := range frames {
					if f.row.H != last.row.H {
						t.Errorf("frame %d: the row is %v high, and it ends %v high: it does not change at once", i, f.row.H, last.row.H)
					}
					if f.hasBar || f.hasLabel || f.access {
						t.Errorf("frame %d: the bar is still drawn, at %v, and its line at %v (in the accessibility tree: %v)", i, f.bar, f.label, f.access)
					}
					peak = max(peak, f.offer.W)
				}
				if !frames[0].hasOffer || frames[0].offer.W >= last.offer.W || peak < last.offer.W*1.02 {
					t.Errorf("what takes the place of the bar does not pop in with an overshoot: %v in the first frame, widest at %v, at rest %v", frames[0].offer.W, peak, last.offer.W)
				}
				if _, ok := row.tt.Find("Cancel"); ok || accessNamed(row.tt, "Cancel") {
					t.Errorf("the button that cancels the task is still there: %q", row.tt.Texts())
				}
				row.rests(t, "the task has ended")
			})
		}
	}
}

// The bar of a task is there at once where the task begins, as it always was: whole, at its place within the row, with nothing of what it takes the place of, and
// the row as high as it is to be in the first frame and in each one after. The window asks for no frame after that and made no layer.
func TestTheBarOfATaskIsThereAtOnceWhereTheTaskBegins(t *testing.T) {
	for _, setting := range []struct {
		name string
		toolRowSetting
	}{{"in a wide window", wideRow}, {"in the narrowest window", narrowRow}} {
		for _, end := range theEnds {
			t.Run(setting.name+"/"+end.name, func(t *testing.T) {
				row := newToolRow(t, setting.toolRowSetting, end.tool, nil)
				layers := row.tt.Stats().Layers
				row.rows.tasks.Set(map[string]pages.TaskInfo{end.tool.Sdk: *running()})
				frames := row.endFrames(30, end.offer)
				first, last := frames[0], frames[len(frames)-1]
				if !first.hasBar || first.bar.W != 24 || first.hasOffer {
					t.Errorf("the first frame does not show the whole bar and nothing of what it takes the place of: %+v", first)
				}
				for i, f := range frames {
					if f.row.H != last.row.H {
						t.Errorf("frame %d: the row is %v high, and it ends %v high", i, f.row.H, last.row.H)
					}
					if f.hasOffer || !f.hasBar || !within(f.bar, f.row) || !within(f.label, f.row) {
						t.Errorf("frame %d: the bar is not whole and within the row, at %v, or something is left of what it takes the place of: %+v", i, f.row, f)
					}
				}
				if got := row.tt.Stats().Layers - layers; got != 0 {
					t.Errorf("the task made %d layers, and none may be made", got)
				}
			})
		}
	}
}

// Where the theme moves nothing the end of the task is as it is to be in the first frame: the bar is gone, and what takes its place is whole, at its place, with
// no frame asked for after it.
func TestTheEndOfARowIsInPlaceAtOnceWhereNothingMoves(t *testing.T) {
	for _, end := range theEnds {
		t.Run(end.name, func(t *testing.T) {
			setting := wideRow
			setting.reduced = true
			row := newToolRow(t, setting, end.tool, running())
			row.endFrames(1, end.offer)
			layers := row.tt.Stats().Layers
			row.rows.tasks.Set(nil)
			first := row.endFrames(1, end.offer)[0]
			row.tt.Advance(time.Second)
			rest := row.endFrames(1, end.offer)[0]
			if first.hasBar || first.hasLabel || !first.hasOffer || first.offer != rest.offer {
				t.Errorf("the first frame is not the one at rest: it has the bar %v, its label %v and the offer at %v, and the frame at rest has it at %v", first.hasBar, first.hasLabel, first.offer, rest.offer)
			}
			if got := row.tt.Stats().Layers - layers; got != 0 {
				t.Errorf("the end of the task made %d layers, and none may be made", got)
			}
			row.rests(t, "the task has ended")
		})
	}
}

// useFamilies has the interface drawn in the families of fonts for the rest of the test, as the census of the fonts that the system chooses does ("sans-serif" is the
// font that the system falls back to, whose digits are not the width of those of the interface), and puts the families that were back at its end.
func useFamilies(t *testing.T, families string) {
	t.Helper()
	if families == "" {
		return
	}
	was, wasMono := kit.UIFamilies, kit.MonoFamilies
	kit.UIFamilies, kit.MonoFamilies = families, "monospace"
	t.Cleanup(func() { kit.UIFamilies, kit.MonoFamilies = was, wasMono })
}

// sticking says what the census says of the window as it is now: the controls and the texts of a row that are drawn beyond its padding (kit.Census.Sticking).
func (r *toolRowOf) sticking(setting toolRowSetting) []string {
	nodes := r.env.Reg.Snapshot(func() { r.tt.Frame() })
	return kit.TakeCensus(nodes, ui.Rect{W: setting.width, H: setting.height}, r.tt.Image()).Sticking
}

// crowdedEnds are what the end of the row of a tool holds that asks for the most of a narrow row: the button that uses the installed version, whose label has a run that
// breaks nowhere (`21.0.12.1+1-`), the split button that has the others in its menu, a button whose label is a run that is wider than the row, and the bar of a task.
var crowdedEnds = []struct {
	name    string
	tool    pages.Tool
	running *pages.TaskInfo
}{
	{"one installed version", pages.Tool{Sdk: "java", Required: "21", Plugin: true, Candidates: []string{"21.0.12.1+1-tem"}}, nil},
	{"two installed versions", pages.Tool{Sdk: "java", Required: "21", Plugin: true, Candidates: []string{"21.0.12.1+1-tem", "21.0.8-tem"}}, nil},
	{"an installed version that is a long run", pages.Tool{Sdk: "java", Required: "21", Plugin: true, Candidates: []string{"21.0.12.1.4.5.6.7.8.9"}}, nil},
	{"a task", pages.Tool{Sdk: "java", Required: "21", Plugin: true}, running()},
}

// The end of the row of a tool is not wider than the room that its row has for it. What the row offers is held by a box that pops it in (toolEnd), and a box of a
// row is as narrow as its content can be and no narrower: for a button that is its icon, its paddings and the longest run of its label that breaks nowhere, where
// the button itself is told to be as narrow as 48 dp and to break the rest of its label under it. The box has to be told the same, or the button is drawn across the
// edge of its row where the room is less than that run, which the narrowest window that the application opens in (360 dp) does at 200 % of text in a font whose digits
// are wide (the census of the fonts that the system chooses found it), and a window of 320 dp, which a phone has, in every font. The census says it: nothing of a row
// is drawn beyond its padding.
func TestTheEndOfTheRowOfAToolIsNotWiderThanTheRoomThatTheRowHasForIt(t *testing.T) {
	for _, families := range []string{"", "sans-serif"} {
		for _, width := range []float32{320, 360} {
			for _, scale := range []float32{1.5, 2} {
				for _, language := range []i18n.SupportedLanguage{i18n.English, i18n.SimplifiedChinese} {
					for _, end := range crowdedEnds {
						name := fmt.Sprintf("%s/%v dp/%v%%/%s/%s", cmp.Or(families, "the interface font"), width, scale*100, language, end.name)
						t.Run(name, func(t *testing.T) {
							useFamilies(t, families)
							setting := narrowRow
							setting.width, setting.height, setting.scale = width, 900, scale
							row := newToolRow(t, setting, end.tool, end.running)
							row.lang.Set(language)
							row.tt.Advance(time.Second)
							if sticking := row.sticking(setting); len(sticking) > 0 {
								t.Errorf("the row draws beyond its padding: %q", sticking)
							}
						})
					}
				}
			}
		}
	}
}

// endShapes are the shapes that the end of the row of a tool takes, by what it holds: one control alone, which the box that holds it is as wide as, and the same with
// the menu of a tool that can be taken out of the project beside it.
var endShapes = []struct {
	name    string
	tool    pages.Tool
	running *pages.TaskInfo
}{
	{"the button that installs, alone", pages.Tool{Sdk: "golang", Required: "1.27.0"}, nil},
	{"the button that installs and the menu", pages.Tool{Sdk: "nodejs", Required: "22", Plugin: true}, nil},
	{"the button that uses a version, alone", pages.Tool{Sdk: "java", Required: "21", Candidates: []string{"21.0.12.1+1-tem"}}, nil},
	{"the button that uses a version and the menu", pages.Tool{Sdk: "java", Required: "21", Plugin: true, Candidates: []string{"21.0.12.1+1-tem"}}, nil},
	{"the split button and the menu", pages.Tool{Sdk: "java", Required: "21", Plugin: true, Candidates: []string{"21.0.12.1+1-tem", "21.0.8-tem"}}, nil},
	{"the mark, alone", pages.Tool{Sdk: "nodejs", Required: "22.21.0", Current: "22.21.0", Plugin: true, Legacy: true}, nil},
	{"the mark and the menu", pages.Tool{Sdk: "nodejs", Required: "22.21.0", Current: "22.21.0", Plugin: true}, nil},
	{"the bar of a task", pages.Tool{Sdk: "nodejs", Required: "24", Plugin: true}, running()},
}

// The end of the row of a tool is inside its row in a text that is set wider than the font draws it, as the census of a wider text sets it (kit.Tracking, letter spacing,
// for the translations that have a third more characters): the width that the engine gives the box of a button is then a fraction of a dp more than the width that the
// button is drawn at, and a box that is as narrow as that and no narrower (a box of the end of a row is, where it is not told otherwise) is wider than the column of the
// list that holds it by that, and has the button, which the end of the row puts at its end (endRoom), drawn across the edge of the row: the census of a text that is wider
// found the button that installs a tool 1 dp across it, in the widest window.
func TestTheEndOfTheRowOfAToolIsInsideItsRowInAWiderText(t *testing.T) {
	windows := []struct {
		name    string
		setting toolRowSetting
	}{
		{"wide", toolRowSetting{scale: 1, width: 768, height: 600}},
		{"narrow", toolRowSetting{scale: 2, width: 360, height: 900, wrap: true}},
	}
	for _, window := range windows {
		for _, tracking := range []float32{0.1, 0.2, 0.3} {
			for _, end := range endShapes {
				t.Run(fmt.Sprintf("%s/%v em/%s", window.name, tracking, end.name), func(t *testing.T) {
					kit.Tracking = tracking
					t.Cleanup(func() { kit.Tracking = 0 })
					row := newToolRow(t, window.setting, end.tool, end.running)
					if sticking := row.sticking(window.setting); len(sticking) > 0 {
						t.Errorf("the row draws beyond its padding: %q", sticking)
					}
				})
			}
		}
	}
}

// plainToolRowHeight is how high the row of tool is where its title is the plain one of the list (pages.PlainToolRow), in the window that setting says, with the task
// running that works on it where running is not nil: the row that a row with the title that rolls is not to be higher than, whatever it holds at its end.
func plainToolRowHeight(t *testing.T, setting toolRowSetting, tool pages.Tool, running *pages.TaskInfo) float32 {
	t.Helper()
	var tasks map[string]pages.TaskInfo
	if running != nil {
		tasks = map[string]pages.TaskInfo{tool.Sdk: *running}
	}
	rows, text := newRows(tasks), textIn(t, i18n.English)
	tt, env := motionWindow(t, setting.reduced, setting.scale, setting.width, setting.height, func(k kit.Ctx) {
		ui.Column().Style(s.Padding(16)).Children(func() {
			kit.ListGroup(k, func() []kit.ListItemSpec {
				return []kit.ListItemSpec{pages.PlainToolRow(k, text, rows, "/work/app", tool, setting.wrap)}
			})
		})
	})
	tt.Frame()
	tt.Advance(time.Second)
	for _, n := range env.Reg.Snapshot(func() { tt.Frame() }) {
		if n.Role == kit.RoleListItem {
			return n.Rect.H
		}
	}
	t.Fatalf("the plain row shows no item: %q", tt.Texts())
	return 0
}

// The title that rolls takes no room that the plain title does not, whatever the row holds at its end: the mark and the menu of a tool in effect, the button that
// installs a tool, the button that uses an installed version, the split button of several, and the bar of a task, in the windows that a pane is narrow in, whether the row
// moves its end under its text or not, at 100 %, at 200 %, which is the most that the application is held to, and at 225 %. The row is the row of ToolList, made once with the title that
// rolls and once with the plain one (pages.PlainToolRow), so that nothing but the title is different.
func TestTheTitleOfAToolTakesNoRoomThatThePlainTitleDoesNotWhateverTheEndOfItsRowIs(t *testing.T) {
	ends := []struct {
		name    string
		tool    func(version string) pages.Tool
		running *pages.TaskInfo
	}{
		{"the mark and the menu", func(v string) pages.Tool { return pages.Tool{Sdk: "nodejs", Required: v, Current: v, Plugin: true} }, nil},
		{"the button that installs", func(v string) pages.Tool { return pages.Tool{Sdk: "nodejs", Required: v, Plugin: true} }, nil},
		{"the button that uses a version", func(v string) pages.Tool {
			return pages.Tool{Sdk: "nodejs", Required: v, Plugin: true, Candidates: []string{"24.11.1"}}
		}, nil},
		{"the split button", func(v string) pages.Tool {
			return pages.Tool{Sdk: "nodejs", Required: v, Plugin: true, Candidates: []string{"24.11.1", "24.10.0"}}
		}, nil},
		{"the bar of a task", func(v string) pages.Tool { return pages.Tool{Sdk: "nodejs", Required: v, Plugin: true} }, running()},
	}
	for _, width := range []float32{320, 360, 412} {
		for _, wrap := range []bool{true, false} {
			for _, scale := range []float32{1, 2, 2.25} {
				for _, end := range ends {
					for _, version := range []string{"21", "22.11.0-rc.1"} {
						t.Run(fmt.Sprintf("%v dp/wrap %v/%v%%/%s/%s", width, wrap, scale*100, end.name, version), func(t *testing.T) {
							setting := toolRowSetting{scale: scale, width: width, height: 1200, wrap: wrap}
							tool := end.tool(version)
							row := newToolRow(t, setting, tool, end.running)
							var height float32
							row.play(1, func(_ int, nodes []*kit.Node) { height = row.row(nodes).H })
							if height == 0 {
								t.Fatalf("the window shows no row: %q", row.tt.Texts())
							}
							// The row is compared with the row of the plain title, which is the one that a version that does not roll has: where the font sets the version too wide to
							// roll (`22.11.0-rc.1` is 6.1 ems in DejaVu Sans, and 5.3 in Ubuntu Sans, which CI installs) there is nothing to compare, and the test says why.
							if !pages.Rolls(row.env, tool.Sdk, version) {
								t.Skipf("the version %q is wider than the %d ems that roll in the font %q at a text of %v: the row has the plain title, which it is compared with",
									version, pages.RollEms, kit.UIFamilies, scale)
							}
							if _, apart := row.tt.Find(version); !apart {
								t.Fatalf("the version %q rolls in the font %q, and is not a text of its own: %q", version, kit.UIFamilies, row.tt.Texts())
							}
							if plain := plainToolRowHeight(t, setting, tool, end.running); height > plain {
								t.Errorf("the row is %v high, and the row of the plain title is %v", height, plain)
							}
						})
					}
				}
			}
		}
	}
}
