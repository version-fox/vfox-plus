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
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// refused checks that the answer of the gateway refuses with status, in the form that the instance refuses in, with
// code and the parameters (a name before its value).
func refused(t *testing.T, name string, response *http.Response, status int, code string, params ...string) pair.Refusal {
	t.Helper()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
		t.Errorf("%s: the content type is %q", name, response.Header.Get("Content-Type"))
	}
	refusal := refusalOf(t, response.StatusCode, string(body))
	if response.StatusCode != status || refusal.Code != code || refusal.Error == "" {
		t.Errorf("%s: got %d %s, want %d %s", name, response.StatusCode, body, status, code)
	}
	for i := 0; i+1 < len(params); i += 2 {
		if refusal.Params[params[i]] != params[i+1] {
			t.Errorf("%s: %s is %q in %s, want %q", name, params[i], refusal.Params[params[i]], body, params[i+1])
		}
	}
	return refusal
}

// A route of the API that the instance does not have is answered in JSON through the gateway, as the instance answers it:
// the web interface, newer than the instance, says that the instance is older.
func TestARouteThatTheInstanceDoesNotHaveIsAnsweredInJSON(t *testing.T) {
	instance := startInstance(t)
	g, server := serveGateway(t, Options{})
	b := pairedBrowser(t, g, server)
	pairGateway(t, b, instance.link())
	for _, path := range []string{"/api/nothing", "/api/environments/local/nothing"} {
		refused(t, path, b.send(http.MethodGet, path, nil, nil), http.StatusNotFound, pair.CodeNoSuchEndpoint)
	}
}

// Every refusal of the gateway for the interface has its code, as those of the instance have: the web interface says
// it in its own words, and does so wherever it is served from.
func TestEveryRefusalOfTheGatewayHasItsCode(t *testing.T) {
	instance := startFakeInstance(t)
	g, server := serveGateway(t, Options{})
	b := pairedBrowser(t, g, server)
	stranger := unpaired(t, server)
	sameOrigin := map[string]string{"Origin": b.base}

	refused(t, "a browser that is not paired", stranger.send(http.MethodGet, "/api/inventory", nil, nil), http.StatusUnauthorized, pair.CodeNotPaired)
	refused(t, "a link asked for by a browser that is not paired", stranger.send(http.MethodGet, "/api/token", nil, nil), http.StatusUnauthorized, pair.CodeNotPaired)
	refused(t, "a method that the link does not take", b.send(http.MethodPost, "/api/token", nil, sameOrigin), http.StatusMethodNotAllowed, pair.CodeMethodNotAllowed)
	refused(t, "a gateway that is paired with nothing", b.send(http.MethodGet, "/api/inventory", nil, nil), http.StatusUnauthorized, pair.CodeGatewayNotPaired)

	pairGateway(t, b, instance.link())
	refused(t, "another site", b.send(http.MethodPost, "/api/echo", strings.NewReader("x"), map[string]string{"Origin": "https://evil.example"}),
		http.StatusForbidden, pair.CodeCrossSite)
	refused(t, "a renewal of the session", b.send(http.MethodPost, renewPath, nil, sameOrigin), http.StatusForbidden, pair.CodeGatewayRenews)

	// An instance that is gone is named, and why it cannot be reached.
	instance.server.Close()
	address := mustURL(t, instance.server.URL).Host
	refusal := refused(t, "an instance that is gone", b.send(http.MethodGet, "/api/echo", nil, nil),
		http.StatusBadGateway, pair.CodeInstanceUnreachable, "address", address)
	if refusal.Params["reason"] == "" || !strings.HasPrefix(refusal.Error, "Cannot reach vfox+ at "+address) {
		t.Errorf("got %+v", refusal)
	}
}
