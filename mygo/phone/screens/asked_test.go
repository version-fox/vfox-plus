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
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// readAgain has the phone read what the computer has now, and draws until read says that it has what the computer has.
func readAgain(t *testing.T, tt *ui.Tester, root *Root, what string, read func() bool) {
	t.Helper()
	root.service.Refresh()
	tsWaitUntil(t, tt, what, read)
	tsSettle(tt)
}

// A switch, a dropdown or a group of choices shows what was chosen at once, until the computer says it, and then what the
// computer says, also where the value is changed back to what it was, on the computer or from another device.
func TestAControlFollowsTheComputerWhereAValueIsChangedBack(t *testing.T) {
	// configured is the phone reading the value of the key.
	configured := func(t *testing.T, tt *ui.Tester, root *Root, key, value string) {
		t.Helper()
		readAgain(t, tt, root, key+" to be read as "+value, func() bool {
			res := root.service.Inventory()
			inventory, _ := res.Value()
			return !res.Loading() && sdkConfigValue(inventory, key) == value
		})
	}
	// set sets the key on the computer, as someone else does.
	set := func(f *tsFake, key, value string) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.setConfig(key, value)
	}

	t.Run("a switch of the configuration", func(t *testing.T) {
		f := settingsServer(t)
		const key, name = "legacyVersionFile.enable", "Read legacy version files"
		root, tt := configWindow(t, f, remote.ConfigEntry{Key: key, Value: "false"})
		n, _ := switchOf(t, root, tt, name)
		clickNode(t, tt, n)
		tsWaitCall(t, tt, f, `PUT /api/config {"key":"legacyVersionFile.enable","value":"true"}`)
		configured(t, tt, root, key, "true")
		set(f, key, "false")
		configured(t, tt, root, key, "false")
		if _, on := switchOf(t, root, tt, name); on {
			t.Errorf("the computer says false, and the switch is on")
		}
	})

	t.Run("a dropdown of the configuration", func(t *testing.T) {
		f := settingsServer(t)
		root, tt := configWindow(t, f, remote.ConfigEntry{Key: "path.mode", Value: "baseline"})
		press(t, root, tt, "PATH order", "Baseline")
		tsSettle(tt)
		if err := tt.Click("Aggressive"); err != nil {
			t.Fatalf("Click(Aggressive): %v; the frame shows %q", err, tt.Texts())
		}
		tsWaitCall(t, tt, f, `PUT /api/config {"key":"path.mode","value":"aggressive"}`)
		configured(t, tt, root, "path.mode", "aggressive")
		set(f, "path.mode", "baseline")
		configured(t, tt, root, "path.mode", "baseline")
		for _, n := range nodes(root, tt) {
			if n.Scope == "PATH order" && n.Name == "Aggressive" {
				t.Errorf("the computer says baseline, and the dropdown shows Aggressive")
			}
		}
	})

	t.Run("a switch of the connections", func(t *testing.T) {
		f := settingsServer(t)
		settingsListening(f)
		root, tt := settingsWindow(t, f)
		tsWaitText(t, tt, "Show code")
		const name = "Lightweight mode"
		light := func(on bool) {
			t.Helper()
			readAgain(t, tt, root, "the connections to be read", func() bool {
				res := root.service.Web()
				web, _ := res.Value()
				return !res.Loading() && web.Lightweight == on
			})
		}
		n, _ := switchOf(t, root, tt, name)
		clickNode(t, tt, n)
		tsWaitCall(t, tt, f, `PUT /api/web {"lightweight":true}`)
		light(true)
		f.mu.Lock()
		f.web.Lightweight = false
		f.mu.Unlock()
		light(false)
		if _, on := switchOf(t, root, tt, name); on {
			t.Errorf("the computer says that lightweight mode is off, and the switch is on")
		}
	})

	t.Run("the language of the application", func(t *testing.T) {
		f := settingsServer(t)
		root, tt := settingsWindow(t, f)
		settingsWaitLoaded(t, root)
		settingsWaitSections(t, tt)
		tsWaitText(t, tt, "Application language")
		tt.Scroll(ui.Point{X: 240, Y: 450}, 0, 600)
		tsSettle(tt)
		// The first "简体中文" and "English" are the application's; those of the screens are further down.
		if err := tt.Click("简体中文"); err != nil {
			t.Fatalf("Click(简体中文): %v", err)
		}
		settingsWaitCall(t, tt, f, "PUT /api/settings")
		said := func(language string) {
			t.Helper()
			readAgain(t, tt, root, "the settings to be read", func() bool {
				res := root.service.Settings()
				settings, _ := res.Value()
				return !res.Loading() && settings.Language == language
			})
		}
		said(remote.LanguageSimplifiedChinese)
		f.mu.Lock()
		f.settings.Language = remote.LanguageEnglish
		f.mu.Unlock()
		said(remote.LanguageEnglish)
		for _, n := range nodes(root, tt) {
			if n.Choice && n.Name == "English" {
				if !n.Selected {
					t.Errorf("the computer says English, and another language is chosen; the frame shows %q", tt.Texts())
				}
				return
			}
		}
		t.Fatalf("no choice of English; the frame shows %q", tt.Texts())
	})

	t.Run("the distribution of the versions to download", func(t *testing.T) {
		f := availNewComputer(t)
		f.profiles["go"] = availGoProfile()
		f.versions["go"] = availGoVersions()
		f.inventory = availGoInventory()
		root := availRoot(t, f)
		tt := newTester(t, root, 480, 900)
		availOpenVersions(t, root, tt, "3 versions")
		if err := tt.Click("All distributions"); err != nil {
			t.Fatalf("Click(the choice in use): %v", err)
		}
		availWaitText(t, tt, "Distribution")
		if err := tt.Click("LTS only"); err != nil {
			t.Fatalf("Click(LTS only): %v", err)
		}
		availWaitCalls(t, tt, f)
		current := func(value string) {
			t.Helper()
			readAgain(t, tt, root, "the profile to be read", func() bool {
				res := root.service.Profile("go")
				profile, _ := res.Value()
				return !res.Loading() && profile != nil && availSearchValue(profile) == value
			})
		}
		current("lts")
		f.mu.Lock()
		f.profiles["go"].Search.Current = "all"
		f.mu.Unlock()
		current("all")
		found := false
		for _, n := range nodes(root, tt) {
			found = found || n.Visible() && n.Role == kit.RoleButton && n.Name == "All distributions"
		}
		if !found {
			t.Errorf("the computer lists all distributions, and the page names another choice; the frame shows %q", tt.Texts())
		}
	})
}
