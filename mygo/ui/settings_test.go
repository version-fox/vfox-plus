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
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/i18n"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// environmentField is the field of the environment variables of the settings.
func (ta *testApp) environmentField() *kit.Node {
	ta.t.Helper()
	field, ok := ta.find(kit.RoleTextField, "VFOX_NODEJS_MIRROR=https://npmmirror.com/mirrors/node")
	if !ok {
		ta.t.Fatalf("no field of the environment variables: %q", ta.texts())
	}
	return field
}

// storedEnvironment are the variables that the settings keep for the computer.
func (ta *testApp) storedEnvironment() map[string]string {
	return ta.app.model().Preference().ExtraEnvironment
}

// A variable that was set elsewhere, as the mirror of a plugin in its options, is in the field of
// the settings when the person returns to it, and stays when they save what they add to it.
func TestSavingTheEnvironmentKeepsTheVariablesSetElsewhere(t *testing.T) {
	ta := defaultApp(t)
	ta.button("Settings")
	if got := ta.environmentField().Text; got != "" {
		t.Fatalf("the field holds %q", got)
	}
	// The options of Node.js set its mirror.
	ta.button("Toolchain")
	ta.item("nodejs")
	ta.openOptionsTab()
	ta.until("the configuration", func() bool { return ta.app.model().VfoxConfig.HasValue() })
	ta.loaded()
	ta.button("Change Download mirror")
	ta.button("npmmirror")
	ta.button("Save")
	const mirror = "VFOX_NODEJS_MIRROR=https://npmmirror.com/mirrors/node"
	ta.button("Settings")
	field := ta.environmentField()
	if got := field.Text; got != mirror {
		t.Fatalf("the field holds %q, want %q", got, mirror)
	}
	ta.fill(field, field.Text+"\nHTTP_PROXY=http://proxy.example:8080", false)
	ta.button("Save")
	want := map[string]string{
		"VFOX_NODEJS_MIRROR": "https://npmmirror.com/mirrors/node", "HTTP_PROXY": "http://proxy.example:8080",
	}
	if got := ta.storedEnvironment(); !maps.Equal(got, want) {
		t.Errorf("stored %v, want %v", got, want)
	}
}

// A change made elsewhere while the person has typed something that they have not saved is added to
// what they typed, and neither is lost.
func TestWhatIsTypedInTheEnvironmentStaysWhenItChangesElsewhere(t *testing.T) {
	ta := defaultApp(t)
	ta.button("Settings")
	ta.fill(ta.environmentField(), "# the proxy\nHTTP_PROXY=http://proxy.example:8080\nHTTPS_PR", false)
	// Another device sets a variable while the text is not saved.
	ta.app.model().UpdatePreference(func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
		current.ExtraEnvironment["GOPROXY"] = "https://goproxy.cn"
		return current
	})
	ta.settle()
	want := "# the proxy\nHTTP_PROXY=http://proxy.example:8080\nHTTPS_PR\nGOPROXY=https://goproxy.cn"
	if got := ta.environmentField().Text; got != want {
		t.Fatalf("the field holds %q, want %q", got, want)
	}
	// The line that is not finished is what stops the save, as before.
	ta.button("Save")
	ta.mustText("Line 3 is not KEY=VALUE.")
	ta.fill(ta.environmentField(), "# the proxy\nHTTP_PROXY=http://proxy.example:8080\nGOPROXY=https://goproxy.cn", false)
	ta.button("Save")
	wanted := map[string]string{"HTTP_PROXY": "http://proxy.example:8080", "GOPROXY": "https://goproxy.cn"}
	if got := ta.storedEnvironment(); !maps.Equal(got, wanted) {
		t.Errorf("stored %v, want %v", got, wanted)
	}
}

func TestTheStoredEnvironmentIsAddedToWhatIsTyped(t *testing.T) {
	for _, c := range []struct {
		name   string
		text   string
		before map[string]string
		after  map[string]string
		want   string
	}{
		{
			name: "a field that says what was stored says what is stored",
			text: "B=2", before: map[string]string{"B": "2"}, after: map[string]string{"B": "2", "A": "1"}, want: "A=1\nB=2",
		},
		{
			name: "an added variable goes after the lines",
			text: "# mine\nC=3\n\n", before: nil, after: map[string]string{"A": "1"}, want: "# mine\nC=3\nA=1\n\n",
		},
		{
			name: "a variable that changed elsewhere changes in its line",
			text: "A=1\nB=2\nC=new", before: map[string]string{"A": "1", "B": "2"}, after: map[string]string{"A": "9", "B": "2"},
			want: "A=9\nB=2\nC=new",
		},
		{
			name: "a variable that was taken away elsewhere is taken out",
			text: "A=1\nB=2\nC=new", before: map[string]string{"A": "1", "B": "2"}, after: map[string]string{"B": "2"},
			want: "B=2\nC=new",
		},
		{
			name: "what the person changed stays",
			text: "A=mine\n", before: map[string]string{"A": "1"}, after: map[string]string{"A": "2"}, want: "A=mine\n",
		},
		{
			name: "what the person took out stays out",
			text: "B=2", before: map[string]string{"A": "1", "B": "2"}, after: map[string]string{"A": "3", "B": "2"}, want: "B=2",
		},
		{
			name: "what the person added stays, though added elsewhere too",
			text: "A=mine\nZ=1", before: nil, after: map[string]string{"A": "theirs"}, want: "A=mine\nZ=1",
		},
		{
			name: "what the person saved is left as they typed it",
			text: "# proxy\nB=2\nA=1", before: nil, after: map[string]string{"A": "1", "B": "2"}, want: "# proxy\nB=2\nA=1",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := mergeEnvironment(c.text, c.before, c.after); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// tallSettings is the application on the page of the settings, in a window tall enough to show
// all of them.
func tallSettings(t *testing.T, runner *testsupport.FakeProcessRunner) *testApp {
	t.Helper()
	ta := newTestApp(t, runner, windowWidth, 3000, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.button("Settings")
	ta.until("the vfox configuration", func() bool { return ta.app.model().VfoxConfig.HasValue() })
	ta.loaded()
	ta.item("Advanced")
	return ta
}

// A value that vfox refuses does not stay in its field, which shows what vfox kept, and the same
// value can be submitted again.
func TestARejectedSettingOfVfoxGivesItsFieldTheStoredValueBack(t *testing.T) {
	const refused = "config plugin.http.timeout 5"
	runner := testsupport.FixtureRunner().On(refused, core.ProcessOutput{Stderr: "invalid duration\n", ExitCode: 1})
	ta := tallSettings(t, runner)
	field, ok := ta.fieldIn("Request timeout")
	if !ok {
		t.Fatalf("no field of the timeout: %q", ta.texts())
	}
	stored := field.Text
	for attempt := 1; attempt <= 2; attempt++ {
		field, _ = ta.fieldIn("Request timeout")
		ta.fill(field, "5", true)
		ta.until("vfox to be asked", func() bool { return len(ta.runner.Calls(refused)) == attempt })
		ta.until("the stored value to come back", func() bool {
			field, _ = ta.fieldIn("Request timeout")
			return field.Text == stored
		})
	}
}

// What the person typed after submitting a value, and what vfox refuses of it is not in the way of, stays. The field waits for
// vfox from the frame after the submission, where it takes no more typing, and goes with the focus: what they type on goes in
// before that frame, between the input that the tester sends and the frame that follows it, which the save that marks the key
// may reach first. The test puts in the field what they typed, as their typing does, once the field waits.
func TestARefusalDoesNotTakeWhatWasTypedSince(t *testing.T) {
	const refused = "config plugin.http.timeout 5"
	answer := make(chan struct{})
	runner := testsupport.FixtureRunner().OnDynamic(refused, func() core.ProcessOutput {
		<-answer
		return core.ProcessOutput{Stderr: "invalid duration\n", ExitCode: 1}
	})
	ta := tallSettings(t, runner)
	field, _ := ta.fieldIn("Request timeout")
	ta.fill(field, "5", true)
	ta.until("vfox to be asked", func() bool { return len(ta.runner.Calls(refused)) == 1 })
	if field, _ = ta.fieldIn("Request timeout"); field.Enabled {
		t.Error("the field takes typing while vfox is asked")
	}
	ta.app.configFor("plugin.http.timeout").text.Set("5s")
	close(answer)
	ta.until("vfox to answer", func() bool { return !ta.app.model().VfoxConfig.IsSaving("plugin.http.timeout") })
	ta.settle()
	if calls := ta.runner.Calls("config plugin.http.timeout"); len(calls) != 1 {
		t.Errorf("vfox is asked %d times, while the field waits for it", len(calls))
	}
	if field, _ = ta.fieldIn("Request timeout"); field.Text != "5s" {
		t.Errorf("the field holds %q", field.Text)
	}
}

// clickInto gives the field the focus, as a click on it does.
func (ta *testApp) clickInto(n *kit.Node) {
	ta.t.Helper()
	ta.tester.ClickAt(mui.Point{X: n.Rect.X + n.Rect.W/2, Y: n.Rect.Y + n.Rect.H/2})
	ta.settle()
}

// leave takes the focus from the field that has it, as the Tab key does.
func (ta *testApp) leave() {
	ta.t.Helper()
	ta.tester.Key(0, mui.KeyTab)
	ta.settle()
	ta.tester.Advance(time.Second)
}

// updateMirrorField is the field of the mirror of the updates.
func (ta *testApp) updateMirrorField() *kit.Node {
	ta.t.Helper()
	field, ok := ta.find(kit.RoleTextField, "https://gh-proxy.org/")
	if !ok {
		ta.t.Fatalf("no field of the mirror: %q", ta.texts())
	}
	return field
}

// The mirror of the updates is saved when its field is left, as the other fields of the settings
// are, and not only on Enter.
func TestTheUpdateMirrorIsSavedWhenItsFieldIsLeft(t *testing.T) {
	ta := tallSettings(t, testsupport.FixtureRunner())
	mirror := func() string { return ta.app.workspace.Settings.Settings().UpdateMirror }
	// Leaving it as it was saves nothing, and says nothing.
	ta.clickInto(ta.updateMirrorField())
	ta.leave()
	if ta.text("Saved") {
		t.Errorf("a field that was left as it was says it saved: %q", ta.texts())
	}
	ta.clickInto(ta.updateMirrorField())
	ta.tester.Type("https://gh-proxy.org/")
	ta.settle()
	ta.leave()
	if got := mirror(); got != "https://gh-proxy.org/" {
		t.Fatalf("the mirror is %q", got)
	}
	ta.mustText("Saved")
	// The field shows the mirror that another device set, and leaving it does not undo that.
	ta.updateSettings(func(s *settings.AppSettings) { s.UpdateMirror = "https://mirror.example/" })
	field := ta.updateMirrorField()
	if got := field.Text; got != "https://mirror.example/" {
		t.Fatalf("the field holds %q", got)
	}
	ta.clickInto(field)
	ta.leave()
	if got := mirror(); got != "https://mirror.example/" {
		t.Errorf("the mirror is %q", got)
	}
}

// What is no address of a mirror is not saved, and the field says what one is: a mirror such as "gh-proxy.org" was saved
// all the same, and the downloads then came from GitHub without a word.
func TestAnUpdateMirrorThatIsNoAddressIsNotSaved(t *testing.T) {
	const refused = "Use an address that starts with http:// or https://."
	ta := tallSettings(t, testsupport.FixtureRunner())
	mirror := func() string { return ta.app.workspace.Settings.Settings().UpdateMirror }
	write := func(text string) {
		t.Helper()
		ta.clickInto(ta.updateMirrorField())
		ta.tester.Command("selectAll")
		ta.tester.Type(text)
		ta.settle()
	}
	write("gh-proxy.org")
	if ta.text(refused) {
		t.Errorf("the field refuses what is still being typed: %q", ta.texts())
	}
	ta.leave()
	ta.mustText(refused)
	if got, kept := mirror(), ta.updateMirrorField().Text; got != "" || kept != "gh-proxy.org" || ta.text("Saved") {
		t.Fatalf("the mirror is %q, the field holds %q, and the page says %q", got, kept, ta.texts())
	}
	write("https://gh-proxy.org/")
	if ta.text(refused) {
		t.Errorf("the line stays while the person writes the address: %q", ta.texts())
	}
	ta.leave()
	if got := mirror(); got != "https://gh-proxy.org/" || ta.text(refused) {
		t.Fatalf("the mirror is %q, and the page says %q", got, ta.texts())
	}
	// A mirror that is stored already and is no address, as an earlier version could save it, says so too.
	ta.updateSettings(func(s *settings.AppSettings) { s.UpdateMirror = "abc" })
	ta.mustText(refused)
	ta.updateSettings(func(s *settings.AppSettings) { s.UpdateMirror = "" })
	if ta.text(refused) {
		t.Errorf("no mirror is refused: %q", ta.texts())
	}
}

// What the person typed into a field of the settings that saves it when it is left is saved when the field goes with the
// focus: with the window, as the application quits or runs on without it, and with its section, as when another device
// turns other devices off. Only a build of the field saved it, and none came: the mirror typed before the window was
// closed was gone.
func TestAFieldOfTheSettingsSavesWhatItHoldsWhenItGoesWithTheFocus(t *testing.T) {
	typeMirror := func(ta *testApp) {
		t.Helper()
		ta.clickInto(ta.updateMirrorField())
		ta.tester.Type("https://gh-proxy.org/")
		ta.settle()
		if got := ta.app.workspace.Settings.Settings().UpdateMirror; got != "" {
			t.Fatalf("a field that has the focus saved %q", got)
		}
	}
	serving := func(t *testing.T) *testApp {
		t.Helper()
		ta := newTestApp(t, testsupport.FixtureRunner(), windowWidth, 3000, settings.NewMemorySettingsStore(settings.DefaultSettings()))
		ta.start()
		ta.updateSettings(func(s *settings.AppSettings) {
			s.WebRemote, s.WebPort, s.Lightweight = true, testsupport.FreePort(t), true
		})
		ta.waitFor("other devices", func(status pair.Status) bool { return status.Remote })
		ta.button("Settings")
		return ta
	}

	t.Run("the window closes, and the application quits", func(t *testing.T) {
		ta := tallSettings(t, testsupport.FixtureRunner())
		typeMirror(ta)
		ta.app.windowsClosed()
		if got := ta.app.workspace.Settings.Settings().UpdateMirror; ta.desktop.quits != 1 || got != "https://gh-proxy.org/" {
			t.Errorf("%d quits, and the mirror is %q", ta.desktop.quits, got)
		}
	})

	t.Run("the window closes, and the application runs on without it", func(t *testing.T) {
		ta := serving(t)
		typeMirror(ta)
		ta.app.windowsClosed()
		if got := ta.app.workspace.Settings.Settings().UpdateMirror; ta.desktop.quits != 0 || got != "https://gh-proxy.org/" {
			t.Errorf("%d quits, and the mirror is %q", ta.desktop.quits, got)
		}
	})

	t.Run("another device turns other devices off, and the port goes", func(t *testing.T) {
		ta := serving(t)
		field, ok := ta.fieldIn("Port")
		if !ok {
			t.Fatalf("no field for the port: %q", ta.texts())
		}
		ta.clickInto(field)
		port := testsupport.FreePort(t)
		ta.fill(field, itoa(port), false)
		ta.updateSettings(func(s *settings.AppSettings) { s.WebRemote = false })
		ta.settle()
		if _, ok := ta.fieldIn("Port"); ok {
			t.Fatal("the field of the port is there while other devices are off")
		}
		if got := ta.app.workspace.Settings.Settings().WebPort; got != port {
			t.Errorf("the port is %d, want %d", got, port)
		}
	})
}

// refusingStore keeps what it saves, and refuses to save while it has a reason, as a folder of the settings that
// cannot be written in does: one that root owns after a run with sudo, a read-only home, a full disk.
type refusingStore struct {
	*settings.MemorySettingsStore
	mu     sync.Mutex
	reason error
}

func (s *refusingStore) refuse(reason error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reason = reason
}

func (s *refusingStore) Save(saved settings.AppSettings) error {
	s.mu.Lock()
	reason := s.reason
	s.mu.Unlock()
	if reason != nil {
		return reason
	}
	return s.MemorySettingsStore.Save(saved)
}

// notSaved is what the person reads when the settings are not saved, because the disk is full.
const notSaved = "Could not save the settings: the disk is full"

// refusingApp is the application, whose settings cannot be saved from now on.
func refusingApp(t *testing.T, height int) (*testApp, *refusingStore) {
	t.Helper()
	store := &refusingStore{MemorySettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings())}
	ta := newTestApp(t, testsupport.FixtureRunner(), windowWidth, height, store)
	ta.start()
	store.refuse(errors.New("the disk is full"))
	return ta, store
}

// A change of the settings that cannot be saved is not said to be saved: the person is told that it was not, and
// why. The change is used all the same, until the application ends or a save that works writes it.
func TestASettingThatCannotBeSavedIsNotSaidToBeSaved(t *testing.T) {
	t.Run("the mirror of the updates", func(t *testing.T) {
		ta, store := refusingApp(t, 3000)
		ta.button("Settings")
		ta.clickInto(ta.updateMirrorField())
		ta.tester.Type("https://gh-proxy.org/")
		ta.settle()
		ta.leave()
		ta.mustText(notSaved)
		if ta.text("Saved") {
			t.Errorf("a mirror that was not saved is said to be: %q", ta.texts())
		}
		if got := ta.app.workspace.Settings.Settings().UpdateMirror; got != "https://gh-proxy.org/" {
			t.Errorf("the mirror in use is %q", got)
		}
		// The field, left once more when the disk has room again, saves it, and says so.
		store.refuse(nil)
		ta.tester.Advance(time.Minute)
		ta.settle()
		ta.clickInto(ta.updateMirrorField())
		ta.leave()
		ta.mustText("Saved")
		if got := store.Load().UpdateMirror; got != "https://gh-proxy.org/" {
			t.Errorf("the store holds %q", got)
		}
	})

	t.Run("the environment variables", func(t *testing.T) {
		ta, store := refusingApp(t, 3000)
		ta.button("Settings")
		ta.fill(ta.environmentField(), "HTTP_PROXY=http://proxy.example:8080", false)
		ta.button("Save")
		ta.mustText(notSaved)
		if ta.text("Saved") {
			t.Errorf("variables that were not saved are said to be: %q", ta.texts())
		}
		if got := ta.storedEnvironment(); got["HTTP_PROXY"] != "http://proxy.example:8080" {
			t.Errorf("the variables in use are %v", got)
		}
		// Saving the same text again, once the disk has room, writes it.
		store.refuse(nil)
		ta.tester.Advance(time.Minute)
		ta.settle()
		ta.button("Save")
		ta.mustText("Saved")
		if got := store.Load().ExtraEnvironment; got["HTTP_PROXY"] != "http://proxy.example:8080" {
			t.Errorf("the store holds %v", got)
		}
	})

	t.Run("a setting that says nothing when it is saved", func(t *testing.T) {
		ta, _ := refusingApp(t, 3000)
		ta.button("Settings")
		ta.button("Dark")
		ta.mustText(notSaved)
		if got := ta.app.workspace.Settings.Settings().Theme; got != settings.ThemeDark {
			t.Errorf("the theme in use is %v", got)
		}
	})

	t.Run("the variable of a plugin", func(t *testing.T) {
		ta, _ := refusingApp(t, windowHeight)
		ta.button("Toolchain")
		ta.item("nodejs")
		// The window is wide enough for the tabs to be buttons.
		ta.button("Options")
		ta.until("the configuration", func() bool { return ta.app.model().VfoxConfig.HasValue() })
		ta.loaded()
		ta.button("Change Download mirror")
		ta.button("npmmirror")
		ta.button("Save")
		ta.mustText(notSaved)
		if ta.text("Saved") {
			t.Errorf("a mirror that was not saved is said to be: %q", ta.texts())
		}
		if got := ta.app.model().PluginVariable("VFOX_NODEJS_MIRROR"); got != "https://npmmirror.com/mirrors/node" {
			t.Errorf("the mirror in use is %q", got)
		}
	})
}

// A switch of the configuration of vfox that is flipped with the keyboard keeps the focus while its value is saved and
// after, and its row stays: the row lost its OnClick meanwhile, which made it another row, and the focus went with it.
func TestFlippingASettingOfVfoxKeepsTheFocusOnItsSwitch(t *testing.T) {
	ta := defaultApp(t)
	ta.button("Settings")
	ta.until("the vfox configuration", func() bool { return ta.app.model().VfoxConfig.HasValue() })
	ta.loaded()
	const label = "Download through a proxy"
	node, ok := ta.find(kit.RoleSwitch, label)
	if !ok {
		t.Fatalf("no switch: %q", ta.texts())
	}
	node.El.ScrollIntoView(mui.ScrollIntoViewOptions{})
	ta.settle()
	node, _ = ta.find(kit.RoleSwitch, label)
	node.El.Focus()
	ta.settle()
	element := node.El
	release := make(chan struct{})
	ta.runner.OnDynamic("config proxy.enable true", func() core.ProcessOutput {
		<-release
		return core.ProcessOutput{}
	})
	ta.tester.Key(0, mui.KeySpace)
	ta.until("the value to be saved", func() bool { return ta.app.model().VfoxConfig.IsSaving("proxy.enable") })
	ta.frame()
	if !element.Valid() || !ta.tester.Focused(label) {
		t.Errorf("while it is saved, the switch is the same: %v, and focused: %v", element.Valid(), ta.tester.Focused(label))
	}
	close(release)
	ta.until("the value saved", func() bool { return !ta.app.model().VfoxConfig.IsSaving("proxy.enable") })
	ta.settle()
	if !element.Valid() || !ta.tester.Focused(label) {
		t.Errorf("once saved, the switch is the same: %v, and focused: %v", element.Valid(), ta.tester.Focused(label))
	}
}

// The controls of the settings that are made once say their words in the language that is chosen on the page: the names of
// the switches of vfox's configuration and the hints of its fields stayed in the language that the page was made in.
func TestTheControlsOfTheSettingsOfVfoxFollowTheLanguage(t *testing.T) {
	ta := tallSettings(t, testsupport.FixtureRunner().On("config storage.sdkPath", core.ProcessOutput{Stdout: "\n"}))
	has := func(name string) bool {
		return slices.ContainsFunc(ta.nodes(), func(n *kit.Node) bool {
			return (n.Role == kit.RoleSwitch || n.Role == kit.RoleTextField || n.Role == kit.RoleButton) && n.Name == name
		})
	}
	ta.until("the folder of the versions", func() bool { return has("Move…") })
	for _, name := range []string{"Download through a proxy", "Official registry", "Move…"} {
		if !has(name) {
			t.Fatalf("no control %q: %q", name, ta.texts())
		}
	}
	ta.updateSettings(func(s *settings.AppSettings) { s.Language = settings.LanguageSimplifiedChinese })
	ta.settle()
	catalogue, err := readCatalogue(i18n.SimplifiedChinese)
	if err != nil {
		t.Fatal(err)
	}
	zh := i18n.NewLocalizations(i18n.SimplifiedChinese, catalogue, ta.app.english)
	for _, key := range []string{"configProxyEnable", "configRegistryHint", "storageMigrate"} {
		if name := zh.T(key, nil); !has(name) {
			t.Errorf("no control %q in Chinese", name)
		}
	}
}

// A value of vfox's configuration that is reset with the keyboard leaves the keyboard on what it was: on the field of a
// value, whose button goes with the value, and on the button of a list, which goes once the keyboard leaves it.
func TestResettingASettingOfVfoxKeepsTheKeyboardThere(t *testing.T) {
	runner := testsupport.FixtureRunner()
	list := testsupport.FixtureOutput("config-list", 0)
	list.Stdout = strings.Replace(list.Stdout, "path.preserve = []", "path.preserve = [/opt/corp/bin]", 1)
	var unset sync.Map
	runner.OnDynamic("config --list", func() core.ProcessOutput {
		out := list
		for key, value := range map[string]string{"cache.availableHookDuration": "12h", "path.preserve": "[/opt/corp/bin]"} {
			if _, ok := unset.Load(key); ok {
				out.Stdout = strings.Replace(out.Stdout, key+" = "+value, key+" = ", 1)
			}
		}
		return out
	})
	for _, key := range []string{"cache.availableHookDuration", "path.preserve"} {
		runner.OnDynamic("config --unset "+key, func() core.ProcessOutput {
			unset.Store(key, true)
			return core.ProcessOutput{}
		})
	}
	ta := tallSettings(t, runner)
	reset := func(scope string) *kit.Node {
		t.Helper()
		for _, n := range ta.nodes() {
			if n.Role == kit.RoleButton && strings.HasPrefix(n.Name, "Reset to default") && n.Scope == scope {
				return n
			}
		}
		t.Fatalf("no button that resets %q: %q", scope, ta.texts())
		return nil
	}
	press := func(button *kit.Node) {
		button.El.Focus()
		ta.settle()
		ta.tester.Key(0, mui.KeyEnter)
		ta.settle()
		ta.settle()
	}
	press(reset("Cache version lists for"))
	if !slices.ContainsFunc(ta.nodes(), func(n *kit.Node) bool {
		return n.Role == kit.RoleInput && n.Scope == "Cache version lists for" && n.El.Valid() && n.El.Focused()
	}) {
		t.Error("the keyboard is not on the field of the value that was reset")
	}
	button := reset("Directories kept in front")
	press(button)
	// A list cannot be written again from here, so resetting it is asked first.
	ta.mustText("Reset path.preserve?")
	ta.button("Reset to default")
	ta.until("the list to be reset", func() bool { return len(runner.Calls("config --unset path.preserve")) == 1 })
	ta.settle()
	if !button.El.Valid() || !button.El.Focused() {
		t.Errorf("the button of the list is there: %v, and has the keyboard: %v", button.El.Valid(), button.El.Valid() && button.El.Focused())
	}
	ta.tester.Key(0, mui.KeyTab)
	ta.settle()
	if button.El.Valid() {
		t.Error("the button of a list that has nothing to reset stays after the keyboard left it")
	}
}

// The configuration of vfox is read again once the environment that the settings show is made again, as when a
// distribution restarts: the section does not stay loading for good.
func TestTheConfigurationOfAnEnvironmentThatRestartsIsReadAgain(t *testing.T) {
	const id = "wsl:Ubuntu"
	ubuntu := testsupport.NewFakeEnvironment(env.Info{ID: id, Kind: env.KindWSL, Name: "Ubuntu", Running: true, Instance: "1"},
		testsupport.FixtureRunner(), t.TempDir())
	ta := newTestAppOn(t, "linux", testsupport.FixtureRunner(), windowWidth, windowHeight,
		settings.NewMemorySettingsStore(settings.DefaultSettings()), ubuntu)
	ta.start()
	<-ta.app.workspace.Discover()
	ta.settle()
	ta.app.selectEnvironment(id)
	ta.app.navigate(destSettings)
	ta.settle()
	shown := func() bool { return ta.text("Download through a proxy") }
	ta.until("the configuration of vfox", shown)
	// Discovery says that the distribution is another instance: all that was read of it goes.
	ubuntu.Change(func(info *env.Info) { info.Instance = "2" })
	<-ta.app.workspace.Discover()
	ta.settle()
	ta.until("the configuration of vfox again", shown)
}

// A query that vfox does not answer in time is said in the words of the window, not in those of the program.
func TestAQueryThatTimesOutIsSaidInTheLanguageOfTheWindow(t *testing.T) {
	runner := testsupport.FixtureRunner().OnRun("config --list", func(core.ProcessOptions) (core.ProcessOutput, error) {
		return core.ProcessOutput{}, &vfox.TimeoutError{Arguments: []string{"config", "--list"}, Limit: time.Minute}
	})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openSettings()
	ta.until("the reason", func() bool { return ta.text("vfox did not answer in time, and was stopped.") })
	ta.updateSettings(func(s *settings.AppSettings) { s.Language = settings.LanguageSimplifiedChinese })
	ta.mustText("vfox 没有及时回应，已停止。")
}

// A switch of the configuration of vfox shows what was chosen while vfox saves it, and goes back, with why, where vfox
// keeps what it had; neither asks to be told that it was saved.
func TestASwitchOfTheConfigurationShowsTheChoiceAtOnce(t *testing.T) {
	answer := make(chan struct{})
	runner := testsupport.FixtureRunner().OnDynamic("config proxy.enable true", func() core.ProcessOutput {
		<-answer
		return core.ProcessOutput{ExitCode: 1, Stderr: "cannot write config.yaml\n"}
	})
	ta := tallSettings(t, runner)
	on := func() bool {
		node, ok := ta.find(kit.RoleSwitch, "Download through a proxy")
		if !ok {
			t.Fatalf("no switch: %q", ta.texts())
		}
		return node.Selected
	}
	if on() {
		t.Fatal("the proxy is on before it is chosen")
	}
	ta.click(kit.RoleSwitch, "Download through a proxy")
	ta.until("vfox to be asked", func() bool { return len(ta.runner.Calls("config proxy.enable true")) == 1 })
	if !on() {
		t.Error("the switch waits for vfox to answer")
	}
	close(answer)
	ta.until("the choice back", func() bool { return !on() })
	ta.until("why", func() bool { return ta.shows("cannot write config.yaml") })
	if ta.text("Saved") {
		t.Errorf("said saved: %q", ta.texts())
	}
}

// What is rarely changed is folded away, and the address of the proxy shows once downloads go through it.
func TestTheSettingsOfVfoxShowWhatIsNeededAsItIs(t *testing.T) {
	answer := make(chan struct{})
	runner := testsupport.FixtureRunner().OnDynamic("config proxy.enable true", func() core.ProcessOutput {
		<-answer
		return core.ProcessOutput{}
	})
	ta := newTestApp(t, runner, windowWidth, 3000, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openSettings()
	ta.until("the configuration", func() bool { return ta.text("Download through a proxy") })
	for _, hidden := range []string{"Proxy URL", "Request timeout"} {
		if ta.text(hidden) {
			t.Errorf("%q shows before it is needed", hidden)
		}
	}
	ta.click(kit.RoleSwitch, "Download through a proxy")
	ta.until("the address of the proxy", func() bool { return ta.text("Proxy URL") })
	close(answer)
	ta.item("Advanced")
	ta.mustText("Request timeout")
}

// A value of the configuration that is reset is set again by Undo.
func TestResettingAValueOfTheConfigurationIsUndone(t *testing.T) {
	list := testsupport.FixtureOutput("config-list", 0)
	list.Stdout = strings.Replace(list.Stdout, "registry.address = ", "registry.address = https://plugins.example", 1)
	runner := testsupport.FixtureRunner().On("config --list", list).
		On("config --unset registry.address", core.ProcessOutput{}).
		On("config registry.address https://plugins.example", core.ProcessOutput{})
	ta := tallSettings(t, runner)
	field, ok := ta.fieldIn("Plugin registry")
	if !ok || field.Text != "https://plugins.example" {
		t.Fatalf("no field of the registry: %q", ta.texts())
	}
	var reset *kit.Node
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleButton && strings.HasPrefix(n.Name, "Reset to default") && n.Scope == "Plugin registry" {
			reset = n
		}
	}
	if reset == nil {
		t.Fatalf("no button that resets the registry: %q", ta.texts())
	}
	ta.pressNode(reset)
	ta.until("what is said", func() bool { return ta.text("registry.address is back to its default") })
	ta.button("Undo")
	ta.until("the value back", func() bool { return len(ta.runner.Calls("config registry.address https://plugins.example")) == 1 })
}

// The numbers of the lines of the environment variables that are not KEY=VALUE are a list, which the language writes with its own
// separator, as the other lists of the window.
func TestTheLinesThatAreNotKeyValueAreListedWithTheSeparatorOfTheLanguage(t *testing.T) {
	for _, c := range []struct {
		language settings.LanguagePreference
		said     string
		save     string
	}{
		{settings.LanguageEnglish, "Lines 2, 4 are not KEY=VALUE.", "Save"},
		{settings.LanguageSimplifiedChinese, "第 2、4 行不是 KEY=VALUE 格式。", "保存"},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			ta := defaultApp(t)
			ta.button("Settings")
			ta.inLanguage(c.language)
			ta.settle()
			ta.fill(ta.environmentField(), "HTTP_PROXY=http://proxy.example:8080\nwhat\nGOPROXY=https://goproxy.cn\nwhatever", false)
			ta.button(c.save)
			ta.mustText(c.said)
		})
	}
}
