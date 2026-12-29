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

package loopback

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSplit(t *testing.T) {
	base, token, err := Split("http://127.0.0.1:43123/auth/connect/abc\n")
	if err != nil || base != "http://127.0.0.1:43123" || token != "abc" {
		t.Fatalf("Split = %q, %q, %v", base, token, err)
	}
	for _, link := range []string{"http://localhost:8369/auth/connect/abc", "http://[::1]:8369/auth/connect/abc"} {
		if _, _, err := Split(link); err != nil {
			t.Errorf("Split(%q): %v", link, err)
		}
	}
	for _, link := range []string{
		"https://127.0.0.1:43123/auth/connect/abc", // Not the plain loopback server of the build.
		"http://10.0.2.2:43123/auth/connect/abc",   // Not the loopback interface.
		"http://127.0.0.1:43123/app",
		"http://127.0.0.1:43123/auth/connect/",
		"://",
		"",
	} {
		if _, _, err := Split(link); err == nil {
			t.Errorf("Split(%q) succeeded", link)
		} else if strings.Contains(err.Error(), "abc") {
			t.Errorf("the error names the token: %v", err)
		}
	}
}

// application is a loopback server that answers its links as the application does, with the Set-Cookie headers that
// a path names. Only a POST pairs: a GET or a HEAD of a link is a page about it, with no cookie, as the application
// answers a browser or a link-preview bot.
func application(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch path := r.URL.Path; {
		case strings.HasPrefix(path, "/auth/connect/") && r.Method != http.MethodPost:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, "<!doctype html><title>Pairing link of vfox+</title>")
		case path == "/auth/connect/good":
			http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "s1", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
			w.WriteHeader(http.StatusNoContent)
		case path == "/auth/connect/raw":
			// The attributes that the application writes, after another cookie.
			w.Header().Add("Set-Cookie", "other=1")
			w.Header().Add("Set-Cookie", "vfox-plus-session=abc123; Path=/; Secure; HttpOnly; SameSite=Lax")
			w.WriteHeader(http.StatusNoContent)
		case path == "/auth/connect/redirect":
			http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "s2", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
			http.Redirect(w, r, "/auth/connect/good", http.StatusSeeOther)
		case path == "/auth/connect/page":
			_, _ = io.WriteString(w, "a page, to a POST too")
		case strings.HasPrefix(path, "/auth/connect/nocookie"):
			// The headers without a session that measure-lightweight read by hand.
			for _, header := range strings.Split(strings.TrimPrefix(path, "/auth/connect/nocookie"), "|") {
				if header != "" {
					w.Header().Add("Set-Cookie", header)
				}
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// The tool pairs by a POST of the link, which is what pairs at the application: a GET would be answered with a page
// about the link, and no session.
func TestPairTakesTheSessionFromTheAnswerToTheLink(t *testing.T) {
	server := application(t)
	for path, want := range map[string]string{"/auth/connect/good\n": "s1", "/auth/connect/raw": "abc123"} {
		session, err := Pair(context.Background(), server.Client(), server.URL+path)
		if err != nil || session.Base != server.URL || session.Value != want {
			t.Errorf("%q: %+v, %v", path, session, err)
		}
		if got := session.Cookie(); got != "vfox-plus-session="+want {
			t.Errorf("%q: the header is %q", path, got)
		}
	}
}

func TestPairRefusesALinkThatGivesNoSession(t *testing.T) {
	server := application(t)
	for path, wants := range map[string][]string{
		"/auth/connect/page":     {"want 204"},
		"/auth/connect/redirect": {"303", "want 204"},
		"/auth/connect/nocookie": {"no session", "no vfox-plus-session cookie"},
		// What measure-lightweight read by hand: no cookie, another one, an empty value and no value.
		"/auth/connect/nocookie|other=1|vfox-plus-session=|vfox-plus-session": {"no session"},
	} {
		_, err := Pair(context.Background(), server.Client(), server.URL+path)
		for _, want := range wants {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %v, want an error that says %q", path, err, want)
			}
		}
	}
}

// A link is a secret until it is used: no error names it, nor its token, not even that of a server that is not there.
func TestPairNamesNoToken(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	server := application(t)
	for _, link := range []string{
		"http://" + address + "/auth/connect/secret-token",
		server.URL + "/auth/connect/secret-token",
		"http://192.0.2.1/auth/connect/secret-token",
	} {
		_, err := Pair(context.Background(), server.Client(), link)
		if err == nil || strings.Contains(err.Error(), "secret-token") {
			t.Errorf("an error that names the token: %v", err)
		}
	}
}
