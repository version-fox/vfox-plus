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
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
)

// picturedMap is the map of the fake computer: a project that misses a version of
// maven, which is not added, beside the global version of go.
func picturedMap() scene.Map {
	return scene.Map{
		Nodes: []scene.Node{
			{ID: "global", Layer: scene.LayerProjects, Kind: scene.KindGlobal, State: scene.StateReady, X: -0.35},
			{ID: "project:/work/shop", Layer: scene.LayerProjects, Kind: scene.KindProject, Label: "shop", Path: "/work/shop", State: scene.StateMissing, X: 0.35},
			{ID: "version:go@1.22.0", Layer: scene.LayerVersions, Kind: scene.KindVersion, Label: "1.22.0", Sdk: "go", State: scene.StateReady, X: -0.35},
			{ID: "version:maven@3.9.16", Layer: scene.LayerVersions, Kind: scene.KindVersion, Label: "3.9.16", Sdk: "maven", State: scene.StateMissing, X: 0.35},
			{ID: "plugin:go", Layer: scene.LayerPlugins, Kind: scene.KindPlugin, Label: "go", Sdk: "go", Versions: 1, State: scene.StateReady, X: -0.35},
			{ID: "plugin:maven", Layer: scene.LayerPlugins, Kind: scene.KindPlugin, Label: "maven", Sdk: "maven", State: scene.StateMissing, X: 0.35},
		},
		Links: []scene.Link{
			{From: "global", To: "version:go@1.22.0", State: scene.StateReady},
			{From: "version:go@1.22.0", To: "plugin:go", State: scene.StateReady},
			{From: "project:/work/shop", To: "version:maven@3.9.16", State: scene.StateMissing},
			{From: "version:maven@3.9.16", To: "plugin:maven", State: scene.StateMissing},
		},
	}
}

// pictureDesktop is a computer whose pictures are those of pictured.
func pictureDesktop(t *testing.T, pictured scene.Scene) *pairDesktop {
	t.Helper()
	body, err := json.Marshal(pictured)
	if err != nil {
		t.Fatal(err)
	}
	fd := newPairDesktop(t)
	fd.scene = string(body)
	return fd
}

// hasLabel reports whether the frame has an element whose name starts with
// prefix.
func hasLabel(tt *ui.Tester, prefix string) bool {
	return slices.ContainsFunc(tt.Texts(), func(s string) bool { return strings.HasPrefix(s, prefix) })
}

// TestTheOverviewDrawsTheMapOrListsWhatIsInUse checks that the overview shows the
// map of what is in use, that the choice of the lists is kept, and that a phone
// that comes back shows them.
func TestTheOverviewDrawsTheMapOrListsWhatIsInUse(t *testing.T) {
	fd := pictureDesktop(t, scene.Scene{Map: picturedMap()})
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	tt := newTester(t, root, 480, 900)
	description := i18n.Text("phoneMapDescription", "projects", 1, "versions", 2, "plugins", 2)
	pairWaitUntil(t, tt, "the map", func() bool { _, ok := tt.Find(description); return ok })
	if hasText(tt, "1.22.0") {
		t.Errorf("the lists show beside the map: %q", tt.Texts())
	}
	pairSavePicture(t, tt, "overview-map")
	if err := tt.Click("List"); err != nil {
		t.Fatalf("Click(List): %v", err)
	}
	pairWaitFor(t, tt, "1.22.0")
	if _, ok := tt.Find(description); ok {
		t.Error("the map shows beside the lists")
	}
	if !loadOverviewView().List {
		t.Error("the choice of the lists is not kept")
	}
	// Another window of the same phone reads the choice.
	again, err := newQuietRoot()
	if err != nil {
		t.Fatal(err)
	}
	if !again.prefersList() {
		t.Error("a phone that comes back does not show the lists")
	}
	if err := tt.Click("Map"); err != nil {
		t.Fatalf("Click(Map): %v", err)
	}
	pairWaitUntil(t, tt, "the map again", func() bool { _, ok := tt.Find(description); return ok })
	if loadOverviewView().List {
		t.Error("the choice of the map is not kept")
	}
}

// A finger that taps a project on the map of the overview opens the page of the
// project, as on the emulator (vfxtool measure-apk --check-map-tap). The project is
// where the pointer that moves over the map becomes a hand; a tap on another node
// opens what that node stands for, which the test leaves.
func TestATapOnAProjectOfTheMapOpensItsPage(t *testing.T) {
	fd := pictureDesktop(t, scene.Scene{Map: picturedMap()})
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	tt := newTester(t, root, 480, 900)
	description := i18n.Text("phoneMapDescription", "projects", 1, "versions", 2, "plugins", 2)
	pairWaitUntil(t, tt, "the map", func() bool { _, ok := tt.Find(description); return ok })
	settle(tt)
	box, _ := tt.Find(description)
	shop := app.Page{Kind: app.PageProject, Name: "/work/shop"}
	for y := box.Y + 4; y < box.Y+box.H; y += 8 {
		for x := box.X + 4; x < box.X+box.W; x += 8 {
			at := ui.Point{X: x, Y: y}
			tt.MoveTo(at)
			if tt.Cursor() != mygostyle.CursorPointer {
				continue
			}
			tt.FingerDown(at)
			tt.Advance(50 * time.Millisecond)
			tt.FingerUp(at)
			settle(tt)
			if top, ok := root.App().Top(); ok && top == shop {
				// The page is titled with the name of the project, as the emulator finds it.
				pairWaitFor(t, tt, "shop")
				if !hasText(tt, "Back") {
					t.Errorf("the page of the project has no way back: %q", tt.Texts())
				}
				return
			}
			// Another node: back to the map.
			root.App().SelectTab(app.TabOverview)
			settle(tt)
		}
	}
	t.Fatalf("no tap on the map opened the project; the frame shows %q", tt.Texts())
}

// TestWhatTheMapOpens checks where a press on each kind of node leads.
func TestWhatTheMapOpens(t *testing.T) {
	fd := pictureDesktop(t, scene.Scene{Map: picturedMap()})
	m := picturedMap()
	for _, tc := range []struct {
		node string
		page app.Page
		tab  app.Tab
	}{
		{node: "project:/work/shop", page: app.Page{Kind: app.PageProject, Name: "/work/shop"}},
		{node: "global", tab: app.TabToolchain},
		{node: "version:go@1.22.0", page: app.Page{Kind: app.PageSDK, Name: "go"}},
		{node: "plugin:go", page: app.Page{Kind: app.PageSDK, Name: "go"}},
		// What is missing leads to the project that misses it.
		{node: "version:maven@3.9.16", page: app.Page{Kind: app.PageProject, Name: "/work/shop"}},
		{node: "plugin:maven", page: app.Page{Kind: app.PageProject, Name: "/work/shop"}},
	} {
		root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
		i := slices.IndexFunc(m.Nodes, func(n scene.Node) bool { return n.ID == tc.node })
		root.openNode(m, m.Nodes[i])
		if tc.page != (app.Page{}) {
			if top, _ := root.App().Top(); top != tc.page {
				t.Errorf("%s opens %v, want %v", tc.node, top, tc.page)
			}
		} else if root.App().Tab() != tc.tab || len(root.App().Pages()) != 0 {
			t.Errorf("%s opens the tab %v with %v, want %v", tc.node, root.App().Tab(), root.App().Pages(), tc.tab)
		}
	}
	if got, want := nodeSays(m.Nodes[1]), "Project shop, which misses versions"; got != want {
		t.Errorf("the project says %q, want %q", got, want)
	}
}

// TestTheOverviewShowsTheInstallationOnTheConveyor checks that the conveyor shows
// the installation that runs, with its stages in words and the way to the tasks, in
// the language of the phone.
func TestTheOverviewShowsTheInstallationOnTheConveyor(t *testing.T) {
	progress := 0.42
	fd := pictureDesktop(t, scene.Scene{
		Pipeline: scene.Pipeline{
			Current: &scene.Parcel{Task: 2, Sdk: "java", Version: "25", Status: scene.StatusRunning, Stage: scene.StageDownloading, Progress: &progress},
			Queue:   []scene.Parcel{{Task: 3, Sdk: "maven", Version: "3.9.16", Status: scene.StatusQueued}},
		},
	})
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	i18n.SetLanguage(i18n.Chinese)
	tt := newTester(t, root, 480, 900)
	for _, want := range []string{"进行中", "解析, 已完成", "下载 42%, 进行中", "校验, 未开始", "全部任务"} {
		pairWaitUntil(t, tt, want, func() bool { _, ok := tt.Find(want); return ok || hasText(tt, want) })
	}
	if !hasLabel(tt, "正在安装 java 25") {
		t.Errorf("the conveyor says nothing of the installation: %q", tt.Texts())
	}
	pairSavePicture(t, tt, "overview-conveyor-zh")
	// The picture is that of the function whose task it shows, and no person chooses it: the header has the way to the tasks, and
	// nothing that picks an animation (it was "动画：传送带", with the five of them to pick from).
	if hasLabel(tt, "动画") {
		t.Errorf("the header offers a choice of the animation: %q", tt.Texts())
	}
	for _, gone := range []string{"传送带", "轨道仪表", "织机", "船闸", "节拍"} {
		if _, ok := tt.Find(gone); ok {
			t.Errorf("the overview offers the picture %q", gone)
		}
	}
}

// The picture of the overview is that of the function whose task it shows (docs/en/dev/design-system.md#the-pictures-of-the-functions):
// the computer says the tasks of the other functions in the doing of its scene, and the phone says each in the words of its list of
// the tasks, with no stages, which are those of an installation.
func TestTheOverviewPicturesTheTaskOfEachFunction(t *testing.T) {
	for _, run := range []struct {
		name   string
		parcel scene.Parcel
		says   string
	}{
		{"use", scene.Parcel{Task: 4, Operation: "use", Sdk: "go", Version: "1.24", Scope: scene.ScopeGlobal, Status: scene.StatusRunning}, "Use globally go@1.24"},
		// A use that is in a project, or that a computer says no scope of, is not said to be global.
		{"useProject", scene.Parcel{Task: 4, Operation: "use", Sdk: "go", Version: "1.24", Scope: scene.ScopeProject, Status: scene.StatusRunning}, "Use go@1.24"},
		{"useUnscoped", scene.Parcel{Task: 4, Operation: "use", Sdk: "go", Version: "1.24", Status: scene.StatusRunning}, "Use go@1.24"},
		{"plugins", scene.Parcel{Task: 5, Operation: "addPlugin", Sdk: "golang", Status: scene.StatusRunning}, "Add plugin golang"},
		{"migrate", scene.Parcel{Task: 6, Operation: "migrate", Target: "/data/sdks", Status: scene.StatusRunning}, "Move installed versions to /data/sdks"},
		{"uninstall", scene.Parcel{Task: 7, Operation: "uninstall", Sdk: "go", Version: "1.22.0", Status: scene.StatusRunning}, "Uninstall go@1.22.0"},
	} {
		t.Run(run.name, func(t *testing.T) {
			parcel := run.parcel
			fd := pictureDesktop(t, scene.Scene{Doing: scene.Pipeline{Current: &parcel}})
			root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
			pairStartService(t, root)
			tt := newTester(t, root, 480, 900)
			pairWaitUntil(t, tt, run.says, func() bool { _, ok := tt.Find(run.says); return ok })
			settle(tt)
			// The stages are those of an installation: a task of another function has none.
			for _, stage := range []string{"Resolve", "Download", "Verify", "Unpack", "Installed"} {
				if hasLabel(tt, stage) {
					t.Errorf("a task that is no installation shows the stage %q: %q", stage, tt.Texts())
				}
			}
			if hasLabel(tt, "Animation") {
				t.Errorf("the header offers a choice of the animation: %q", tt.Texts())
			}
			if !hasText(tt, "All tasks") {
				t.Errorf("the header has no way to the tasks: %q", tt.Texts())
			}
			pairSavePicture(t, tt, "overview-"+run.name)
		})
	}
}

// What a task of another function became is said as the task that ended says it, and one that waits says how it stands.
func TestThePictureOfAnotherFunctionSaysWhatBecameOfItsTask(t *testing.T) {
	fd := pictureDesktop(t, scene.Scene{Doing: scene.Pipeline{
		Ended: []scene.Parcel{{Task: 8, Operation: "use", Sdk: "go", Version: "1.24", Scope: scene.ScopeGlobal, Status: scene.StatusSucceeded}},
	}})
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	tt := newTester(t, root, 480, 900)
	says := i18n.Text("taskSucceeded", "title", "Use globally go@1.24")
	pairWaitUntil(t, tt, says, func() bool { _, ok := tt.Find(says); return ok })
}

// A computer that says no more than the installations (the one of before the pictures of the functions, or one that has none to say)
// has the conveyor, as before, and a task of a function that this version does not know is no picture.
func TestTheOverviewKeepsTheConveyorForAComputerThatSaysTheInstallationsOnly(t *testing.T) {
	progress := 0.42
	body, err := json.Marshal(scene.Scene{Pipeline: scene.Pipeline{
		Current: &scene.Parcel{Task: 2, Sdk: "java", Version: "25", Status: scene.StatusRunning, Stage: scene.StageDownloading, Progress: &progress},
	}})
	if err != nil {
		t.Fatal(err)
	}
	// What the computer of before said has no "doing", and one of after it says a function that this version has no picture for.
	var said map[string]any
	if err := json.Unmarshal(body, &said); err != nil {
		t.Fatal(err)
	}
	if _, ok := said["doing"]; ok {
		t.Fatalf("a scene that says no task of another function has a doing: %s", body)
	}
	said["doing"] = map[string]any{"current": map[string]any{"task": 3, "operation": "teleport", "status": "running"}}
	body, err = json.Marshal(said)
	if err != nil {
		t.Fatal(err)
	}
	fd := newPairDesktop(t)
	fd.scene = string(body)
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	tt := newTester(t, root, 480, 900)
	pairWaitUntil(t, tt, "the conveyor", func() bool { return hasLabel(tt, "Installing java 25") })
	if hasLabel(tt, "Teleport") {
		t.Errorf("a task that no picture is for is said: %q", tt.Texts())
	}
	pairWaitUntil(t, tt, "its stages", func() bool { return hasLabel(tt, "Resolve") })
}

// The phone of before the pictures of the functions kept which picture the installation had, in "activity". Nobody chooses that now:
// the file is read for the lists only, and the next save drops it.
func TestTheRetiredChoiceOfThePictureIsReadByNobodyAndNeverWritten(t *testing.T) {
	i18n.SetLanguage(i18n.English)
	t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := overviewViewPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"list":true,"activity":"locks"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadOverviewView(); !got.List {
		t.Errorf("the choice of the lists, which the file has beside the retired one, is lost: %+v", got)
	}
	root, err := newQuietRoot()
	if err != nil {
		t.Fatal(err)
	}
	if !root.prefersList() {
		t.Error("a phone that kept the lists does not show them")
	}
	root.chooseList(false)
	// The path joins the configuration directory of the test and the name of the file.
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	var kept map[string]any
	if err := json.Unmarshal(data, &kept); err != nil {
		t.Fatalf("the file is not JSON after the save: %s", data)
	}
	if _, ok := kept["activity"]; ok || len(kept) != 1 || kept["list"] != false {
		t.Errorf("the save keeps what it should not, or loses the choice: %s", data)
	}
}

// TestAComputerWithoutPicturesHasTheLists checks an older computer, which answers
// nothing about the pictures: the overview lists what is in use, without the choice.
func TestAComputerWithoutPicturesHasTheLists(t *testing.T) {
	fd := newPairDesktop(t)
	tt := overviewPaired(t, fd)
	pairWaitFor(t, tt, "1.22.0")
	for _, absent := range []string{"Map", "List"} {
		if hasText(tt, absent) {
			t.Errorf("a computer without pictures offers %q: %q", absent, tt.Texts())
		}
	}
}
