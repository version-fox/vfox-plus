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

package state_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// planSdk is a plugin that a planWorld has added: the versions of it that are installed and the one in effect globally.
type planSdk struct {
	name     string
	versions []string
	current  string
}

// planWorld plays a vfox whose SDKs change as the commands that it is given run, as they do on a computer: what `vfox list`
// says after an installation is what the installation made, which the undo of a plan is made of. A command that the world was
// not told of answers as the fixture runner does.
type planWorld struct {
	mu   sync.Mutex
	sdks []planSdk
	// listFails makes `vfox list` fail, as it does where vfox cannot read its folder.
	listFails bool
	// gate holds `vfox list` until it is closed, as a vfox that takes long to list its SDKs does (see holdLists).
	gate   chan struct{}
	runner *testsupport.FakeProcessRunner
}

func newPlanWorld(sdks ...planSdk) *planWorld {
	world := &planWorld{sdks: slices.Clone(sdks), runner: testsupport.FixtureRunner()}
	world.runner.OnDynamic("list", world.list).OnDirectory("current", world.currentIn)
	return world
}

// currentIn is `vfox current` in directory: what is in effect globally, and, in a project that has a .vfox.toml, what that asks
// for where it is installed, and nothing where it is not (see testsupport.ProjectCurrent).
func (w *planWorld) currentIn(directory string) core.ProcessOutput {
	global := w.currentList()
	if directory == "" {
		return global
	}
	content, err := os.ReadFile(filepath.Join(directory, vfox.ProjectFile)) //nolint:gosec // A folder of a test.
	if err != nil {
		return global
	}
	requirements, err := vfox.ParseProjectFile(vfox.ProjectFile, content)
	if err != nil {
		return core.ProcessOutput{ExitCode: 1, Stderr: err.Error()}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	var installed []vfox.SdkVersions
	for _, sdk := range w.sdks {
		installed = append(installed, vfox.SdkVersions{Name: sdk.name, Versions: slices.Clone(sdk.versions)})
	}
	return core.ProcessOutput{Stdout: testsupport.ProjectCurrent(global.Stdout, installed, requirements)}
}

// find is the plugin called name, which the caller of it holds the lock for.
func (w *planWorld) find(name string) int {
	return slices.IndexFunc(w.sdks, func(sdk planSdk) bool { return sdk.name == name })
}

// list is `vfox list`: the tree of the plugins and their versions, and the failure of vfox where there is none.
func (w *planWorld) list() core.ProcessOutput {
	w.mu.Lock()
	gate := w.gate
	w.mu.Unlock()
	if gate != nil {
		<-gate
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.listFails {
		return core.ProcessOutput{ExitCode: 1, Stderr: "cannot read the folder of the SDKs\n"}
	}
	if len(w.sdks) == 0 {
		return core.ProcessOutput{ExitCode: 1, Stderr: "you don't have any sdk installed yet\n"}
	}
	var out strings.Builder
	out.WriteString("All installed sdk versions\n")
	for i, sdk := range w.sdks {
		lastSdk := i == len(w.sdks)-1
		trunk, branch := "│ ", "├─"
		if lastSdk {
			trunk, branch = "  ", "└─"
		}
		if len(sdk.versions) == 0 {
			out.WriteString(branch + "─" + sdk.name + "\n")
			continue
		}
		out.WriteString(branch + "┬" + sdk.name + "\n")
		for j, version := range sdk.versions {
			leaf := "├──"
			if j == len(sdk.versions)-1 {
				leaf = "└──"
			}
			out.WriteString(trunk + leaf + version + "\n")
		}
	}
	return core.ProcessOutput{Stdout: out.String()}
}

// holdLists has every `vfox list` wait until the returned function is called, which the test calls once what it looks at while
// vfox has not answered is seen: no timing is guessed. It is called when the test ends too.
func (w *planWorld) holdLists(t *testing.T) (release func()) {
	t.Helper()
	gate := make(chan struct{})
	w.mu.Lock()
	w.gate = gate
	w.mu.Unlock()
	var once sync.Once
	release = func() { once.Do(func() { close(gate) }) }
	t.Cleanup(release)
	return release
}

// currentList is `vfox current`: the version in effect of each plugin.
func (w *planWorld) currentList() core.ProcessOutput {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out strings.Builder
	for _, sdk := range w.sdks {
		if sdk.current == "" {
			out.WriteString(sdk.name + " -> N/A \n")
			continue
		}
		out.WriteString(sdk.name + " -> " + sdk.current + "\n")
	}
	return core.ProcessOutput{Stdout: out.String()}
}

// versions are the versions of the plugin that are installed now, and whether the plugin is there.
func (w *planWorld) versions(name string) ([]string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	i := w.find(name)
	if i < 0 {
		return nil, false
	}
	return slices.Clone(w.sdks[i].versions), true
}

// setCurrent is what a use or an unuse outside the application, or of it, does to what is in effect of the plugin: version, or
// nothing where it is empty.
func (w *planWorld) setCurrent(name, version string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if i := w.find(name); i >= 0 {
		w.sdks[i].current = version
	}
}

// installs plays `vfox install --yes sdk@version`, for the version as it is named: the versions that it resolves to are there
// afterwards, which is the version itself where none is given, and the ones of `latest` or `22` otherwise. Where all of them
// are there already, it says so and installs nothing, with an exit code of 0 as vfox does.
func (w *planWorld) installs(sdk, version string, resolved ...string) {
	if len(resolved) == 0 {
		resolved = []string{version}
	}
	w.runner.OnDynamic("install --yes "+sdk+"@"+version, func() core.ProcessOutput {
		w.mu.Lock()
		defer w.mu.Unlock()
		i := w.find(sdk)
		if i < 0 {
			return core.ProcessOutput{ExitCode: 1, Stderr: "plugin " + sdk + " is not added\n"}
		}
		added := false
		for _, one := range resolved {
			if !slices.Contains(w.sdks[i].versions, one) {
				w.sdks[i].versions = append(w.sdks[i].versions, one)
				added = true
			}
		}
		if !added {
			return core.ProcessOutput{Stdout: sdk + "@" + resolved[0] + " is already installed\n"}
		}
		return core.ProcessOutput{Stdout: "Install " + sdk + "@" + resolved[0] + " success!\n"}
	})
}

// uninstalls plays `vfox uninstall sdk@version`: the version is gone afterwards, and it is told that it was not there where it
// was not, as vfox does of a name that is none of the versions (`latest`, `22`).
func (w *planWorld) uninstalls(sdk, version string) {
	w.runner.OnDynamic("uninstall "+sdk+"@"+version, func() core.ProcessOutput {
		w.mu.Lock()
		defer w.mu.Unlock()
		i := w.find(sdk)
		if i < 0 || !slices.Contains(w.sdks[i].versions, version) {
			return core.ProcessOutput{ExitCode: 1, Stderr: sdk + "@" + version + " is not installed\n"}
		}
		w.sdks[i].versions = slices.DeleteFunc(w.sdks[i].versions, func(one string) bool { return one == version })
		return core.ProcessOutput{Stdout: "Uninstalled " + sdk + "@" + version + "\n"}
	})
}

// adds plays `vfox add plugin`: the plugin is there afterwards, without a version. One that is there already is left as it is,
// with an exit code of 0.
func (w *planWorld) adds(plugin string) {
	w.runner.OnDynamic("add "+plugin, func() core.ProcessOutput {
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.find(plugin) < 0 {
			w.sdks = append(w.sdks, planSdk{name: plugin})
		}
		return core.ProcessOutput{Stdout: plugin + " is added\n"}
	})
}

// removes plays `vfox remove --yes plugin`: the plugin is gone, with all its versions.
func (w *planWorld) removes(plugin string) {
	w.runner.OnDynamic("remove --yes "+plugin, func() core.ProcessOutput {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.sdks = slices.DeleteFunc(w.sdks, func(sdk planSdk) bool { return sdk.name == plugin })
		return core.ProcessOutput{Stdout: plugin + " is removed\n"}
	})
}

// coldPlanModel is the model of the machine of an application whose vfox is runner's, with vfox checked and nothing else
// loaded, as it is where a remote device asks for a plan before anything else did.
func coldPlanModel(t *testing.T, runner *testsupport.FakeProcessRunner) *state.EnvModel {
	t.Helper()
	workspace := containerWorkspace(t, runner, nil)
	workspace.Local.Vfox.Check()
	return workspace.Local
}

// planModel is coldPlanModel with the installed SDKs loaded, which is what a plan is made of.
func planModel(t *testing.T, runner *testsupport.FakeProcessRunner) *state.EnvModel {
	t.Helper()
	model := coldPlanModel(t, runner)
	<-model.Installed.EnsureLoaded()
	return model
}
