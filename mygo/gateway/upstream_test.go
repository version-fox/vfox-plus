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

package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

func TestAPairingLinkIsTakenApartForWhatItMayBeUsedFor(t *testing.T) {
	good := map[string]struct{ base, token string }{
		"https://192.168.1.20:8369/auth/connect/0123456789abcdef0123456789abcdef": {"https://192.168.1.20:8369", "0123456789abcdef0123456789abcdef"},
		"  https://host.example:8369/auth/connect/abcdefgh12345678  \n":           {"https://host.example:8369", "abcdefgh12345678"},
		"https://[fe80::1]:8369/auth/connect/abcdefgh12345678":                    {"https://[fe80::1]:8369", "abcdefgh12345678"},
		"http://127.0.0.1:41233/auth/connect/abcdefgh12345678":                    {"http://127.0.0.1:41233", "abcdefgh12345678"},
		"http://localhost:41233/auth/connect/abcdefgh12345678":                    {"http://localhost:41233", "abcdefgh12345678"},
		"http://[::1]:41233/auth/connect/abcdefgh12345678":                        {"http://[::1]:41233", "abcdefgh12345678"},
		// Whatever follows the token is not the instance's address, and is dropped.
		"https://host:8369/auth/connect/abcdefgh12345678?x=1#fragment": {"https://host:8369", "abcdefgh12345678"},
	}
	for link, want := range good {
		base, token, err := parseLink(link)
		if err != nil || base.String() != want.base || token != want.token {
			t.Errorf("parseLink(%q) = %v, %q, %v; want %s, %q", link, base, token, err, want.base, want.token)
		}
	}
	bad := map[string]string{
		"":                                                      "not a pairing link",
		"hello":                                                 "not a pairing link",
		"https://":                                              "not a pairing link",
		"://x/auth/connect/abcdefgh12345678":                    "not a pairing link",
		"ftp://host/auth/connect/abcdefgh1234":                  "begins with https://",
		"file:///auth/connect/abcdefgh1234":                     "not a pairing link",
		"https://host/auth/connect/":                            "not a pairing link",
		"https://host/auth/connect/short":                       "not a pairing link",
		"https://host/auth/connect/ab/cdefghij":                 "not a pairing link",
		"https://host/auth/connect/..%2f..%2fx":                 "not a pairing link",
		"https://host/auth/connect/abcdefgh!!!":                 "not a pairing link",
		"https://host/elsewhere/abcdefgh12345":                  "not a pairing link",
		"https://host/api/token":                                "not a pairing link",
		"https://u:p@host/auth/connect/abcdefgh12345678":        "not a pairing link",
		"http://192.168.1.2:8369/auth/connect/abcdefgh12345678": "only on the loopback address",
		"http://host.example/auth/connect/abcdefgh12345678":     "only on the loopback address",
	}
	for link, reason := range bad {
		if base, _, err := parseLink(link); err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("parseLink(%q) = %v, %v; want an error with %q", link, base, err, reason)
		}
	}
}

func TestTheAddressInALinkHasTheFormOfAHostNameOrAnIPAddressAndAPort(t *testing.T) {
	path := "/auth/connect/abcdefgh12345678"
	for _, address := range []string{
		"https://192.168.1.20:8369", "https://localhost", "https://localhost:1", "https://host_name.example:65535", "https://vfox.example.com",
		"https://[::1]:8369", "https://[2001:db8::1]:8369", "https://[::ffff:192.168.1.5]:8369", "https://a-b.c-d.example:8369",
		"https://" + strings.Repeat("a", 63) + ".example:8369", "https://host.docker.internal:8369", "https://10.0.2.2:8369", "https://1e3.example",
	} {
		if base, _, err := parseLink(address + path); err != nil || base.String() != address {
			t.Errorf("parseLink(%q) = %v, %v; want the address to be taken as it is", address, base, err)
		}
	}
	bad := map[string]string{
		// Numbers that a resolver reads as an address of a form of its own, and the loopback with it: they are not names,
		// and not addresses.
		"https://127.1:8369":      "is not a host name or an IP address",
		"https://2130706433:8369": "is not a host name or an IP address",
		"https://0x7f.0.0.1:8369": "is not a host name or an IP address",
		"http://127.1:8369":       "is not a host name or an IP address",
		"http://2130706433":       "is not a host name or an IP address",
		"https://1.2.3:8369":      "is not a host name or an IP address",
		// What has the form of an address and is none.
		"https://999.1.1.1:8369":           "is not an IP address",
		"https://010.0.0.1:8369":           "is not an IP address",
		"https://1.2.3.4.5:8369":           "is not a host name or an IP address",
		"https://[::gg]:8369":              "not a pairing link",
		"https://[1:2:3:4:5:6:7:8:9]:8369": "not a pairing link",
		// A zone is of one computer's interface and means nothing to the gateway.
		"https://[fe80::1%25eth0]:8369": "not a pairing link",
		// A port is a number from 1 to 65535.
		"https://host:0":     "is not a port",
		"https://host:65536": "is not a port",
		"https://host:99999": "is not a port",
		"https://host:":      "not a pairing link",
		"https://host:80a":   "not a pairing link",
		// What a URL allows in a host and a host name does not have.
		"https://exa!mple.com:8369":                       "is not a host name or an IP address",
		"https://exa(mple.com":                            "is not a host name or an IP address",
		"https://a;b.example":                             "is not a host name or an IP address",
		"https://a,b.example":                             "is not a host name or an IP address",
		"https://a'b.example":                             "is not a host name or an IP address",
		"https://a*b.example":                             "is not a host name or an IP address",
		"https://a+b.example":                             "is not a host name or an IP address",
		"https://a=b.example":                             "is not a host name or an IP address",
		"https://münchen.example":                         "is not a host name or an IP address",
		"https://-host.example":                           "is not a host name or an IP address",
		"https://host-.example":                           "is not a host name or an IP address",
		"https://host..example":                           "is not a host name or an IP address",
		"https://.example":                                "is not a host name or an IP address",
		"https://host.example.":                           "is not a host name or an IP address",
		"https://" + strings.Repeat("a", 64) + ".example": "is not a host name or an IP address",
	}
	for address, reason := range bad {
		base, _, err := parseLink(address + path)
		if err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("parseLink(%q) = %v, %v; want an error with %q", address, base, err, reason)
		}
	}
}

func TestOnlyTheLoopbackIsTheLoopback(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost": true, "LOCALHOST": true, "127.0.0.1": true, "127.1.2.3": true, "::1": true, "[::1]": true,
		"192.168.1.2": false, "10.0.0.1": false, "example.com": false, "localhost.example.com": false, "": false, "0.0.0.0": false,
	} {
		if got := isLoopback(host); got != want {
			t.Errorf("isLoopback(%q) = %t, want %t", host, got, want)
		}
	}
}

func TestAMessageBeginsWithACapital(t *testing.T) {
	for in, want := range map[string]string{
		"cannot reach vfox+": "Cannot reach vfox+", "Already one": "Already one", "": "", "é ok": "É ok", "1 is a number": "1 is a number",
	} {
		if got := sentence(in); got != want {
			t.Errorf("sentence(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWhatAnInstanceAnswersToAPairingLinkThatIsNotAPairingIsSaid(t *testing.T) {
	cases := map[string]struct {
		answer http.HandlerFunc
		want   string
		is     error
	}{
		"a refusal": {func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", http.StatusForbidden) }, "", errRefused},
		"a page instead of no content": {func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("hello")) },
			"is not what an instance of vfox+ does", nil},
		"a redirect, even with a session": {func(w http.ResponseWriter, r *http.Request) {
			http.SetCookie(w, &http.Cookie{Name: instanceCookie, Value: "session", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
			http.Redirect(w, r, "/app", http.StatusSeeOther)
		}, "is not what an instance of vfox+ does", nil},
		"no content without a session": {func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) },
			"gave the gateway no session", nil},
		"no content with another cookie": {func(w http.ResponseWriter, r *http.Request) {
			http.SetCookie(w, &http.Cookie{Name: "other", Value: "x", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
			w.WriteHeader(http.StatusNoContent)
		}, "gave the gateway no session", nil},
		"no content with an empty session": {func(w http.ResponseWriter, r *http.Request) {
			http.SetCookie(w, &http.Cookie{Name: instanceCookie, Value: "", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
			w.WriteHeader(http.StatusNoContent)
		}, "gave the gateway no session", nil},
	}
	for name, c := range cases {
		fake := httptest.NewServer(c.answer)
		up := newUpstream(mustURL(t, fake.URL), nil, nil)
		session, err := up.pairWith(context.Background(), "abcdefgh12345678")
		fake.Close()
		switch {
		case session != "":
			t.Errorf("%s: the gateway took a session: %q", name, session)
		case c.is != nil && !errors.Is(err, c.is):
			t.Errorf("%s: %v, want %v", name, err, c.is)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: %v, want it to say %q", name, err, c.want)
		}
	}
}

// The gateway pairs with an instance by the request that pairs, a POST of its link: an instance answers a GET with a page
// about the link, which uses nothing up and gives no session. The instance then lists the gateway, and nothing else, and
// the link is used up.
func TestTheGatewayPairsWithAnInstanceByAPostOfItsLink(t *testing.T) {
	instance := startInstance(t)
	base, token, err := parseLink(instance.link())
	if err != nil {
		t.Fatal(err)
	}
	up := newUpstream(base, nil, nil)
	t.Cleanup(func() { up.end(errForgotten) })
	session, err := up.pairWith(t.Context(), token)
	if err != nil || session == "" {
		t.Fatalf("pairWith = %q, %v, want a session", session, err)
	}
	if devices := instance.server.Devices(); len(devices) != 1 || devices[0].Kind != pair.DeviceGateway {
		t.Errorf("the instance lists %+v, want the gateway alone", devices)
	}
	if _, err := up.pairWith(t.Context(), token); !errors.Is(err, errRefused) {
		t.Errorf("the link a second time: %v, want it refused", err)
	}
}

func TestAPairingLinkIsNotFollowedWhereTheInstanceSendsIt(t *testing.T) {
	// An instance answers a link with its cookie and no content. A redirect is not that answer, and it is not
	// followed either: following it would go where the instance says, which is of no use and, for an address that
	// is not an instance, a way to make the gateway ask for pages. So the pairing is refused, and nothing is asked
	// of the address that the redirect names.
	visited := make(chan string, 4)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { visited <- r.URL.Path }))
	defer target.Close()
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: instanceCookie, Value: "session", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		http.Redirect(w, r, target.URL+"/elsewhere", http.StatusSeeOther)
	}))
	defer fake.Close()
	session, err := newUpstream(mustURL(t, fake.URL), nil, nil).pairWith(context.Background(), "abcdefgh12345678")
	if err == nil || session != "" {
		t.Fatalf("pairWith = %q, %v, want the redirect refused", session, err)
	}
	select {
	case path := <-visited:
		t.Errorf("the gateway followed the redirect to %s", path)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestAnInstanceThatDoesNotAnswerInTimeIsGivenUpOn(t *testing.T) {
	held := make(chan struct{})
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-held }))
	defer fake.Close()
	defer close(held)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := newUpstream(mustURL(t, fake.URL), nil, nil).pairWith(ctx, "abcdefgh12345678"); err == nil || !strings.Contains(err.Error(), "cannot reach vfox+") {
		t.Errorf("pairWith = %v, want the instance to be unreachable", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Error("the gateway waited for an instance that does not answer")
	}
}

// The links of the browsers are those of the record of the devices that the servers of the application keep, whose tests
// see that the links that expired are swept when a new one is made (TestNewTokenSweepsExpired): here, that the links of the
// gateway expire with its lifetimes, and that each pairs once.
func TestTheTokensThatExpiredAreSweptWhenANewOneIsMade(t *testing.T) {
	moment := newClock()
	b := newBrowsers(newID(), moment.now)
	request := httptest.NewRequest(http.MethodGet, pairingPath, nil)
	for range 5 {
		if _, err := b.NewLink(""); err != nil {
			t.Fatal(err)
		}
	}
	if b.Links() != 5 {
		t.Fatalf("%d links, want 5", b.Links())
	}
	moment.advance(DefaultTokenTTL + time.Second)
	fresh, err := b.NewLink("")
	if err != nil {
		t.Fatal(err)
	}
	if b.Links() != 1 {
		t.Errorf("%d links work after the others expired, want only the new one", b.Links())
	}
	if _, ok := b.Redeem(fresh, request); !ok {
		t.Error("the new link does not pair")
	}
	if _, ok := b.Redeem(fresh, request); ok {
		t.Error("a link paired twice")
	}
	if _, ok := b.Redeem("", request); ok {
		t.Error("no link paired")
	}
	if _, ok := b.Redeem("never-made", request); ok {
		t.Error("a link that was never made paired")
	}
}

func TestATokenIsLongAndDifferentEachTime(t *testing.T) {
	b := newBrowsers(newID(), nil)
	request := httptest.NewRequest(http.MethodGet, pairingPath, nil)
	seen := map[string]bool{}
	for range 200 {
		token, err := b.NewLink("")
		if err != nil {
			t.Fatal(err)
		}
		if len(token) < 20 || seen[token] {
			t.Fatalf("token %q is short or was made before", token)
		}
		seen[token] = true
		// A link is used as soon as it is made, as a pairing does; the open links stay under their cap.
		session, ok := b.Redeem(token, request)
		if !ok || len(session) < 20 || seen[session] {
			t.Fatalf("the session %q of a link is short, or is a link", session)
		}
	}
}

// Open links are capped: a link that is made and never used would otherwise keep the list growing.
func TestTooManyOpenLinksAreRefused(t *testing.T) {
	b := newBrowsers(newID(), nil)
	for range 64 {
		if _, err := b.NewLink(""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := b.NewLink(""); err == nil {
		t.Error("a link beyond the open ones was made")
	}
}

func TestWhatTheGatewayRemembersSurvivesAndABadDirectoryIsNoFailureOfTheGateway(t *testing.T) {
	dir := t.TempDir()
	want := saved{Upstream: "https://host:8369", Certificate: []byte{0x30, 0x82, 0x01}, Session: "secret", RenewedAt: time.Unix(1_700_000_000, 0).UTC()}
	if err := saveState(dir, want); err != nil {
		t.Fatal(err)
	}
	if got := loadState(dir); !reflect.DeepEqual(got, want) {
		t.Errorf("loadState = %+v, want %+v", got, want)
	}
	if got := loadState(filepath.Join(dir, "none")); !reflect.DeepEqual(got, saved{}) {
		t.Errorf("a directory that is not there: %+v", got)
	}

	// A directory that cannot be written is a gateway that does not remember, and works.
	file := filepath.Join(dir, "a-file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := saveState(filepath.Join(file, "inside"), want); err == nil {
		t.Error("a state was saved in a place that is a file")
	}
	instance := startFakeInstance(t)
	g, server := serveGateway(t, Options{Dir: filepath.Join(file, "inside")})
	b := pairedBrowser(t, g, server)
	pairGateway(t, b, instance.link())
	if status, _ := b.get("/api/echo"); status != http.StatusOK {
		t.Errorf("a gateway that cannot remember does not serve: %d", status)
	}
}

// A GET of another site makes no link: a page that a browser loads from another site, with an image or a script, could
// otherwise fill the open links, which are capped.
func TestATokenIsNotMadeForAnotherSite(t *testing.T) {
	g, server := serveGateway(t, Options{})
	b := pairedBrowser(t, g, server)
	before := g.browsers.Links()
	for _, site := range []string{"cross-site", "same-site"} {
		response := b.send(http.MethodGet, "/api/token", nil, map[string]string{"Sec-Fetch-Site": site})
		if response.StatusCode != http.StatusForbidden {
			t.Errorf("a GET from a %s page answers %d, want 403", site, response.StatusCode)
		}
	}
	if response := b.send(http.MethodGet, "/api/token", nil, map[string]string{"Origin": "https://evil.example"}); response.StatusCode != http.StatusForbidden {
		t.Errorf("a GET with another origin answers %d, want 403", response.StatusCode)
	}
	if got := g.browsers.Links(); got != before {
		t.Errorf("refused requests made %d links", got-before)
	}
	if response := b.send(http.MethodGet, "/api/token", nil, map[string]string{"Sec-Fetch-Site": "same-origin"}); response.StatusCode != http.StatusOK {
		t.Errorf("the page of the gateway gets %d, want 200", response.StatusCode)
	}
}
