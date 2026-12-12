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
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// A list of the configuration of vfox that the computer changes while the settings show
// their top, far above it, shows as it is once the person scrolls down to it: as it shows
// once the window is laid out again, and what follows it where it belongs. mygo
// before v1.0.0-beta.7 left the section in its old size, and the one after it 20 dp too high (egoist/mygo#3112).
func TestAListOfTheConfigChangedFarDownShowsAsItIs(t *testing.T) {
	f := settingsServer(t)
	f.config = append(f.config, remote.ConfigEntry{Key: "path.preserve", Value: "[/opt/corp/bin]", List: true})
	root := tsRoot(t, f)
	root.App().SelectTab(app.TabSettings)
	tt := newTester(t, root, 412, 700)
	settingsWaitLoaded(t, root)
	settingsWaitSections(t, tt)

	// More folders that vfox keeps on the PATH, set on the computer.
	const folders = "[/opt/corp/bin, /usr/local/go/bin, /home/me/.cargo/bin, /home/me/.local/bin]"
	f.mu.Lock()
	f.config[2].Value = folders
	f.mu.Unlock()
	root.Service().Refresh()
	// Nothing reads where the rows are before they show: a read would lay them out.
	tsWaitText(t, tt, "path.preserve\n"+folders+"\n"+i18n.TextIn(i18n.English, "configListReadOnly"))
	tsSettle(tt)

	for range 8 {
		tt.Scroll(ui.Point{X: 206, Y: 350}, 0, 300)
		tsSettle(tt)
	}
	shown := configRows(root, tt)
	// The window laid out again, as a change of the language of the toolkit has it.
	tt.SetLocale("en")
	tsSettle(tt)
	again := configRows(root, tt)
	if len(shown) == 0 || len(shown) != len(again) {
		t.Fatalf("the window shows %q of the configuration, and %q once it is laid out again", shown, again)
	}
	for i := range shown {
		if shown[i] != again[i] {
			t.Errorf("the configuration shows %s, and %s once the window is laid out again", shown[i], again[i])
		}
	}
}

// configRows says where the rows of the configuration of vfox, and what they hold, are,
// and the title of the section after them.
func configRows(root *Root, tt *ui.Tester) []string {
	var out []string
	for _, n := range nodes(root, tt) {
		if n.Rect.H <= 0 {
			continue
		}
		switch {
		case n.Scope == i18n.TextIn(i18n.English, "configProxyUrl") || n.Scope == i18n.TextIn(i18n.English, "configLegacyEnable") ||
			n.Scope == i18n.TextIn(i18n.English, "configPathPreserve"),
			n.Text == i18n.TextIn(i18n.English, "settingsAbout"):
			out = append(out, fmt.Sprintf("%s %q at %v", n.Role, n.Name+n.Text, n.Rect))
		}
	}
	return out
}
