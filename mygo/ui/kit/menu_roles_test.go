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

package kit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Assistive technology hears a menu and its entries as such, and not as plain buttons.
func TestAMenuAndItsEntriesHaveTheRolesOfAMenu(t *testing.T) {
	h := newMenued(t, true)
	h.open()
	if _, ok := h.tester.AccessByRole(ui.RoleMenu, ""); !ok {
		t.Error("the open menu has no node of the role menu")
	}
	for _, name := range h.names {
		if _, ok := h.tester.AccessByRole(ui.RoleMenuItem, name); !ok {
			t.Errorf("the entry %q has no node of the role menu item", name)
		}
		if _, ok := h.tester.AccessByRole(ui.RoleButton, name); ok {
			t.Errorf("the entry %q is heard as a button", name)
		}
	}
}
