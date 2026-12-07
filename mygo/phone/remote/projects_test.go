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

package remote

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
)

// projectFolder is a folder whose .vfox.toml asks for a version of nodejs that vfox
// cannot use, though one that stands for it is installed, and for a plugin that is
// not added.
func projectFolder(t *testing.T) string {
	t.Helper()
	folder := filepath.Join(t.TempDir(), "app")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	file := "[tools]\njava = \"17\"\ngolang = \"1.27.0\"\n"
	if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	return folder
}

func TestProjectCallsDecodeAsTheClientTypes(t *testing.T) {
	folder := projectFolder(t)
	// A development container of the computer made the project, so the computer
	// suggests its folder.
	container := testsupport.NewFakeEnvironment(
		env.Info{ID: "container:aaaaaaaaaaaa", Kind: env.KindContainer, Name: "app", Project: folder, Running: true},
		testsupport.FixtureRunner(), t.TempDir())
	s := startServer(t, container)
	client, rec := s.paired(t)
	ctx := t.Context()

	listed, err := client.Projects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	strictly[Projects](t, rec)
	if len(listed.Projects) != 0 || !slices.Equal(listed.Suggestions, []string{folder}) {
		t.Fatalf("the projects before one is added are %+v", listed)
	}

	// The computer adds a folder that it suggests, and no other.
	if _, err := client.AddProject(ctx, filepath.Dir(folder)); err == nil {
		t.Error("the computer added a folder that it does not suggest")
	}
	listed, err = client.AddProject(ctx, folder)
	if err != nil {
		t.Fatal(err)
	}
	strictly[Projects](t, rec)
	project, ok := listed.Find(folder)
	if !ok || project.Name != "app" || project.Source != ProjectAdded || !project.File || project.Error != "" || project.Loading {
		t.Fatalf("the added project is %+v (%t)", project, ok)
	}
	// The fixtures put maven and nodejs in effect, and neither java nor golang.
	if project.Missing != 2 || len(project.Tools) != 2 {
		t.Fatalf("the tools are %+v, %d missing", project.Tools, project.Missing)
	}
	golang, java := project.Tools[0], project.Tools[1]
	if golang.Sdk != "golang" || golang.Plugin || !golang.Missing() || !golang.Installable() {
		t.Errorf("golang is %+v, want a missing plugin that installing puts right", golang)
	}
	if java.Sdk != "java" || !java.Plugin || !java.Missing() || java.Installable() || !slices.Equal(java.Candidates, []string{"17.0.9-tem"}) {
		t.Errorf("java is %+v, want it to offer the installed 17.0.9-tem", java)
	}

	// Installing queues what only installing puts right.
	tasks, err := client.InstallProject(ctx, folder)
	if err != nil {
		t.Fatal(err)
	}
	strictly[[]Task](t, rec)
	if len(tasks) != 1 || tasks[0].Operation != OperationInstall || tasks[0].Sdk != "golang" || tasks[0].Version != "1.27.0" {
		t.Errorf("the tasks of the installation are %+v", tasks)
	}

	// A version that the project could use instead is used in the project.
	used, err := client.StartTask(ctx, TaskRequest{Operation: RequestUse, Sdk: "java", Version: "17.0.9-tem", Scope: ScopeProject, Path: folder})
	if err != nil {
		t.Fatal(err)
	}
	if task := strictly[Task](t, rec); task.ID != used.ID || task.Operation != OperationUse {
		t.Errorf("the use in the project is %+v", task)
	}
	if _, err := client.StartTask(ctx, TaskRequest{Operation: RequestUse, Sdk: "java", Version: "17.0.9-tem", Scope: ScopeProject, Path: filepath.Dir(folder)}); err == nil {
		t.Error("the computer used a version in a folder that is not a project")
	}

	// Forgetting the project leaves it as a suggestion again.
	listed, err = client.RemoveProject(ctx, folder)
	if err != nil {
		t.Fatal(err)
	}
	strictly[Projects](t, rec)
	if len(listed.Projects) != 0 || !slices.Equal(listed.Suggestions, []string{folder}) {
		t.Errorf("the projects after the removal are %+v", listed)
	}
	if _, err := client.RemoveProject(ctx, folder); !errors.Is(err, ErrNotFound) {
		t.Errorf("removing a project twice = %v, want ErrNotFound", err)
	}
	if _, err := client.InstallProject(ctx, folder); !errors.Is(err, ErrNotFound) {
		t.Errorf("installing a project that is not listed = %v, want ErrNotFound", err)
	}
}

func TestThePicturesDecodeAsTheModel(t *testing.T) {
	folder := projectFolder(t)
	const id = "container:aaaaaaaaaaaa"
	container := testsupport.NewFakeEnvironment(
		env.Info{ID: id, Kind: env.KindContainer, Name: "app", Project: folder, Running: true},
		testsupport.FixtureRunner(), t.TempDir())
	s := startServer(t, container)
	client, rec := s.paired(t)
	ctx := t.Context()
	if _, err := client.AddProject(ctx, folder); err != nil {
		t.Fatal(err)
	}

	pictured, err := client.Scene(ctx)
	if err != nil {
		t.Fatal(err)
	}
	strictly[scene.Scene](t, rec)
	// The project misses versions, and the map says so.
	if !slices.ContainsFunc(pictured.Map.Nodes, func(n scene.Node) bool {
		return n.Kind == scene.KindProject && n.Path == folder && n.State == scene.StateMissing
	}) {
		t.Errorf("the map of the computer is %+v", pictured.Map)
	}
	// The container has a map of its own.
	if of, err := client.In(id).Scene(ctx); err != nil || len(of.Map.Nodes) == 0 {
		t.Errorf("the map of the container: %+v, %v", of, err)
	}
	strictly[scene.Scene](t, rec)
	if _, err := client.In("container:none").Scene(ctx); !errors.Is(err, ErrNotFound) {
		t.Errorf("the pictures of an environment that is not listed: %v, want ErrNotFound", err)
	}
}

func TestDetectListsWhatAPluginFindsAndSaysWhenItCannotLook(t *testing.T) {
	s := startServer(t)
	client, rec := s.paired(t)
	ctx := t.Context()

	found, err := client.Detect(ctx, "nodejs")
	if err != nil {
		t.Fatal(err)
	}
	strictly[[]Detected](t, rec)
	want := []Detected{
		{Version: "system", Path: "/usr/local", Note: "the Node.js of the system"},
		{Version: "18.19.0", Path: "/opt/node18"},
	}
	if found.Unsupported || !slices.Equal(found.Found, want) {
		t.Errorf("the installs that nodejs finds are %+v, want %+v", found, want)
	}
	// A plugin that cannot look is not an error.
	if none, err := client.Detect(ctx, "java"); err != nil || !none.Unsupported || len(none.Found) != 0 {
		t.Errorf("what java finds = %+v, %v; want a plugin that cannot look", none, err)
	}
	if _, err := client.Detect(ctx, "no/name"); err == nil {
		t.Error("a name that is no plugin's was asked for")
	}
}

// The installed versions carry what vfox says of them besides their names.
func TestTheInventoryCarriesTheMarksOfVersions(t *testing.T) {
	s := startServer(t)
	client, rec := s.paired(t)
	inventory, err := client.Inventory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	strictly[Inventory](t, rec)
	var java InstalledSdk
	for _, sdk := range inventory.Installed.Value {
		if sdk.Name == "java" {
			java = sdk
		}
	}
	copyOf, linked := java.Marks["17.0.9-tem"], java.Marks["21.0.5-tem"]
	if copyOf.CopyOf != "17.0.8-tem" || linked.LinkedTo != "/usr/lib/jvm/21" || !slices.Equal(linked.Aliases, []string{"j21", "lts"}) {
		t.Errorf("the marks of java are %+v", java.Marks)
	}
}

// A change of the projects is told by an event of the kind projects.
func TestEventsTellOfTheProjects(t *testing.T) {
	folder := projectFolder(t)
	container := testsupport.NewFakeEnvironment(
		env.Info{ID: "container:aaaaaaaaaaaa", Kind: env.KindContainer, Name: "app", Project: folder, Running: true},
		testsupport.FixtureRunner().On("--version", core.ProcessOutput{Stdout: "vfox version 1.1.0\n"}), t.TempDir())
	s := startServer(t, container)
	client, _ := s.paired(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	kinds := make(chan string, 64)
	done := make(chan error, 1)
	go func() { done <- client.Events(ctx, func(kind, _ string) { kinds <- kind }) }()
	waitForKind := func(want string) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case kind := <-kinds:
				if kind == want {
					return
				}
			case err := <-done:
				t.Fatalf("Events ended before %q: %v", want, err)
			case <-deadline:
				t.Fatalf("no %q event", want)
			}
		}
	}
	waitForKind(EventHello)
	if _, err := client.AddProject(ctx, folder); err != nil {
		t.Fatal(err)
	}
	waitForKind(EventProjects)
}

// The phone refuses a path as the computer does, without being told: a computer from before it
// said so answers a tool whose version is a path with no reason (Refused), and such a tool is
// no tool to install. A name that is none of vfox's but no path is left to the computer.
func TestAToolThatIsAPathIsRefusedByThePhoneWhateverTheComputerSays(t *testing.T) {
	for name, tc := range map[string]struct {
		tool        ProjectTool
		refusal     string
		installable bool
	}{
		"a version that is a path":      {ProjectTool{Sdk: "testsdk", Required: "x/../../../../Documents", Plugin: true}, RefusedPath, false},
		"a version of two dots":         {ProjectTool{Sdk: "nodejs", Required: ".."}, RefusedPath, false},
		"a version of a Windows path":   {ProjectTool{Sdk: "gradle", Required: `C:\Users\me`}, RefusedPath, false},
		"a plugin that is a path":       {ProjectTool{Sdk: "../x", Required: "1.0.0"}, RefusedPath, false},
		"a version that is no path":     {ProjectTool{Sdk: "nodejs", Required: "20 || 22", Plugin: true}, "", true},
		"what the computer says":        {ProjectTool{Sdk: "nodejs", Required: "22", Refused: RefusedName}, RefusedName, false},
		"what the computer says of one": {ProjectTool{Sdk: "nodejs", Required: "22", Refused: RefusedPath}, RefusedPath, false},
		"a version that is fine":        {ProjectTool{Sdk: "nodejs", Required: "22.21.0", Plugin: true}, "", true},
		"a version to look for":         {ProjectTool{Sdk: "nodejs", Required: "latest"}, "", true},
		"a version that stands for one": {ProjectTool{Sdk: "java", Required: "21", Candidates: []string{"21.0.8-tem"}}, "", false},
		"a version in effect":           {ProjectTool{Sdk: "nodejs", Required: "22", Current: "22.21.0"}, "", false},
	} {
		if got := tc.tool.Refusal(); got != tc.refusal {
			t.Errorf("%s: the refusal of %+v is %q, want %q", name, tc.tool, got, tc.refusal)
		}
		if got := tc.tool.Installable(); got != tc.installable {
			t.Errorf("%s: %+v is installable: %t, want %t", name, tc.tool, got, tc.installable)
		}
	}
}

// What asks the computer to install what a project misses leaves the choice of the tools to the
// computer, so it is safe only where the computer refuses the tools that the phone does.
func TestAProjectIsUnguardedWhereTheComputerLetsThroughWhatThePhoneRefuses(t *testing.T) {
	path := ProjectTool{Sdk: "testsdk", Required: "x/../../../../Documents", Plugin: true}
	fine := ProjectTool{Sdk: "nodejs", Required: "22.21.0", Plugin: true}
	guarded := path
	guarded.Refused = RefusedPath
	inEffect := path
	inEffect.Current = "x"
	covered := path
	covered.Candidates = []string{"21.0.8-tem"}
	for name, tc := range map[string]struct {
		tools []ProjectTool
		want  bool
	}{
		"no tool":             {nil, false},
		"tools that are fine": {[]ProjectTool{fine}, false},
		"a path that the computer does not refuse":   {[]ProjectTool{path}, true},
		"a path among tools that are fine":           {[]ProjectTool{fine, path}, true},
		"a path that the computer refuses":           {[]ProjectTool{fine, guarded}, false},
		"a path that is in effect, so not installed": {[]ProjectTool{fine, inEffect}, false},
		"a path that an installed version covers":    {[]ProjectTool{fine, covered}, false},
	} {
		if got := (Project{File: true, Tools: tc.tools}).Unguarded(); got != tc.want {
			t.Errorf("%s: unguarded is %t, want %t", name, got, tc.want)
		}
	}
}
