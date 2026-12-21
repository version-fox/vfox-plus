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
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// served is a path that a route of the gateway serves, the methods by which a request for it changes something, and how
// the route refuses the other methods that are not safe: 405 when it is zero.
type served struct {
	path    string
	changes []string
	refusal int
}

// unsafe are the methods that are not safe: a browser sends them across sites, and the cross-origin protection of
// net/http looks at no other.
var unsafe = []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

// Every request that changes something refuses a page of another site, on every route of the gateway: the forms of its pages,
// and what it forwards to the instance. The table says, for each route, which of its requests change something; the routes are
// those that the gateway has, so that a route that is added fails here until the table says what it changes. Any other
// request that is not safe is refused all the same, by the route (405, or as it refuses every request), or for its origin.
func TestEveryRequestThatChangesSomethingRefusesAPageOfAnotherSite(t *testing.T) {
	instance := startFakeInstance(t)
	g, server := serveGateway(t, Options{})
	b := pairedBrowser(t, g, server)
	pairGateway(t, b, instance.link())
	// Another browser, which the form that revokes names: a request that is let through does not revoke the one that asks.
	other := pairedBrowser(t, g, server)
	var otherID string
	for _, browser := range g.browsers.Devices() {
		if id, _ := g.browsers.DeviceOf(other.request(http.MethodGet, "/", nil, nil)); browser.ID == id {
			otherID = browser.ID
		}
	}
	post, link := []string{http.MethodPost}, pairingPath+g.NewToken()

	routes := map[string]served{
		"GET /{$}": {path: "/"},
		"/{$}":     {path: "/"},
		// The button of the page of a link pairs the browser that shows it, and a page of another site that holds a link
		// does not pair the browser that shows that one; the page only looks at the link.
		"GET " + pairingPath:  {path: link},
		"POST " + pairingPath: {link, post, 0},
		pairingPath:           {path: link},
		// A GET makes a link, which the page that asked reads, and a page of another site cannot. A GET of another site
		// is refused by its own test (TestATokenIsNotMadeForAnotherSite): the table refuses by route and method alone.
		"/api/token":             {path: "/api/token"},
		"POST /gateway/connect":  {"/gateway/connect", post, 0},
		"/gateway/connect":       {path: "/gateway/connect"},
		"POST /gateway/trust":    {"/gateway/trust", post, 0},
		"/gateway/trust":         {path: "/gateway/trust"},
		"POST /gateway/invite":   {"/gateway/invite", post, 0},
		"/gateway/invite":        {path: "/gateway/invite"},
		"POST /gateway/language": {"/gateway/language", post, 0},
		"/gateway/language":      {path: "/gateway/language"},
		"POST /gateway/revoke":   {"/gateway/revoke", post, 0},
		"/gateway/revoke":        {path: "/gateway/revoke"},
		"GET /gateway/forget":    {path: "/gateway/forget"},
		"POST /gateway/forget":   {"/gateway/forget", post, 0},
		"/gateway/forget":        {path: "/gateway/forget"},
		"GET /app":               {path: "/app"},
		"/app":                   {path: "/app"},
		"/manifest.webmanifest":  {path: "/manifest.webmanifest"},
		// A path that is none of the gateway's is not found, whatever the method.
		"/": {path: "/nothing", refusal: http.StatusNotFound},
		// The gateway renews its session at the instance itself, and refuses every browser that asks.
		renewPath: {path: renewPath, refusal: http.StatusForbidden},
		// What the instance changes is the instance's to say: the gateway refuses another site whatever it forwards.
		"/api/": {"/api/echo", unsafe, 0},
	}

	patterns := g.routes().Patterns()
	var paths []string
	byPath := map[string]*served{}
	for _, pattern := range patterns {
		one, ok := routes[pattern]
		if !ok {
			t.Errorf("the route %s is not in the table: say which of its requests change something, if any", pattern)
			continue
		}
		path := byPath[one.path]
		if path == nil {
			path = &served{path: one.path, refusal: http.StatusMethodNotAllowed}
			byPath[one.path] = path
			paths = append(paths, one.path)
		}
		path.changes = append(path.changes, one.changes...)
		if one.refusal != 0 {
			path.refusal = one.refusal
		}
	}
	for pattern := range routes {
		if !slices.Contains(patterns, pattern) {
			t.Errorf("the table names %s, which is no route of the gateway", pattern)
		}
	}

	form := url.Values{"link": {instance.link()}, "fingerprint": {sampleFingerprint}, "id": {otherID}, "page": {pageInvite}}.Encode()
	for _, path := range paths {
		s := byPath[path]
		for _, method := range unsafe {
			changes := slices.Contains(s.changes, method)
			for from, headers := range map[string]map[string]string{
				"a page of the same site":  {"Sec-Fetch-Site": "same-site"},
				"a page of another origin": {"Origin": "https://evil.example"},
			} {
				headers["Content-Type"] = "application/x-www-form-urlencoded"
				response := b.send(method, path, strings.NewReader(form), headers)
				body := readAll(t, response)
				switch {
				case response.StatusCode == http.StatusForbidden && refusedAsCrossSite(response, body):
				case !changes && response.StatusCode == s.refusal:
				case changes:
					t.Errorf("%s %s from %s answers %d, want 403 for another site: %.300s", method, path, from, response.StatusCode, body)
				default:
					t.Errorf("%s %s from %s answers %d, want %d: a route that takes the method has to refuse another site, and "+
						"the table has to say that the request changes something: %.300s", method, path, from, response.StatusCode, s.refusal, body)
				}
			}
		}
	}
	if !g.Status().Connected {
		t.Error("a request of another site took the gateway away from its instance")
	}
}

// refusedAsCrossSite says whether an answer refuses a request because it came from another site: the page that says so,
// or the refusal of /api/ in JSON.
func refusedAsCrossSite(response *http.Response, body string) bool {
	if strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
		var refusal pair.Refusal
		return json.Unmarshal([]byte(body), &refusal) == nil && refusal.Code == pair.CodeCrossSite
	}
	return strings.Contains(body, `data-page="error"`) && strings.Contains(body, texts[english]["e.crossSite.title"])
}
