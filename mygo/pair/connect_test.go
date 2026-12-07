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
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// A browser that the link is opened in, as a link-preview bot or the scanner of a mail says it is.
const browserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36"

// A pairing link is used up by the request that pairs, a POST of the device that holds it, and by no other. A link-preview
// bot, the scanner of a mail or of a messenger and a person who opens the link in a browser send a GET or a HEAD: none of
// them may leave a device that nobody holds in the list of the paired ones, nor use up the link of the person who was
// going to use it. They get a page that says what the link is.
func TestOnlyAPostPairsAndUsesUpAPairingLink(t *testing.T) {
	server := ownServer(t, pair.Options{})
	owner := webSession(t, server)
	url := link(t, server)

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		for range 2 {
			response, body := pairWith(t, noRedirect, method, url, map[string]string{"User-Agent": browserAgent})
			if response.StatusCode != http.StatusOK || sessionOf(response.Cookies()) != "" || len(response.Cookies()) != 0 {
				t.Errorf("a %s of a link that works answers %d with the cookies %v, want 200 and none", method, response.StatusCode, response.Cookies())
			}
			if !strings.HasPrefix(response.Header.Get("Content-Type"), "text/html") || response.Header.Get("Cache-Control") != "no-store" {
				t.Errorf("a %s of a link: %v", method, response.Header)
			}
			if method == http.MethodGet && (!strings.Contains(body, "<h1>Pairing link of vfox+</h1>") || !strings.Contains(body, "<h1>vfox+ 的配对链接</h1>")) {
				t.Errorf("the page of a link that works does not say what it is: %s", body)
			}
		}
	}
	for _, method := range []string{http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions} {
		response, _ := pairWith(t, noRedirect, method, url, nil)
		if response.StatusCode != http.StatusMethodNotAllowed || len(response.Cookies()) != 0 {
			t.Errorf("a %s to the link answers %d with %v, want 405 and no cookie", method, response.StatusCode, response.Cookies())
		}
		if allow := response.Header.Get("Allow"); allow != "GET, HEAD, POST" {
			t.Errorf("a %s to the link: Allow = %q, want %q", method, allow, "GET, HEAD, POST")
		}
	}
	if devices := listedDevices(t, server, owner); len(devices) != 1 {
		t.Fatalf("what only looked at the link paired %d devices: %+v", len(devices)-1, devices)
	}

	// The link is still good for the device that has it: a POST pairs, once.
	session := pairAs(t, noRedirect, url, pair.PhoneAgent+"/1.0 (Pixel 9)")
	if devices := listedDevices(t, server, owner); len(devices) != 2 || session == "" {
		t.Fatalf("the POST did not pair: %+v", devices)
	}
	if status, _, cookies := connect(t, url); status != http.StatusForbidden || sessionOf(cookies) != "" {
		t.Errorf("a POST to a link that was used answers %d, want 403 and no session", status)
	}

	// The page says that a link that was used, or that was never made, does not work, and pairs nobody.
	for _, dead := range []string{url, server.BaseURL() + "/auth/connect/0123", server.BaseURL() + "/auth/connect/"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			response, body := pairWith(t, noRedirect, method, dead, nil)
			if response.StatusCode != http.StatusForbidden || len(response.Cookies()) != 0 {
				t.Errorf("a %s of %s, which does not work, answers %d with %v, want 403 and no cookie", method, dead, response.StatusCode, response.Cookies())
			}
			if method == http.MethodGet && (!strings.Contains(body, "<h1>This pairing link does not work</h1>") || !strings.Contains(body, "<h1>这个配对链接无法使用</h1>")) {
				t.Errorf("the page of %s does not say that it does not work: %s", dead, body)
			}
		}
	}
	if devices := listedDevices(t, server, owner); len(devices) != 2 {
		t.Errorf("a GET or a HEAD paired a device: %+v", devices)
	}
}

// The page of a link says what it is to a person who opened it in a browser, in English and in Simplified Chinese, as the
// server does not know which the person reads: what pairs with it, and where it goes. It says nothing of the token, loads
// nothing, runs nothing, posts nothing, is framed by nothing and is not kept.
func TestThePageOfAPairingLinkSaysWhatItIsAndCarriesNothing(t *testing.T) {
	server := ownServer(t, pair.Options{})
	url := link(t, server)
	_, token, _ := strings.Cut(url, "/auth/connect/")
	response, page := pairWith(t, noRedirect, http.MethodGet, url, nil)
	for _, said := range []string{
		`<html lang="en">`, `<section lang="zh-CN">`,
		"pairs the vfox+ app on a phone, or a gateway of vfox+", "Opening it in a browser does nothing", "the pairing page of the vfox+ app", "the page of the gateway",
		"手机上的 vfox+ 应用或 vfox+ 网关", "在浏览器里打开它不会有任何作用", "vfox+ 应用的配对页面", "网关的页面",
	} {
		if !strings.Contains(page, said) {
			t.Errorf("the page does not say %q: %s", said, page)
		}
	}
	if strings.Contains(page, token) || strings.Contains(page, "<form") || strings.Contains(page, "<script") || strings.Contains(page, "src=") || strings.Contains(page, "href=") {
		t.Errorf("the page carries what it should not: %s", page)
	}
	header := response.Header
	for name, want := range map[string]string{
		"Content-Type": "text/html; charset=utf-8", "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer",
		"Content-Security-Policy": "default-src 'none'; form-action 'none'; frame-ancestors 'none'; base-uri 'none'",
	} {
		if got := header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	// Once the link does not work, the page says so, and what to do.
	connect(t, url)
	_, dead := pairWith(t, noRedirect, http.MethodGet, url, nil)
	for _, said := range []string{"was used already or has expired", "Settings → Other devices → Pair a phone → Show code", "设置 → 其他设备 → 配对手机 → 显示二维码"} {
		if !strings.Contains(dead, said) {
			t.Errorf("the page of a link that does not work does not say %q: %s", said, dead)
		}
	}
}

// A POST that a page of another site makes a browser send is refused, as every request that changes something is, and the
// link stays good for the device that holds it: no page of another site pairs the browser that shows it.
func TestAPageOfAnotherSiteDoesNotPairWithALink(t *testing.T) {
	server := ownServer(t, pair.Options{})
	owner := webSession(t, server)
	url := link(t, server)
	for from, headers := range map[string]map[string]string{
		"a page of another origin":          {"Origin": "https://evil.example"},
		"a page of another site":            {"Sec-Fetch-Site": "cross-site"},
		"a page of the same site elsewhere": {"Sec-Fetch-Site": "same-site"},
	} {
		headers["User-Agent"] = browserAgent
		response, body := pairWith(t, noRedirect, http.MethodPost, url, headers)
		var refusal pair.Refusal
		if response.StatusCode != http.StatusForbidden || json.Unmarshal([]byte(body), &refusal) != nil || refusal.Code != pair.CodeCrossSite || len(response.Cookies()) != 0 {
			t.Errorf("a POST from %s answers %d %s with %v, want 403 %s and no cookie", from, response.StatusCode, body, response.Cookies(), pair.CodeCrossSite)
		}
	}
	if devices := listedDevices(t, server, owner); len(devices) != 1 {
		t.Fatalf("a page of another site paired a device: %+v", devices)
	}
	if session := pairAs(t, noRedirect, url, pair.GatewayAgent); session == "" {
		t.Error("the link does not pair the device that holds it")
	}
}
