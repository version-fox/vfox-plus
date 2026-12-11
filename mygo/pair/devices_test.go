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

package pair_test

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

// pairAs pairs a device whose request says userAgent by link, and returns its session.
func pairAs(t *testing.T, client *http.Client, link, userAgent string) string {
	t.Helper()
	headers := map[string]string{}
	if userAgent != "" {
		headers["User-Agent"] = userAgent
	}
	response, _ := pairWith(t, client, http.MethodPost, link, headers)
	if session := sessionOf(response.Cookies()); session != "" {
		return session
	}
	t.Fatalf("pairing answered %d without a session", response.StatusCode)
	return ""
}

// linkOf makes a pairing link as the device of session.
func linkOf(t *testing.T, server *pair.Server, session string) string {
	t.Helper()
	status, body := webGet(t, server.BaseURL()+"/api/token", session)
	var made struct{ URL string }
	if status != http.StatusOK {
		t.Fatalf("got %d: %s", status, body)
	}
	decodeJSON(t, body, &made)
	return made.URL
}

// listedDevices are the paired devices as the device of session sees them.
func listedDevices(t *testing.T, server *pair.Server, session string) []pair.DeviceDTO {
	t.Helper()
	status, body := webGet(t, server.BaseURL()+"/api/devices", session)
	if status != http.StatusOK {
		t.Fatalf("got %d: %s", status, body)
	}
	var dto pair.DevicesDTO
	decodeJSON(t, body, &dto)
	return dto.Devices
}

// currentDevice is the device that the list marks as the one that asks.
func currentDevice(t *testing.T, server *pair.Server, session string) pair.DeviceDTO {
	t.Helper()
	devices := listedDevices(t, server, session)
	i := slices.IndexFunc(devices, func(device pair.DeviceDTO) bool { return device.Current })
	if i < 0 {
		t.Fatalf("no current device: %+v", devices)
	}
	return devices[i]
}

// renew renews the session at the server and returns the new one.
func renew(t *testing.T, server *pair.Server, session string) (int, string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, server.BaseURL()+"/api/session/renew", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	return response.StatusCode, sessionOf(response.Cookies())
}

// ownServer is a server of its own with the options besides the application state.
func ownServer(t *testing.T, options pair.Options) *pair.Server {
	t.Helper()
	if options.Workspace == nil {
		options.Workspace = testModel(t, testsupport.FixtureRunner()).Workspace()
	}
	server, err := pair.NewServer(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return server
}

// A renewal replaces the session of a device: the device stays the same one of the list, with a session that lasts from the
// renewal. What becomes of the session before it is the matter of renew_test.go.
func TestARenewalReplacesTheSessionOfTheSameDevice(t *testing.T) {
	server := ownServer(t, pair.Options{SessionTTL: time.Hour})
	first := webSession(t, server)
	before := currentDevice(t, server, first)
	time.Sleep(1100 * time.Millisecond) // The times of the list are to the second.
	status, second := renew(t, server, first)
	if status != http.StatusNoContent || second == "" || second == first {
		t.Fatalf("got %d, %q", status, second)
	}
	after := currentDevice(t, server, second)
	if after.ID != before.ID || after.PairedAt != before.PairedAt {
		t.Errorf("the device is the same: %+v, %+v", before, after)
	}
	if after.ExpiresAt <= before.ExpiresAt {
		t.Errorf("the new session lasts from the renewal: %s, then %s", before.ExpiresAt, after.ExpiresAt)
	}
	if devices := listedDevices(t, server, second); len(devices) != 1 {
		t.Errorf("a renewal pairs no device: %+v", devices)
	}
	url := server.BaseURL() + "/api/session/renew"
	if status, _ := send(t, http.MethodGet, url, second, "", ""); status != http.StatusMethodNotAllowed {
		t.Errorf("by GET: %d", status)
	}
	if status, _ := send(t, http.MethodPost, url, second, "", "https://evil.example"); status != http.StatusForbidden {
		t.Errorf("from another site: %d", status)
	}
	if status, _ := send(t, http.MethodPost, url, "", "", ""); status != http.StatusUnauthorized {
		t.Errorf("without a session: %d", status)
	}
	// A session that lasts as long as the server is renewed as well, and says no end.
	forever := ownServer(t, pair.Options{})
	session := webSession(t, forever)
	if status, next := renew(t, forever, session); status != http.StatusNoContent || currentDevice(t, forever, next).ExpiresAt != "" {
		t.Errorf("got %d", status)
	}
}

// The list says what each device is, from the User-Agent of the request that paired it, which one invited it, and
// which one asks.
func TestTheListOfTheDevicesSaysWhatEachIsAndWhoInvitedIt(t *testing.T) {
	server := ownServer(t, pair.Options{SessionTTL: time.Hour})
	gateway := pairAs(t, noRedirect, link(t, server), pair.GatewayAgent)
	phone := pairAs(t, noRedirect, linkOf(t, server, gateway), pair.PhoneAgent+"/1.2 (Pixel 9)")
	pairAs(t, noRedirect, link(t, server), "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0")
	pairAs(t, noRedirect, link(t, server), "Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.0 Mobile/15E148 Safari/604.1")
	pairAs(t, noRedirect, link(t, server), "Mozilla/5.0 (Windows NT 10.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36 Edg/140.0")
	pairAs(t, noRedirect, link(t, server), "curl/8.5.0")
	pairAs(t, noRedirect, link(t, server), pair.PhoneAgent+"/1.2")
	pairAs(t, noRedirect, link(t, server), "evil\tname"+strings.Repeat("x", 100))

	devices := listedDevices(t, server, phone)
	var got []string
	for _, device := range devices {
		got = append(got, device.Kind+" "+device.Name)
	}
	want := []string{
		"gateway ", "phone Pixel 9", "browser Firefox · Windows", "browser Safari · iPhone", "browser Edge · Windows",
		"other curl", "phone ", "other evilname" + strings.Repeat("x", 56),
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if !devices[1].Current || devices[0].Current || devices[1].InvitedBy != devices[0].ID || devices[0].InvitedBy != "" || devices[2].InvitedBy != "" {
		t.Errorf("who asks, and who invited whom: %+v", devices)
	}
	for _, device := range devices {
		if len(device.ID) < 12 || device.Address != "127.0.0.1" || device.PairedAt == "" || device.LastSeenAt == "" || device.ExpiresAt == "" {
			t.Errorf("got %+v", device)
		}
	}
	if status, _ := send(t, http.MethodPost, server.BaseURL()+"/api/devices", phone, "{}", ""); status != http.StatusMethodNotAllowed {
		t.Errorf("got %d", status)
	}
	if status, _ := webGet(t, server.BaseURL()+"/api/devices", ""); status != http.StatusUnauthorized {
		t.Errorf("got %d", status)
	}
}

// link makes a pairing link of the computer.
func link(t *testing.T, server *pair.Server) string {
	t.Helper()
	_, url, err := server.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	return url
}

// Revoking a device ends its session, those of the devices that it invited, directly or through others, and the links
// that they made; the others stay.
func TestRevokingADeviceRevokesTheDevicesThatItInvited(t *testing.T) {
	server := ownServer(t, pair.Options{})
	a := webSession(t, server)
	b := pairAs(t, noRedirect, linkOf(t, server, a), "")
	c := pairAs(t, noRedirect, linkOf(t, server, b), "")
	other := webSession(t, server)
	waiting := linkOf(t, server, c) // A link that was not used yet.
	// The device that is revoked is not the one that asks.
	idOfA := currentDevice(t, server, a).ID
	idOfB := currentDevice(t, server, b).ID
	idOfC := currentDevice(t, server, c).ID

	url := server.BaseURL() + "/api/devices/"
	if status, _ := send(t, http.MethodDelete, url+idOfB, other, "", "https://evil.example"); status != http.StatusForbidden {
		t.Errorf("from another site: %d", status)
	}
	if status, _ := send(t, http.MethodGet, url+idOfB, other, "", ""); status != http.StatusMethodNotAllowed {
		t.Errorf("got %d", status)
	}
	if status, _ := send(t, http.MethodDelete, url+idOfB, "", "", ""); status != http.StatusUnauthorized {
		t.Errorf("got %d", status)
	}
	if status, body := send(t, http.MethodDelete, url+"0000", other, "", ""); status != http.StatusNotFound || !strings.Contains(body, pair.CodeNoSuchDevice) {
		t.Errorf("an unknown device: %d %s", status, body)
	}
	status, body := send(t, http.MethodDelete, url+idOfB, other, "", "")
	var answer struct{ Revoked []string }
	if status != http.StatusOK {
		t.Fatalf("got %d: %s", status, body)
	}
	decodeJSON(t, body, &answer)
	want := []string{idOfB, idOfC}
	slices.Sort(want)
	if !slices.Equal(answer.Revoked, want) {
		t.Errorf("revoked %v, want %v", answer.Revoked, want)
	}
	for name, session := range map[string]string{"the device": b, "the one that it invited": c} {
		if status, _ := webGet(t, server.BaseURL()+"/api/devices", session); status != http.StatusUnauthorized {
			t.Errorf("%s is let in: %d", name, status)
		}
	}
	if status, _, cookies := connect(t, waiting); status != http.StatusForbidden || sessionOf(cookies) != "" {
		t.Errorf("a link of a revoked device pairs: %d", status)
	}
	if devices := listedDevices(t, server, a); len(devices) != 2 {
		t.Errorf("the others stay: %+v", devices)
	}
	// A device revokes itself, and what it invited.
	if status, body := send(t, http.MethodDelete, url+idOfA, a, "", ""); status != http.StatusOK {
		t.Fatalf("got %d: %s", status, body)
	}
	if status, _ := webGet(t, server.BaseURL()+"/api/devices", a); status != http.StatusUnauthorized {
		t.Errorf("got %d", status)
	}
}

// A device whose session ended stays on record while one that it invited lasts, so that revoking it, or the one that
// invited it, still revokes what it invited.
func TestRevokingReachesPastADeviceWhoseSessionEnded(t *testing.T) {
	const ttl = 1500 * time.Millisecond
	server := ownServer(t, pair.Options{SessionTTL: ttl})
	root := webSession(t, server)
	middle := pairAs(t, noRedirect, linkOf(t, server, root), "")
	idOfRoot := currentDevice(t, server, root).ID
	idOfMiddle := currentDevice(t, server, middle).ID
	time.Sleep(ttl - 400*time.Millisecond)
	last := pairAs(t, noRedirect, linkOf(t, server, middle), "")
	_, root = renew(t, server, root)
	time.Sleep(800 * time.Millisecond) // The middle one's session has ended, the others' not.
	devices := listedDevices(t, server, root)
	if len(devices) != 2 || devices[1].InvitedBy != idOfMiddle {
		t.Fatalf("a device whose session ended is listed no longer, and the one that it invited names it: %+v", devices)
	}
	if revoked := server.Revoke(idOfRoot); len(revoked) != 3 {
		t.Errorf("revoked %v", revoked)
	}
	if status, _ := webGet(t, server.BaseURL()+"/api/devices", last); status != http.StatusUnauthorized {
		t.Errorf("a device that was invited through one whose session ended is let in: %d", status)
	}
}

// eventStream opens the events of the server as the device of session, and returns a channel that is closed once the
// stream ends.
func eventStream(t *testing.T, server *pair.Server, session string) <-chan struct{} {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.BaseURL()+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	response, err := http.DefaultClient.Do(request) //nolint:bodyclose // Closed once the stream is read to its end.
	if err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(response.Body)
	if line, err := reader.ReadString('\n'); err != nil || !strings.HasPrefix(line, "event: hello") {
		t.Fatalf("got %d %q %v", response.StatusCode, line, err)
	}
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		defer func() { _ = response.Body.Close() }()
		_, _ = io.Copy(io.Discard, reader)
	}()
	return ended
}

// open fails the test where the stream has ended.
func open(t *testing.T, ended <-chan struct{}, when string) {
	t.Helper()
	select {
	case <-ended:
		t.Fatalf("the stream ended %s", when)
	default:
	}
}

// endsBy waits for the stream to end until the deadline.
func endsBy(t *testing.T, ended <-chan struct{}, deadline time.Time, what string) {
	t.Helper()
	select {
	case <-ended:
	case <-time.After(time.Until(deadline)):
		t.Fatalf("the stream did not end %s", what)
	}
}

// The events of a session end with it: when it expires, also where the device renewed it meanwhile, and the stream that
// the new session opens goes on.
func TestTheEventsEndWithTheirSession(t *testing.T) {
	const ttl = 2 * time.Second
	server := ownServer(t, pair.Options{SessionTTL: ttl})
	paired := time.Now()
	first := webSession(t, server)
	old := eventStream(t, server, first)
	time.Sleep(ttl / 2)
	_, second := renew(t, server, first)
	renewed := time.Now()
	fresh := eventStream(t, server, second)
	open(t, old, "when the session was renewed")
	endsBy(t, old, paired.Add(ttl+time.Second), "when its session expired")
	if time.Since(paired) < ttl {
		t.Error("the stream ended before its session did")
	}
	open(t, fresh, "while its session lasts")
	endsBy(t, fresh, renewed.Add(ttl+time.Second), "when the renewed session expired")
}

// A watch of a session says when it is over, for what goes on for it after the request was let in, such as the events
// that the gateway forwards: when its device is revoked, and when the clock passes its end, as it does while the
// computer sleeps. A watch that was stopped says nothing, and a session that is over is not watched.
func TestAWatchSaysWhenASessionIsOver(t *testing.T) {
	clock := &sleepingClock{}
	registry := pair.NewRegistry(pair.RegistryOptions{Cookie: "session", SessionTTL: time.Hour, Now: clock.now})
	paired := func() *http.Request {
		t.Helper()
		token, err := registry.NewLink("")
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, "/", nil)
		value, ok := registry.Redeem(token, request)
		if !ok {
			t.Fatal("the link pairs nothing")
		}
		request.AddCookie(&http.Cookie{Name: "session", Value: value, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		return request
	}
	watch := func(request *http.Request) (over chan struct{}, stop func()) {
		t.Helper()
		over = make(chan struct{})
		stop, ok := registry.Watch(request, 10*time.Millisecond, func() { close(over) })
		if !ok {
			t.Fatal("a session that lasts is not watched")
		}
		return over, stop
	}
	says := func(over chan struct{}, when string) {
		t.Helper()
		select {
		case <-over:
		case <-time.After(10 * time.Second):
			t.Fatalf("the watch says nothing %s", when)
		}
	}

	revoked, stopped, slept := paired(), paired(), paired()
	overRevoked, stopRevoked := watch(revoked)
	defer stopRevoked()
	overStopped, stopStopped := watch(stopped)
	stopStopped()
	overSlept, stopSlept := watch(slept)
	defer stopSlept()
	for _, request := range []*http.Request{revoked, stopped} {
		id, _ := registry.DeviceOf(request)
		registry.Revoke(id)
	}
	says(overRevoked, "when the device is revoked")
	select {
	case <-overStopped:
		t.Error("a watch that was stopped says that its session is over")
	case <-overSlept:
		t.Error("the watch of another device says that its session is over")
	case <-time.After(100 * time.Millisecond):
	}
	clock.sleep(2 * time.Hour)
	says(overSlept, "when the computer wakes past the end of the session")
	if _, ok := registry.Watch(slept, time.Second, func() {}); ok {
		t.Error("a session that is over is watched")
	}
}

// The events of a device that is revoked end at once, and so do those of the devices that it invited; the others go on.
func TestRevokingADeviceEndsItsEvents(t *testing.T) {
	server := ownServer(t, pair.Options{SessionTTL: time.Hour})
	a := webSession(t, server)
	b := pairAs(t, noRedirect, linkOf(t, server, a), "")
	c := webSession(t, server)
	ofA, ofB, ofC := eventStream(t, server, a), eventStream(t, server, b), eventStream(t, server, c)
	server.Revoke(currentDevice(t, server, a).ID)
	soon := time.Now().Add(5 * time.Second)
	endsBy(t, ofA, soon, "when its device was revoked")
	endsBy(t, ofB, soon, "when the device that invited its one was revoked")
	open(t, ofC, "of a device that was not revoked")
}

// A stream hears that the paired devices changed: a client shows the list anew.
func TestTheEventsSayThatTheDevicesChanged(t *testing.T) {
	server := ownServer(t, pair.Options{})
	session := webSession(t, server)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.BaseURL()+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	reader := bufio.NewReader(response.Body)
	waitFor := func(kind string) {
		t.Helper()
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				t.Fatalf("waiting for %s: %v", kind, err)
			}
			if strings.TrimSpace(line) == "event: "+kind {
				return
			}
		}
	}
	waitFor("hello")
	other := webSession(t, server)
	waitFor("web")
	server.Revoke(currentDevice(t, server, other).ID)
	waitFor("web")
}

// The devices of the server for other devices are those that the settings list: the links that a paired device makes
// there invite, those of the computer do not.
func TestTheHostListsAndRevokesTheDevicesOfOtherDevices(t *testing.T) {
	f := newHostWith(t, pair.HostOptions{Addresses: func() []string { return []string{"192.0.2.17"} }})
	if f.host.Devices() != nil || f.host.RevokeDevice("x") != nil {
		t.Error("there are no devices without a server")
	}
	port := testsupport.FreePort(t)
	f.set(func(s *settings.AppSettings) { s.WebRemote, s.WebPort = true, port })
	var told int
	stop := f.host.AddListener(func() { told++ })
	defer stop()
	client := noRedirectTLS()
	onLoopback := func(link string) string {
		t.Helper()
		_, token, found := strings.Cut(link, "/auth/connect/")
		if !found {
			t.Fatalf("got %q", link)
		}
		return loopback(port) + "/auth/connect/" + token
	}
	computer, err := f.host.RemoteLink("")
	if err != nil {
		t.Fatal(err)
	}
	gateway := pairAs(t, client, onLoopback(computer), pair.GatewayAgent)
	if told == 0 {
		t.Error("the settings are told that a device paired")
	}
	status, body := tlsRequest(t, http.MethodPost, loopback(port)+"/api/web/pairing", gateway, `{}`)
	if status != http.StatusOK {
		t.Fatalf("got %d: %s", status, body)
	}
	var made struct{ URL string }
	decodeJSON(t, body, &made)
	pairAs(t, client, onLoopback(made.URL), pair.PhoneAgent)
	devices := f.host.Devices()
	if len(devices) != 2 || devices[0].Kind != pair.DeviceGateway || devices[1].InvitedBy != devices[0].ID || devices[1].Kind != pair.DevicePhone {
		t.Fatalf("got %+v", devices)
	}
	before := told
	if revoked := f.host.RevokeDevice(devices[0].ID); len(revoked) != 2 || told == before {
		t.Errorf("revoked %v, told %d then %d", revoked, before, told)
	}
	if left := f.host.Devices(); len(left) != 0 {
		t.Errorf("got %+v", left)
	}
}

// loopback is the server for other devices on port, over the loopback interface.
func loopback(port int) string { return "https://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) }

// tlsRequest sends a request of a paired device to the server for other devices, on a connection of its own, as a
// client that did not keep one does.
func tlsRequest(t *testing.T, method, url, session, body string) (int, string) {
	t.Helper()
	client := tlsClient()
	defer client.CloseIdleConnections()
	request, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if session != "" {
		request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer func() { _ = response.Body.Close() }()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("%s %s: the answer was lost: %v", method, url, err)
	}
	return response.StatusCode, string(content)
}

// remoteHost is a host whose server for other devices runs on a free port, with a device paired with it.
func remoteHost(t *testing.T) (*hostFixture, int, string) {
	t.Helper()
	f := newHostWith(t, pair.HostOptions{Addresses: func() []string { return []string{"192.0.2.17"} }})
	port := testsupport.FreePort(t)
	f.set(func(s *settings.AppSettings) { s.WebRemote, s.WebPort = true, port })
	f.host.Start()
	return f, port, deviceOf(t, f, port)
}

// deviceOf pairs a device with the server for other devices of f on port.
func deviceOf(t *testing.T, f *hostFixture, port int) string {
	t.Helper()
	link, err := f.host.RemoteLink("")
	if err != nil {
		t.Fatal(err)
	}
	_, token, _ := strings.Cut(link, "/auth/connect/")
	return pairAs(t, noRedirectTLS(), loopback(port)+"/auth/connect/"+token, "")
}

// waitForStatus waits until the host says what condition asks of it.
func waitForStatus(t *testing.T, f *hostFixture, what string, condition func(pair.Status) bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !condition(f.host.Status()) {
		if time.Now().After(deadline) {
			t.Fatalf("waiting for %s: %v", what, f.host.Status())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A change of the settings of the application, on the computer or from a device, is said to the pages that are open,
// which show them.
func TestTheEventsSayThatTheSettingsChanged(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.BaseURL()+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	reader := bufio.NewReader(response.Body)
	waitFor := func(kind string) {
		t.Helper()
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				t.Fatalf("waiting for %s: %v", kind, err)
			}
			if strings.TrimSpace(line) == "event: "+kind {
				return
			}
		}
	}
	waitFor("hello")
	model.Workspace().Settings.Update(func(current settings.AppSettings) settings.AppSettings {
		current.Language = settings.LanguageSimplifiedChinese
		return current
	})
	waitFor("settings")
}
