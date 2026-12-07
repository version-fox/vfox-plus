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

package remote

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// forgetAgent has the requests say the product alone, as in a process whose app has not
// said more, and again once the test is done.
func forgetAgent(t *testing.T) {
	t.Helper()
	userAgent.Store(nil)
	t.Cleanup(func() { userAgent.Store(nil) })
}

// roundTripFunc is a transport that is a function.
type roundTripFunc func(*http.Request) (*http.Response, error)

// RoundTrip implements http.RoundTripper.
func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

// The computer lists a paired device by the product that its User-Agent names, and the
// phone must name the one that the server knows.
func TestTheProductIsTheOneThatTheComputerListsAPhoneBy(t *testing.T) {
	if Product != pair.PhoneAgent {
		t.Errorf("the phone names itself %q, and the computer lists %q as a phone", Product, pair.PhoneAgent)
	}
}

func TestUserAgentNamesTheProductTheVersionAndTheModel(t *testing.T) {
	long := strings.Repeat("x", 63) + " yz"
	for _, tc := range []struct{ name, version, model, want string }{
		{"a phone", "0.1.0", "Pixel 9", "vfox-plus-phone/0.1.0 (Pixel 9)"},
		{"the code of a model", "1.2.3", "SM-S921B", "vfox-plus-phone/1.2.3 (SM-S921B)"},
		{"a model with a slash", "0.1.0", "Nexus 5X/Bullhead", "vfox-plus-phone/0.1.0 (Nexus 5X/Bullhead)"},
		{"no model", "0.1.0", "", "vfox-plus-phone/0.1.0"},
		{"a model of blanks", "0.1.0", " \t ", "vfox-plus-phone/0.1.0"},
		{"a model with blanks around it", "0.1.0", "  Pixel 9  ", "vfox-plus-phone/0.1.0 (Pixel 9)"},
		{"no version", "", "Pixel 9", "vfox-plus-phone/dev (Pixel 9)"},
		{"neither", "", "", "vfox-plus-phone/dev"},
		{"a pre-release", "0.2.0-rc.1+build5", "", "vfox-plus-phone/0.2.0-rc.1+build5"},
		{"a version with a space and a slash", "1.0 beta/2", "", "vfox-plus-phone/1.0beta2"},
		{"a version that has nothing of one", " / ", "", "vfox-plus-phone/dev"},
		{"the parentheses of a model", "0.1.0", "Pixel (9)", "vfox-plus-phone/0.1.0 (Pixel 9)"},
		{"a model that would end its comment early", "0.1.0", "Pixel 9) evil (", "vfox-plus-phone/0.1.0 (Pixel 9 evil)"},
		{"the end of a line in a model", "0.1.0", "Pixel\r\nInjected: 1", "vfox-plus-phone/0.1.0 (PixelInjected: 1)"},
		{"a control character in a model", "0.1.0", "Pixel\x00 9", "vfox-plus-phone/0.1.0 (Pixel 9)"},
		{"a model that is not Latin", "0.1.0", "小米 14", "vfox-plus-phone/0.1.0 (小米 14)"},
		{"a model that is too long, cut where it ends a word", "0.1.0", long, "vfox-plus-phone/0.1.0 (" + strings.Repeat("x", 63) + ")"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := UserAgent(tc.version, tc.model); got != tc.want {
				t.Errorf("UserAgent(%q, %q) = %q, want %q", tc.version, tc.model, got, tc.want)
			}
		})
	}
	if got := UserAgent("0.1.0", strings.Repeat("é", 200)); got != "vfox-plus-phone/0.1.0 ("+strings.Repeat("é", maxModel)+")" {
		t.Errorf("a model of 200 characters is %q, want the first %d", got, maxModel)
	}
}

// seenRequest is what a stub of the computer saw of one request.
type seenRequest struct {
	method, path, contentType, agent string
}

// agentStub is a plain HTTP server of the loopback interface that answers what the phone asks of
// it, and keeps what it saw of each request.
type agentStub struct {
	mu   sync.Mutex
	seen []seenRequest
}

// newAgentStub starts the stub and returns it with a client of it that has no session.
func newAgentStub(t *testing.T) (*agentStub, *Client) {
	t.Helper()
	stub := &agentStub{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stub.mu.Lock()
		stub.seen = append(stub.seen, seenRequest{r.Method, r.URL.Path, r.Header.Get("Content-Type"), r.UserAgent()})
		stub.mu.Unlock()
		switch {
		case strings.HasPrefix(r.URL.Path, "/auth/connect/") && r.Method != http.MethodPost:
			// Only a POST pairs, as on the computer: anything else is a page about the link.
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, "<!doctype html><title>Pairing link of vfox+</title>")
		case strings.HasPrefix(r.URL.Path, "/auth/connect/"):
			http.SetCookie(w, &http.Cookie{
				Name: sessionCookie, Value: "a-session", Path: "/",
				Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
			})
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/events":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "event: hello\ndata: {}\n\n")
		default:
			_, _ = io.Copy(io.Discard, r.Body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, "{}")
		}
	}))
	t.Cleanup(server.Close)
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client, err := New(base, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	return stub, client
}

// requests returns what the stub saw so far.
func (a *agentStub) requests() []seenRequest {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]seenRequest(nil), a.seen...)
}

// Whatever makes a request of the computer names the phone in it: the link that pairs, a
// call of each method, a call in an environment, the form that sends a file, and the
// stream of events.
func TestEveryRequestOfAClientNamesThePhone(t *testing.T) {
	forgetAgent(t)
	SetUserAgent("0.1.0", "Pixel 9")
	const want = "vfox-plus-phone/0.1.0 (Pixel 9)"
	stub, client := newAgentStub(t)
	ctx := t.Context()

	if _, err := client.Pair(ctx, "0123456789abcdef"); err != nil {
		t.Fatalf("Pair: %v", err)
	}
	if _, err := client.Settings(ctx); err != nil {
		t.Fatalf("Settings: %v", err)
	}
	if _, err := client.AddPlugin(ctx, "https://example.test/plugin.zip", ""); err != nil {
		t.Fatalf("AddPlugin: %v", err)
	}
	if _, err := client.UploadPlugin(ctx, "plugin.zip", strings.NewReader("zip"), 3, ""); err != nil {
		t.Fatalf("UploadPlugin: %v", err)
	}
	if err := client.PutConfig(ctx, "proxy.url", "http://proxy.example:8080"); err != nil {
		t.Fatalf("PutConfig: %v", err)
	}
	if err := client.DeleteConfig(ctx, "proxy.url"); err != nil {
		t.Fatalf("DeleteConfig: %v", err)
	}
	if _, err := client.In("wsl:Ubuntu").Inventory(ctx); err != nil {
		t.Fatalf("Inventory of an environment: %v", err)
	}
	if err := client.Events(ctx, nil); err != nil {
		t.Fatalf("Events: %v", err)
	}

	got := stub.requests()
	var kinds []string
	for _, r := range got {
		kinds = append(kinds, r.method+" "+r.path)
		if r.agent != want {
			t.Errorf("%s %s said it was %q, want %q", r.method, r.path, r.agent, want)
		}
	}
	for _, kind := range []string{
		"POST /auth/connect/0123456789abcdef", "GET /api/settings", "POST /api/plugins", "PUT /api/config",
		"DELETE /api/config", "GET /api/events",
	} {
		if !slices.Contains(kinds, kind) {
			t.Errorf("the stub did not see %s: it saw %v", kind, kinds)
		}
	}
	var jsonPosts, formPosts int
	for _, r := range got {
		switch {
		case r.method == http.MethodPost && r.path == "/api/plugins" && strings.HasPrefix(r.contentType, "application/json"):
			jsonPosts++
		case r.method == http.MethodPost && r.path == "/api/plugins" && strings.HasPrefix(r.contentType, "multipart/form-data"):
			formPosts++
		}
	}
	if jsonPosts != 1 || formPosts != 1 {
		t.Errorf("the stub saw %d posts of JSON and %d of a form, want one of each: %v", jsonPosts, formPosts, kinds)
	}
	if len(got) < 8 {
		t.Errorf("the stub saw %d requests, want the 8 that were made: %v", len(got), kinds)
	}
}

// The app makes its clients before it knows the model of the phone, and says it once it
// does: a client that is made earlier uses it from its next request on. Until then the
// requests name the product, and never Go's own.
func TestTheUserAgentIsReadAtEachRequest(t *testing.T) {
	forgetAgent(t)
	stub, client := newAgentStub(t)
	ctx := t.Context()
	if _, err := client.Settings(ctx); err != nil {
		t.Fatal(err)
	}
	SetUserAgent("0.2.0", "Pixel 9")
	if _, err := client.Settings(ctx); err != nil {
		t.Fatal(err)
	}
	SetUserAgent("0.3.0", "")
	if err := client.Events(ctx, nil); err != nil {
		t.Fatal(err)
	}
	var agents []string
	for _, r := range stub.requests() {
		agents = append(agents, r.agent)
	}
	want := []string{"vfox-plus-phone/dev", "vfox-plus-phone/0.2.0 (Pixel 9)", "vfox-plus-phone/0.3.0"}
	if strings.Join(agents, "|") != strings.Join(want, "|") {
		t.Errorf("the requests said %q, want %q", agents, want)
	}
}

// A transport must not change the request that it is given, which the caller may reuse; and
// the User-Agent of the phone replaces any other.
func TestTheTransportLeavesTheRequestItIsGiven(t *testing.T) {
	forgetAgent(t)
	SetUserAgent("0.1.0", "")
	var sent string
	transport := agentTransport{next: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		sent = r.Header.Get("User-Agent")
		return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody, Request: r}, nil
	})}
	for _, own := range []string{"", "Go-http-client/1.1"} {
		made, err := http.NewRequest(http.MethodGet, "http://127.0.0.1/api/settings", nil)
		if err != nil {
			t.Fatal(err)
		}
		if own != "" {
			made.Header.Set("User-Agent", own)
		}
		response, err := transport.RoundTrip(made)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if sent != "vfox-plus-phone/0.1.0" {
			t.Errorf("a request that said %q went out as %q", own, sent)
		}
		if got := made.Header.Get("User-Agent"); got != own {
			t.Errorf("the request that was given now says %q, it said %q", got, own)
		}
	}
}

// The wrapper hides the transport that has the idle connections, and a stream that went silent
// closes them (see Events): they are closed through it.
func TestIdleConnectionsAreClosedThroughTheTransport(t *testing.T) {
	var (
		mu     sync.Mutex
		closed int
	)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "{}")
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			mu.Lock()
			closed++
			mu.Unlock()
		}
	}
	server.Start()
	t.Cleanup(server.Close)
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client, err := New(base, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Settings(t.Context()); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	before := closed
	mu.Unlock()
	if before != 0 {
		t.Fatalf("the connection was closed after the call, so there is none to keep: %d", before)
	}
	client.streamer.CloseIdleConnections()
	deadline := time.Now().Add(3 * time.Second)
	for {
		mu.Lock()
		now := closed
		mu.Unlock()
		if now == 1 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the idle connection was not closed: %d closed", now)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// The computer lists the phone that paired as a phone, named by its model, which a request
// that says nothing of itself would not have it do: it would be listed as another device.
func TestTheComputerListsAPairedPhoneAsAPhone(t *testing.T) {
	for _, tc := range []struct {
		name     string
		say      bool
		version  string
		model    string
		wantName string
	}{
		{name: "with its model", say: true, version: "0.1.0", model: "Pixel 9", wantName: "Pixel 9"},
		{name: "without a model", say: true, version: "0.1.0"},
		{name: "before the app has said more", say: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			forgetAgent(t)
			if tc.say {
				SetUserAgent(tc.version, tc.model)
			}
			s := startServer(t)
			_, link, err := s.server.NewToken()
			if err != nil {
				t.Fatal(err)
			}
			client, err := New(s.base, s.certificate, "")
			if err != nil {
				t.Fatal(err)
			}
			session, err := client.Pair(t.Context(), tokenOf(link))
			if err != nil {
				t.Fatalf("Pair: %v", err)
			}
			paired, _ := s.client(t, session)
			answer, err := paired.call(t.Context(), http.MethodGet, "/api/devices", nil, nil)
			if err != nil {
				t.Fatalf("the list of devices: %v", err)
			}
			var list struct {
				Devices []struct {
					Kind    string `json:"kind"`
					Name    string `json:"name"`
					Current bool   `json:"current"`
				} `json:"devices"`
			}
			if err := json.Unmarshal(answer, &list); err != nil {
				t.Fatalf("the list of devices %s: %v", answer, err)
			}
			for _, device := range list.Devices {
				if !device.Current {
					continue
				}
				if device.Kind != "phone" || device.Name != tc.wantName {
					t.Errorf("the computer lists the phone as kind %q named %q, want a phone named %q", device.Kind, device.Name, tc.wantName)
				}
				return
			}
			t.Errorf("the phone is not in the list of devices: %s", answer)
		})
	}
}
