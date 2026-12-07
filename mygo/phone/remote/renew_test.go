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

package remote

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

// A renewal gives the phone a new session of the same device, which it puts to use; the session that was replaced is
// accepted a while longer, and a renewal that carries it is answered with the same new session, as the server of the
// computer does.
func TestRenewSessionGivesTheDeviceANewSessionAndCanBeAskedAgain(t *testing.T) {
	s := startServer(t)
	client, _ := s.paired(t)
	ctx := t.Context()
	devices := s.server.Devices()
	if len(devices) != 1 {
		t.Fatalf("the paired phone is %d devices of the computer, want 1", len(devices))
	}

	renewed, err := client.RenewSession(ctx)
	if err != nil || renewed == "" || renewed == client.session {
		t.Fatalf("RenewSession = %q, %v, want a session that is not the one that the client has", renewed, err)
	}
	next := client.WithSession(renewed)
	if next.session != renewed || client.session == renewed {
		t.Fatalf("WithSession changed the client it was made from, or did not take the session: %q, %q", client.session, next.session)
	}
	if next.base != client.base || next.client != client.client {
		t.Error("the client with the new session does not keep the connections of the one it comes from")
	}
	if _, err := next.Web(ctx); err != nil {
		t.Fatalf("the new session is not accepted: %v", err)
	}
	// The one that was replaced is still the phone's for a while, and asking again with it gives the session that the first
	// renewal made, so that a renewal whose answer was lost can be sent again.
	if _, err := client.Web(ctx); err != nil {
		t.Errorf("the session that was replaced is refused at once: %v", err)
	}
	again, err := client.RenewSession(ctx)
	if err != nil || again != renewed {
		t.Errorf("asking again with the session that was replaced: %q, %v, want %q", again, err, renewed)
	}
	// It is the same device all along: the computer lists no other.
	if after := s.server.Devices(); len(after) != 1 || after[0].ID != devices[0].ID {
		t.Errorf("the devices of the computer after the renewals: %+v, want the one that paired, %s", after, devices[0].ID)
	}
}

// A server that does not accept the session says so, and a renewal does not pair the phone: a session that never was
// the phone's gets no new one.
func TestRenewSessionOfASessionThatTheServerDoesNotKnowIsUnpaired(t *testing.T) {
	s := startServer(t)
	client, _ := s.client(t, strings.Repeat("0", 32))
	session, err := client.RenewSession(t.Context())
	if !errors.Is(err, ErrUnpaired) || session != "" {
		t.Fatalf("RenewSession = %q, %v, want ErrUnpaired", session, err)
	}
	anonymous, _ := s.client(t, "")
	if _, err := anonymous.RenewSession(t.Context()); !errors.Is(err, ErrUnpaired) {
		t.Errorf("without a session: %v, want ErrUnpaired", err)
	}
}

// A server that has no such route is older than the phone, which is told by ErrNotFound; one that answers
// with a success and no session, or with another status, is no server of vfox+ that renews.
func TestRenewSessionSaysWhatItDoesNotUnderstand(t *testing.T) {
	for name, c := range map[string]struct {
		answer func(http.ResponseWriter, *http.Request)
		check  func(error) bool
	}{
		"a server that is older": {
			func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
			func(err error) bool { return errors.Is(err, ErrNotFound) },
		},
		"a session that is refused": {
			func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", http.StatusUnauthorized) },
			func(err error) bool { return errors.Is(err, ErrUnpaired) },
		},
		"an answer without a session": {
			func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) },
			func(err error) bool { return err != nil && strings.Contains(err.Error(), "sent none") },
		},
		"a page": {
			func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("<html>")) },
			func(err error) bool {
				var failed *APIError
				return errors.As(err, &failed) && failed.Status == http.StatusOK
			},
		},
	} {
		fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/api/session/renew" {
				t.Errorf("%s: asked for %s %s", name, r.Method, r.URL.Path)
			}
			if cookie, err := r.Cookie(sessionCookie); err != nil || cookie.Value != "kept" {
				t.Errorf("%s: the session that the phone sends is %v, %v, want kept", name, cookie, err)
			}
			c.answer(w, r)
		}))
		base, err := url.Parse(fake.URL)
		if err != nil {
			t.Fatal(err)
		}
		client, err := New(base, nil, "kept")
		if err != nil {
			t.Fatal(err)
		}
		if session, err := client.RenewSession(context.Background()); session != "" || !c.check(err) {
			t.Errorf("%s: RenewSession = %q, %v", name, session, err)
		}
		fake.Close()
	}
}

// startShortLivedServer is a server of the desktop whose sessions last ttl, with a certificate of its own: the session of a
// phone that does not renew it ends, as it does after a day.
func startShortLivedServer(t *testing.T, ttl time.Duration) *testServer {
	t.Helper()
	certFile, keyFile, fingerprint, err := pair.EnsureServerCert(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	pairOfFiles, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		t.Fatal(err)
	}
	control := &fakeControl{}
	server, err := pair.NewServer(pair.Options{
		Workspace:   newModel(t, testsupport.FixtureRunner(), t.TempDir()).Workspace(),
		TLSCertFile: certFile,
		TLSKeyFile:  keyFile,
		Control:     control,
		SessionTTL:  ttl,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	base, err := url.Parse(server.BaseURL())
	if err != nil {
		t.Fatal(err)
	}
	return &testServer{server: server, base: base, fingerprint: fingerprint, certificate: pairOfFiles.Certificate[0], control: control}
}

// A phone that renews its session stays paired past the time that a session lasts, and one that does not has to pair again
// when it ends: the reason that the phone renews.
func TestAPhoneThatRenewsStaysPairedPastTheLifeOfASession(t *testing.T) {
	const lifetime = 2 * time.Second
	s := startShortLivedServer(t, lifetime)
	renewing, _ := s.paired(t)
	neglected, _ := s.paired(t)
	ctx := t.Context()

	start := time.Now()
	for time.Since(start) < lifetime+time.Second {
		time.Sleep(lifetime / 4)
		value, err := renewing.RenewSession(ctx)
		if err != nil {
			t.Fatalf("renewing after %v: %v", time.Since(start), err)
		}
		renewing = renewing.WithSession(value)
		if _, err := renewing.Web(ctx); err != nil {
			t.Fatalf("the session that was renewed is refused after %v: %v", time.Since(start), err)
		}
	}
	if _, err := neglected.Web(ctx); !errors.Is(err, ErrUnpaired) {
		t.Errorf("a phone that never renewed, after %v, which is more than the life of a session: %v, want ErrUnpaired", time.Since(start), err)
	}
	if _, err := renewing.Web(ctx); err != nil {
		t.Errorf("the phone that renewed, after %v: %v", time.Since(start), err)
	}
}
