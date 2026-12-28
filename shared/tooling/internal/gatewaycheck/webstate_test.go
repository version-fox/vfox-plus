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

package gatewaycheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/fakevfox"
)

// The fake vfox of the application remembers what it installs and adds, in a file that the check names, and plays the machine of
// every official plugin: the undo of a plan takes back only what it sees the plan add, so a fake that forgot would leave the flow
// of the plan with nothing to undo.
func TestTheApplicationOfAWebCheckHasAFakeVfoxThatRemembers(t *testing.T) {
	state := filepath.Join("run", "vfox-state.jsonl")
	env := webApplicationEnv(filepath.Join("run", "link.txt"), state, filepath.Join("run", "tmp"), "http://127.0.0.1:1/releases")
	got := map[string]string{}
	for _, entry := range env {
		name, value, found := strings.Cut(entry, "=")
		if !found {
			t.Fatalf("%q is no variable", entry)
		}
		if _, twice := got[name]; twice {
			t.Errorf("%s is set twice", name)
		}
		got[name] = value
	}
	for name, want := range map[string]string{
		fakevfox.StateVariable:     state,
		"VFOX_PLUS_FAKE_INVENTORY": "official",
		"VFOX_PLUS_E2E_LINK":       filepath.Join("run", "link.txt"),
		"VFOX_PLUS_E2E_MACHINE":    "1",
		"TMPDIR":                   filepath.Join("run", "tmp"),
		"VFOX_PLUS_E2E_UPDATE_API": "http://127.0.0.1:1/releases",
	} {
		if got[name] != want {
			t.Errorf("%s = %q, want %q", name, got[name], want)
		}
	}
	// The state is not in the directory that the application makes the folders of the SDKs of other tools in.
	if filepath.Dir(got[fakevfox.StateVariable]) == got["TMPDIR"] {
		t.Errorf("the state is in the temporary directory of the application: %s", got[fakevfox.StateVariable])
	}
}

// The flows install versions that the page offers to install: ones that the versions that can be downloaded list and the machine
// of every official plugin does not have, and each flow its own, because the fake vfox remembers what was installed and the page
// offers no installation of a version that the machine has.
func TestTheVersionsThatTheFlowsInstallAreOnesThatTheMachineLacks(t *testing.T) {
	root, err := appsession.FindRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	fixtures := appsession.FixturesDir(root)
	search, err := os.ReadFile(filepath.Join(fixtures, "search-nodejs.stdout"))
	if err != nil {
		t.Fatal(err)
	}
	machine, err := fakevfox.Listed(fixtures, "official", "")
	if err != nil || !strings.Contains(machine, "└─┬zig") {
		t.Fatalf("the machine of every official plugin is %q (%v)", machine, err)
	}
	seen := map[string]string{}
	for flow, version := range map[string]string{"the installation": installed, "the refusal": refused, "the plan": planned} {
		if other, same := seen[version]; same {
			t.Errorf("%s and %s install the same version, %s", flow, other, version)
		}
		seen[version] = flow
		if !strings.Contains(string(search), "\n - "+version+" ") {
			t.Errorf("%s installs %s, which the versions that can be downloaded do not list", flow, version)
		}
		if strings.Contains(machine, "──"+version+"\n") || strings.Contains(machine, "──"+version+" ") {
			t.Errorf("%s installs %s, which the machine has", flow, version)
		}
	}
}
