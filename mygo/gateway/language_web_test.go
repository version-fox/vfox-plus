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
	"net/http"
	"os"
	"strings"
	"testing"
)

// The web interface keeps the language of its page in the cookie in which the gateway keeps the choice of its pages, with
// the values that the gateway reads: the two are in one language, whichever the person chose it on. They were kept in two
// places, the storage of the browser and this cookie, and neither page saw the choice made on the other.
func TestTheWebInterfaceKeepsItsLanguageInTheCookieOfTheGateway(t *testing.T) {
	source, err := os.ReadFile("../web/src/page-language.ts")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), `languageCookie = "`+languageCookie+`"`) {
		t.Errorf("mygo/web/src/page-language.ts keeps the language in another cookie than %s", languageCookie)
	}
	// What the interface writes is what the pages of the gateway read.
	for value, want := range map[string]language{"en": english, "zh": chinese} {
		request, err := http.NewRequest(http.MethodGet, "https://gateway.example/", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Accept-Language", "fr")
		request.Header.Set("Cookie", languageCookie+"="+value)
		if got, asked := languageOf(request); got != want || asked {
			t.Errorf("a cookie of %q is the language %q (asked %v), want %q", value, got, asked, want)
		}
		if !strings.Contains(string(source), `"`+value+`"`) {
			t.Errorf("mygo/web/src/page-language.ts does not write %q", value)
		}
	}
}
