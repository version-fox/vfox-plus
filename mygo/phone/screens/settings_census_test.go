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

// The census of the settings, with every row of the connections, of what the port
// asks and says, and of the lines of the extra environment (kit.Census,
// docs/en/dev/design-system.md#budgets).

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// censusSettings is the settings of a phone paired with a computer that accepts other
// devices, in a window of the census, once they are read.
func censusSettings(t *testing.T, window phoneWindow) (*tsFake, *Root, *ui.Tester) {
	t.Helper()
	f := settingsServer(t)
	settingsListening(f)
	f.web.Lightweight = true
	f.busyPort = 9000
	root := tsRoot(t, f)
	i18n.SetLanguage(window.language)
	root.env.Reg.CollectText = true
	pairStartService(t, root)
	root.App().SelectTab(app.TabSettings)
	tt := newTesterWith(t, root, float32(window.width), float32(window.height), ui.TesterOptions{
		Preferences: ui.Preferences{TextScale: window.scale, ReduceMotion: true}, Dark: window.dark,
	})
	tsWaitUntil(t, tt, "the settings", func() bool {
		return countText(root, tt, "legacyVersionFile.enable") == 1 && countText(root, tt, i18n.Text("webQuit")) == 1
	})
	return f, root, tt
}

// censusPortField is the field of the port in the frame, which it scrolls to.
func censusPortField(t *testing.T, root *Root, tt *ui.Tester) textField {
	t.Helper()
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleTextField && n.Name == i18n.Text("settingsWebPort") {
			return textField{t: t, tt: tt, node: n}
		}
	}
	t.Fatalf("no field of the port: %q", shownTexts(root, tt))
	return textField{}
}

func TestTheSettingsAreWithinTheBudgetsOfTheCensus(t *testing.T) {
	for _, window := range censusWindows(phoneWindows...) {
		t.Run(window.String(), func(t *testing.T) {
			_, root, tt := censusSettings(t, window)
			censusScrolled(t, root, tt, window, "settings")
			tt.Scroll(ui.Point{X: float32(window.width) / 2, Y: float32(window.height) / 2}, 0, -1e5)
			settle(tt)
			censusPortField(t, root, tt).Fill("9000", true)
			settle(tt)
			if !root.env.HasDialog() {
				t.Fatalf("no question about the port: %q", shownTexts(root, tt))
			}
			censusScrolled(t, root, tt, window, "port-question")
			press(t, root, tt, "", i18n.Text("webPortConfirmAction"))
			pairWaitUntil(t, tt, "the refusal of the port", func() bool {
				return censusPortField(t, root, tt).Value() == "8443" && !root.env.HasDialog()
			})
			censusScrolled(t, root, tt, window, "port-busy")
		})
	}
}
