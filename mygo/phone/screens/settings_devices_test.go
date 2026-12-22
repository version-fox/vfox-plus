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
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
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
