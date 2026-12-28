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
	"cmp"
	"slices"
	"testing"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// Screen readers are told whether what a button folds open is shown, which the button says no other way.
func TestScreenReadersAreToldWhatIsFoldedOpen(t *testing.T) {
	for _, fold := range []struct {
		// scene is the scene of the census that opens it, button the name of its button and opened that name while it is open,
		// the same unless the name changes. row is the row that holds the button, where more rows than one do.
		scene, row, button, opened string
	}{
		{scene: "overview-clink", button: "How to activate Command Prompt"},
		{scene: "overview-more-shells", button: "More shells"},
		{scene: "notices-page-resolved", button: "Resolved · 2"},
		{scene: "install-vfox-more", button: "More ways, which need an administrator"},
		{scene: "ssh-failure-details", button: "Details"},
		{scene: "task-output", row: "Install maven@3.9.16", button: "Show output Install maven@3.9.16", opened: "Hide output Install maven@3.9.16"},
	} {
		t.Run(fold.scene, func(t *testing.T) {
			i := slices.IndexFunc(censusScenes, func(s censusScene) bool { return s.name == fold.scene })
			if i < 0 {
				t.Fatalf("no scene %q", fold.scene)
			}
			ta := takeScene(t, censusScenes[i], censusScenes[i].in()[0])
			opened := cmp.Or(fold.opened, fold.button)
			read := func(name string, open bool) {
				t.Helper()
				info, ok := ta.tester.AccessByRole(mui.RoleDisclosure, name)
				if !ok {
					t.Fatalf("%q is not read as a disclosure: %+v", name, ta.tester.AccessAll())
				}
				if info.Expanded != open {
					t.Errorf("%q is read as open: %v, want %v", name, info.Expanded, open)
				}
			}
			read(opened, true)
			if fold.row != "" {
				ta.buttonNear(fold.row, opened)
			} else {
				ta.reveal(kit.RoleButton, opened)
				ta.button(opened)
			}
			read(fold.button, false)
		})
	}
}
