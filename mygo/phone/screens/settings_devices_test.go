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
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// pairedDevices are the devices of a computer that this phone is paired with: a browser that invited a second one, and the
// phone itself.
func pairedDevices() []remote.Device {
	return []remote.Device{
		{ID: "aaaa", Kind: "browser", Name: "Firefox", Address: "10.0.0.7", PairedAt: "2026-12-01T09:00:00Z", LastSeenAt: "2026-12-01T10:15:00Z"},
		{ID: "bbbb", Kind: "phone", Name: "Pixel 9", PairedAt: "2026-12-02T09:00:00Z", LastSeenAt: "2026-12-02T10:15:00Z", Current: true},
	}
}

// settingsScrollTo scrolls the settings down until text is shown.
func settingsScrollTo(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	for range 30 {
		if tsHas(tt, text) {
			// A little more, so that the rows under it clear the bar of the tabs.
			tt.Scroll(ui.Point{X: 240, Y: 450}, 0, 300)
			settle(tt)
			return
		}
		tt.Scroll(ui.Point{X: 240, Y: 450}, 0, 300)
		settle(tt)
	}
	t.Fatalf("the settings never show %q; the frame shows %q", text, tt.Texts())
}

// The settings list the devices that are paired with the computer, as the web interface does, with the one that is this phone
// named, and revoke one after a question, which the list then no longer has.
func TestTheSettingsListThePairedDevicesAndRevokeOne(t *testing.T) {
	f := settingsServer(t)
	f.devices = pairedDevices()
	root, tt := settingsWindow(t, f)
	settingsWaitSections(t, tt)
	settingsScrollTo(t, tt, "Paired devices")
	for _, want := range []string{"Browser · Firefox", "Phone · Pixel 9", "This phone", "From 10.0.0.7"} {
		if !showsLine(tt, want) {
			t.Errorf("the devices do not say %q; the frame shows %q", want, tt.Texts())
		}
	}
	tsShot(t, tt, "settings-devices")

	if err := tt.Click("Revoke: Browser · Firefox"); err != nil {
		t.Fatalf("Click(Revoke Firefox): %v; the frame shows %q", err, tt.Texts())
	}
	settle(tt)
	if !showsLine(tt, "Revoke this device?") || showsLine(tt, "is this phone") {
		t.Fatalf("revoking another device asks the wrong question; the frame shows %q", tt.Texts())
	}
	if !pressDialog(t, root, tt, "Revoke") {
		t.Fatalf("the question has no Revoke; the frame shows %q", tt.Texts())
	}
	tsWaitCall(t, tt, f, "DELETE /api/devices/aaaa")
	for range 40 {
		if !showsLine(tt, "Browser · Firefox") {
			break
		}
		settle(tt)
	}
	if showsLine(tt, "Browser · Firefox") {
		t.Errorf("the revoked device is still listed; the frame shows %q", tt.Texts())
	}
	if !showsLine(tt, "Phone · Pixel 9") {
		t.Errorf("the device that was not revoked is gone; the frame shows %q", tt.Texts())
	}
}

// Revoking this phone's own device says so before it does, since it ends the connection of the phone, and the phone then asks
// to pair again.
func TestRevokingThisPhoneSaysThatItEndsTheConnection(t *testing.T) {
	f := settingsServer(t)
	f.devices = pairedDevices()
	root, tt := settingsWindow(t, f)
	settingsWaitSections(t, tt)
	settingsScrollTo(t, tt, "Paired devices")
	if err := tt.Click("Revoke: Phone · Pixel 9"); err != nil {
		t.Fatalf("Click(Revoke the phone): %v; the frame shows %q", err, tt.Texts())
	}
	settle(tt)
	if !showsLine(tt, "is this phone") || !showsLine(tt, "Pair again with a new link") {
		t.Fatalf("revoking this phone does not say that it ends the connection; the frame shows %q", tt.Texts())
	}
	if !pressDialog(t, root, tt, "Revoke") {
		t.Fatalf("the question has no Revoke; the frame shows %q", tt.Texts())
	}
	tsWaitCall(t, tt, f, "DELETE /api/devices/bbbb")
	tsWaitText(t, tt, "This phone must pair again")
}

// A computer with an older vfox+ has no list, so the settings have no group of it.
func TestAnOlderComputerHasNoListOfDevices(t *testing.T) {
	f := settingsServer(t)
	_, tt := settingsWindow(t, f)
	settingsWaitSections(t, tt)
	tt.Scroll(ui.Point{X: 240, Y: 450}, 0, 6000)
	settle(tt)
	for _, text := range tt.Texts() {
		if strings.Contains(text, "Paired devices") {
			t.Errorf("the settings list devices of a computer that has no list: %q", tt.Texts())
		}
	}
}

// A read of the devices that the app's going to the background cancelled is no failure: the settings do not say that the list could not
// be read while the app is away, and the list is read again, and shown, as the app comes back.
func TestTheDevicesThatTheAppLeftWhileTheyWereReadAreNoFailureAndAreReadAgainAsItComesBack(t *testing.T) {
	f := settingsServer(t)
	f.devices = pairedDevices()
	// The computer keeps the answer to the first read, so that the app goes away while the list is being read.
	arrived, _ := f.tsHoldReply(t, http.MethodGet, "/api/devices", nil)
	root, tt := settingsWindow(t, f)
	tsWaitUntil(t, tt, "the first read of the devices to be held", func() bool { return closed(arrived) })
	root.Service().Suspend()
	// The call ends as the app goes, and the frames that follow show what they showed before the list was asked for.
	for range 20 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	if tsHas(tt, "Paired devices") || tsHas(tt, "Retry") {
		t.Fatalf("the settings say that the devices could not be read, where the app only went away; the frame shows %q", tt.Texts())
	}
	if err := root.Service().Devices().Err(); err != nil {
		t.Errorf("the read that the going away cancelled is kept as the failure of the list: %v", err)
	}
	asked := f.tsReadsOf("/api/devices")
	root.Service().Resume()
	tsWaitUntil(t, tt, "the devices to be read again", func() bool { return showsLine(tt, "Browser · Firefox") })
	if got := f.tsReadsOf("/api/devices"); got <= asked {
		t.Errorf("the computer was asked %d times for the list, as many as before the app came back", got)
	}
	if tsHas(tt, "Retry") {
		t.Errorf("the list is shown with a button that asks again; the frame shows %q", tt.Texts())
	}
}

// A pull of the settings reads the list of the paired devices again with the rest, and the indicator spins until it is read.
func TestAPullOfTheSettingsReadsThePairedDevicesAgainAndSpinsWhileTheyAreRead(t *testing.T) {
	var made []*pull
	pullsMade = func(p *pull) { made = append(made, p) }
	t.Cleanup(func() { pullsMade = nil })
	f := settingsServer(t)
	f.devices = pairedDevices()
	_, tt := settingsWindow(t, f)
	settingsWaitSections(t, tt)
	tsWaitUntil(t, tt, "the devices to be shown", func() bool { return showsLine(tt, "Browser · Firefox") })
	if len(made) != 1 {
		t.Fatalf("the settings made %d pulls, want one", len(made))
	}
	before := f.tsReadsOf("/api/devices")
	// The computer reads the list slowly, and the other reads that the pull asks for are answered at once.
	arrived, release := f.tsHoldReply(t, http.MethodGet, "/api/devices", nil)
	pullFarEnough(made[0], tt)
	tsWaitUntil(t, tt, "the list of the devices to be asked for again", func() bool { return closed(arrived) })
	tsWaitUntil(t, tt, "the other reads to be answered", func() bool {
		return f.tsReadsOf("/api/settings") >= 2 && f.tsReadsOf("/api/web") >= 2 && f.tsInventoryReads() >= 2
	})
	tt.Advance(3 * refreshHold)
	if !made[0].refreshing.Peek() {
		t.Error("the indicator went while the list of the devices was still being read")
	}
	if got := f.tsReadsOf("/api/devices"); got <= before {
		t.Errorf("the computer was asked %d times for the list, as many as before the pull", got)
	}
	release()
	tsWaitUntil(t, tt, "the indicator to go once the list was read", func() bool {
		tt.Advance(100 * time.Millisecond)
		return !made[0].refreshing.Peek()
	})
}

// Where the computer cannot read the list of the devices, the settings say why and have a button that asks again. The button waits for
// the answer: the list is not asked for again while it is being asked for.
func TestTheRetryOfTheDevicesAsksOnceAndWaitsForTheAnswer(t *testing.T) {
	f := settingsServer(t)
	f.devices = pairedDevices()
	f.tsBreakDevices("the list of the devices is out of reach")
	_, tt := settingsWindow(t, f)
	settingsWaitSections(t, tt)
	tsWaitText(t, tt, "the list of the devices is out of reach")
	if !tsHas(tt, "Paired devices") || !tsHas(tt, "Retry") {
		t.Fatalf("the group of the devices does not say why it has none, and offer to ask again; the frame shows %q", tt.Texts())
	}
	// The computer can read the list now, and does it slowly.
	f.tsBreakDevices("")
	arrived, release := f.tsHoldReply(t, http.MethodGet, "/api/devices", nil)
	before := f.tsReadsOf("/api/devices")
	if err := tt.Click("Retry"); err != nil {
		t.Fatalf("Click(Retry): %v; the frame shows %q", err, tt.Texts())
	}
	tsWaitUntil(t, tt, "the list to be asked for again", func() bool { return closed(arrived) })
	tsWaitUntil(t, tt, "the button to wait for the answer", func() bool {
		info, ok := tt.AccessByRole(ui.RoleButton, "Retry")
		return ok && info.Disabled
	})
	// A press on a button that waits asks the computer nothing.
	_ = tt.Click("Retry")
	tsSettle(tt)
	if got := f.tsReadsOf("/api/devices"); got != before+1 {
		t.Errorf("the computer was asked %d times for the list while it was being read, want once", got-before)
	}
	release()
	tsWaitUntil(t, tt, "the devices to be shown", func() bool { return showsLine(tt, "Browser · Firefox") })
	if tsHas(tt, "Retry") || tsHas(tt, "the list of the devices is out of reach") {
		t.Errorf("the group still says that the list could not be read; the frame shows %q", tt.Texts())
	}
}

// The lines of a paired device are what a person decides by (when it paired, from where, who invited it), and where the system makes the
// text twice as large, none of them is cut off: the row has as many lines as they need.
func TestThePairedDevicesAreNotCutAtLargeText(t *testing.T) {
	f := settingsServer(t)
	f.devices = []remote.Device{
		{ID: "bbbb", Kind: "phone", Name: "Pixel 9", Address: "192.168.1.23", InvitedBy: "gone", Current: true,
			PairedAt: "2026-12-02T09:00:00Z", LastSeenAt: "2026-12-02T10:15:00Z"},
	}
	window := narrowestWindow
	root := tsRoot(t, f)
	root.env.Reg.CollectText = true
	pairStartService(t, root)
	root.App().SelectTab(app.TabSettings)
	tt := newTesterWith(t, root, float32(window.width), float32(window.height), ui.TesterOptions{
		Preferences: ui.Preferences{TextScale: window.scale, ReduceMotion: true},
	})
	tsWaitUntil(t, tt, "the settings", func() bool { return countText(root, tt, "legacyVersionFile.enable") == 1 })
	tsWaitUntil(t, tt, "the devices", func() bool { return countText(root, tt, "Paired devices") == 1 })
	// The row is scrolled to the middle of the window, as a person who reads it does.
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleListItem && strings.HasPrefix(n.Name, "Phone · Pixel 9") && n.El.Valid() {
			n.El.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	}
	settle(tt)
	var row *kit.Node
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleText && strings.Contains(n.Text, "no longer paired") {
			row = n
		}
	}
	if row == nil {
		t.Fatalf("the last line of the device is not shown; the frame shows %q", shownTexts(root, tt))
	}
	if row.Lines > 0 && row.Needs > row.Lines {
		t.Errorf("the lines of the device need %d lines of text and the row has %d: the rest is cut off", row.Needs, row.Lines)
	}
	census := kit.TakeCensus(nodes(root, tt), ui.Rect{W: float32(window.width), H: float32(window.height)}, tt.Image())
	if len(census.Cut) > 0 {
		t.Errorf("the settings cut text off at large text: %q", census.Cut)
	}
}
