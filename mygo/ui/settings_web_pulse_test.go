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

// The rows of the section of the other devices pulse as the settings that they hold change, as the other rows of the settings do
// (docs/en/dev/design-system.md#settings-in-motion): the icon swells to kit.PulseScale and goes back, and the row swells to
// kit.PulseRowScale round its middle, whoever changes the setting. The switch of the other devices, the lightweight mode, the port, the
// public address and the certificate are the rows that hold a setting; the pairing and the quit are actions, and the public tunnel is a
// switch of the same code as the first two, which a tunnel of Cloudflare would flip. A row that is made with a change (the port, the address
// and the certificate come as the other devices are turned on) is no change of its own.

import (
	"os"
	"path/filepath"
	"testing"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

// The titles of the rows. The switch of the other devices is called what its group is, so that its title is no way to tell it.
const (
	wpDevices     = "Other devices"
	wpLightweight = "Lightweight mode"
	wpPort        = "Port"
	wpAddress     = "Public address"
	wpCertificate = "Certificate"
	wpQuit        = "Quit vfox+"
)

// wpRows are the rows that are told by their titles, and wpAll are those that hold a setting.
var (
	wpRows = []string{wpLightweight, wpPort, wpAddress, wpCertificate}
	wpAll  = append([]string{wpDevices}, wpRows...)
)

// ofRow is the scale of the icon that leads the row of the title as the page has it now, nil where it has none. The port and the public
// address are led by the icons of a proxy, as the row of the proxy of vfox is, and are made together, the port first and the public
// tunnel after them: the last pair of proxies that comes before an icon of the other devices.
func (s *cpScales) ofRow(title string) *mui.Animated {
	switch title {
	case wpDevices:
		// The switch of the other devices is the first row of its group, and its pulse is the same whenever the row is made anew.
		return s.at("otherDevices", false)
	case wpLightweight:
		return s.at("lightweight", true)
	case wpCertificate:
		return s.at("certificate", true)
	case wpPort, wpAddress:
		for i := len(s.order) - 1; i >= 2; i-- {
			if s.order[i].name == "otherDevices" && s.order[i-1].name == "proxy" && s.order[i-2].name == "proxy" {
				if title == wpPort {
					return s.order[i-2].scale
				}
				return s.order[i-1].scale
			}
		}
	}
	return nil
}

// wpRun is the application on the settings, with the rows of the section of the other devices watched from the first frame that shows
// them, and whether the desktop asks for less motion.
type wpRun struct {
	t       *testing.T
	ta      *testApp
	w       *cpWatch
	reduced bool
}

// openWeb shows the settings, with the server for other devices running where serving says so, and has the rows of the section watched
// from the first frame: the page as it is made does not pulse.
func openWeb(t *testing.T, reduced, serving bool) *wpRun {
	t.Helper()
	scales := cpRecord(t)
	prefs := settings.DefaultSettings()
	prefs.Theme = settings.ThemeLight
	ta := newTestApp(t, testsupport.FixtureRunner(), 1280, 3400, settings.NewMemorySettingsStore(prefs))
	ta.start()
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1, ReduceMotion: reduced})
	if serving {
		ta.updateSettings(func(s *settings.AppSettings) { s.WebRemote, s.WebPort = true, testsupport.FreePort(t) })
		ta.waitFor("other devices", func(status pair.Status) bool { return status.Remote })
	}
	w := newRowWatch(t, ta, wpRows, scales.ofRow)
	w.only = []string{wpDevices}
	run := &wpRun{t: t, ta: ta, w: w, reduced: reduced}
	// The page is shown and nothing runs until the first frame, so that what the rows do as they are made is seen from the first.
	ta.smTouch("Settings")
	ta.cpSteps("the section of the other devices", func() bool {
		return ta.cpShows(wpLightweight)() && (!serving || ta.cpShows(wpCertificate)())
	}, w.read)
	run.nothing("the page as it is made")
	return run
}

// change makes the change as another device, or the page of a browser, would, and draws frames until done says that the page shows what
// it waits for, and for 700 ms more.
func (r *wpRun) change(what string, change func(*settings.AppSettings), done func() bool) {
	r.t.Helper()
	r.ta.app.updateSettings(change)
	r.ta.cpSteps(what, done, r.w.read)
}

// nothing says that no row of the section moved since the last count, and that the window is at rest, and counts anew.
func (r *wpRun) nothing(what string) {
	r.t.Helper()
	for _, title := range wpAll {
		r.w.stays(what, title)
	}
	smRests(r.t, r.ta, -1, what)
	r.w.forget()
}

// pulses says that the row of the title pulsed, once, where the desktop does not ask for less motion, and that no other row of the
// section did; and where it does, that none did and the new value is there all the same. It says that the window is at rest, and counts anew.
func (r *wpRun) pulses(what, title string) {
	r.t.Helper()
	others := make([]string, 0, len(wpAll))
	for _, other := range wpAll {
		if other != title {
			others = append(others, other)
		}
	}
	switch {
	case r.reduced:
		r.w.stays(what, title)
		for _, other := range others {
			r.w.stays(what, other)
		}
	case title == wpDevices:
		r.w.iconMoves(what, title, others...)
	default:
		r.w.moves(what, title, others...)
	}
	smRests(r.t, r.ta, -1, what)
	r.w.forget()
}

// gone is what the page shows no more.
func (ta *testApp) gone(text string) func() bool {
	return func() bool { return !ta.cpShows(text)() }
}

// both is a file with a certificate and its key, as the chooser of the tests gives the same path twice.
func both(t *testing.T) string {
	t.Helper()
	certFile, keyFile, _, err := pair.EnsureServerCert(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := os.ReadFile(certFile) //nolint:gosec // The test reads the file it just made.
	if err != nil {
		t.Fatal(err)
	}
	key, err := os.ReadFile(keyFile) //nolint:gosec // Likewise.
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "both.pem")
	if err := os.WriteFile(file, append(certificate, key...), 0o600); err != nil { //nolint:gosec // A file in the temporary directory of the test.
		t.Fatal(err)
	}
	return file
}

// whichMotion names the run for the table of the tests that go with and without motion.
func whichMotion(reduced bool) string {
	if reduced {
		return "still"
	}
	return "moving"
}

// The rows of the lightweight mode, the port, the public address and the certificate pulse as their settings change, and those of the
// others and the rows of what is not a setting do not; the same settings saved as they were are no change; and with less motion the new
// value is shown at once and nothing moves.
func TestTheRowsOfTheServerForOtherDevicesPulseAsTheirSettingsChange(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		t.Run(whichMotion(reduced), func(t *testing.T) {
			run := openWeb(t, reduced, true)
			ta := run.ta
			immediately := func() bool { return true }

			run.change("the settings saved as they were", func(*settings.AppSettings) {}, immediately)
			run.nothing("the settings were saved as they were")

			run.change("the lightweight mode", func(s *settings.AppSettings) { s.Lightweight = true }, ta.cpShows(wpQuit))
			run.pulses("the lightweight mode was turned on", wpLightweight)
			run.change("the lightweight mode off", func(s *settings.AppSettings) { s.Lightweight = false }, ta.gone(wpQuit))
			run.pulses("the lightweight mode was turned off", wpLightweight)

			port := testsupport.FreePort(t)
			run.change("the port", func(s *settings.AppSettings) { s.WebPort = port }, func() bool {
				status := ta.web.Status()
				return status.Remote && status.Port == port && ta.cpShows(wpCertificate)()
			})
			run.pulses("the port was changed", wpPort)

			run.change("the public address", func(s *settings.AppSettings) { s.WebPublicAddress = "https://vfox.example.com" }, immediately)
			run.pulses("the public address was set", wpAddress)

			file := both(t)
			run.change("the certificate", func(s *settings.AppSettings) { s.WebCertificate, s.WebKey = file, file }, func() bool {
				status := ta.web.Status()
				return status.Remote && !status.SelfSigned && ta.cpShows(wpCertificate)()
			})
			run.pulses("the certificate was chosen", wpCertificate)

			run.change("the settings saved as they were once more", func(*settings.AppSettings) {}, immediately)
			run.nothing("the settings were saved as they were once more")
		})
	}
}

// The switch of the other devices pulses its icon as it is flipped, either way; the rows that come with it, the port, the public address
// and the certificate, are made with their values and do not pulse for them.
func TestTheSwitchOfTheOtherDevicesPulsesAsItIsFlipped(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		t.Run(whichMotion(reduced), func(t *testing.T) {
			run := openWeb(t, reduced, false)
			ta := run.ta

			port := testsupport.FreePort(t)
			run.change("other devices on", func(s *settings.AppSettings) { s.WebRemote, s.WebPort = true, port }, func() bool {
				return ta.web.Status().Remote && ta.cpShows(wpCertificate)()
			})
			run.pulses("other devices were turned on", wpDevices)

			run.change("other devices off", func(s *settings.AppSettings) { s.WebRemote = false }, func() bool {
				return !ta.web.Status().Remote && ta.gone(wpCertificate)()
			})
			run.pulses("other devices were turned off", wpDevices)
		})
	}
}
