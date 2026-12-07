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

package gatewaycheck

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
)

func TestTheCheckNeedsOneOfTheImageAndTheProgramAndTheApplication(t *testing.T) {
	for name, args := range map[string][]string{
		"nothing":                     {},
		"the application only":        {"app"},
		"an image without the app":    {"--image", "vfox-plus-gateway"},
		"a program without the app":   {"--binary", "gateway"},
		"both an image and a program": {"--image", "x", "--binary", "y", "app"},
	} {
		if err := Run(args); err == nil || !strings.Contains(err.Error(), "Usage:") {
			t.Errorf("%s: %v, want the usage", name, err)
		}
	}
}

func TestALinkIsMovedToAnotherHostOfTheSameApplication(t *testing.T) {
	for _, c := range []struct{ link, host, want string }{
		{"https://192.168.1.20:8369/auth/connect/abc", "host.docker.internal", "https://host.docker.internal:8369/auth/connect/abc"},
		{"https://192.168.1.20:8369/auth/connect/abc", "10.0.2.2", "https://10.0.2.2:8369/auth/connect/abc"},
		{"https://192.168.1.20:8369/auth/connect/abc", "fd00::1", "https://[fd00::1]:8369/auth/connect/abc"},
		{"https://[fd00::1]:8369/auth/connect/abc", "192.168.1.20", "https://192.168.1.20:8369/auth/connect/abc"},
		{"https://192.168.1.20:8369/auth/connect/abc?x=1", "10.0.2.2", "https://10.0.2.2:8369/auth/connect/abc?x=1"},
	} {
		if got := withHost(c.link, c.host); got != c.want {
			t.Errorf("withHost(%q, %q) = %q, want %q", c.link, c.host, got, c.want)
		}
	}
	if got := withHost("://", "x"); got != "://" {
		t.Errorf("a link that is not one is left as it is: %q", got)
	}
}

func TestWhatThePageOfTheGatewayCompainsOfIsReadFromItsAlert(t *testing.T) {
	// The alert of a page that says why a gateway cannot reach the application: the sentence, with the address in monospace, and
	// the reason that the system gave, in elements that are inside the element that has the role.
	page := `<div class="alert" role="alert"><svg class="ic"><use href="#i-error"/></svg><div class="text">
<p>Cannot reach vfox&#43; at <code>10.1.2.3:8369</code>.</p>
<p class="detail">Reason: <code lang="en">dial tcp 10.1.2.3:8369: i/o timeout</code></p></div></div><div class="list"><p>Other text</p></div>`
	if got, want := firstAlert(page), "Cannot reach vfox+ at 10.1.2.3:8369 . Reason: dial tcp 10.1.2.3:8369: i/o timeout"; got != want {
		t.Errorf("firstAlert = %q, want %q", got, want)
	}
	// An element of one paragraph, and one that is not closed, are read as far as they go.
	if got := firstAlert(`<div class="card error" role="alert"><p>Cannot reach vfox+ at 10.1.2.3:8369.</p></div><div class="card"><p>Other text</p>`); got != "Cannot reach vfox+ at 10.1.2.3:8369." {
		t.Errorf("firstAlert = %q", got)
	}
	if got := firstAlert(`<p role="alert">is not closed`); got != "is not closed" {
		t.Errorf("an alert that is not closed: %q", got)
	}
	if got := firstAlert("<p>no alert here</p>"); got != "<p>no alert here</p>" {
		t.Errorf("a page without an alert is shown as it is: %q", got)
	}
}

func TestAPageOfTheGatewayIsKnownByWhatItsBodySaysOfItAndNotByItsWords(t *testing.T) {
	c := &check{Session: &appsession.Session{}}
	page := reply{status: 200, body: `<body data-page="home" data-state="paired"><span class="group">2E:66:1D:4C:</span><span class="group">EA:A5:CB:2F</span>`}
	if got := failure(t, func() { c.expectPage(page, "home", "paired", "the page") }); got != "" {
		t.Errorf("a page that says what it is failed the check: %s", got)
	}
	if got := failure(t, func() { c.expectPage(page, "home", "", "the page") }); got != "" {
		t.Errorf("a page of which no state is asked failed the check: %s", got)
	}
	for name, wrong := range map[string][2]string{"another page": {"intro", ""}, "another state": {"home", "ended"}} {
		if got := failure(t, func() { c.expectPage(page, wrong[0], wrong[1], "the page") }); !strings.Contains(got, "the page: the page is not the one that says data-page=") {
			t.Errorf("%s: %q", name, got)
		}
	}
	// What a person reads of the fingerprint is the groups together, whichever way the page breaks them into lines.
	if got := failure(t, func() { c.expectText(page, "2E:66:1D:4C:EA:A5:CB:2F", "the page") }); got != "" {
		t.Errorf("the groups of a fingerprint are not read together: %s", got)
	}
}

// The button of the page of a pairing link of the gateway is found by its form, which posts the link; a page without it,
// such as that of a link that does not work or the form that pairs the gateway with an application, has none.
func TestTheButtonOfThePageOfAPairingLinkIsFoundByItsForm(t *testing.T) {
	page := `<body data-page="connect"><div class="actions"><form method="post" action="/auth/connect/0123abcd">` +
		`<button class="btn primary" type="submit">Pair this browser</button></form><a class="btn outline" href="/">Cancel</a></div>`
	if action, ok := buttonOf(page); !ok || action != "/auth/connect/0123abcd" {
		t.Errorf("the button posts to %q (%t), want the link", action, ok)
	}
	for _, other := range []string{
		`<body data-page="error"><a class="btn primary" href="/">Back to the gateway</a>`,
		`<form class="pairing" method="post" action="/gateway/connect"><input id="link"><button class="btn primary" type="submit">Pair</button></form>`,
	} {
		if action, ok := buttonOf(other); ok {
			t.Errorf("a page without the button has one that posts to %q", action)
		}
	}
	// What the check does with the answer: a page that is not the one that asks fails the scenario.
	c := &check{Session: &appsession.Session{}}
	if got := failure(t, func() { c.expectPage(reply{status: 200, body: page}, "connect", "", "the page of the link") }); got != "" {
		t.Errorf("the page of the link failed the check: %s", got)
	}
}

func TestAnAnswerIsShortenedForAMessage(t *testing.T) {
	if got := excerpt("  short \n"); got != "short" {
		t.Errorf("excerpt = %q", got)
	}
	long := strings.Repeat("x", 1000)
	if got := excerpt(long); len(got) > 410 || !strings.HasSuffix(got, "…") {
		t.Errorf("excerpt of %d bytes is %d bytes: %.20s", len(long), len(got), got)
	}
}

func TestAFreePortIsFree(t *testing.T) {
	port, err := freePort()
	if err != nil || port < 1024 {
		t.Fatalf("freePort = %d, %v", port, err)
	}
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatalf("the port is not free: %v", err)
	}
	_ = listener.Close()
}

// failure is the message of the failure of a check, which ends the scenario with a panic.
func failure(t *testing.T, check func()) (message string) {
	t.Helper()
	defer func() {
		if recovered := recover(); recovered != nil {
			message = fmt.Sprint(recovered)
		}
	}()
	check()
	return ""
}

func TestWhatTheCheckExpectsOfAnAnswerIsSaidWhenItIsNot(t *testing.T) {
	c := &check{Session: &appsession.Session{}}
	good := reply{status: 200, body: "all is well, vfox&#43;"}
	if got := failure(t, func() { c.expect(good, nil, 200, "the page") }); got != "" {
		t.Errorf("an answer that is expected failed the check: %s", got)
	}
	if got := failure(t, func() { c.expectText(good, "vfox+", "the page") }); got != "" {
		t.Errorf("a text that is there failed the check: %s", got)
	}
	if got := failure(t, func() { c.expect(reply{status: 403, body: "no"}, nil, 200, "the page") }); !strings.Contains(got, "the page: answered 403, want 200: no") {
		t.Errorf("a status that is not expected: %q", got)
	}
	if got := failure(t, func() { c.expect(reply{}, errors.New("refused"), 200, "the page") }); !strings.Contains(got, "the page: refused") {
		t.Errorf("a request that failed: %q", got)
	}
	if got := failure(t, func() { c.expectText(good, "missing", "the page") }); !strings.Contains(got, `the page: the answer does not say "missing"`) {
		t.Errorf("a text that is not there: %q", got)
	}
}
