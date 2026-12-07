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
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
)

// serveTLSGateway serves a gateway over HTTPS, as the program does, so that a browser keeps its Secure cookie.
func serveTLSGateway(t *testing.T, dir string) (*Gateway, *httptest.Server) {
	t.Helper()
	g, err := New(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(g.Handler())
	t.Cleanup(server.Close)
	return g, server
}

// pageOf is the page that the gateway at base shows the browser of client: what data-page of its body says.
func pageOf(t *testing.T, client *http.Client, base string) string {
	t.Helper()
	response, err := client.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	_, page, found := strings.Cut(string(body), `data-page="`)
	if !found {
		t.Fatalf("the page of %s has no data-page: %.300s", base, body)
	}
	page, _, _ = strings.Cut(page, `"`)
	return page
}

// Two gateways on one host, each on a port of its own, keep the browsers that are paired with them apart: a browser keeps
// its cookies by host and not by port, and sends both gateways the cookies of both, so a cookie of one name for both would
// have a browser that pairs with the second lose the first.
func TestTwoGatewaysOnOneHostKeepTheirBrowsersApart(t *testing.T) {
	first, firstServer := serveTLSGateway(t, t.TempDir())
	second, secondServer := serveTLSGateway(t, t.TempDir())
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	// One browser, which trusts the certificate of the tests that both serve with, and keeps its cookies by host.
	browser := firstServer.Client()
	browser.Jar = jar
	for _, pairing := range []struct {
		g      *Gateway
		server *httptest.Server
	}{{first, firstServer}, {second, secondServer}} {
		response, err := browser.Get(pairing.server.URL + pairingPath + pairing.g.NewToken())
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
	}
	for name, server := range map[string]*httptest.Server{"the first gateway": firstServer, "the second gateway": secondServer} {
		if page := pageOf(t, browser, server.URL); page != pageHome {
			t.Errorf("%s shows the browser that paired with both gateways the page %q, want %q: it is not paired with it", name, page, pageHome)
		}
	}
}

// A gateway of a version that remembered no ID keeps the instance that it is paired with, and its session there, when it
// is started again: it gets an ID, and remembers it with the rest.
func TestAGatewayThatRemembersNoIDStaysPairedAndGetsOne(t *testing.T) {
	instance := startFakeInstance(t)
	dir := t.TempDir()
	g, server := serveGateway(t, Options{Dir: dir})
	pairGateway(t, pairedBrowser(t, g, server), instance.link())
	before := loadState(dir)
	before.ID = ""
	if err := saveState(dir, before); err != nil {
		t.Fatal(err)
	}

	again, err := New(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if status := again.Status(); !status.Connected || status.Address != before.Upstream[len("http://"):] {
		t.Errorf("the gateway that was started again: %+v, want it paired with %s still", status, before.Upstream)
	}
	after := loadState(dir)
	if !idPattern.MatchString(after.ID) || after.ID != again.id {
		t.Errorf("the gateway remembers the ID %q, and has %q", after.ID, again.id)
	}
	if after.Upstream != before.Upstream || after.Session != before.Session || !after.RenewedAt.Equal(before.RenewedAt) {
		t.Errorf("what the gateway remembers of the instance changed: %+v, then %+v", before, after)
	}
}

// The name of the cookie of a gateway stays what it is when the gateway is started again, with what it remembers: a browser
// that has the cookie of a gateway, and the next cookie of the same gateway, does not hold two of them.
func TestTheCookieOfAGatewayKeepsItsNameAcrossARestart(t *testing.T) {
	dir := t.TempDir()
	g, server := serveTLSGateway(t, dir)
	client := server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Get(server.URL + pairingPath + g.NewToken())
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	var name string
	for _, cookie := range response.Cookies() {
		if strings.HasPrefix(cookie.Name, cookiePrefix) {
			name = cookie.Name
		}
	}
	if name == "" || name == cookiePrefix || name == languageCookie {
		t.Fatalf("the cookie of a paired browser is %q, want one whose name is that of the gateway", name)
	}
	again, err := New(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if again.cookieName() != name {
		t.Errorf("the gateway that was started again names its cookie %q, want %q", again.cookieName(), name)
	}
	if other, _ := serveTLSGateway(t, t.TempDir()); other.cookieName() == name {
		t.Errorf("two gateways with directories of their own name their cookies alike: %q", name)
	}
}
