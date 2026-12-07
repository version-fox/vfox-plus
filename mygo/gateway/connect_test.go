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
	"strings"
	"testing"
)

// A link-preview bot, the scanner of a mail or of a messenger, and a browser that the link is opened in, as they say they are.
const previewAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36"

// A pairing link of the gateway is used up by the button of its page, a POST of the page, and by nothing else. A link that a
// person shares through a messenger or a mail is fetched by a link-preview bot or a scanner before the person opens it, with a
// GET or a HEAD: the link must still be good for the browser it was made for, and nothing may be paired by them.
func TestOpeningAPairingLinkOfABrowserPairsNothingAndItsButtonDoes(t *testing.T) {
	g, server := serveGateway(t, Options{})
	g.served = &servedCertificate{fingerprint: sampleFingerprint}
	b := unpaired(t, server)
	path := pairingPath + g.NewToken()

	// A GET and a HEAD, as often as they come, are the page that asks, and pair nobody.
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodGet, http.MethodHead} {
		response := b.send(method, path, nil, map[string]string{"User-Agent": previewAgent})
		page := readAll(t, response)
		if response.StatusCode != http.StatusOK || len(response.Cookies()) != 0 {
			t.Errorf("a %s of a link that works: %d with the cookies %v, want 200 and none", method, response.StatusCode, response.Cookies())
		}
		if method == http.MethodGet && buttonOf(t, page) != path {
			t.Errorf("the button of the page posts to %q, want the link %q", buttonOf(t, page), path)
		}
	}
	// Another method is none that the link takes.
	for _, method := range []string{http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions} {
		response := b.send(method, path, nil, map[string]string{"Origin": b.base})
		if response.StatusCode != http.StatusMethodNotAllowed || response.Header.Get("Allow") != "GET, HEAD, POST" || len(response.Cookies()) != 0 {
			t.Errorf("a %s to the link: %d, Allow %q, %d cookies, want 405 with GET, HEAD, POST and none", method, response.StatusCode, response.Header.Get("Allow"), len(response.Cookies()))
		}
	}
	if devices := g.browsers.Devices(); len(devices) != 0 || !g.browsers.LinkWorks(strings.TrimPrefix(path, pairingPath)) {
		t.Fatalf("what only looked at the link paired %+v, or used the link up", devices)
	}

	// The link is still good: the button pairs the browser, once, and takes it to the page of the gateway.
	paired := b.send(http.MethodPost, path, nil, map[string]string{"Origin": b.base, "User-Agent": previewAgent})
	if paired.StatusCode != http.StatusSeeOther || paired.Header.Get("Location") != "/" || len(paired.Cookies()) == 0 {
		t.Fatalf("the button of the page: %d to %q with %d cookies, want 303 to / and a session", paired.StatusCode, paired.Header.Get("Location"), len(paired.Cookies()))
	}
	if devices := g.browsers.Devices(); len(devices) != 1 || devices[0].Name != "Chrome · Windows" {
		t.Errorf("the button paired %+v, want the browser that pressed it", devices)
	}
	if response, _ := unpaired(t, server).post(path, url.Values{}); response.StatusCode != http.StatusForbidden || len(response.Cookies()) != 0 {
		t.Errorf("the button of a link that was used answers %d with %v, want 403 and no cookie", response.StatusCode, response.Cookies())
	}
	// A GET and a HEAD say that a link does not work as the button would, and a link that was never made is no better.
	for _, link := range []string{path, pairingPath + "never-made-0123456789"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			response := b.send(method, link, nil, nil)
			page := readAll(t, response)
			if response.StatusCode != http.StatusForbidden || len(response.Cookies()) != 0 {
				t.Errorf("a %s of %s, which does not work: %d with %d cookies, want 403 and none", method, link, response.StatusCode, len(response.Cookies()))
			}
			if method == http.MethodGet && (!strings.Contains(page, `data-page="error"`) || strings.Contains(page, `action="`+pairingPath)) {
				t.Errorf("the page of %s, which does not work, is not the one that says so, or it has the button: %.400s", link, page)
			}
		}
	}
	if devices := g.browsers.Devices(); len(devices) != 1 {
		t.Errorf("a GET or a HEAD paired a browser: %+v", devices)
	}
}

// The page asks before it pairs: it says what pressing the button does, and shows the fingerprint of the certificate of
// the gateway to compare with the one in its log, as the first page does. A person who reads Chinese chooses it there, and
// choosing the language uses nothing up.
func TestThePageOfAPairingLinkAsksBeforeItPairsTheBrowser(t *testing.T) {
	g, server := serveGateway(t, Options{})
	g.served = &servedCertificate{fingerprint: sampleFingerprint}
	b := unpaired(t, server)
	path := pairingPath + g.NewToken()

	response, page := b.getWith(path, in(askEnglish))
	said := plainText(page)
	for _, want := range []string{"Pair this browser?", "pairs the browser that you are using with the gateway of vfox+", "It works once", "Compare the certificate", "Pair this browser", "Cancel"} {
		if !strings.Contains(said, want) {
			t.Errorf("the page does not say %q: %s", want, said)
		}
	}
	if got := fingerprintsOf(page); len(got) != 1 || got[0] != sampleFingerprint {
		t.Errorf("the page shows the fingerprints %q, want that of the gateway", got)
	}
	if !strings.Contains(page, `<a class="btn outline" href="/">Cancel</a>`) || response.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("the page has no way back, or may be kept: %v %.1500s", response.Header, page)
	}
	// The other language is a link to the same page, which shows it again and uses nothing up.
	if !strings.Contains(page, `href="`+path+`?lang=zh"`) {
		t.Fatalf("the page offers no Chinese of its own: %.1500s", page)
	}
	response, zh := b.getWith(path+"?lang=zh", in(askEnglish))
	if response.StatusCode != http.StatusOK || !strings.Contains(visibleText(zh), "配对此浏览器吗？") || buttonOf(t, zh) != path {
		t.Errorf("the page in Chinese: %d %s", response.StatusCode, visibleText(zh))
	}
	if remembered := response.Cookies(); len(remembered) != 1 || remembered[0].Name != languageCookie || remembered[0].Value != "zh" {
		t.Errorf("the choice of Chinese is not remembered alone: %v", remembered)
	}
	if paired := b.open(path, nil); paired.StatusCode != http.StatusSeeOther {
		t.Errorf("the link after its page was shown in Chinese: %d, want 303", paired.StatusCode)
	}
}

// A page of another site that holds a pairing link of the gateway, such as one that was shared, does not pair the browser that
// shows it: the button is a form of the gateway, and a request of another site is refused as for every form of the gateway.
// The link stays good for the browser that it was made for.
func TestAPageOfAnotherSiteDoesNotPairABrowserWithALink(t *testing.T) {
	g, server := serveGateway(t, Options{})
	b := unpaired(t, server)
	path := pairingPath + g.NewToken()
	for from, headers := range map[string]map[string]string{
		"a page of another origin":          {"Origin": "https://evil.example"},
		"a page of another site":            {"Sec-Fetch-Site": "cross-site"},
		"a page of the same site elsewhere": {"Sec-Fetch-Site": "same-site"},
	} {
		headers["Content-Type"] = "application/x-www-form-urlencoded"
		response := b.send(http.MethodPost, path, strings.NewReader(""), headers)
		if body := readAll(t, response); response.StatusCode != http.StatusForbidden || !refusedAsCrossSite(response, body) || len(response.Cookies()) != 0 {
			t.Errorf("the button, from %s: %d with %v, want 403 for another site and no cookie: %.300s", from, response.StatusCode, response.Cookies(), body)
		}
	}
	if devices := g.browsers.Devices(); len(devices) != 0 {
		t.Fatalf("a page of another site paired a browser: %+v", devices)
	}
	if paired := b.open(path, nil); paired.StatusCode != http.StatusSeeOther {
		t.Errorf("the link that another site tried: %d, want 303", paired.StatusCode)
	}
}
