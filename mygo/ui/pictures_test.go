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
	"strings"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
	layout "github.com/version-fox/vfox-plus/mygo/state/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// picture is the node of the picture of the page whose name starts with prefix.
func (ta *testApp) picture(prefix string) (*kit.Node, bool) {
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleButton && strings.HasPrefix(n.Name, prefix) {
			return n, true
		}
	}
	return nil, false
}

func TestTheOverviewDrawsTheMapAndListsOnRequest(t *testing.T) {
	ta := defaultApp(t)
	m, ok := ta.picture("Map of what is in use. Projects: 0, versions: ")
	if !ok {
		t.Fatalf("no map: %q", ta.texts())
	}
	if ta.text("maven") {
		t.Error("the page lists what the map draws")
	}
	ta.snapshot("overview-map")
	// The node that the keyboard starts on is the global one, which Enter opens.
	if err := ta.tester.Focus(m.Name); err != nil {
		t.Fatal(err)
	}
	ta.tester.Key(0, mui.KeyEnter)
	ta.settle()
	if ta.app.shell.destination.Peek() != destToolchain {
		t.Errorf("the map opens the toolchain, got %v", ta.app.shell.destination.Peek())
	}
	ta.button("Overview")
	ta.button("List")
	if !ta.app.workspace.Settings.Settings().OverviewList {
		t.Error("the choice is kept")
	}
	ta.mustText("maven")
	if _, ok := ta.picture("Map of what is in use"); ok {
		t.Error("the list is drawn with the map")
	}
	ta.button("Map")
	if ta.app.workspace.Settings.Settings().OverviewList {
		t.Error("the choice is kept")
	}
}

// The memory that frames leave in the heap is freed once the window draws none for a
// while, and not while a picture paints itself again, which builds no view, such as
// the water of the map under the pointer.
func TestTheMemoryOfThePaintedFramesIsFreedOnceTheyEnd(t *testing.T) {
	previous := restDelay
	// Longer than a frame takes to draw under the race detector.
	restDelay = time.Second
	t.Cleanup(func() { restDelay = previous })
	ta := defaultApp(t)
	// Things move, and the water that flowed as the map appeared has come to rest.
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	ta.settle()
	ta.tester.Advance(10 * time.Second)
	ta.settle()
	m, ok := ta.picture("Map of what is in use")
	if !ok {
		t.Fatalf("no map: %q", ta.texts())
	}
	ta.tester.MoveTo(mui.Point{X: m.Rect.X + m.Rect.W/2, Y: m.Rect.Y + m.Rect.H/2})
	ta.frame()
	freed := ta.desktop.freed.Load()
	// Two seconds of the water, which paints after the view of the pointer's
	// arrival has settled.
	for range 48 {
		time.Sleep(restDelay / 20)
		ta.tester.Advance(time.Second / 24)
	}
	if got := ta.desktop.freed.Load(); got != freed {
		t.Fatalf("freed %d times while the water flowed", got-freed)
	}
	ta.tester.MoveTo(mui.Point{X: -1, Y: -1})
	ta.settle()
	deadline := time.Now().Add(10 * time.Second)
	for ta.desktop.freed.Load() == freed && time.Now().Before(deadline) {
		ta.tester.Advance(time.Second / 24)
		time.Sleep(restDelay / 20)
	}
	if ta.desktop.freed.Load() == freed {
		t.Error("the memory is not freed once the water rests")
	}
}

func TestTheOverviewListsWhereThereIsNothingToDraw(t *testing.T) {
	runner := testsupport.FixtureRunner()
	runner.On("list", core.ProcessOutput{Stdout: "All installed sdk versions\n"}).On("current", core.ProcessOutput{})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.mustText("In use")
	if _, ok := ta.picture("Map of what is in use"); ok {
		t.Error("an empty map is drawn")
	}
	if _, ok := ta.find(kit.RoleButton, "Map"); ok {
		t.Error("the empty page offers the map")
	}
}

func TestTheOverviewShowsAnInstallationOnTheConveyor(t *testing.T) {
	runner := testsupport.FixtureRunner()
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes maven@3.9.16", func() *testsupport.FakeRunningProcess { return process })
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	t.Cleanup(func() { process.Exit(0) })
	command, err := ta.app.model().Cli.Install("maven", "3.9.16")
	if err != nil {
		t.Fatal(err)
	}
	running := ta.app.model().Run(command)
	process.WriteStdout("Preinstalling maven@3.9.16...\n")
	process.WriteStderr("\rDownloading...  42% [===>  ]\r")
	ta.until("the download", func() bool { return running.Stage() == vfox.StageDownloading })
	ta.settle()
	for _, text := range []string{"Activity", "Resolve", "Download 42%", "Verify", "Unpack", "Installed"} {
		ta.mustText(text)
	}
	conveyor, ok := ta.picture("Installing maven 3.9.16")
	if !ok {
		t.Fatalf("no conveyor: %q", ta.texts())
	}
	ta.snapshot("overview-installing")
	ta.pressNode(conveyor)
	ta.settle()
	if ta.app.shell.destination.Peek() != destTasks {
		t.Errorf("the conveyor opens the tasks, got %v", ta.app.shell.destination.Peek())
	}
	ta.button("Back")
	// The picture is chosen by the kind of task that it shows, and no person chooses it: the header of the section has the way to
	// all the tasks, and nothing that picks an animation.
	for _, gone := range []string{"Conveyor", "Orbit", "Loom", "Locks", "Rhythm"} {
		if _, ok := ta.find(kit.RoleButton, gone); ok {
			t.Errorf("the overview offers the picture %q", gone)
		}
	}
	for _, n := range ta.nodes() {
		if strings.HasPrefix(n.Name, "Animation") || strings.HasPrefix(n.Text, "Animation") {
			t.Errorf("the overview names a choice of the animation: %q %q", n.Name, n.Text)
		}
	}
	if _, ok := ta.find(kit.RoleButton, "All tasks"); !ok {
		t.Errorf("the header has no way to the tasks: %q", ta.texts())
	}
	process.WriteStdout("Verifying checksum ...\n")
	process.WriteStdout("Unpacking ...\n")
	process.WriteStdout("Install maven@3.9.16 success!\n")
	process.Exit(0)
	ta.until("the end", func() bool { return running.Status() == state.TaskSucceeded })
	ta.settle()
	if _, ok := ta.picture("maven 3.9.16 installed"); !ok {
		t.Errorf("the conveyor says the end: %q", ta.texts())
	}
	ta.snapshot("overview-installed")
}

func TestTheMapOpensWhatItsNodesStandFor(t *testing.T) {
	ta := defaultApp(t)
	installed := []core.InstalledSdk{{Name: "nodejs", Versions: []string{"24.11.1"}}}
	m := layout.NewMap(installed, []layout.Project{{Name: "app", Path: "/work/app", Tools: []state.ProjectTool{
		{Sdk: "ruby", Required: "3.4.7"},
		{Sdk: "nodejs", Required: "24", Current: "24.11.1", Plugin: true},
	}}}, nil)
	said := map[string]string{}
	for _, n := range m.Nodes {
		said[n.ID] = ta.app.nodeSays(n)
		ta.app.shell.destination.Set(destOverview)
		ta.app.shell.selectedProject.Set("")
		ta.app.shell.selectedSdk.Set("")
		ta.app.openNode(m, n)
		switch n.Kind {
		case scene.KindProject:
			if ta.app.shell.selectedProject.Peek() != "/work/app" {
				t.Errorf("%s opens %v", n.ID, ta.app.shell.selectedProject.Peek())
			}
		case scene.KindVersion, scene.KindPlugin:
			// What misses opens the project that misses it.
			if n.State == scene.StateMissing && ta.app.shell.selectedProject.Peek() != "/work/app" {
				t.Errorf("%s opens %q", n.ID, ta.app.shell.selectedProject.Peek())
			}
			if n.State == scene.StateReady && ta.app.shell.selectedSdk.Peek() != n.Sdk {
				t.Errorf("%s opens %q", n.ID, ta.app.shell.selectedSdk.Peek())
			}
		}
	}
	for id, want := range map[string]string{
		"project:/work/app":      "Project app, which misses versions",
		"version:ruby@3.4.7":     "ruby 3.4.7, not installed",
		"plugin:ruby":            "Plugin ruby, not added",
		"version:nodejs@24.11.1": "nodejs 24.11.1",
	} {
		if said[id] != want {
			t.Errorf("%s says %q, want %q", id, said[id], want)
		}
	}
	// A plugin that is added says how many versions it has, and the global node
	// opens the toolchain.
	if got := ta.app.nodeSays(scene.Node{Kind: scene.KindPlugin, Sdk: "java", Versions: 2, State: scene.StateReady}); got != "Plugin java, installed versions: 2" {
		t.Error(got)
	}
	ta.app.openNode(m, scene.Node{Kind: scene.KindGlobal})
	if ta.app.shell.destination.Peek() != destToolchain {
		t.Error("the global node opens the toolchain")
	}
	if got := ta.app.nodeSays(scene.Node{Kind: scene.KindGlobal}); !strings.HasPrefix(got, "Global versions") {
		t.Error(got)
	}
	if got := ta.app.nodeSays(scene.Node{Kind: scene.KindVersion, Sdk: "java", Label: "25", State: scene.StateInstalling}); got != "java 25, installing" {
		t.Error(got)
	}
	for _, parcel := range []scene.Parcel{{Status: "succeeded"}, {Status: "failed"}, {Status: "cancelled"}, {Status: "running"}} {
		says := picture.Says(ta.app.T, scene.Picture{Family: scene.FamilyInstall, Pipeline: scene.Pipeline{Ended: []scene.Parcel{parcel}}}, ta.app.parcelTitle)
		if says == "" {
			t.Errorf("%s says nothing", parcel.Status)
		}
	}
}
