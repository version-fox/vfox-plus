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

// The link that the route makes is good once, and each call makes another at the same address: no cache is to keep one. The gateway
// says so of the links that it makes (Cache-Control: no-store), and the instance says the same, in JSON, with the link at the address
// that the caller used.
func TestTheLinkThatIsMadeIsNotToBeKeptByACache(t *testing.T) {
	server := testServer(t)
	session := webSession(t, server)
	answer := call(t, http.MethodGet, server.BaseURL()+"/api/token", session, "", nil)
	if answer.status != http.StatusOK {
		t.Fatalf("got %d %s", answer.status, answer.body)
	}
	if got := answer.header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("the link is sent with Cache-Control %q, want no-store", got)
	}
	if got := answer.header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Errorf("the link is sent as %q, want JSON", got)
	}
	var made struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal([]byte(answer.body), &made); err != nil || !strings.HasPrefix(made.URL, server.BaseURL()+"/auth/connect/") {
		t.Errorf("the answer is no link of this server: %s", answer.body)
	}
}

// Each GET of /api/token makes a link, and the links that are open are capped. The cookie of a paired browser is SameSite=Lax, which
// a navigation of the top level to this address keeps, so that a page of another site could make the links that are allowed, and a
// person who pairs another browser then has none for five minutes. The page, the person who typed the address and what is no browser
// make them; what the browser says is from another site does not.
func TestALinkIsMadeForNoPageOfAnotherSite(t *testing.T) {
	server := testServer(t)
	session := webSession(t, server)
	url := server.BaseURL() + "/api/token"
	for _, c := range []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{"a page of another site", map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"a page of the same site, on another port", map[string]string{"Sec-Fetch-Site": "same-site"}, http.StatusForbidden},
		{"what the browser says that this server does not know", map[string]string{"Sec-Fetch-Site": "elsewhere"}, http.StatusForbidden},
		{"a page of another origin", map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
		{"an opaque origin", map[string]string{"Origin": "null"}, http.StatusForbidden},
		{"another port of the same host", map[string]string{"Origin": "http://127.0.0.1:1"}, http.StatusForbidden},
		{"the page itself, by its fetch metadata", map[string]string{"Sec-Fetch-Site": "same-origin"}, http.StatusOK},
		{"the page itself, by its origin", map[string]string{"Origin": server.BaseURL()}, http.StatusOK},
		{"the person who typed the address", map[string]string{"Sec-Fetch-Site": "none"}, http.StatusOK},
		{"what is no browser", nil, http.StatusOK},
	} {
		answer := call(t, http.MethodGet, url, session, "", c.headers)
		if answer.status != c.want {
			t.Errorf("%s: got %d %s, want %d", c.name, answer.status, answer.body, c.want)
		}
		if c.want == http.StatusForbidden && answer.refusal.Code != pair.CodeCrossSite {
			t.Errorf("%s: refused with %q, want %s", c.name, answer.refusal.Code, pair.CodeCrossSite)
		}
	}
	// More of them than links may be open do not use up the links of the page.
	for i := 0; i < 100; i++ {
		if answer := call(t, http.MethodGet, url, session, "", map[string]string{"Sec-Fetch-Site": "cross-site"}); answer.status != http.StatusForbidden {
			t.Fatalf("the request %d of another site got %d %s", i, answer.status, answer.body)
		}
	}
	if answer := call(t, http.MethodGet, url, session, "", map[string]string{"Sec-Fetch-Site": "same-origin"}); answer.status != http.StatusOK {
		t.Errorf("the page itself got %d %s once the other site had asked for links", answer.status, answer.body)
	}
	// A browser that is not paired is refused first, whatever site it says it comes from.
	if answer := call(t, http.MethodGet, url, "", "", map[string]string{"Sec-Fetch-Site": "cross-site"}); answer.status != http.StatusUnauthorized {
		t.Errorf("not paired: %d %s", answer.status, answer.body)
	}
}
