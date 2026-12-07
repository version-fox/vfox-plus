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
	"testing"
)

// A pairing link of the gateway is used up by the request that pairs, a GET, and by no other. A link-preview bot or a link
// checker sends a HEAD first, and a link that a person shares through a messenger must still be good for the browser it
// was made for.
func TestOnlyAGetPairsABrowserAndUsesUpItsLink(t *testing.T) {
	g, server := serveGateway(t, Options{})
	b := unpaired(t, server)
	path := pairingPath + g.NewToken()

	// A HEAD is told what a GET would be told, and pairs nobody.
	head := b.send(http.MethodHead, path, nil, nil)
	if head.StatusCode != http.StatusSeeOther || head.Header.Get("Location") != "/" || len(head.Cookies()) != 0 {
		t.Errorf("a HEAD to a link that works: %d to %q with %d cookies, want 303 to / and none", head.StatusCode, head.Header.Get("Location"), len(head.Cookies()))
	}
	// Another method is none that the link takes.
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodOptions} {
		response := b.send(method, path, nil, nil)
		if response.StatusCode != http.StatusMethodNotAllowed || response.Header.Get("Allow") != "GET, HEAD" || len(response.Cookies()) != 0 {
			t.Errorf("a %s to the link: %d, Allow %q, %d cookies, want 405 with GET, HEAD and none", method, response.StatusCode, response.Header.Get("Allow"), len(response.Cookies()))
		}
	}

	// The link is still good: the first GET pairs, and only once.
	paired := b.send(http.MethodGet, path, nil, nil)
	if paired.StatusCode != http.StatusSeeOther || len(paired.Cookies()) == 0 {
		t.Fatalf("a GET to the link that only looked at was made for: %d with %d cookies, want 303 and a session", paired.StatusCode, len(paired.Cookies()))
	}
	if again := b.send(http.MethodGet, path, nil, nil); again.StatusCode != http.StatusForbidden {
		t.Errorf("a GET to a link that was used answers %d, want 403", again.StatusCode)
	}
	// A HEAD says that a link does not work as a GET says it, and a link that was never made is no better.
	for _, link := range []string{path, pairingPath + "never-made-0123456789"} {
		if head := b.send(http.MethodHead, link, nil, nil); head.StatusCode != http.StatusForbidden || len(head.Cookies()) != 0 {
			t.Errorf("a HEAD to %s, which does not work: %d with %d cookies, want 403 and none", link, head.StatusCode, len(head.Cookies()))
		}
	}
}
