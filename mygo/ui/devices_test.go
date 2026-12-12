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
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

// firefoxOnWindows is the User-Agent of a browser, which the list of the devices names.
const firefoxOnWindows = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0"

// pairingClient talks to the server for other devices as a device does: it trusts the certificate that the
// application made.
func (ta *testApp) pairingClient() *http.Client {
	ta.t.Helper()
	certificate, err := os.ReadFile(filepath.Join(ta.settingsDir, "serve-cert.pem")) //nolint:gosec // The certificate that the test's host made.
	if err != nil {
		ta.t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(certificate) {
		ta.t.Fatal("no certificate")
	}
	return &http.Client{
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       10 * time.Second,
	}
}

// pairDevice pairs a device whose requests say userAgent, with a link that the device of the session inviter makes, or
// that the computer makes for "", and returns its session.
func (ta *testApp) pairDevice(inviter, userAgent string) string {
	ta.t.Helper()
	client := ta.pairingClient()
	base := "https://127.0.0.1:" + itoa(ta.web.Status().Port)
	var link string
	if inviter == "" {
		var err error
		if link, err = ta.web.RemoteLink(""); err != nil {
			ta.t.Fatal(err)
		}
	} else {
		status, body := ta.deviceGet(inviter, "/api/token")
		var made struct{ URL string }
		if err := json.Unmarshal([]byte(body), &made); status != http.StatusOK || err != nil {
			ta.t.Fatal(status, body, err)
		}
		link = made.URL
	}
	_, token, _ := strings.Cut(link, "/auth/connect/")
	// A POST pairs, as a device does: a GET of the link is a page about it.
	request, err := http.NewRequest(http.MethodPost, base+"/auth/connect/"+token, nil)
	if err != nil {
		ta.t.Fatal(err)
	}
	request.Header.Set("User-Agent", userAgent)
	response, err := client.Do(request)
	if err != nil {
		ta.t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	for _, cookie := range response.Cookies() {
		if cookie.Name == "vfox-plus-session" {
			return cookie.Value
		}
	}
	ta.t.Fatalf("pairing answered %d without a session", response.StatusCode)
	return ""
}

// deviceGet is the answer of the server for other devices to a GET of the device of session.
func (ta *testApp) deviceGet(session, path string) (int, string) {
	ta.t.Helper()
	request, err := http.NewRequest(http.MethodGet, "https://127.0.0.1:"+itoa(ta.web.Status().Port)+path, nil)
	if err != nil {
		ta.t.Fatal(err)
	}
	request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	response, err := ta.pairingClient().Do(request)
	if err != nil {
		ta.t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		ta.t.Fatal(err)
	}
	return response.StatusCode, string(body)
}

// shows reports whether a text on the screen contains part.
func (ta *testApp) shows(part string) bool {
	return strings.Contains(strings.Join(ta.texts(), "\n"), part)
}

// pairSomeDevices shows the settings of a computer with a gateway, a phone that it invited and a browser paired.
func (ta *testApp) pairSomeDevices() {
	ta.t.Helper()
	ta.updateSettings(func(s *settings.AppSettings) { s.WebRemote, s.WebPort = true, testsupport.FreePort(ta.t) })
	ta.waitFor("other devices", func(status pair.Status) bool { return status.Remote })
	ta.openSettings()
	gateway := ta.pairDevice("", pair.GatewayAgent)
	ta.pairDevice(gateway, pair.PhoneAgent+"/1 (Pixel 9 Pro XL)")
	ta.pairDevice("", firefoxOnWindows)
	ta.until("the devices", func() bool { return len(ta.web.Devices()) == 3 })
	ta.settle()
}

// The devices that are paired with this computer are listed in the settings, with what they are and which invited
// them, and revoking one, which the application asks about first, ends the ones that it invited too.
func TestThePairedDevicesAreListedAndRevoked(t *testing.T) {
	ta := defaultApp(t)
	ta.openSettings()
	if ta.text("Paired devices") {
		t.Error("nothing is paired while other devices cannot connect")
	}
	ta.updateSettings(func(s *settings.AppSettings) { s.WebRemote, s.WebPort = true, testsupport.FreePort(t) })
	ta.waitFor("other devices", func(status pair.Status) bool { return status.Remote })
	if ta.text("Paired devices") {
		t.Error("there is no list of devices while none is paired")
	}

	gateway := ta.pairDevice("", pair.GatewayAgent)
	ta.until("the gateway", func() bool { return ta.text("Gateway") })
	phone := ta.pairDevice(gateway, pair.PhoneAgent+"/1 (Pixel 9)")
	ta.pairDevice("", firefoxOnWindows)
	ta.until("the phone and the browser", func() bool { return ta.text("Phone · Pixel 9") && ta.text("Browser · Firefox · Windows") })
	for _, part := range []string{"Paired " + time.Now().Format("2006-01-02"), "last seen", "From 127.0.0.1", "Invited by Gateway"} {
		if !ta.shows(part) {
			t.Errorf("the list does not say %q: %q", part, ta.texts())
		}
	}
	ta.snapshot("settings-web-devices")

	ta.buttonNear("Gateway", "Revoke")
	ta.mustText("Revoke this device?")
	ta.mustText("Gateway loses access at once, and so does every device that it invited. It can pair again with a new link.")
	ta.button("Cancel")
	if len(ta.web.Devices()) != 3 {
		t.Fatalf("nothing is revoked without a yes: %v", ta.web.Devices())
	}
	ta.buttonNear("Gateway", "Revoke")
	ta.button("Revoke")
	ta.until("the gateway and the phone to be gone", func() bool { return !ta.text("Gateway") && !ta.text("Phone · Pixel 9") })
	ta.mustText("Browser · Firefox · Windows")
	for _, session := range []string{gateway, phone} {
		if status, body := ta.deviceGet(session, "/api/web"); status != http.StatusUnauthorized {
			t.Errorf("a revoked device is let in: %d %s", status, body)
		}
	}
	ta.updateSettings(func(s *settings.AppSettings) { s.Language = settings.LanguageSimplifiedChinese })
	ta.mustText("已配对设备")
	ta.mustText("浏览器 · Firefox · Windows")
	// The question, asked in Chinese, is in Chinese.
	ta.buttonNear("浏览器 · Firefox · Windows", "撤销")
	ta.mustText("撤销这台设备？")
	ta.mustText("“浏览器 · Firefox · Windows”会立即失去访问权限，它邀请过的设备也一样。之后可以用新的链接重新配对。")
	ta.snapshot("device-revoke-zh")
	ta.button("取消")
}

// A device that was invited by one that is listed no longer, such as one whose session ended, says so.
func TestADeviceSaysWhoInvitedItAlsoWhenThatIsGone(t *testing.T) {
	ta := defaultApp(t)
	paired := time.Date(2026, 11, 30, 9, 0, 0, 0, time.Local)
	gateway := pair.Device{ID: "1", Kind: pair.DeviceGateway, PairedAt: paired, LastSeen: paired.Add(75 * time.Minute)}
	other := pair.Device{ID: "2", Kind: pair.DeviceOther, Name: "curl", Address: "192.168.1.20", PairedAt: paired, LastSeen: paired, InvitedBy: "1"}
	want := []string{"Paired 2026-11-30 09:00 · last seen 2026-11-30 09:00", "From 192.168.1.20", "Invited by Gateway"}
	if got := ta.app.deviceLines(other, []pair.Device{gateway, other}); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := ta.app.deviceLines(other, []pair.Device{other}); got[len(got)-1] != "Invited by a device that is no longer paired" {
		t.Errorf("got %q", got)
	}
	if got := ta.app.deviceLines(gateway, nil); !slices.Equal(got, []string{"Paired 2026-11-30 09:00 · last seen 2026-11-30 10:15"}) {
		t.Errorf("got %q", got)
	}
}

// A tunnel that ends on its own is shown off, with why.
func TestATunnelThatEndsIsShownOffWithWhy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for cloudflared is a shell script")
	}
	cloudflared := filepath.Join(t.TempDir(), "cloudflared")
	script := "#!/bin/sh\necho '|  https://one-two-three.trycloudflare.com  |' >&2\nsleep 1\necho 'ERR connection to the edge lost' >&2\nexit 1\n"
	if err := os.WriteFile(cloudflared, []byte(script), 0o700); err != nil { //nolint:gosec // A stand-in program is executable.
		t.Fatal(err)
	}
	t.Setenv("VFOX_PLUS_CLOUDFLARED", cloudflared)
	ta := defaultApp(t)
	ta.updateSettings(func(s *settings.AppSettings) { s.WebRemote, s.WebPort = true, testsupport.FreePort(t) })
	ta.waitFor("other devices", func(status pair.Status) bool { return status.Remote })
	ta.openSettings()
	ta.item("Public tunnel")
	ta.button("Publish")
	ta.until("the address", func() bool { return ta.text("https://one-two-three.trycloudflare.com") })
	ta.until("the end of the tunnel", func() bool {
		return ta.shows("The tunnel stopped: cloudflared ended (exit status 1): connection to the edge lost")
	})
	if status := ta.web.Status(); status.TunnelURL != "" {
		t.Errorf("a tunnel that ended has no address: %+v", status)
	}
	if link, err := ta.web.RemoteLink(""); err != nil || strings.Contains(link, "trycloudflare") {
		t.Errorf("links name the computer again: %q %v", link, err)
	}
}

// Turning other devices off ends every pairing, which only a new link makes again: it asks first while devices are
// paired, and does nothing without a yes.
func TestTurningOtherDevicesOffAsksFirstWhileDevicesArePaired(t *testing.T) {
	ta := defaultApp(t)
	ta.pairSomeDevices()
	ta.item("Other devices")
	ta.mustText("Turn off other devices?")
	ta.mustText("Every paired device loses its connection and has to pair again, with a new link.")
	ta.button("Cancel")
	if !ta.app.workspace.Settings.Settings().WebRemote || len(ta.web.Devices()) != 3 {
		t.Fatalf("nothing is turned off without a yes: %v", ta.web.Devices())
	}
	ta.item("Other devices")
	ta.button("Turn off")
	ta.until("other devices to be off", func() bool { return !ta.web.Status().Remote })
	if ta.app.workspace.Settings.Settings().WebRemote {
		t.Error("the settings still let other devices in")
	}
}
