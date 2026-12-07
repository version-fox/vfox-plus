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

// Package loopback pairs a tool with the application as the browser of the
// computer is paired with it: by the link to the server that the application
// keeps on the loopback interface, in plain HTTP, which the end-to-end build
// writes to the file that VFOX_PLUS_E2E_LINK names. A POST of the link answers
// 204 with the session cookie (a GET only shows a page about the link, and uses
// nothing up), which is Secure: a cookie jar does not send it back over plain
// HTTP, so the tool sends it by hand, as the Cookie header of Session.Cookie.
//
// vfxtool phone-link (and measure-apk through it), measure-lightweight and
// gateway-check pair so. The gateway names the cookie of its own browsers after
// itself (vfox-plus-gateway-<id>), and they keep it in a jar, over HTTPS: that is
// not this.
package loopback

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// CookieName is the name of the session cookie of the servers of the
// application.
const CookieName = "vfox-plus-session"

// connectPath begins the path of a pairing link; the token ends it.
const connectPath = "/auth/connect/"

// Session is a tool that is paired with the loopback server of the application.
type Session struct {
	// Base is the address of the server, without a path:
	// http://127.0.0.1:43123.
	Base string
	// Value is the value of the session cookie.
	Value string
}

// Cookie is the Cookie header that carries the session, to send by hand.
func (s Session) Cookie() string { return CookieName + "=" + s.Value }

// Split returns the address of the server of a link to the loopback server of
// the application, and its token. The link is the one that the application
// writes for a browser of this computer, white space around it aside: plain HTTP
// on the loopback interface, /auth/connect/<token>. The error does not name the
// link, which is a secret until it is used.
func Split(link string) (base, token string, err error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || u.Scheme != "http" || !isLoopback(u.Hostname()) || !strings.HasPrefix(u.Path, connectPath) || u.Path == connectPath {
		return "", "", errors.New("not a link to the loopback server of the application (http://127.0.0.1:<port>/auth/connect/<token>)")
	}
	return u.Scheme + "://" + u.Host, strings.TrimPrefix(u.Path, connectPath), nil
}

// isLoopback reports whether host is the loopback interface.
func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Pair uses the one-time token of link, which Split takes, with client, by a
// POST of the link, and returns the session that the server gives: the answer
// must be 204, with the session cookie. No redirect is followed, whatever client
// does: the session is in the answer to the link. The errors name neither the
// link nor its token.
func Pair(ctx context.Context, client *http.Client, link string) (Session, error) {
	base, token, err := Split(link)
	if err != nil {
		return Session{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, base+connectPath+token, nil)
	if err != nil {
		return Session{}, errors.New("the pairing link is no address")
	}
	once := *client
	once.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := once.Do(request)
	if err != nil {
		var unreached *url.Error
		if errors.As(err, &unreached) {
			err = unreached.Err
		}
		return Session{}, fmt.Errorf("POST %s<token>: %w", connectPath, err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<16))
		_ = response.Body.Close()
	}()
	if response.StatusCode != http.StatusNoContent {
		return Session{}, fmt.Errorf("the pairing link answered %s, want 204", response.Status)
	}
	for _, cookie := range response.Cookies() {
		if cookie.Name == CookieName && cookie.Value != "" {
			return Session{Base: base, Value: cookie.Value}, nil
		}
	}
	return Session{}, fmt.Errorf("the pairing link gave no session: it set no %s cookie", CookieName)
}
