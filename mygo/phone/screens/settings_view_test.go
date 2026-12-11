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
	"cmp"
	"slices"
	"strings"
	"testing"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// settingsWindow returns the window of a phone paired with f, on the settings tab.
func settingsWindow(t *testing.T, f *tsFake) (*Root, *ui.Tester) {
	t.Helper()
	root := tsRoot(t, f)
	root.App().SelectTab(app.TabSettings)
	tt := newTester(t, root, 480, 900)
	// Text typed into a field goes to the window that has the keyboard.
	tt.SetFocused(true)
	return root, tt
}

// settingsWaitCall draws the frames until the computer has a change that starts with
// prefix (a method and a path, and the body after them), and fails at the deadline.
func settingsWaitCall(t *testing.T, tt *ui.Tester, f *tsFake, prefix string) string {
	t.Helper()
	var found string
	tsWaitUntil(t, tt, "the computer to receive "+prefix, func() bool {
		for _, call := range f.tsRecorded() {
			if strings.HasPrefix(call, prefix) {
				found = call
				return true
			}
		}
		return false
	})
	return found
}

// settingsServer is the computer of the settings tests: a remote that is off, and a
// configuration of two keys, one of them empty.
func settingsServer(t *testing.T) *tsFake {
	f := tsNewFake(t)
	f.settings = remote.AppSettings{
		VfoxExecutable:   "/usr/bin/vfox",
		Language:         remote.LanguageEnglish,
		ExtraEnvironment: map[string]string{"HTTP_PROXY": "http://proxy:3128"},
	}
	f.config = []remote.ConfigEntry{
		{Key: "proxy.url", Value: ""},
		{Key: "legacyVersionFile.enable", Value: "true"},
	}
	f.web = remote.WebState{Port: 8443, Fingerprint: "AB:CD:EF:01"}
	return f
}

// settingsListening makes the computer of a settings test accept other devices, on
// its public address and one more.
func settingsListening(f *tsFake) {
	f.web.Remote = true
	f.web.Listening = true
	f.web.PublicAddress = "https://10.0.0.2:8443"
	f.web.Addresses = []string{"https://192.168.1.5:8443"}
}

// settingsWaitLoaded waits until the computer has answered the settings, which the
// fields take their values from.
func settingsWaitLoaded(t *testing.T, root *Root) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, ok := root.Service().Settings().Value(); ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the settings of the computer were not loaded")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// settingsWaitSections draws the frames until the reads of the settings tab have
// answered and the frame shows them: the connection, whose last row is "Quit", and
// vfox's configuration, whose first key is legacyVersionFile.enable. The reads are
// separate requests, and each answer changes the layout below it. A test that scrolls
// or clicks before all of them have answered aims at positions that move, and a wait
// for one section says nothing about the others. The tab's transition is over when
// the wait returns, so the layout does not change under the test's next step either.
func settingsWaitSections(t *testing.T, tt *ui.Tester) {
	t.Helper()
	tsWaitText(t, tt, "Quit")
	tsWaitText(t, tt, "legacyVersionFile.enable")
	tsSettle(tt)
}

// settingsCheckSections checks that the settings tab shows each of its sections, as the
// computer answered them. A test calls it once settingsWaitSections has returned.
func settingsCheckSections(t *testing.T, tt *ui.Tester) {
	t.Helper()
	for _, want := range []string{
		"Other devices", "Quit", "Application", "vfox config", "Interface language", "Environment variables",
		"简体中文", "English", "Read legacy version files", "proxy.url\n—",
	} {
		if !tsHas(tt, want) {
			t.Errorf("the settings have no %q; the frame shows %q", want, tt.Texts())
		}
	}
}

func TestSettingsShowTheComputerAndItsSettings(t *testing.T) {
	f := settingsServer(t)
	_, tt := settingsWindow(t, f)
	settingsWaitSections(t, tt)
	settingsCheckSections(t, tt)
	tsShot(t, tt, "settings-closed")
}

// TestTheSettingsAreShownWhenTheConnectionAnswersLast holds the connection's answer until
// the configuration is shown, so that the answers come in the other order. The test used
// to check the connection's rows as soon as the configuration had answered, and it failed
// whenever the connection answered later, which a busy computer does.
func TestTheSettingsAreShownWhenTheConnectionAnswersLast(t *testing.T) {
	f := settingsServer(t)
	release := f.tsHold(t, "/api/web")
	_, tt := settingsWindow(t, f)
	tsWaitText(t, tt, "legacyVersionFile.enable")
	if tsHas(tt, "Quit") {
		t.Fatal("the connection is shown while its answer is held")
	}
	release()
	settingsWaitSections(t, tt)
	settingsCheckSections(t, tt)
}

// The vfox executable and the environment variables choose the program that the tasks
// of the computer start and what it runs with: the computer alone changes them, and
// refuses the phone (changeOnComputer). The settings had a field of each, with a
// button that saved it; they show them now, as the computer has them, with no field
// and no button, and say where they are changed, in the language of the phone.
func TestTheProgramThatRunsIsShownAndChangedOnTheComputer(t *testing.T) {
	f := settingsServer(t)
	f.settings.ExtraEnvironment["VFOX_NODEJS_MIRROR"] = "https://npmmirror.com/mirrors/node"
	root, tt := settingsWindow(t, f)
	settingsWaitLoaded(t, root)
	settingsWaitSections(t, tt)
	tsShot(t, tt, "settings-on-the-computer")
	for _, want := range []string{
		"vfox executable", "/usr/bin/vfox",
		"Environment variables", "HTTP_PROXY=http://proxy:3128\nVFOX_NODEJS_MIRROR=https://npmmirror.com/mirrors/node",
	} {
		if !tsHas(tt, want) {
			t.Errorf("the settings do not show %q: %q", want, tt.Texts())
		}
	}
	if got := settingsCount(tt, "Change this on the computer."); got != 2 {
		t.Errorf("%d notes say where the settings are changed, want 2: %q", got, tt.Texts())
	}
	for _, n := range nodes(root, tt) {
		switch {
		case n.Role == kit.RoleTextField && n.Name != i18n.TextIn(i18n.English, "settingsWebPort"):
			t.Errorf("the settings have a field %q", n.Name)
		case n.Role == kit.RoleButton && n.Name == i18n.TextIn(i18n.English, "actionSave"):
			t.Errorf("the settings have a button that saves")
		}
	}
	setLanguage(i18n.Chinese)
	t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
	tsWaitText(t, tt, "vfox 可执行文件")
	if got := settingsCount(tt, "请在电脑上修改。"); got != 2 {
		t.Errorf("%d notes in Chinese, want 2: %q", got, tt.Texts())
	}
	for _, call := range f.tsRecorded() {
		if strings.HasPrefix(call, "PUT /api/settings") {
			t.Errorf("the settings were sent: %q", call)
		}
	}
}

// Where the computer chose no vfox, and passes no variables, the settings say that it
// looks for vfox itself and that there are none.
func TestTheSettingsSayWhatTheComputerDoesWithoutAChoice(t *testing.T) {
	f := settingsServer(t)
	f.settings.VfoxExecutable, f.settings.ExtraEnvironment = "", map[string]string{}
	root, tt := settingsWindow(t, f)
	settingsWaitLoaded(t, root)
	settingsWaitSections(t, tt)
	for _, want := range []string{"Detected automatically", "None"} {
		if settingsCount(tt, want) != 1 {
			t.Errorf("the settings do not say %q: %q", want, tt.Texts())
		}
	}
}

// settingsCount counts the texts of the frame that are exactly s.
func settingsCount(tt *ui.Tester, s string) int {
	count := 0
	for _, text := range tt.Texts() {
		if text == s {
			count++
		}
	}
	return count
}

func TestOtherDevicesShowTheCodeOfThePublicAddress(t *testing.T) {
	f := settingsServer(t)
	settingsListening(f)
	_, tt := settingsWindow(t, f)
	tsWaitText(t, tt, "Show code")
	tsShot(t, tt, "settings-remote-on")
	if err := tt.Click("Show code"); err != nil {
		t.Fatalf("Click(Show code): %v", err)
	}
	tsWaitText(t, tt, "Each link works once, for five minutes.")
	tsWaitText(t, tt, "Take a photo of this code with the vfox+ phone app, or pick it from your photos.")
	if call := settingsWaitCall(t, tt, f, "POST /api/web/pairing"); !strings.Contains(call, "https://10.0.0.2:8443") {
		t.Errorf("the link names %q, want the public address first", call)
	}
	tsShot(t, tt, "settings-pairing-dialog")
	if err := tt.Click("192.168.1.5:8443"); err != nil {
		t.Fatalf("Click(the other address): %v", err)
	}
	if call := settingsWaitCall(t, tt, f, "POST /api/web/pairing {\"host\":\"https://192.168.1.5:8443\"}"); call == "" {
		t.Error("the other address was not asked for")
	}
	if err := tt.Click("Link and certificate"); err != nil {
		t.Fatalf("Click(Link and certificate): %v", err)
	}
	tsWaitText(t, tt, "AB:CD:EF:01")
	tsShot(t, tt, "settings-pairing-details")
}

// A code that could not be made says why and is asked for again, and one that no longer works, after five minutes, gives way
// to a button that makes another.
func TestThePairingCodeSaysHowLongItWorksAndMakesAnother(t *testing.T) {
	f := settingsServer(t)
	settingsListening(f)
	f.pairingRefused = "no certificate to name"
	root, tt := settingsWindow(t, f)
	clock := newFakeClock()
	root.clock = clock.Now
	tsWaitText(t, tt, "Show code")
	if err := tt.Click("Show code"); err != nil {
		t.Fatalf("Click(Show code): %v", err)
	}
	tsWaitText(t, tt, "no certificate to name")
	f.mu.Lock()
	f.pairingRefused = ""
	f.mu.Unlock()
	if err := tt.Click("Retry"); err != nil {
		t.Fatalf("Click(Retry): %v", err)
	}
	tsWaitText(t, tt, "Expires in 5:00")
	clock.Add(61 * time.Second)
	tt.Advance(time.Second)
	tsWaitText(t, tt, "Expires in 3:59")
	clock.Add(4 * time.Minute)
	tt.Advance(time.Second)
	tsWaitText(t, tt, "This code has expired.")
	if tsHas(tt, "Link and certificate") {
		t.Errorf("a code that no longer works keeps its link; the frame shows %q", tt.Texts())
	}
	tsShot(t, tt, "settings-pairing-expired")
	asked := len(f.tsRecorded())
	if err := tt.Click("New code"); err != nil {
		t.Fatalf("Click(New code): %v", err)
	}
	tsWaitText(t, tt, "Expires in 5:00")
	if len(f.tsRecorded()) != asked+1 {
		t.Errorf("a new code was not asked for: %q", f.tsRecorded())
	}
}

func TestOtherDevicesShowWhyTheyCannotConnect(t *testing.T) {
	f := settingsServer(t)
	f.web.Remote = true
	f.web.Error = "bind: address already in use"
	_, tt := settingsWindow(t, f)
	tsWaitText(t, tt, "Other devices cannot connect: bind: address already in use")
	if tsHas(tt, "Show code") {
		t.Error("the pairing code is offered while the connection fails")
	}
	tsShot(t, tt, "settings-remote-error")
}

func TestTurningOtherDevicesOffAsksFirstAndSaysWhatItCosts(t *testing.T) {
	f := settingsServer(t)
	settingsListening(f)
	_, tt := settingsWindow(t, f)
	tsWaitText(t, tt, "Show code")
	if err := tt.Click("Other devices"); err != nil {
		t.Fatalf("Click(Other devices): %v", err)
	}
	tsWaitText(t, tt, "Stop other devices?")
	if !tt.HasText("this phone") {
		t.Errorf("the dialog does not say that this phone is disconnected too; the frame shows %q", tt.Texts())
	}
	for _, call := range f.tsRecorded() {
		if strings.HasPrefix(call, "PUT /api/web") {
			t.Fatalf("the access was changed before the user confirmed: %q", call)
		}
	}
	tsShot(t, tt, "settings-remote-off-confirm")
	if err := tt.Click("Stop"); err != nil {
		t.Fatalf("Click(Stop): %v", err)
	}
	settingsWaitCall(t, tt, f, `PUT /api/web {"remote":false}`)
	tsWaitUntil(t, tt, "the code to go", func() bool { return !tsHas(tt, "Show code") })
}

// settingsTypePort puts text in place of what the field of the port holds, and presses
// Enter.
func settingsTypePort(t *testing.T, root *Root, tt *ui.Tester, text string) {
	t.Helper()
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleTextField && n.Name == i18n.Text("settingsWebPort") {
			fillNode(t, tt, n, text, true)
			tt.Frame()
			return
		}
	}
	t.Fatalf("no field of the port; the frame shows %q", tt.Texts())
}

// settingsPortField is what the field of the port holds.
func settingsPortField(t *testing.T, root *Root, tt *ui.Tester) string {
	t.Helper()
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleTextField && n.Name == "Port" {
			return (textField{t: t, tt: tt, node: n}).Value()
		}
	}
	t.Fatalf("no field of the port: %q", shownTexts(root, tt))
	return ""
}

// settingsPortCalls are the changes of other devices that the computer was asked for.
func settingsPortCalls(f *tsFake) []string {
	var calls []string
	for _, call := range f.tsRecorded() {
		if strings.HasPrefix(call, "PUT /api/web {") {
			calls = append(calls, call)
		}
	}
	return calls
}

// settingsOnPort is the settings of a phone whose computer accepts other devices on port
// 8443, once the field holds it.
func settingsOnPort(t *testing.T, f *tsFake) (*Root, *ui.Tester) {
	t.Helper()
	settingsListening(f)
	root, tt := settingsWindow(t, f)
	settingsWaitLoaded(t, root)
	settingsWaitSections(t, tt)
	tsWaitText(t, tt, "Show code")
	if got := settingsPortField(t, root, tt); got != "8443" {
		t.Fatalf("the field of the port holds %q, want 8443", got)
	}
	return root, tt
}

func TestThePortOutOfRangeIsSaidAndNotSaved(t *testing.T) {
	f := settingsServer(t)
	root, tt := settingsOnPort(t, f)
	tsShot(t, tt, "settings-port")
	settingsTypePort(t, root, tt, "9")
	tsWaitText(t, tt, "Use a port from 1024 to 65535.")
	tsShot(t, tt, "settings-port-error")
	time.Sleep(20 * time.Millisecond)
	if calls := settingsPortCalls(f); len(calls) != 0 || root.env.HasDialog() {
		t.Fatalf("an out-of-range port was sent or asked about: %q, %v", calls, root.env.HasDialog())
	}
}

// Another port is asked about first, with what it ends, and the field holds the
// computer's port again where the person does not confirm.
func TestAnotherPortIsAskedAboutFirst(t *testing.T) {
	f := settingsServer(t)
	root, tt := settingsOnPort(t, f)
	settingsTypePort(t, root, tt, "9000")
	tsWaitText(t, tt, "Use port 9000?")
	if !tt.HasText("every paired device must pair again") {
		t.Errorf("the question does not say that every paired device must pair again: %q", tt.Texts())
	}
	tsShot(t, tt, "settings-port-confirm")
	if calls := settingsPortCalls(f); len(calls) != 0 {
		t.Fatalf("the port was sent before the answer: %q", calls)
	}
	press(t, root, tt, "", i18n.TextIn(i18n.English, "actionCancel"))
	if got := settingsPortField(t, root, tt); got != "8443" {
		t.Errorf("after Cancel the field holds %q, want the computer's port", got)
	}
	// The field loses the focus after Cancel, which asks nothing again.
	tt.Key(0, ui.KeyTab)
	tsSettle(tt)
	if root.env.HasDialog() {
		t.Errorf("a question opens again: %q", tt.Texts())
	}
	settingsTypePort(t, root, tt, "9000")
	tsWaitText(t, tt, "Use port 9000?")
	press(t, root, tt, "", i18n.TextIn(i18n.English, "webPortConfirmAction"))
	settingsWaitCall(t, tt, f, `PUT /api/web {"port":9000}`)
	// The computer ends every session: the phone must pair again.
	tsWaitText(t, tt, i18n.TextIn(i18n.English, "phonePairNeedsTitle"))
	if calls := settingsPortCalls(f); !slices.Equal(calls, []string{`PUT /api/web {"port":9000}`}) {
		t.Errorf("the computer was asked %q", calls)
	}
}

// A port that the computer cannot use is said under the field, which holds the
// computer's port; the phone stays paired.
func TestABusyPortKeepsTheComputersPort(t *testing.T) {
	f := settingsServer(t)
	f.busyPort = 9000
	root, tt := settingsOnPort(t, f)
	settingsTypePort(t, root, tt, "9000")
	tsWaitText(t, tt, "Use port 9000?")
	press(t, root, tt, "", i18n.TextIn(i18n.English, "webPortConfirmAction"))
	why := "Port 9000 cannot be used: listen tcp :9000: bind: address already in use"
	tsWaitText(t, tt, why)
	tsShot(t, tt, "settings-port-busy")
	if got := settingsPortField(t, root, tt); got != "8443" {
		t.Errorf("the field holds %q after the refusal, want the computer's port", got)
	}
	if session := root.Service().Status().Session; session == app.NeedsPairing {
		t.Errorf("the phone must pair again after a port that was refused")
	}
	if snacks := tt.Texts(); slices.Contains(snacks, i18n.TextIn(i18n.English, "phoneErrRejected")) {
		t.Errorf("the refusal is said twice: %q", snacks)
	}
	// What is typed next takes the reason away.
	settingsTypePort(t, root, tt, "9001")
	tsWaitText(t, tt, "Use port 9001?")
	if tsHas(tt, why) {
		t.Errorf("the reason of the port before stays: %q", tt.Texts())
	}
}

// A computer that gives the code of its refusal is said in the language of the phone, and its words say the port and
// that nothing was changed already: they are not put after the line that says the port, as the message of a computer
// from before the codes is.
func TestABusyPortIsSaidInTheLanguageOfThePhone(t *testing.T) {
	for _, tc := range []struct {
		language i18n.Language
		want     string
	}{
		{i18n.English, "Cannot listen on port 9000: listen tcp :9000: bind: address already in use. Nothing was changed."},
		{i18n.Chinese, "无法监听端口 9000：listen tcp :9000: bind: address already in use。未作任何更改。"},
	} {
		t.Run(string(tc.language), func(t *testing.T) {
			f := settingsServer(t)
			f.busyPort, f.busyCoded = 9000, true
			root, tt := settingsOnPort(t, f)
			settingsTypePort(t, root, tt, "9000")
			tsWaitText(t, tt, "Use port 9000?")
			// The question that is open says its texts again in the language.
			setLanguage(tc.language)
			tsWaitText(t, tt, i18n.TextIn(tc.language, "webPortConfirmAction"))
			press(t, root, tt, "", i18n.TextIn(tc.language, "webPortConfirmAction"))
			tsWaitText(t, tt, tc.want)
			tsShot(t, tt, "settings-port-busy-"+string(tc.language))
			field := ""
			for _, n := range nodes(root, tt) {
				if n.Role == kit.RoleTextField && n.Name == i18n.TextIn(tc.language, "settingsWebPort") {
					field = (textField{t: t, tt: tt, node: n}).Value()
				}
			}
			if field != "8443" {
				t.Errorf("the field holds %q after the refusal, want the computer's port", field)
			}
			wrapper := i18n.TextIn(tc.language, "phoneSetPortRefused", "port", "9000", "error", "")
			for _, text := range tt.Texts() {
				if strings.Contains(text, wrapper) {
					t.Errorf("the line that says the port is there as well: %q", text)
				}
			}
		})
	}
}

// A value of the configuration that holds a list says that it is set in config.yaml,
// and can only be reset: `vfox config` cannot set it. A reset is asked about first, as
// the list cannot be set again from here.
func TestAListOfTheConfigurationIsOnlyReset(t *testing.T) {
	f := settingsServer(t)
	f.config = []remote.ConfigEntry{{Key: "path.preserve", Value: "[/opt/corp/bin]", List: true}}
	_, tt := settingsWindow(t, f)
	tsWaitText(t, tt, "Quit")
	tsWaitText(t, tt, "Directories kept in front")
	// The configuration is below the other sections, which the page scrolls past.
	tt.Scroll(ui.Point{X: 240, Y: 450}, 0, 3000)
	tsSettle(tt)
	tsWaitText(t, tt, "path.preserve\n[/opt/corp/bin]\nSet in config.yaml.")
	if err := tt.Click("Actions: Directories kept in front"); err != nil {
		t.Fatalf("Click(Actions): %v", err)
	}
	tsSettle(tt)
	if tsHas(tt, "Edit") {
		t.Errorf("a list is offered to be edited: %q", tt.Texts())
	}
	if err := tt.Click("Reset"); err != nil {
		t.Fatalf("Click(Reset): %v", err)
	}
	tsSettle(tt)
	tsWaitText(t, tt, "Reset path.preserve?")
	if f.tsHasCall("DELETE /api/config path.preserve") {
		t.Fatal("the list was reset before the question was answered")
	}
	if err := tt.Click("Reset"); err != nil {
		t.Fatalf("Click(Reset) in the dialog: %v", err)
	}
	settingsWaitCall(t, tt, f, "DELETE /api/config")
}

// An emptied value resets the key to its default, as the desktop and the web interface do.
func TestTheConfigurationEditResetsAKeyThatIsEmptied(t *testing.T) {
	f := settingsServer(t)
	_, tt := settingsWindow(t, f)
	settingsWaitSections(t, tt)
	tsWaitText(t, tt, "proxy.url\n—")
	// The configuration is below the other sections, which the page scrolls past.
	tt.Scroll(ui.Point{X: 240, Y: 450}, 0, 3000)
	tsSettle(tt)
	tsShot(t, tt, "settings-config")
	if err := tt.Click("Actions: Proxy URL"); err != nil {
		t.Fatalf("Click(Actions): %v", err)
	}
	tsSettle(tt)
	if tsHas(tt, "Reset") {
		t.Errorf("a key that is not set is offered to be reset: %q", tt.Texts())
	}
	if err := tt.Click("Edit"); err != nil {
		t.Fatalf("Click(Edit): %v", err)
	}
	tsWaitText(t, tt, "Change the value. An empty value resets it to the default.")
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("Click(Save): %v", err)
	}
	if call := settingsWaitCall(t, tt, f, "DELETE /api/config"); !strings.Contains(call, "proxy.url") {
		t.Errorf("the configuration was reset as %q, want proxy.url", call)
	}
	for _, call := range f.tsRecorded() {
		if strings.HasPrefix(call, "PUT /api/config") {
			t.Errorf("an empty value was saved: %q", call)
		}
	}
}

func TestTheApplicationLanguageIsSentToTheComputer(t *testing.T) {
	f := settingsServer(t)
	root, tt := settingsWindow(t, f)
	settingsWaitLoaded(t, root)
	settingsWaitSections(t, tt)
	tsWaitText(t, tt, "Application language")
	tt.Scroll(ui.Point{X: 240, Y: 450}, 0, 600)
	tsSettle(tt)
	// The first "简体中文" is the application's; the screens' one is further down.
	if err := tt.Click("简体中文"); err != nil {
		t.Fatalf("Click(简体中文): %v", err)
	}
	if call := settingsWaitCall(t, tt, f, "PUT /api/settings"); !strings.Contains(call, `"language":"simplifiedChinese"`) {
		t.Errorf("the application language was sent as %q, want simplifiedChinese", call)
	}
}

func TestTheScreenLanguageIsSavedOnThePhoneAndAppliedAtOnce(t *testing.T) {
	f := settingsServer(t)
	root, tt := settingsWindow(t, f)
	tsWaitText(t, tt, i18n.TextIn(i18n.English, "phoneThisPhone"))
	preference := ui.NewSignal(i18n.PreferenceSystem)
	root.settingsSetScreenLanguage(kit.Ctx{Env: root.env}, preference, i18n.PreferenceChinese)
	tt.Frame()
	if preference.Peek() != i18n.PreferenceChinese || i18n.Current() != i18n.Chinese {
		t.Errorf("the screens answer %s after the choice of zh, want zh", i18n.Current())
	}
	if !tt.HasExactText(i18n.TextIn(i18n.Chinese, "phoneThisPhone")) || tt.HasExactText(i18n.TextIn(i18n.English, "phoneThisPhone")) {
		t.Errorf("the screens do not say their texts in zh at once: %q", tt.Texts())
	}
	if got := loadUILanguage(); got != i18n.PreferenceChinese {
		t.Errorf("the saved preference is %q, want zh", got)
	}
}

// The language of the screens changes in place, as the person chooses it in the
// settings: the page says its texts in the language at once, and keeps what the person
// did on it, the place that it is scrolled to, the port that they typed and did not
// send, with what is wrong with it, and the focus on their choice. Nothing of the page
// goes, and nothing is made anew. The page has no row that opens; the shells of the
// overview keep theirs open (TestAShellWhoseLineCallsVfoxByAnUnknownNameSaysSo).
func TestAChangeOfLanguageKeepsWhatThePersonDid(t *testing.T) {
	f := settingsServer(t)
	settingsListening(f)
	root, tt := settingsWindow(t, f)
	t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
	settingsWaitLoaded(t, root)
	settingsWaitSections(t, tt)
	// The toolkit hears of the language once the choice is taken, as mygo.App.WhenReady
	// has it.
	told := ""
	previous := tellToolkit
	tellToolkit = func(tag string) { told = tag }
	t.Cleanup(func() { tellToolkit = previous })
	find := func(what string, match func(n *kit.Node) bool) []*kit.Node {
		t.Helper()
		var found []*kit.Node
		for _, n := range nodes(root, tt) {
			if match(n) {
				found = append(found, n)
			}
		}
		if len(found) == 0 {
			t.Fatalf("no %s; the frame shows %q", what, tt.Texts())
		}
		return found
	}
	english := func(key string) string { return i18n.TextIn(i18n.English, key) }
	header := find("title of the group of the phone", func(n *kit.Node) bool {
		return n.Role == kit.RoleText && n.Text == english("phoneThisPhone")
	})[0]
	// A port that the person typed and did not send, which is none: the field says why.
	port := find("field of the port", func(n *kit.Node) bool {
		return n.Role == kit.RoleTextField && n.Name == english("settingsWebPort")
	})[0]
	fillNode(t, tt, port, "80", false)
	tsWaitText(t, tt, english("phoneSetPortRange"))
	// Down to the language of the screens, whose choice of Chinese is the second on the
	// page, after the application's.
	choices := find("choice of Chinese", func(n *kit.Node) bool { return n.Role == kit.RoleButton && n.Name == chineseName })
	if len(choices) != 2 {
		t.Fatalf("the settings have %d choices of Chinese, want the application's and the screens'", len(choices))
	}
	choice := choices[1]
	// The place that the settings are scrolled to is how far their first title, the first
	// thing in their scroll container, is above the top of the container. The place of the
	// title in the window is not: the bars above and below the container are as high as the
	// font of the language makes them, and Noto Sans CJK makes them higher in Chinese.
	container := func(what string, el ui.Element) ui.Rect {
		t.Helper()
		at := el.Bounds().Center()
		for _, a := range tt.AccessAll() {
			if a.Role == ui.RoleScroll && a.Bounds.Contains(at) {
				return a.Bounds
			}
		}
		t.Fatalf("no scroll container shows the %s; the frame shows %q", what, tt.Texts())
		return ui.Rect{}
	}
	place := func(box ui.Rect) float32 { return box.Y - header.El.Bounds().Y }
	top := place(container("first title of the settings", header.El))
	choice.El.ScrollIntoView(ui.ScrollIntoViewOptions{Align: mygostyle.Center})
	tsSettle(tt)
	scrolled := place(container("choice of Chinese", choice.El))
	if scrolled <= top {
		t.Fatalf("the settings did not scroll down to the language: their first title went from %v to %v DIPs above the top of their scroll container", top, scrolled)
	}
	before := nodes(root, tt)
	made := tt.Stats().Made
	clickNode(t, tt, choice)
	tsSettle(tt)
	if told != chineseTag {
		t.Fatalf("the toolkit was told %q, want %s", told, chineseTag)
	}
	tt.SetLocale(told)
	tsSettle(tt)

	if i18n.Current() != i18n.Chinese {
		t.Fatalf("the screens answer %s after the choice of Chinese", i18n.Current())
	}
	checkLeftovers(t, tt, i18n.English)
	for _, key := range []string{"phoneThisPhone", "phoneSetUILanguage", "settingsWebPort", "phoneSetPortRange"} {
		if !tt.HasExactText(i18n.TextIn(i18n.Chinese, key)) {
			t.Errorf("the settings do not say %s in Chinese: %q", key, tt.Texts())
		}
	}
	after := map[uint64]*kit.Node{}
	for _, n := range nodes(root, tt) {
		after[n.El.ID()] = n
	}
	for _, n := range before {
		if now, ok := after[n.El.ID()]; !ok || !n.El.Valid() {
			t.Errorf("the %s %q went with the change of language", n.Role, cmp.Or(n.Name, n.Text))
		} else {
			delete(after, n.El.ID())
			if n.El == header.El && now.Text != i18n.TextIn(i18n.Chinese, "phoneThisPhone") {
				t.Errorf("the first title of the settings says %q", now.Text)
			}
			if n.El == port.El && now.Text != "80" {
				t.Errorf("the field of the port holds %q, want the 80 that was typed", now.Text)
			}
		}
	}
	for _, n := range after {
		t.Errorf("the %s %q came with the change of language", n.Role, cmp.Or(n.Name, n.Text))
	}
	if more := tt.Stats().Made - made; more != 0 {
		t.Errorf("the change of language made %d elements", more)
	}
	// The settings keep their place, unless the language made them end above it: they are
	// then at their end, which a scroll down does not move.
	if box := container("choice of Chinese", choice.El); place(box) != scrolled {
		now := place(box)
		tt.Scroll(box.Center(), 0, box.H)
		tsSettle(tt)
		if end := place(box); end != now || now > scrolled {
			t.Errorf("the first title of the settings was %v DIPs above the top of their scroll container, and %v after the change of language, where their end is at %v", scrolled, now, end)
		}
	}
	if !choice.El.Focused() {
		t.Error("the choice of Chinese lost the focus with the change of language")
	}
}

func TestQuittingTheComputerAsksFirst(t *testing.T) {
	f := settingsServer(t)
	_, tt := settingsWindow(t, f)
	tsWaitText(t, tt, "Quit vfox+")
	if err := tt.Click("Quit"); err != nil {
		t.Fatalf("Click(Quit): %v", err)
	}
	tsWaitText(t, tt, "Quit vfox+?")
	for _, call := range f.tsRecorded() {
		if strings.HasPrefix(call, "POST /api/quit") {
			t.Fatal("the computer quit before the user confirmed")
		}
	}
	tsShot(t, tt, "settings-quit-confirm")
	if err := tt.Click("Quit"); err != nil {
		t.Fatalf("Click(the confirmation Quit): %v", err)
	}
	settingsWaitCall(t, tt, f, "POST /api/quit")
	tsWaitText(t, tt, "vfox+ is quitting…")
}

// A switch of the connection shows what was chosen at once, before the computer answers.
func TestASwitchOfTheConnectionShowsTheChoiceAtOnce(t *testing.T) {
	f := settingsServer(t)
	settingsListening(f)
	root, tt := settingsWindow(t, f)
	tsWaitText(t, tt, "Show code")
	release := f.tsHold(t, "/api/web")
	n, on := switchOf(t, root, tt, "Lightweight mode")
	if on {
		t.Fatalf("lightweight mode is on from the start")
	}
	clickNode(t, tt, n)
	tsSettle(tt)
	if _, on := switchOf(t, root, tt, "Lightweight mode"); !on {
		t.Errorf("the switch did not move until the computer answered")
	}
	release()
	tsWaitCall(t, tt, f, `PUT /api/web {"lightweight":true}`)
}
