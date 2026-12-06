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
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// What goes wrong with a link that was pasted is said by a code and its values, which the pages say in their language, and
// by the English text that the log and the answers of the API have.
func TestWhatGoesWrongWithALinkIsSaidByACodeAndInEnglish(t *testing.T) {
	for link, want := range map[string]struct {
		code   string
		params []string
		text   string
	}{
		"":                                 {problemLinkNotALink, nil, "that is not a pairing link of vfox+: it looks like https://192.168.1.20:8369/auth/connect/…"},
		"hello":                            {problemLinkNotALink, nil, ""},
		"ftp://x/auth/connect/abcdef0123":  {problemLinkScheme, nil, "a pairing link of vfox+ begins with https:// (or http:// for the computer's own address)"},
		"https://host/other/abcdef0123":    {problemLinkNotALink, nil, ""},
		"https://host:8369/auth/connect/a": {problemLinkNotALink, nil, ""},
		"https://u:p@host:8369/auth/connect/abcdef0123":   {problemLinkNotALink, nil, ""},
		"https://127.1/auth/connect/abcdef0123":           {problemLinkHost, []string{"host", "127.1"}, `"127.1" is not a host name or an IP address`},
		"https://999.1.1.1/auth/connect/abcdef0123":       {problemLinkIP, []string{"host", "999.1.1.1"}, `"999.1.1.1" is not an IP address`},
		"https://host:70000/auth/connect/abcdef0123":      {problemLinkPort, []string{"port", "70000"}, `"70000" is not a port`},
		"http://192.168.1.2:8369/auth/connect/abcdef0123": {problemLinkPlainHTTP, nil, "vfox+ serves plain HTTP only on the loopback address"},
	} {
		_, _, err := parseLink(link)
		if err == nil {
			t.Errorf("%q is a link", link)
			continue
		}
		found := problemOf(err)
		if found.Code != want.code || strings.Join(found.Params, ",") != strings.Join(want.params, ",") {
			t.Errorf("%q is said as %s %v, want %s %v", link, found.Code, found.Params, want.code, want.params)
		}
		if !strings.Contains(err.Error(), want.text) {
			t.Errorf("%q says %q in English, want %q", link, err.Error(), want.text)
		}
		if _, ok := texts[english]["p."+found.Code]; !ok {
			t.Errorf("%q: the pages have no sentence for %s", link, found.Code)
		}
	}
}

func TestWhatNoSentenceIsMadeForIsSaidAsAFailureWithWhatItSaid(t *testing.T) {
	found := problemOf(errors.New("no TLS connection"))
	if found.Code != problemFailed || found.Detail != "No TLS connection" {
		t.Errorf("problemOf = %+v", found)
	}
	// What the instance answered, and that it gave no session, have sentences of their own, and the refusal of a link keeps its.
	if found := problemOf(newReason(problemPairingAnswer, "vfox+ answered 500", "status", "500 Internal Server Error")); found.Code != problemPairingAnswer || found.Params[1] != "500 Internal Server Error" {
		t.Errorf("problemOf = %+v", found)
	}
	if !errors.Is(errRefused, errRefused) || problemOf(errRefused).Code != problemLinkRefused || !strings.Contains(errRefused.Error(), "was used already or has expired") {
		t.Errorf("the refusal of a link: %+v", problemOf(errRefused))
	}
}

// An instance that cannot be reached is said with the address, what the system said and, for the address of the container itself,
// what to do; a certificate that is not the one that was trusted is said with both fingerprints. The API keeps its own refusal.
func TestAnInstanceThatCannotBeReachedIsSaidInTheWordsOfThePage(t *testing.T) {
	loopback := newUpstream(mustURL(t, "https://127.0.0.1:8369"), nil, nil).unreachable(errors.New("dial tcp 127.0.0.1:8369: connect: connection refused"))
	found := loopback.problem()
	if found.Code != pair.CodeInstanceUnreachable || found.Detail != "dial tcp 127.0.0.1:8369: connect: connection refused" || found.Hint != problemLoopbackHint ||
		strings.Join(found.Params, ",") != "address,127.0.0.1:8369" {
		t.Errorf("a loopback address: %+v", found)
	}
	if loopback.refusal.Code != pair.CodeInstanceUnreachable || !strings.Contains(loopback.refusal.Error, "inside a container") || !strings.Contains(loopback.refusal.Params["reason"], "inside a container") {
		t.Errorf("the refusal of the API changed: %+v", loopback.refusal)
	}
	if other := newUpstream(mustURL(t, "https://192.168.1.20:8369"), nil, nil).unreachable(errors.New("timeout")).problem(); other.Hint != "" {
		t.Errorf("an address that is the computer's own has a hint: %+v", other)
	}

	// A certificate that is not the one that was trusted.
	now := time.Now()
	trusted, err := x509.ParseCertificate(selfSigned(t, []string{"a.example"}, nil, now.Add(-time.Hour), now.Add(time.Hour)).Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	shown, err := x509.ParseCertificate(selfSigned(t, []string{"a.example"}, nil, now.Add(-time.Hour), now.Add(time.Hour)).Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	failure := &tls.CertificateVerificationError{UnverifiedCertificates: []*x509.Certificate{shown}, Err: errors.New("x509: unknown authority")}
	changed := newUpstream(mustURL(t, "https://a.example:8369"), trusted, nil).unreachable(failure).problem()
	if changed.Code != pair.CodeInstanceCertificate || changed.Detail != "" || changed.Hint != "" ||
		strings.Join(changed.Params, ",") != "address,a.example:8369,fingerprint,"+pair.Fingerprint(shown.Raw)+",trusted,"+pair.Fingerprint(trusted.Raw) {
		t.Errorf("a certificate that changed: %+v", changed)
	}

	// Each says itself, in each language, on the page of a gateway that is paired with nothing.
	for _, c := range []struct {
		found problem
		want  map[string]string
	}{
		{found, map[string]string{"en": "Cannot reach vfox+ at 127.0.0.1:8369", "zh": "无法连接 127.0.0.1:8369 上的 vfox+"}},
		{changed, map[string]string{"en": "is not the one that was trusted", "zh": "不是之前信任的那个"}},
	} {
		for lang, ask := range map[string]string{"en": askEnglish, "zh": askChinese} {
			request := httptest.NewRequest(http.MethodPost, "/gateway/connect", nil)
			request.Header.Set("Accept-Language", ask)
			recorder := httptest.NewRecorder()
			render(recorder, request, http.StatusBadGateway, view{Page: pageHome, State: stateUnpaired, Problem: &c.found})
			if body := recorder.Body.String(); !strings.Contains(plainText(body), c.want[lang]) || !strings.Contains(body, `role="alert"`) {
				t.Errorf("%s: the page does not say %q: %s", lang, c.want[lang], plainText(body))
			}
		}
	}
}
