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
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
)

// The error of an answer that refuses has what the computer said of why: its message, in English, and the code and the
// values that a client says in its own words. What is not text is left out, and an answer that has no code, as that of a computer from
// before the codes or one that passes on what vfox said, has none.
func TestTheErrorOfAnAnswerHasItsMessageItsCodeAndItsValues(t *testing.T) {
	long := strings.Repeat("x", 2*maxMessageRunes)
	for name, tc := range map[string]struct {
		body string
		want APIError
	}{
		"a refusal with its code": {
			`{"error":"Choose a port between 1024 and 65535.","code":"invalidPort","params":{"min":"1024","max":"65535"}}`,
			APIError{Message: "Choose a port between 1024 and 65535.", Code: "invalidPort", Params: map[string]string{"min": "1024", "max": "65535"}},
		},
		"a refusal with no values": {
			`{"error":"No such task.","code":"noSuchTask"}`,
			APIError{Message: "No such task.", Code: "noSuchTask"},
		},
		"what vfox said": {`{"error":"exit status 1: no such file"}`, APIError{Message: "exit status 1: no such file"}},
		"values that are text only": {
			`{"error":"x","code":"noDirectory","params":{"path":"/tmp","n":3,"list":["a"],"none":null}}`,
			APIError{Message: "x", Code: "noDirectory", Params: map[string]string{"path": "/tmp"}},
		},
		"a code that is no text":  {`{"error":"x","code":7,"params":"nothing"}`, APIError{Message: "x"}},
		"values that are no list": {`{"error":"x","code":"a","params":["b"]}`, APIError{Message: "x", Code: "a"}},
		"no values that are text": {`{"error":"x","code":"a","params":{"n":3}}`, APIError{Message: "x", Code: "a"}},
		"a body that is no JSON":  {"Not paired. Open a pairing link first.\n", APIError{Message: "Not paired. Open a pairing link first."}},
		"a body that is no object": {
			`["a"]`, APIError{Message: `["a"]`},
		},
		"a message and a value that are long": {
			`{"error":"` + long + `","code":"noDirectory","params":{"path":"` + long + `"}}`,
			APIError{Message: long[:maxMessageRunes], Code: "noDirectory", Params: map[string]string{"path": long[:maxMessageRunes]}},
		},
	} {
		got := newAPIError(http.StatusBadRequest, []byte(tc.body))
		tc.want.Status = http.StatusBadRequest
		if !reflect.DeepEqual(*got, tc.want) {
			t.Errorf("%s: got %+v, want %+v", name, *got, tc.want)
		}
	}
}

// The refusals that the real server makes carry their codes and the values of their messages, which the phone says in its own
// words in both languages with none of them left unsaid.
func TestTheRefusalsOfTheServerAreSaidInTheLanguageOfTheApp(t *testing.T) {
	s := startServer(t)
	client, _ := s.paired(t)
	ctx := t.Context()
	t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
	low := 80
	for name, tc := range map[string]struct {
		call   func() error
		code   string
		values []string
		status int
	}{
		"a port of the system": {
			func() error { _, err := client.PutWeb(ctx, WebPatch{Port: &low}); return err },
			"invalidPort", []string{"1024", "65535"}, http.StatusBadRequest,
		},
		"a version that is a flag": {
			func() error {
				_, err := client.StartTask(ctx, TaskRequest{Operation: RequestInstall, Sdk: "go", Version: "-x"})
				return err
			},
			"invalidVersion", []string{"-x"}, http.StatusBadRequest,
		},
		"a name of a version that cannot be one": {
			func() error {
				_, err := client.StartTask(ctx, TaskRequest{Operation: RequestLink, Sdk: "nodejs", Version: "latest", Path: "/usr/local"})
				return err
			},
			"linkNameInvalid", []string{"latest"}, http.StatusBadRequest,
		},
		"a name of a version that is installed": {
			func() error {
				_, err := client.StartTask(ctx, TaskRequest{Operation: RequestLink, Sdk: "nodejs", Version: "24.11.1", Path: "/usr/local"})
				return err
			},
			"linkNameInstalled", []string{"nodejs", "24.11.1"}, http.StatusBadRequest,
		},
		"a plugin that is no plugin": {
			func() error {
				_, err := client.StartTask(ctx, TaskRequest{Operation: RequestInstall, Sdk: "bad name", Version: "1"})
				return err
			},
			"invalidPluginName", []string{"bad name"}, http.StatusBadRequest,
		},
	} {
		err := tc.call()
		var refused *APIError
		if !errors.As(err, &refused) || refused.Status != tc.status || refused.Code != tc.code || refused.Message == "" {
			t.Errorf("%s: %v, want a refusal %d with the code %s and its message in English", name, err, tc.status, tc.code)
			continue
		}
		for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
			i18n.SetLanguage(lang)
			text, said := i18n.Refusal(refused.Code, refused.Params)
			if !said || strings.ContainsAny(text, "{}") {
				t.Errorf("%s in %s: %q, %v; want the words of the code, with its values in them", name, lang, text, said)
			}
			for _, value := range tc.values {
				if !strings.Contains(text, value) {
					t.Errorf("%s in %s: %q does not name %q", name, lang, text, value)
				}
			}
		}
	}
}
