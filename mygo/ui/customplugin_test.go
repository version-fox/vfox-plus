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

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The name that a plugin from source is added as follows the one rule of the names of plugins (#191), what vfox can
// store: the dialog refuses at once what vfox would refuse later, and says what a name may be.
func TestTheNameOfAPluginFromSourceIsOneThatVfoxCanStore(t *testing.T) {
	const problem = "Start with a lowercase letter, and use only lowercase letters, digits, dashes and underscores, up to 64 characters."
	for _, c := range []struct {
		name    string
		refused bool
	}{
		{"my-plugin", false},
		{"node_2", false},
		{"My.Plugin", true},
		{"node.js", true},
		{"node+x", true},
		{"1plugin", true},
		{"Nodejs", true},
		{strings.Repeat("a", 65), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ta := newTestApp(t, testsupport.FixtureRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
			ta.start()
			ta.app.askCustomPlugin()
			ta.settle()
			ta.mustText("Add a plugin from source")
			ta.fill(ta.field("Source"), "/nonexistent/plugin.zip", false)
			ta.fill(ta.field("Name (optional)"), c.name, false)
			t.Logf("BEFORE CLICK: %q", ta.texts())
			ta.click(kit.RoleButton, "Add plugin")
			ta.settle()
			shown := strings.Contains(strings.Join(ta.texts(), "\n"), problem)
			if shown != c.refused {
				t.Errorf("%q: the dialog says what a name may be: %v, want %v; the screen shows %q", c.name, shown, c.refused, ta.texts())
			}
		})
	}
}
