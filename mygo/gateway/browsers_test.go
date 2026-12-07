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
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The User-Agent of two browsers, which the list names them by.
const (
	firefox = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0"
	safari  = "Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.0 Mobile/15E148 Safari/604.1"
)

// browserAs is a browser whose User-Agent is agent, paired by the link at path, which the gateway or a paired browser made.
func browserAs(t *testing.T, g *Gateway, base, path, agent string) *browser {
	t.Helper()
	b := &browser{t: t, base: base, cookie: g.cookieName()}
	response := b.send(http.MethodGet, path, nil, map[string]string{"User-Agent": agent})
	for _, cookie := range response.Cookies() {
		if cookie.Name == b.cookie {
			b.session = cookie.Value
		}
	}
	if b.session == "" {
		t.Fatalf("pairing a browser by %s answered %d without a session", path, response.StatusCode)
	}
	return b
}

// inviteFrom is the path of the link that the browser b makes for another one (Pair another browser).
func inviteFrom(t *testing.T, b *browser) string {
	t.Helper()
	_, page := b.post("/gateway/invite", url.Values{})
	link := regexp.MustCompile(`<code class="link">(.*?)</code>`).FindStringSubmatch(page)
	if link == nil {
		t.Fatalf("the page has no link: %.400s", page)
	}
	_, path, found := strings.Cut(link[1], pairingPath)
	if !found {
		t.Fatalf("the link %q is no pairing link", link[1])
	}
	return pairingPath + path
}

// idOf is the ID of the browser that the gateway names name, with the browser that asks the page.
func idOf(t *testing.T, g *Gateway, name string) string {
	t.Helper()
	for _, device := range g.browsers.Devices() {
		if device.Name == name {
			return device.ID
		}
	}
	t.Fatalf("no browser is named %q: %+v", name, g.browsers.Devices())
	return ""
}

// pagedAsPaired says whether the page of the gateway that the browser gets is the page of a paired browser.
func pagedAsPaired(b *browser) bool {
	_, body := b.get("/")
	return strings.Contains(body, `data-page="home"`)
}

// The page of a paired browser lists the browsers that are paired with the gateway: by name, from where, and since when, the
// one that asks marked as this browser, with Sign out, and each other with Revoke.
func TestThePageOfAPairedBrowserListsThePairedBrowsers(t *testing.T) {
	moment := newClock()
	g, server := serveGateway(t, Options{clock: moment.now})
	first := browserAs(t, g, server.URL, pairingPath+g.NewToken(), firefox)
	moment.advance(2 * time.Hour)
	second := browserAs(t, g, server.URL, inviteFrom(t, first), safari)
	moment.advance(3 * time.Minute)
	_, _ = second.get("/")

	_, page := first.get("/")
	firstID, secondID := idOf(t, g, "Firefox · Windows"), idOf(t, g, "Safari · iPhone")
	for _, want := range []string{
		"Paired browsers", "Firefox · Windows", "Safari · iPhone", "This browser",
		"Paired 2 hours ago · last seen just now", "Paired 3 minutes ago · last seen just now", "From 127.0.0.1",
		`<form method="post" action="/gateway/revoke"><input type="hidden" name="id" value="` + firstID + `"><button class="btn outline" type="submit">Sign out</button></form>`,
		`<form method="post" action="/gateway/revoke"><input type="hidden" name="id" value="` + secondID + `"><button class="btn warn" type="submit">Revoke</button></form>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page of the first browser lacks %q: %s", want, page)
		}
	}
	if strings.Index(page, "Firefox · Windows") > strings.Index(page, "Safari · iPhone") {
		t.Error("the browser that paired first is not listed first")
	}
	// In Chinese, the times are said in Chinese.
	_, chinese := first.getWith("/?lang=zh", nil)
	for _, want := range []string{"已配对的浏览器", "此浏览器", "配对于 2 小时前 · 最近活动 刚刚", "退出登录", "撤销"} {
		if !strings.Contains(chinese, want) {
			t.Errorf("the page in Chinese lacks %q", want)
		}
	}
}

// Revoking a browser ends its session at once, and those of the browsers that were paired with a link that it made, and of
// the links that it made; the others stay. A person who shared a link by mistake, or lost a laptop, does it without
// stopping the gateway for everybody.
func TestRevokingABrowserEndsItsSessionAndThoseOfTheBrowsersThatItInvited(t *testing.T) {
	g, server := serveGateway(t, Options{})
	keeper := browserAs(t, g, server.URL, pairingPath+g.NewToken(), firefox)
	lost := browserAs(t, g, server.URL, pairingPath+g.NewToken(), safari)
	invited := browserAs(t, g, server.URL, inviteFrom(t, lost), "Mozilla/5.0 (X11; Linux x86_64) Chrome/140.0 Safari/537.36")
	waiting := inviteFrom(t, lost)

	response, body := keeper.post("/gateway/revoke", url.Values{"id": {idOf(t, g, "Safari · iPhone")}})
	if response.StatusCode != http.StatusSeeOther || response.Header.Get("Location") != "/" {
		t.Fatalf("revoking answered %d to %q: %.300s", response.StatusCode, response.Header.Get("Location"), body)
	}
	for _, c := range response.Cookies() {
		if c.Name == keeper.cookie {
			t.Errorf("revoking another browser touched the cookie of the browser that asked: %+v", c)
		}
	}
	for name, b := range map[string]*browser{"the browser that was revoked": lost, "the browser that it invited": invited} {
		if pagedAsPaired(b) {
			t.Errorf("%s is paired still", name)
		}
		if status, _ := b.get("/api/token"); status != http.StatusUnauthorized {
			t.Errorf("%s asks for a link: %d, want 401", name, status)
		}
	}
	if status, _ := unpaired(t, server).get(waiting); status != http.StatusForbidden {
		t.Errorf("a link that the revoked browser made pairs: %d, want 403", status)
	}
	if !pagedAsPaired(keeper) {
		t.Error("the browser that revoked another lost its own session")
	}
	if devices := g.browsers.Devices(); len(devices) != 1 || devices[0].Name != "Firefox · Windows" {
		t.Errorf("the browsers that are paired: %+v", devices)
	}
}

// Signing out ends the session of the browser that asks, and takes its cookie away: it is a browser that is not paired, and
// needs a new link.
func TestSigningOutEndsTheSessionOfThisBrowser(t *testing.T) {
	g, server := serveGateway(t, Options{})
	b := browserAs(t, g, server.URL, pairingPath+g.NewToken(), firefox)
	other := browserAs(t, g, server.URL, pairingPath+g.NewToken(), safari)
	response, body := b.post("/gateway/revoke", url.Values{"id": {idOf(t, g, "Firefox · Windows")}})
	if response.StatusCode != http.StatusSeeOther || response.Header.Get("Location") != "/" {
		t.Fatalf("signing out answered %d to %q: %.300s", response.StatusCode, response.Header.Get("Location"), body)
	}
	var cleared *http.Cookie
	for _, c := range response.Cookies() {
		if c.Name == b.cookie {
			cleared = c
		}
	}
	if cleared == nil || cleared.Value != "" || cleared.MaxAge >= 0 || !cleared.Secure || !cleared.HttpOnly || cleared.Path != "/" {
		t.Errorf("the cookie of the browser that signed out: %+v, want it taken away", cleared)
	}
	if pagedAsPaired(b) {
		t.Error("the browser that signed out is paired still")
	}
	if !pagedAsPaired(other) {
		t.Error("signing out ended the session of another browser")
	}
}

// Revoking is a form of the page: a browser that is not paired, a page of another site and a method that is not POST are
// refused as the other forms are, and an ID that no browser has revokes nothing.
func TestRevokingIsAFormOfThePageOfAPairedBrowser(t *testing.T) {
	g, server := serveGateway(t, Options{})
	b := browserAs(t, g, server.URL, pairingPath+g.NewToken(), firefox)
	id := idOf(t, g, "Firefox · Windows")

	if response, _ := unpaired(t, server).post("/gateway/revoke", url.Values{"id": {id}}); response.StatusCode != http.StatusUnauthorized {
		t.Errorf("a browser that is not paired: %d, want 401", response.StatusCode)
	}
	response := b.send(http.MethodPost, "/gateway/revoke", strings.NewReader(url.Values{"id": {id}}.Encode()), map[string]string{
		"Content-Type": "application/x-www-form-urlencoded", "Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site",
	})
	if response.StatusCode != http.StatusForbidden {
		t.Errorf("a form of another site: %d, want 403", response.StatusCode)
	}
	if get := b.send(http.MethodGet, "/gateway/revoke", nil, nil); get.StatusCode != http.StatusMethodNotAllowed || get.Header.Get("Allow") != "POST" {
		t.Errorf("a GET: %d with Allow %q, want 405 with POST", get.StatusCode, get.Header.Get("Allow"))
	}
	if response, _ := b.post("/gateway/revoke", url.Values{"id": {"0000000000000000"}}); response.StatusCode != http.StatusSeeOther {
		t.Errorf("an ID that no browser has: %d, want 303 to the page", response.StatusCode)
	}
	if !pagedAsPaired(b) {
		t.Error("the browser lost its session to what was refused")
	}
}
