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
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

// busyPort is a port that another program has, until release is called.
func busyPort(t *testing.T) (port int, release func()) {
	t.Helper()
	taken, err := net.Listen("tcp", "0.0.0.0:0") //nolint:gosec // The test takes the port that the server for other devices wants.
	if err != nil {
		t.Skipf("no interface to take a port on: %v", err)
	}
	port = taken.Addr().(*net.TCPAddr).Port
	if !settings.ValidWebPort(port) {
		_ = taken.Close()
		t.Skipf("the system gave the port %d, which the settings do not accept", port)
	}
	t.Cleanup(func() { _ = taken.Close() })
	return port, func() { _ = taken.Close() }
}

// accepts reports whether something listens on port of this computer.
func accepts(port int) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", itoa(port)), time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// servingApp is the application with other devices allowed, on a free port, and the section of the settings open.
func servingApp(t *testing.T) (*testApp, int) {
	t.Helper()
	ta := defaultApp(t)
	port := testsupport.FreePort(t)
	ta.updateSettings(func(s *settings.AppSettings) { s.WebRemote, s.WebPort = true, port })
	ta.waitFor("other devices", func(status pair.Status) bool { return status.Remote })
	ta.openSettings()
	return ta, port
}

// A port that another program has is refused before anything is saved: the server that runs goes on, on its port, with
// the devices that are paired to it, and the field holds that port again. The settings once saved the port, which closed
// the server and left the devices with a connection that nothing answered.
func TestAPortThatAnotherProgramHasIsRefusedAndTheServerStays(t *testing.T) {
	ta, port := servingApp(t)
	busy, _ := busyPort(t)
	field, ok := ta.fieldIn("Port")
	if !ok {
		t.Fatalf("no field for the port: %q", ta.texts())
	}
	ta.fill(field, itoa(busy), true)

	ta.mustTextWith("Cannot listen on port " + itoa(busy) + ": ")
	if !ta.shows("Nothing was changed.") {
		t.Errorf("it says that the server goes on as it was: %q", ta.texts())
	}
	if got := ta.app.workspace.Settings.Settings().WebPort; got != port {
		t.Errorf("the port that cannot be used was saved: %d, want %d", got, port)
	}
	if status := ta.web.Status(); !status.Remote || status.Port != port || status.RemoteError != "" {
		t.Errorf("the server stays: %v", status)
	}
	if !accepts(port) {
		t.Errorf("the port %d answers no more", port)
	}
	if ta.app.pages.portText.Peek() != itoa(port) {
		t.Errorf("the field holds the port that is set again, got %q", ta.app.pages.portText.Peek())
	}
	ta.mustText("Listening on port " + itoa(port))
}

// A port that another program has is refused after the question too, when devices are paired: they stay paired.
func TestAPortThatIsRefusedAfterTheQuestionLeavesTheDevicesPaired(t *testing.T) {
	ta, port := servingApp(t)
	session := ta.pairDevice("", firefoxOnWindows)
	busy, _ := busyPort(t)
	field, _ := ta.fieldIn("Port")
	ta.fill(field, itoa(busy), true)
	ta.mustText("Use port " + itoa(busy) + "?")
	ta.button("Change port")
	ta.mustTextWith("Cannot listen on port " + itoa(busy) + ": ")
	if status, body := ta.deviceGet(session, "/api/web"); status != http.StatusOK {
		t.Errorf("the device stays paired: %d %s", status, body)
	}
	if status := ta.web.Status(); !status.Remote || status.Port != port {
		t.Errorf("the server stays: %v", status)
	}
}

// Moving the port ends the connections of the devices that are paired, so the settings ask first, and say what it does to
// them. No changes nothing, and yes moves the server, and the sessions of the old one end with it.
func TestMovingThePortAsksWhileDevicesArePairedAndTheirConnectionsEndOnlyOnYes(t *testing.T) {
	ta, port := servingApp(t)
	session := ta.pairDevice("", firefoxOnWindows)
	next := testsupport.FreePort(t)

	field, _ := ta.fieldIn("Port")
	ta.fill(field, itoa(next), true)
	ta.mustText("Use port " + itoa(next) + "?")
	ta.mustText("Every paired device loses its connection and has to pair again, with a new link.")
	ta.button("Cancel")
	if got := ta.app.workspace.Settings.Settings().WebPort; got != port {
		t.Errorf("a question that was answered no changed the port to %d", got)
	}
	if ta.app.pages.portText.Peek() != itoa(port) {
		t.Errorf("the field holds the port that is set again, got %q", ta.app.pages.portText.Peek())
	}
	if status, body := ta.deviceGet(session, "/api/web"); status != http.StatusOK {
		t.Errorf("the device stays paired: %d %s", status, body)
	}

	field, _ = ta.fieldIn("Port")
	ta.fill(field, itoa(next), true)
	ta.button("Change port")
	ta.waitFor("the server to move", func(status pair.Status) bool { return status.Remote && status.Port == next })
	if status, _ := ta.deviceGet(session, "/api/web"); status != http.StatusUnauthorized {
		t.Errorf("the sessions of the old server ended with it, got %d", status)
	}
	if accepts(port) {
		t.Errorf("the old port %d answers still", port)
	}
	ta.mustText("Listening on port " + itoa(next))
}

// With no device paired a move of the port ends no connection, so nothing is asked.
func TestMovingThePortAsksNothingWhileNoDeviceIsPaired(t *testing.T) {
	ta, _ := servingApp(t)
	next := testsupport.FreePort(t)
	field, _ := ta.fieldIn("Port")
	ta.fill(field, itoa(next), true)
	if ta.text("Use port " + itoa(next) + "?") {
		t.Fatal("there is no connection to end")
	}
	ta.waitFor("the server to move", func(status pair.Status) bool { return status.Remote && status.Port == next })
}

// The failed start is not remembered as done: once the other program lets the port go, saving the port again serves.
func TestSavingThePortAgainOnceAnotherProgramLetItGoServesAgain(t *testing.T) {
	ta := defaultApp(t)
	busy, release := busyPort(t)
	ta.updateSettings(func(s *settings.AppSettings) { s.WebRemote, s.WebPort = true, busy })
	ta.waitFor("the verdict on the port", func(status pair.Status) bool { return status.RemoteError != "" })
	ta.openSettings()
	ta.mustTextWith("Other devices cannot connect: ")
	release()

	field, _ := ta.fieldIn("Port")
	ta.fill(field, itoa(busy), true)
	ta.waitFor("other devices", func(status pair.Status) bool { return status.Remote && status.RemoteError == "" })
	ta.mustText("Listening on port " + itoa(busy))
	if ta.text("Use port " + itoa(busy) + "?") {
		t.Error("the port did not change, so nothing was asked")
	}
}

// A certificate and key that the server cannot serve with are refused before they are saved, as a port is: it goes on with
// the one that it has.
func TestACertificateThatCannotBeUsedIsRefusedAndTheServerStays(t *testing.T) {
	ta, port := servingApp(t)
	fingerprint := ta.web.Status().Fingerprint
	notACertificate := filepath.Join(t.TempDir(), "certificate.pem")
	if err := os.WriteFile(notACertificate, []byte("this is no certificate\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ta.desktop.choose(notACertificate)
	ta.buttonNear("Certificate", "Browse…")
	ta.until("both choosers", func() bool { return len(ta.desktop.choices()) == 2 })
	ta.until("the refusal", func() bool { _, ok := ta.textWith("Cannot use this certificate: "); return ok })
	if !ta.shows("Nothing was changed.") {
		t.Errorf("it says that the server goes on as it was: %q", ta.texts())
	}
	if got := ta.app.workspace.Settings.Settings(); got.WebCertificate != "" || got.WebKey != "" {
		t.Errorf("a certificate that cannot be used was saved: %+v", got)
	}
	if status := ta.web.Status(); !status.Remote || status.Port != port || !status.SelfSigned || status.Fingerprint != fingerprint || status.RemoteError != "" {
		t.Errorf("the server stays, with its certificate: %v", status)
	}
	if !accepts(port) {
		t.Errorf("the port %d answers no more", port)
	}
}

// A certificate that loads replaces the one that the server has, after the question while devices are paired, and so does
// going back to the one that the application makes.
func TestChangingTheCertificateAsksWhileDevicesArePaired(t *testing.T) {
	ta, port := servingApp(t)
	session := ta.pairDevice("", firefoxOnWindows)
	certFile, keyFile, fingerprint, err := pair.EnsureServerCert(t.TempDir(), []string{"vfox.example"})
	if err != nil {
		t.Fatal(err)
	}
	both := filepath.Join(t.TempDir(), "both.pem")
	certificate, err := os.ReadFile(certFile) //nolint:gosec // The test reads the file it just made.
	if err != nil {
		t.Fatal(err)
	}
	key, err := os.ReadFile(keyFile) //nolint:gosec // Likewise.
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(both, append(certificate, key...), 0o600); err != nil { //nolint:gosec // A file in the temporary directory of the test.
		t.Fatal(err)
	}

	ta.desktop.choose(both)
	ta.buttonNear("Certificate", "Browse…")
	ta.until("the question", func() bool { return ta.text("Change the certificate?") })
	ta.mustText("Every paired device loses its connection and has to pair again, with a new link.")
	ta.button("Cancel")
	if got := ta.app.workspace.Settings.Settings(); got.WebCertificate != "" {
		t.Errorf("a question that was answered no changed the certificate: %+v", got)
	}
	if status, body := ta.deviceGet(session, "/api/web"); status != http.StatusOK {
		t.Errorf("the device stays paired: %d %s", status, body)
	}

	ta.desktop.forgetChoices()
	ta.buttonNear("Certificate", "Browse…")
	ta.until("the question", func() bool { return ta.text("Change the certificate?") })
	ta.button("Change certificate")
	ta.waitFor("the certificate of the user", func(status pair.Status) bool {
		return status.Remote && !status.SelfSigned && status.Fingerprint == fingerprint && status.Port == port
	})
	if devices := ta.web.Devices(); len(devices) != 0 {
		t.Errorf("the sessions ended with the server that had the other certificate: %+v", devices)
	}

	// Back to the certificate that the application makes: no device is paired now, so nothing is asked.
	ta.button("Use the certificate that vfox+ makes")
	ta.waitFor("the certificate that vfox+ makes", func(status pair.Status) bool { return status.Remote && status.SelfSigned })
}

// The public address needs no restart: it is saved at once, whatever the devices do.
func TestThePublicAddressIsSavedWithoutAQuestionWhileDevicesArePaired(t *testing.T) {
	ta, _ := servingApp(t)
	session := ta.pairDevice("", firefoxOnWindows)
	field, ok := ta.fieldIn("Public address")
	if !ok {
		t.Fatalf("no field for the public address: %q", ta.texts())
	}
	ta.fill(field, "https://vfox.example.com/", true)
	if got := ta.app.workspace.Settings.Settings().WebPublicAddress; got != "https://vfox.example.com" {
		t.Errorf("got %q", got)
	}
	if status, body := ta.deviceGet(session, "/api/web"); status != http.StatusOK {
		t.Errorf("the device stays paired: %d %s", status, body)
	}
}
