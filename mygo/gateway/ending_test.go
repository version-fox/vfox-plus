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
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// stream is a stream of events that a browser reads through the gateway, as the page of the interface does.
type stream struct{ ended chan struct{} }

// openStream asks for the events at path, and reads the first of them, which the instance sends as the connection opens.
func openStream(t *testing.T, b *browser, path string) *stream {
	t.Helper()
	response := b.send(http.MethodGet, path, nil, nil)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("%s answers %d", path, response.StatusCode)
	}
	reader := bufio.NewReader(response.Body)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("the first message of %s: %v", path, err)
		}
		if strings.TrimSpace(line) == "" {
			break
		}
	}
	s := &stream{ended: make(chan struct{})}
	go func() {
		_, _ = io.Copy(io.Discard, reader)
		close(s.ended)
	}()
	return s
}

// stillOpen fails the test if the stream ends within a short while.
func (s *stream) stillOpen(t *testing.T, though string) {
	t.Helper()
	select {
	case <-s.ended:
		t.Errorf("the stream ended %s", though)
	case <-time.After(300 * time.Millisecond):
	}
}

// ends fails the test unless the stream ends.
func (s *stream) ends(t *testing.T, when string) {
	t.Helper()
	select {
	case <-s.ended:
	case <-time.After(10 * time.Second):
		t.Fatalf("the stream does not end %s", when)
	}
}

// What the gateway forwards ends with the pairing that it was forwarded for. A stream that outlived it would hold a
// connection to the instance that the gateway left, and tell the browser what it has no business to hear.
func TestWhatTheGatewayForwardsEndsWhenItLeavesThePairing(t *testing.T) {
	for name, leave := range map[string]func(t *testing.T, g *Gateway, b *browser, first, second *fakeInstance){
		"it is paired with another instance": func(t *testing.T, _ *Gateway, b *browser, _, second *fakeInstance) {
			pairGateway(t, b, second.link())
		},
		"it forgets the instance": func(t *testing.T, _ *Gateway, b *browser, _, _ *fakeInstance) {
			if response, _ := b.post("/gateway/forget", url.Values{}); response.StatusCode != http.StatusSeeOther {
				t.Fatalf("forgetting answers %d", response.StatusCode)
			}
		},
		"the instance ended its session, which it learns by renewing it": func(t *testing.T, g *Gateway, _ *browser, first, _ *fakeInstance) {
			first.endSessions()
			if err := g.renew(context.Background()); !errors.Is(err, errSessionEnded) {
				t.Fatalf("renew = %v", err)
			}
		},
		"the instance ended its session, which it learns from a request": func(t *testing.T, _ *Gateway, b *browser, first, _ *fakeInstance) {
			first.endSessions()
			if status, _ := b.get("/api/echo"); status != http.StatusUnauthorized {
				t.Fatalf("got %d", status)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			first, second := startFakeInstance(t), startFakeInstance(t)
			g, server := serveGateway(t, Options{})
			b := pairedBrowser(t, g, server)
			pairGateway(t, b, first.link())
			events := openStream(t, b, "/api/stream")
			waitUntil(t, "the instance to hold the stream", func() bool { return first.openStreams() == 1 })
			events.stillOpen(t, "by itself")

			leave(t, g, b, first, second)

			events.ends(t, "when "+name)
			waitUntil(t, "the instance to see that the connection closed", func() bool { return first.openStreams() == 0 })
		})
	}
}

// A renewal is the same pairing with a new session, and ends nothing that is forwarded for it.
func TestARenewalLeavesWhatTheGatewayForwardsOpen(t *testing.T) {
	instance := startFakeInstance(t)
	g, server := serveGateway(t, Options{})
	b := pairedBrowser(t, g, server)
	pairGateway(t, b, instance.link())
	events := openStream(t, b, "/api/stream")
	waitUntil(t, "the instance to hold the stream", func() bool { return instance.openStreams() == 1 })

	for range 3 {
		if err := g.renew(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	events.stillOpen(t, "with a renewal of the session")
	if open := instance.openStreams(); open != 1 {
		t.Errorf("the instance holds %d streams, want the one", open)
	}
	// It is the pairing that it ends with.
	if response, _ := b.post("/gateway/forget", url.Values{}); response.StatusCode != http.StatusSeeOther {
		t.Fatalf("forgetting answers %d", response.StatusCode)
	}
	events.ends(t, "when the gateway forgot the instance")
}

// The instance ends the events of a device that it revokes, and the browser at the gateway hears that they end: it asks
// again, is told that the gateway is not paired any more, and goes to the page of the gateway.
func TestRevokingTheGatewayAtTheInstanceEndsTheEventsOfItsBrowsers(t *testing.T) {
	instance := startInstance(t)
	g, server := serveGateway(t, Options{})
	b := pairedBrowser(t, g, server)
	pairGateway(t, b, instance.link())
	events := openStream(t, b, "/api/events")

	devices := instance.server.Devices()
	if len(devices) != 1 || devices[0].Kind != pair.DeviceGateway {
		t.Fatalf("the instance lists %+v, want the gateway", devices)
	}
	instance.server.Revoke(devices[0].ID)
	events.ends(t, "when the instance revoked the gateway")

	status, body := b.get("/api/inventory")
	if status != http.StatusUnauthorized {
		t.Fatalf("got %d: %s", status, body)
	}
	if g.Status().Connected || g.Status().Address == "" {
		t.Errorf("status = %+v, want the instance kept and the session gone", g.Status())
	}
}

// revokeBrowser presses, on the page of by, the button that ends the session of the browser of, which is Sign out where
// they are one browser.
func revokeBrowser(t *testing.T, g *Gateway, by, of *browser) {
	t.Helper()
	id, ok := g.browsers.DeviceOf(of.request(http.MethodGet, "/", nil, nil))
	if !ok {
		t.Fatal("the browser to revoke is not paired")
	}
	if response, body := by.post("/gateway/revoke", url.Values{"id": {id}}); response.StatusCode != http.StatusSeeOther {
		t.Fatalf("revoking answers %d: %.300s", response.StatusCode, body)
	}
}

// What the gateway forwards for a browser ends with the session of that browser, as the events of a device end at an
// instance that revokes it: a browser that is revoked, signs out or whose session expired reads no more of the events,
// which the instance would go on sending to the gateway. Those of another browser go on.
func TestWhatTheGatewayForwardsEndsWithTheSessionOfItsBrowser(t *testing.T) {
	for name, end := range map[string]func(t *testing.T, g *Gateway, now *clock, reader, other *browser){
		"another browser revoked it": func(t *testing.T, g *Gateway, _ *clock, reader, other *browser) {
			revokeBrowser(t, g, other, reader)
		},
		"it signed out": func(t *testing.T, g *Gateway, _ *clock, reader, _ *browser) {
			revokeBrowser(t, g, reader, reader)
		},
		// By the clock alone, which a computer that sleeps moves past the end of a session and no timer of it does.
		"its session expired": func(_ *testing.T, _ *Gateway, now *clock, _, _ *browser) {
			now.advance(DefaultSessionTTL - time.Hour)
		},
	} {
		t.Run(name, func(t *testing.T) {
			instance := startFakeInstance(t)
			now := newClock()
			g, server := serveGateway(t, Options{clock: now.now, check: 10 * time.Millisecond})
			reader := pairedBrowser(t, g, server)
			pairGateway(t, reader, instance.link())
			// The other browser is paired an hour later, so that its session outlasts that of the first.
			now.advance(time.Hour)
			other := pairedBrowser(t, g, server)
			read := openStream(t, reader, "/api/stream")
			kept := openStream(t, other, "/api/stream")
			waitUntil(t, "the instance to hold both streams", func() bool { return instance.openStreams() == 2 })
			read.stillOpen(t, "by itself")

			end(t, g, now, reader, other)

			read.ends(t, "though "+name)
			waitUntil(t, "the instance to see that its connection closed", func() bool { return instance.openStreams() == 1 })
			kept.stillOpen(t, "though its browser has its session")
			if status, body := reader.get("/api/echo"); status != http.StatusUnauthorized {
				t.Errorf("the browser asks again and is answered %d: %s", status, body)
			}
		})
	}
}

// A request that is under way as the session of its browser ends is answered that the browser is not paired, without
// waiting for the instance.
func TestARequestUnderWayAsTheSessionOfItsBrowserEndsIsAnsweredNotPaired(t *testing.T) {
	instance := startFakeInstance(t)
	g, server := serveGateway(t, Options{})
	b := pairedBrowser(t, g, server)
	pairGateway(t, b, instance.link())
	release := instance.holdRequests()
	defer release()
	pending := b.later(http.MethodGet, gatedPath, nil, nil)
	waitUntil(t, "the instance to have the request", func() bool { return len(instance.requests(gatedPath)) == 1 })

	revokeBrowser(t, g, b, b)

	got := within(t, pending, "the request that was under way")
	if got.status != http.StatusUnauthorized || refusalOf(t, got.status, got.body).Code != pair.CodeNotPaired {
		t.Errorf("got %d %s, want 401 %s", got.status, got.body, pair.CodeNotPaired)
	}
}

// echoed is what the fake instance says of the request that it got.
type echoed struct{ Method, Body string }

// The renewal of the session of the gateway ends the one before it at the instance. A request that was under way with
// that one has no news of the end of the session in its refusal: the gateway sends it again with the new one.
func TestARequestThatWasUnderWayWhenTheSessionWasRenewedIsSentAgain(t *testing.T) {
	instance := startFakeInstance(t)
	g, server := serveGateway(t, Options{})
	b := pairedBrowser(t, g, server)
	pairGateway(t, b, instance.link())
	before := g.current().session
	release := instance.holdRequests()
	defer release()

	got := b.later(http.MethodPost, gatedPath, strings.NewReader(`{"n":1}`), map[string]string{"Origin": b.base, "Content-Type": "application/json"})
	waitUntil(t, "the instance to see the request", func() bool { return len(instance.requests(gatedPath)) == 1 })
	if err := g.renew(context.Background()); err != nil {
		t.Fatal(err)
	}
	after := g.current().session
	if after == before {
		t.Fatal("the session was not renewed")
	}
	release()

	answer := within(t, got, "the request")
	var said echoed
	if err := json.Unmarshal([]byte(answer.body), &said); err != nil || answer.status != http.StatusOK || said.Method != http.MethodPost || said.Body != `{"n":1}` {
		t.Errorf("got %d %s (%v)", answer.status, answer.body, err)
	}
	seen := instance.requests(gatedPath)
	if len(seen) != 2 || seen[0].Header.Get("Cookie") != instanceCookie+"="+before || seen[1].Header.Get("Cookie") != instanceCookie+"="+after || seen[1].Body != `{"n":1}` {
		t.Errorf("the instance saw %+v, want the request with the old session, and again with the new one and its body", seen)
	}
	if !g.Status().Connected {
		t.Error("the gateway took the refusal for the end of its session")
	}
}

// A body that is too large to hold cannot be sent again, which the browser is told, so that it does.
func TestARequestThatCannotBeSentAgainSaysThatTheSessionWasRenewed(t *testing.T) {
	instance := startFakeInstance(t)
	g, server := serveGateway(t, Options{})
	b := pairedBrowser(t, g, server)
	pairGateway(t, b, instance.link())
	release := instance.holdRequests()
	defer release()

	got := b.later(http.MethodPost, gatedPath, strings.NewReader(strings.Repeat("x", maxHeld+1)), map[string]string{"Origin": b.base})
	waitUntil(t, "the instance to see the request", func() bool { return len(instance.requests(gatedPath)) == 1 })
	if err := g.renew(context.Background()); err != nil {
		t.Fatal(err)
	}
	release()

	answer := within(t, got, "the request")
	refusal := refusalOf(t, answer.status, answer.body)
	if answer.status != http.StatusServiceUnavailable || refusal.Code != pair.CodeSessionRenewed || refusal.Error == "" {
		t.Errorf("got %d %s", answer.status, answer.body)
	}
	if requests := instance.requests(gatedPath); len(requests) != 1 {
		t.Errorf("the instance saw %d requests: a body that is gone is not sent again", len(requests))
	}
	if !g.Status().Connected {
		t.Error("the gateway took the refusal for the end of its session")
	}
	if status, _ := b.get(gatedPath); status != http.StatusOK {
		t.Errorf("the next request: %d", status)
	}
}

// A request under way when the gateway leaves the pairing is ended, and the browser is told which it was: that the
// gateway has another instance now, or none.
func TestARequestThatWasUnderWayWhenTheGatewayLeftTheInstanceSaysWhatHappened(t *testing.T) {
	for name, c := range map[string]struct {
		leave  func(t *testing.T, b *browser, second *fakeInstance)
		status int
		code   string
	}{
		"it was paired with another instance": {
			func(t *testing.T, b *browser, second *fakeInstance) { pairGateway(t, b, second.link()) },
			http.StatusBadGateway, pair.CodeInstanceChanged,
		},
		"it forgot the instance": {
			func(t *testing.T, b *browser, _ *fakeInstance) {
				if response, _ := b.post("/gateway/forget", url.Values{}); response.StatusCode != http.StatusSeeOther {
					t.Fatalf("forgetting answers %d", response.StatusCode)
				}
			},
			http.StatusUnauthorized, pair.CodeGatewayNotPaired,
		},
	} {
		t.Run(name, func(t *testing.T) {
			first, second := startFakeInstance(t), startFakeInstance(t)
			g, server := serveGateway(t, Options{})
			b := pairedBrowser(t, g, server)
			pairGateway(t, b, first.link())
			release := first.holdRequests()
			defer release()

			got := b.later(http.MethodGet, gatedPath, nil, nil)
			waitUntil(t, "the instance to see the request", func() bool { return len(first.requests(gatedPath)) == 1 })
			c.leave(t, b, second)

			answer := within(t, got, "the request")
			refusal := refusalOf(t, answer.status, answer.body)
			if answer.status != c.status || refusal.Code != c.code || refusal.Error == "" {
				t.Errorf("got %d %s", answer.status, answer.body)
			}
		})
	}
}

// The session at the instance is the gateway's: a browser that renews it would take the session away from the
// gateway, and the gateway renews it by itself.
func TestABrowserCannotRenewTheSessionOfTheGateway(t *testing.T) {
	instance := startFakeInstance(t)
	g, server := serveGateway(t, Options{})
	b := pairedBrowser(t, g, server)
	pairGateway(t, b, instance.link())
	session := g.current().session

	response := b.send(http.MethodPost, renewPath, nil, map[string]string{"Origin": b.base})
	content, _ := io.ReadAll(response.Body)
	if refusal := refusalOf(t, response.StatusCode, string(content)); response.StatusCode != http.StatusForbidden || refusal.Code != pair.CodeGatewayRenews {
		t.Errorf("got %d %s", response.StatusCode, content)
	}
	if requests := instance.requests(renewPath); len(requests) != 0 || g.current().session != session {
		t.Errorf("the instance was asked %d times, and the session is %q, want %q", len(requests), g.current().session, session)
	}
	// A browser that is not paired is told that, as for any other route.
	response = unpaired(t, server).send(http.MethodPost, renewPath, nil, nil)
	content, _ = io.ReadAll(response.Body)
	if refusal := refusalOf(t, response.StatusCode, string(content)); response.StatusCode != http.StatusUnauthorized || refusal.Code != pair.CodeNotPaired {
		t.Errorf("got %d %s", response.StatusCode, content)
	}
}
