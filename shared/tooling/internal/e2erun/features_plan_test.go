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

package e2erun

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/fakevfox"
)

// theStateAfter is the file that the fake vfox leaves once it was asked for the commands, as the application asks them, and what
// vfox lists with it on the machine that the scenario plays: the captured one, which has no golang and has Node.js 24.11.1.
func theStateAfter(t *testing.T, commands ...fakevfox.Change) string {
	t.Helper()
	root, err := appsession.FindRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	var lines strings.Builder
	for _, command := range commands {
		line, err := json.Marshal(command)
		if err != nil {
			t.Fatal(err)
		}
		lines.Write(append(line, '\n'))
	}
	state := filepath.Join(t.TempDir(), "state.jsonl")
	if err := os.WriteFile(state, []byte(lines.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	listed, err := fakevfox.Listed(appsession.FixturesDir(root), "", state)
	if err != nil {
		t.Fatal(err)
	}
	return listed
}

// What the scenario holds the list of vfox to: the plan changes it, which a fake that forgot would not, and undoing the plan
// leaves it as it was, which a command that took too little or too much does not.
func TestTheListOfVfoxSaysWhetherTheScenarioPlanWasAppliedAndTakenBack(t *testing.T) {
	add := fakevfox.Change{Op: "add", Sdk: "golang"}
	installGolang := fakevfox.Change{Op: "install", Sdk: "golang", Version: "1.25.0"}
	installNode := fakevfox.Change{Op: "install", Sdk: "nodejs", Version: "26.15.0"}
	removeNode := fakevfox.Change{Op: "uninstall", Sdk: "nodejs", Version: "26.15.0"}
	removeGolang := fakevfox.Change{Op: "uninstall", Sdk: "golang", Version: "1.25.0"}
	removePlugin := fakevfox.Change{Op: "remove", Sdk: "golang"}

	before := theStateAfter(t)
	if !strings.Contains(before, "24.11.1") || strings.Contains(before, "golang") {
		t.Fatalf("the machine of the scenario lists %q before the plan", before)
	}
	applied := theStateAfter(t, add, installGolang, installNode)
	if problem := planChangedTheList(before, applied); problem != "" {
		t.Errorf("the list after the plan is refused: %s\n%s", problem, applied)
	}
	// A fake that forgot lists what it listed, and a plan that was not made lists less than the plan makes.
	if problem := planChangedTheList(before, before); !strings.Contains(problem, "does not remember") {
		t.Errorf("a list that the plan did not change was taken for one that it did: %q", problem)
	}
	for name, commands := range map[string][]fakevfox.Change{
		"no version of golang":       {add, installNode},
		"no version of nodejs":       {add, installGolang},
		"only the plugin of golang":  {add},
		"only a version of golang":   {installGolang},
		"nothing of the plan, again": {},
	} {
		if problem := planChangedTheList(before, theStateAfter(t, commands...)); problem == "" {
			t.Errorf("the list with %s was taken for the list after the plan", name)
		}
	}

	// Undone with the commands that the scenario expects, which the plan takes back one by one, the list is what it was.
	undone := theStateAfter(t, add, installGolang, installNode, removeNode, removeGolang, removePlugin)
	if undone != before {
		t.Errorf("the plan and what undoes it leave vfox listing\n%s\nwant what it listed before\n%s", undone, before)
	}
	if problem := planTakenBack(before, undone); problem != "" {
		t.Errorf("the plan that was taken back is refused: %s", problem)
	}

	// Too little taken back, or too much. A version of golang that is not uninstalled goes with the plugin that is removed, as it
	// does in vfox, so that it is the commands that the scenario expects that tell that one, and the list tells the others.
	for name, commands := range map[string][]fakevfox.Change{
		"the plugin is left":                    {add, installGolang, installNode, removeNode, removeGolang},
		"the version of nodejs is left":         {add, installGolang, installNode, removeGolang, removePlugin},
		"nothing is taken back":                 {add, installGolang, installNode},
		"a version that was there is taken too": {add, installGolang, installNode, removeNode, removeGolang, removePlugin, {Op: "uninstall", Sdk: "nodejs", Version: "24.11.1"}},
		"a plugin that was there is taken too":  {add, installGolang, installNode, removeNode, removeGolang, removePlugin, {Op: "remove", Sdk: "maven"}},
	} {
		after := theStateAfter(t, commands...)
		problem := planTakenBack(before, after)
		if problem == "" {
			t.Errorf("%s, and the plan was taken for taken back:\n%s", name, after)
		} else if !strings.Contains(problem, before) || !strings.Contains(problem, after) {
			t.Errorf("%s: the failure does not say both lists:\n%s", name, problem)
		}
	}
}
