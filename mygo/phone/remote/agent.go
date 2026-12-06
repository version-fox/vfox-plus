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
	"net/http"
	"strings"
	"sync/atomic"
	"unicode"
)

// Product is the name that the phone gives itself in the User-Agent of its requests. The
// computer lists a paired device by the User-Agent of the request that paired it: a device
// that names this product is a phone, and the comment after the version is the model that
// the list says of it. It is the PhoneAgent of mygo/pair, which a test keeps it equal to;
// the package does not import the server.
const Product = "vfox-plus-phone"

const (
	// unknownVersion stands for the version of a build that does not know its own, such as
	// one that runs from the source.
	unknownVersion = "dev"
	// maxModel is the most characters of the model that the User-Agent says. The computer
	// keeps the first 64 of what it is told.
	maxModel = 64
)

// UserAgent returns the User-Agent of the phone, "vfox-plus-phone/<version> (<model>)":
// the product, the version of the app and, in parentheses, the model of the phone, left out
// where it is not known. The computer reads the model up to the first closing parenthesis,
// so the parentheses of a model are dropped, with what cannot be printed; a model is cut to
// maxModel characters. A version that is empty, or has nothing but what a version cannot
// have (a space, a slash), is "dev".
func UserAgent(version, model string) string {
	agent := Product + "/" + versionToken(version)
	if model = modelComment(model); model != "" {
		agent += " (" + model + ")"
	}
	return agent
}

// versionToken is version as the token that follows the product: its letters, digits and
// ".", "-", "_", "+" and "~", or unknownVersion where it has none.
func versionToken(version string) string {
	token := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', strings.ContainsRune("._-+~", r):
			return r
		}
		return -1
	}, version)
	if token == "" {
		return unknownVersion
	}
	return token
}

// modelComment is model as the text of the comment of a User-Agent: printable, without
// parentheses, and at most maxModel characters long.
func modelComment(model string) string {
	model = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '(' || r == ')' || r == unicode.ReplacementChar || !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, model))
	if runes := []rune(model); len(runes) > maxModel {
		model = strings.TrimSpace(string(runes[:maxModel]))
	}
	return model
}

// userAgent is what the requests of every client say from, which SetUserAgent changes. It
// is nil until then, and the requests say the product with no version.
var userAgent atomic.Pointer[string]

// SetUserAgent sets the User-Agent that the requests of every client send from then on, to
// UserAgent(version, model). The app sets it once, when it knows its version and the model
// of the phone; before that its requests name the product only, which is all that the
// computer needs to list the phone as one, but for its model.
func SetUserAgent(version, model string) {
	agent := UserAgent(version, model)
	userAgent.Store(&agent)
}

// currentUserAgent returns the User-Agent that a request says now.
func currentUserAgent() string {
	if agent := userAgent.Load(); agent != nil {
		return *agent
	}
	return UserAgent("", "")
}

// agentTransport sends the User-Agent of the phone with every request that it carries. The
// calls, the pairing and the event stream build their requests apart, and one of them that
// said nothing would go out as Go's own, which the computer lists as another device.
type agentTransport struct {
	next http.RoundTripper
}

// RoundTrip implements http.RoundTripper. The request that it is given is left as it is.
func (t agentTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	request.Header.Set("User-Agent", currentUserAgent())
	return t.next.RoundTrip(request)
}

// CloseIdleConnections closes the idle connections of the transport underneath, which is
// what http.Client.CloseIdleConnections asks of a transport that has them.
func (t agentTransport) CloseIdleConnections() {
	if idle, ok := t.next.(interface{ CloseIdleConnections() }); ok {
		idle.CloseIdleConnections()
	}
}
