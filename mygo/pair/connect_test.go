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
	"net/http"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// try sends a request without a session and without following where it sends the client, and returns the answer.
func try(t *testing.T, method, url string) *http.Response {
	t.Helper()
	request, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := noRedirect.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	return response
}

// A pairing link is used up by the request that pairs, a GET, and by no other. A link-preview bot, a scanner or a link
// checker sends a HEAD first, and a browser that asks what a page may be sent sends an OPTIONS: none of them may leave a
// device that nobody holds in the list of the paired ones, and burn the link of the person who was going to use it.
func TestOnlyAGetPairsAndUsesUpAPairingLink(t *testing.T) {
	server := ownServer(t, pair.Options{})
	owner := webSession(t, server)
	url := link(t, server)

	head := try(t, http.MethodHead, url)
	if head.StatusCode != http.StatusNoContent || sessionOf(head.Cookies()) != "" {
		t.Errorf("a HEAD to a link that works answers %d with the session %q, want what a GET answers and no session", head.StatusCode, sessionOf(head.Cookies()))
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions} {
		response := try(t, method, url)
		if response.StatusCode != http.StatusMethodNotAllowed || sessionOf(response.Cookies()) != "" {
			t.Errorf("a %s to the link answers %d with the session %q, want 405 and no session", method, response.StatusCode, sessionOf(response.Cookies()))
		}
		if allow := response.Header.Get("Allow"); allow != "GET, HEAD" {
			t.Errorf("a %s to the link: Allow = %q, want %q", method, allow, "GET, HEAD")
		}
	}
	if devices := listedDevices(t, server, owner); len(devices) != 1 {
		t.Fatalf("what only looked at the link paired %d devices: %+v", len(devices)-1, devices)
	}

	// The link is still good for the device that has it: a GET pairs, once.
	session := pairAs(t, noRedirect, url, pair.PhoneAgent+"/1.0 (Pixel 9)")
	if devices := listedDevices(t, server, owner); len(devices) != 2 {
		t.Fatalf("the GET did not pair: %+v", devices)
	}
	if status, _, _ := get(t, url, ""); status != http.StatusForbidden {
		t.Errorf("a GET to a link that was used answers %d, want 403", status)
	}
	if session == "" {
		t.Error("the GET gave no session")
	}

	// A HEAD says what a GET would say of a link that does not work, and still pairs nobody.
	if head := try(t, http.MethodHead, url); head.StatusCode != http.StatusForbidden || sessionOf(head.Cookies()) != "" {
		t.Errorf("a HEAD to a link that was used answers %d, want 403 and no session", head.StatusCode)
	}
	if head := try(t, http.MethodHead, server.BaseURL()+"/auth/connect/0123"); head.StatusCode != http.StatusForbidden {
		t.Errorf("a HEAD to a link that was never made answers %d, want 403", head.StatusCode)
	}
	if devices := listedDevices(t, server, owner); len(devices) != 2 {
		t.Errorf("a HEAD paired a device: %+v", devices)
	}
}
