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
	"net/http"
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

// A control shows what was chosen until the computer answers the choice, and then what the computer says, also where that is
// what it said before the choice: the computer took the choice and the value was changed back before the phone read it.
func TestAControlShowsWhatTheComputerSaysWhereItKeptWhatItHad(t *testing.T) {
	t.Run("a switch of the configuration", func(t *testing.T) {
		f := settingsServer(t)
		f.keeps = true
		const key, name = "legacyVersionFile.enable", "Read legacy version files"
		root, tt := configWindow(t, f, remote.ConfigEntry{Key: key, Value: "false"})
		before := f.tsInventoryReads()
		n, _ := switchOf(t, root, tt, name)
		clickNode(t, tt, n)
		tsWaitCall(t, tt, f, `PUT /api/config {"key":"legacyVersionFile.enable","value":"true"}`)
		tsWaitUntil(t, tt, "the phone to read the computer again", func() bool {
			return f.tsInventoryReads() > before && !root.service.Inventory().Loading()
		})
		tsWaitUntil(t, tt, "the switch to show what the computer has", func() bool { _, on := switchOf(t, root, tt, name); return !on })
	})

	t.Run("a dropdown of the configuration", func(t *testing.T) {
		f := settingsServer(t)
		f.keeps = true
		root, tt := configWindow(t, f, remote.ConfigEntry{Key: "path.mode", Value: "baseline"})
		before := f.tsInventoryReads()
		press(t, root, tt, "PATH order", "Baseline")
		tsSettle(tt)
		if err := tt.Click("Aggressive"); err != nil {
			t.Fatalf("Click(Aggressive): %v; the frame shows %q", err, tt.Texts())
		}
		tsWaitCall(t, tt, f, `PUT /api/config {"key":"path.mode","value":"aggressive"}`)
		tsWaitUntil(t, tt, "the phone to read the computer again", func() bool {
			return f.tsInventoryReads() > before && !root.service.Inventory().Loading()
		})
		tsWaitUntil(t, tt, "the dropdown to show what the computer has", func() bool {
			for _, n := range nodes(root, tt) {
				if n.Scope == "PATH order" && n.Name == "Aggressive" {
					return false
				}
			}
			return true
		})
	})

	t.Run("a switch of the connections", func(t *testing.T) {
		f := settingsServer(t)
		settingsListening(f)
		f.keeps = true
		root, tt := settingsWindow(t, f)
		tsWaitText(t, tt, "Show code")
		const name = "Lightweight mode"
		n, _ := switchOf(t, root, tt, name)
		clickNode(t, tt, n)
		tsWaitCall(t, tt, f, `PUT /api/web {"lightweight":true}`)
		tsWaitUntil(t, tt, "the switch to show what the computer has", func() bool { _, on := switchOf(t, root, tt, name); return !on })
	})

	t.Run("the switch of other devices", func(t *testing.T) {
		f := settingsServer(t)
		f.keeps = true
		root, tt := settingsWindow(t, f)
		tsWaitText(t, tt, "Application")
		const name = "Other devices"
		n, on := switchOf(t, root, tt, name)
		if on {
			t.Fatalf("the switch of the computer that has no other devices is on")
		}
		clickNode(t, tt, n)
		tsWaitText(t, tt, "Allow other devices?")
		if err := tt.Click("Allow"); err != nil {
			t.Fatalf("Click(Allow): %v; the frame shows %q", err, tt.Texts())
		}
		tsWaitCall(t, tt, f, `PUT /api/web {"remote":true}`)
		tsWaitUntil(t, tt, "the switch to show what the computer has", func() bool { _, on := switchOf(t, root, tt, name); return !on })
	})

	t.Run("the distribution of the versions to download", func(t *testing.T) {
		f := availNewComputer(t)
		f.profiles["go"] = availGoProfile()
		f.versions["go"] = availGoVersions()
		f.inventory = availGoInventory()
		f.keeps = true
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
		tsWaitUntil(t, tt, "the page to name what the computer lists", func() bool {
			for _, n := range nodes(root, tt) {
				if n.Visible() && n.Role == kit.RoleButton && n.Name == "All distributions" {
					return true
				}
			}
			return false
		})
	})

	t.Run("the language of the application", func(t *testing.T) {
		f := settingsServer(t)
		f.keeps = true
		root, tt := settingsWindow(t, f)
		settingsWaitLoaded(t, root)
		settingsWaitSections(t, tt)
		tsWaitText(t, tt, "Application language")
		tt.Scroll(ui.Point{X: 240, Y: 450}, 0, 600)
		tsSettle(tt)
		if err := tt.Click("简体中文"); err != nil {
			t.Fatalf("Click(简体中文): %v", err)
		}
		settingsWaitCall(t, tt, f, "PUT /api/settings")
		// The computer has English, as the one of the tests does, and keeps it. The first English is the application's.
		tsWaitUntil(t, tt, "the choice to show what the computer has", func() bool {
			for _, n := range nodes(root, tt) {
				if n.Choice && n.Name == "English" {
					return n.Selected
				}
			}
			return false
		})
	})
}

// What the computer answers to a read that began before the choice, and that reaches the phone after it, is no answer to the
// choice: the control stays as it was chosen, and does not go back for the time that the computer takes to say the choice.
func TestAControlStaysChosenWhereAnOlderReadIsAnsweredAfterTheChoice(t *testing.T) {
	f := settingsServer(t)
	const key, name = "legacyVersionFile.enable", "Read legacy version files"
	root, tt := configWindow(t, f, remote.ConfigEntry{Key: key, Value: "false"})
	// A read of the computer, which says that the switch is off, is on its way as the switch is chosen.
	arrived, release := f.tsHoldReply(t, http.MethodGet, "/api/inventory", nil)
	root.service.Refresh()
	tsWaitUntil(t, tt, "the read to be held", func() bool { return closed(arrived) })
	n, _ := switchOf(t, root, tt, name)
	clickNode(t, tt, n)
	tsWaitCall(t, tt, f, `PUT /api/config {"key":"legacyVersionFile.enable","value":"true"}`)
	// The next read is the one that the change asks for: it waits, once the old answer has come.
	next, again := f.tsHoldReply(t, http.MethodGet, "/api/inventory", nil)
	release()
	tsWaitUntil(t, tt, "the read after the change to be held", func() bool { return closed(next) })
	tsSettle(tt)
	if _, on := switchOf(t, root, tt, name); !on {
		t.Errorf("the switch went back as the old read was answered, before the computer said the choice")
	}
	again()
	tsWaitUntil(t, tt, "the switch to show what the computer says", func() bool {
		_, on := switchOf(t, root, tt, name)
		return on && f.tsInventoryReads() >= 2
	})
}

// closed reports whether ch is closed.
func closed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// Two changes of a switch that are asked for one after the other, and answered the other way round, leave the switch as the
// computer has it, which is what the last of them made: the answer of the first says the state as it was then.
func TestTwoChangesOfASwitchThatAreAnsweredTheOtherWayRoundShowWhatTheComputerHas(t *testing.T) {
	f := settingsServer(t)
	settingsListening(f)
	root, tt := settingsWindow(t, f)
	tsWaitText(t, tt, "Show code")
	const name = "Lightweight mode"
	arrived, release := f.tsHoldReply(t, http.MethodPut, "/api/web", func(body string) bool { return body == `{"lightweight":true}` })
	n, _ := switchOf(t, root, tt, name)
	clickNode(t, tt, n)
	tsWaitUntil(t, tt, "the first change to be handled", func() bool { return closed(arrived) })
	// The switch shows the choice, which the second change takes back.
	n, on := switchOf(t, root, tt, name)
	if !on {
		t.Fatalf("the switch does not show the first choice; the frame shows %q", tt.Texts())
	}
	clickNode(t, tt, n)
	tsWaitCall(t, tt, f, `PUT /api/web {"lightweight":false}`)
	tsSettle(tt)
	// The answer of the first change, which the computer made on, comes last.
	release()
	tsSettle(tt)
	tsWaitUntil(t, tt, "the phone to have what the computer has", func() bool {
		res := root.service.Web()
		web, _ := res.Value()
		return !res.Loading() && !web.Lightweight
	})
	tsSettle(tt)
	if _, on := switchOf(t, root, tt, name); on {
		t.Errorf("the computer has lightweight mode off, and the switch is on")
	}
}

// A change that the computer refuses, which comes after a later choice of the same control, takes that choice back no more than
// the others: the control shows the last choice until the computer says what it has.
func TestARefusalOfAnEarlierChoiceDoesNotTakeBackALaterOne(t *testing.T) {
	f := settingsServer(t)
	root, tt := configWindow(t, f, remote.ConfigEntry{Key: "path.mode", Value: "baseline"})
	shows := func(name string) bool {
		for _, n := range nodes(root, tt) {
			if n.Scope == "PATH order" && n.Name == name {
				return true
			}
		}
		return false
	}
	// The computer refuses the first choice, and takes the second.
	f.mu.Lock()
	f.configRefused = "the computer does not take it"
	f.mu.Unlock()
	arrived, release := f.tsHoldReply(t, http.MethodPut, "/api/config", nil)
	press(t, root, tt, "PATH order", "Baseline")
	tsSettle(tt)
	if err := tt.Click("Aggressive"); err != nil {
		t.Fatalf("Click(Aggressive): %v; the frame shows %q", err, tt.Texts())
	}
	tsWaitUntil(t, tt, "the first change to be handled", func() bool { return closed(arrived) })
	tsSettle(tt)
	f.mu.Lock()
	f.configRefused = ""
	f.mu.Unlock()
	// What the computer says of the second change waits, once it took it.
	next, again := f.tsHoldReply(t, http.MethodGet, "/api/inventory", nil)
	press(t, root, tt, "PATH order", "Aggressive")
	tsSettle(tt)
	if err := tt.Click("Legacy"); err != nil {
		t.Fatalf("Click(Legacy): %v; the frame shows %q", err, tt.Texts())
	}
	tsWaitCall(t, tt, f, `PUT /api/config {"key":"path.mode","value":"legacy"}`)
	tsWaitUntil(t, tt, "the read after the second change to be held", func() bool { return closed(next) })
	release()
	tsWaitText(t, tt, "the computer does not take it")
	tsSettle(tt)
	if !shows("Legacy") {
		t.Errorf("the refusal of the first choice took back the second; the frame shows %q", tt.Texts())
	}
	again()
	tsWaitUntil(t, tt, "the dropdown to show what the computer says", func() bool {
		return shows("Legacy") && !root.service.Inventory().Loading()
	})
}
