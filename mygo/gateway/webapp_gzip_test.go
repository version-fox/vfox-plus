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
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// thePage is the page of the interface as a browser that takes no compression is sent it: its pieces, joined.
func thePage() string {
	return string(webappHead) + faviconLink + string(webappMiddle) + faviconURI + string(webappTail)
}

// plainClient sends what it is given and undoes nothing: the client of the other tests asks for gzip by itself, where the request says
// nothing of it, and gives the page back unpacked, which is not what these tests read.
var plainClient = &http.Client{
	Timeout:       30 * time.Second,
	Transport:     &http.Transport{DisableCompression: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// askForThePage asks the gateway for the page of the interface, as a paired browser that sends these lines of Accept-Encoding, and none
// where there are none. It gives the answer with its body as it was sent.
func askForThePage(t *testing.T, b *browser, method string, accept ...string) (*http.Response, []byte) {
	t.Helper()
	request := b.request(method, "/app", nil, nil)
	for _, line := range accept {
		request.Header.Add("Accept-Encoding", line)
	}
	t.Cleanup(plainClient.CloseIdleConnections)
	response, err := plainClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response, body
}

// pairedWithAnInstance is a browser that is paired with the gateway, which is paired with an instance: the page is served to it.
func pairedWithAnInstance(t *testing.T) *browser {
	t.Helper()
	instance := startFakeInstance(t)
	g, server := serveGateway(t, Options{})
	b := pairedBrowser(t, g, server)
	pairGateway(t, b, instance.link())
	return b
}

func unpack(t *testing.T, packed []byte) string {
	t.Helper()
	reader, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		t.Fatalf("what the page was sent as is no gzip: %v", err)
	}
	page, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("what the page was sent as does not unpack: %v", err)
	}
	return string(page)
}

func variesWithTheCoding(header http.Header) bool {
	for _, line := range header.Values("Vary") {
		for _, name := range strings.Split(line, ",") {
			if strings.EqualFold(strings.TrimSpace(name), "Accept-Encoding") {
				return true
			}
		}
	}
	return false
}

// A browser that takes gzip is sent the page compressed: the same page, with the length that it is sent in, and with every header that the
// page of the interface has, which no page may be framed or kept by.
func TestThePageOfTheInterfaceIsSentCompressedToABrowserThatTakesGzip(t *testing.T) {
	b := pairedWithAnInstance(t)
	response, body := askForThePage(t, b, http.MethodGet, "gzip, deflate, br")
	header := response.Header
	if response.StatusCode != http.StatusOK || header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("/app answers %d with Content-Encoding %q, want 200 and gzip: %v", response.StatusCode, header.Get("Content-Encoding"), header)
	}
	if !variesWithTheCoding(header) {
		t.Errorf("the answer does not say that it varies with Accept-Encoding: %v", header.Values("Vary"))
	}
	if header.Get("Content-Length") != strconv.Itoa(len(body)) {
		t.Errorf("Content-Length is %q for a body of %d bytes", header.Get("Content-Length"), len(body))
	}
	if !strings.HasPrefix(header.Get("Content-Type"), "text/html") || header.Get("Cache-Control") != "no-store" || header.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(header.Get("Content-Security-Policy"), "frame-ancestors 'none'") || header.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("the compressed page lost a header of the page: %v", header)
	}
	if page := unpack(t, body); page != thePage() {
		t.Errorf("the page that was sent compressed is %d bytes unpacked, and not the page of %d bytes", len(page), len(thePage()))
	}
	// It is what it is for: a third of the page, and certainly less than half of it.
	if 2*len(body) > len(thePage()) {
		t.Errorf("the compressed page is %d bytes of %d", len(body), len(thePage()))
	}
}

// A browser that does not take gzip, or does not say that it does, is sent the page as it is, as it was before, and its answer still says
// that it could have been another with the header, which a cache between must know.
func TestThePageOfTheInterfaceIsSentAsItIsToABrowserThatDoesNotTakeGzip(t *testing.T) {
	b := pairedWithAnInstance(t)
	for name, accept := range map[string][]string{
		"no header":                         {},
		"identity":                          {"identity"},
		"another coding":                    {"deflate, br"},
		"a gzip that is refused":            {"gzip;q=0"},
		"a gzip of weight 0.000":            {"deflate, gzip;q=0.000"},
		"an x-gzip that is refused":         {"x-gzip; q=0"},
		"everything refused":                {"*;q=0"},
		"gzip refused before all":           {"gzip;q=0, *"},
		"a weight that is no weight":        {"gzip;q=abc"},
		"a weight above 1":                  {"gzip;q=2"},
		"a weight of one and a half":        {"gzip;q=1.5"},
		"a weight of four decimals":         {"gzip;q=0.1234"},
		"a negative weight":                 {"gzip;q=-1"},
		"an empty weight":                   {"gzip;q="},
		"the plain page liked more":         {"gzip;q=0.5, identity"},
		"a name that only begins with gzip": {"gzipped, gzip2"},
		"the lines of one header":           {"br", "gzip;q=0"},
	} {
		response, body := askForThePage(t, b, http.MethodGet, accept...)
		if response.StatusCode != http.StatusOK || response.Header.Get("Content-Encoding") != "" {
			t.Errorf("%s: /app answers %d with Content-Encoding %q, want 200 and none", name, response.StatusCode, response.Header.Get("Content-Encoding"))
			continue
		}
		if string(body) != thePage() {
			t.Errorf("%s: the page is %d bytes, and not the page of %d bytes", name, len(body), len(thePage()))
		}
		if response.Header.Get("Content-Length") != strconv.Itoa(len(body)) {
			t.Errorf("%s: Content-Length is %q for a body of %d bytes", name, response.Header.Get("Content-Length"), len(body))
		}
		if !variesWithTheCoding(response.Header) {
			t.Errorf("%s: the answer does not say that it varies with Accept-Encoding: %v", name, response.Header.Values("Vary"))
		}
		if response.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: the page is kept: %v", name, response.Header)
		}
	}
}

// The header says what a browser takes in more ways than the one that browsers send: weights, other cases, the names that mean the same,
// the lines of one header, and the star.
func TestWhichBrowsersTakeGzipIsWhatTheHeaderSaysAccordingToTheStandard(t *testing.T) {
	takes := [][]string{
		{"gzip"}, {"GZIP"}, {"x-gzip"}, {"X-Gzip"}, {"  gzip  "}, {"gzip;q=1"}, {"gzip; q=0.5"}, {"gzip;Q=0.001"}, {"gzip;q=1.000"}, {"gzip;q=1."},
		{"deflate, gzip;q=0.8"}, {"br;q=1.0, gzip;q=0.1"}, {"gzip;foo=bar;q=0.7"}, {"br", "gzip"}, {"deflate,gzip,br"},
		// A coding that is not listed is what the star says, and the plain page weighs what it says, unless it is listed.
		{"*"}, {"*;q=0.5"}, {"gzip, identity;q=0"}, {"*;q=0, gzip"}, {"gzip;q=0.5, identity;q=0.5"}, {"gzip;q=0.9, identity;q=0.5"},
	}
	for _, accept := range takes {
		if !takesGzip(http.Header{"Accept-Encoding": accept}) {
			t.Errorf("%q: gzip is not taken", accept)
		}
	}
	refuses := [][]string{
		{}, {""}, {","}, {";q=1"}, {"identity"}, {"br"}, {"deflate, br"}, {"gzipp"}, {"xgzip"}, {"gzip2"},
		{"gzip;q=0"}, {"gzip;q=0.0"}, {"gzip;q=0.000"}, {"x-gzip;q=0"}, {"gzip;q=0, *"}, {"gzip;q=0, x-gzip;q=0"}, {"br", "gzip;q=0"},
		// A weight is 0 or 1, with three decimals at the most, and what is not one weighs nothing.
		{"gzip;q="}, {"gzip;q=abc"}, {"gzip;q=2"}, {"gzip;q=1.5"}, {"gzip;q=1.001"}, {"gzip;q=0.1234"}, {"gzip;q=-1"}, {"gzip;q=+1"}, {"gzip;q=1e0"}, {"gzip;q=.5"},
		// The star refuses what it refuses, and the plain page is liked more where it weighs more.
		{"*;q=0"}, {"br, *;q=0"}, {"identity, *;q=0"}, {"gzip;q=0.5, identity"}, {"gzip;q=0.5, identity;q=0.9"}, {"gzip;q=0.1, *;q=0.2"},
	}
	for _, accept := range refuses {
		if takesGzip(http.Header{"Accept-Encoding": accept}) {
			t.Errorf("%q: gzip is taken", accept)
		}
	}
	if takesGzip(http.Header{}) {
		t.Error("a request that says nothing takes gzip")
	}
}

// What a HEAD asks for is the length of what a GET is sent, and no body.
func TestTheHeadOfThePageOfTheInterfaceSaysTheLengthOfTheCompressedPage(t *testing.T) {
	b := pairedWithAnInstance(t)
	response, body := askForThePage(t, b, http.MethodHead, "gzip")
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Encoding") != "gzip" || len(body) != 0 {
		t.Fatalf("HEAD /app answers %d with Content-Encoding %q and %d bytes", response.StatusCode, response.Header.Get("Content-Encoding"), len(body))
	}
	if response.Header.Get("Content-Length") != strconv.Itoa(len(webappGzip())) {
		t.Errorf("Content-Length is %q, and the compressed page is %d bytes", response.Header.Get("Content-Length"), len(webappGzip()))
	}
	response, body = askForThePage(t, b, http.MethodHead, "identity")
	if response.Header.Get("Content-Encoding") != "" || len(body) != 0 || response.Header.Get("Content-Length") != strconv.Itoa(len(thePage())) {
		t.Errorf("HEAD /app answers with Content-Encoding %q, Content-Length %q and %d bytes", response.Header.Get("Content-Encoding"), response.Header.Get("Content-Length"), len(body))
	}
}

// The compressed page is made once, and is the page.
func TestTheCompressedPageIsMadeOnceAndUnpacksToThePage(t *testing.T) {
	first, second := webappGzip(), webappGzip()
	if len(first) == 0 || &first[0] != &second[0] {
		t.Errorf("the compressed page is not made once: %d bytes, and %d bytes at another place", len(first), len(second))
	}
	if page := unpack(t, first); page != thePage() {
		t.Error("the compressed page does not unpack to the page")
	}
}

// A browser that is not paired is sent away as before, whatever it takes, with nothing of the page.
func TestABrowserThatIsNotPairedIsSentAwayFromThePageWhateverItTakes(t *testing.T) {
	_, server := serveGateway(t, Options{})
	response, body := askForThePage(t, unpaired(t, server), http.MethodGet, "gzip")
	if response.StatusCode != http.StatusFound || response.Header.Get("Location") != "/" {
		t.Errorf("a browser that is not paired is answered %d to %q, want 302 to /", response.StatusCode, response.Header.Get("Location"))
	}
	if response.Header.Get("Content-Encoding") != "" || strings.Contains(string(body), "<head>") {
		t.Errorf("the answer is sent with Content-Encoding %q and %d bytes, which say something of the page", response.Header.Get("Content-Encoding"), len(body))
	}
}

// The page is one file that every visit of a device downloads, over the link of a phone away from home, and it is sent with no-store: a font
// or an image that is inlined by mistake, or a library that is pulled in, shows here first, and is to be weighed before it is kept. 400 KB
// gzipped is a third more than the page was when it was set (about 290 KB).
func TestThePageOfTheInterfaceStaysSmallEnoughToBeSentOverAPhonesLink(t *testing.T) {
	const budget = 400 * 1024
	packed := len(webappGzip())
	if packed == 0 {
		t.Fatal("the page cannot be compressed")
	}
	if packed > budget {
		t.Errorf("the page of the interface is %d bytes compressed (%d unpacked), over the budget of %d: what made it grow is to be weighed", packed, len(thePage()), budget)
	}
	// And it is worth sending compressed.
	if 5*packed > 2*len(thePage()) {
		t.Errorf("the compressed page is %d bytes of %d: it is not worth the time", packed, len(thePage()))
	}
}
