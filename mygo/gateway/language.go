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
	"slices"
	"strconv"
	"strings"
	"time"
)

// The pages of the gateway are in one language at a time: English or Simplified Chinese, as the application is
// (docs/en/dev/i18n.md). The language is what the person chose on the page, which the gateway remembers in a cookie, and
// else what the browser asks for in Accept-Language, and else English.

// language is a language of the pages.
type language string

const (
	english language = "en"
	chinese language = "zh"
)

// languageCookie is where the gateway remembers the language that a person chose: nothing but that, for a year, and no
// more than the name of a language. It is not the cookie of a session, which it must not be mistaken for, and it is made
// only when the person chooses.
const languageCookie = "vfox-plus-gateway-language"

// languageLife is how long a choice of language is remembered.
const languageLife = 365 * 24 * time.Hour

// tag is the language as the pages say it in the lang attribute and in Content-Language: the tag that the web interface
// puts on its own page for Simplified Chinese.
func (l language) tag() string {
	if l == chinese {
		return "zh-CN"
	}
	return "en"
}

// languageChoice is a language that a person may choose, on the page that says it.
type languageChoice struct {
	// Code is what the link of the choice says (?lang=zh), and Tag the lang of its name.
	Code, Tag string
	// Name is the language in itself: the names of languages are always written in their own language.
	Name    string
	Current bool
}

// choices are the languages that a person may choose from, the one that the page is in marked.
func choices(current language) []languageChoice {
	return []languageChoice{
		{Code: string(english), Tag: english.tag(), Name: "English", Current: current == english},
		{Code: string(chinese), Tag: chinese.tag(), Name: "简体中文", Current: current == chinese},
	}
}

// tagLanguage is the language that a language tag asks for, if the pages have it: English for any English, and
// Simplified Chinese for every Chinese, as the application does for the locales of the desktop.
func tagLanguage(tag string) (language, bool) {
	primary, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(tag)), "-")
	switch primary {
	case "en":
		return english, true
	case "zh":
		return chinese, true
	}
	return "", false
}

// acceptedLanguage is the language that an Accept-Language header asks for first, among those that the pages are in,
// in the order that the weights say (the order that it is written in, for equal weights). A header that asks for none of
// them, or for none, is English.
func acceptedLanguage(header string) language {
	type asked struct {
		tag    string
		weight float64
	}
	var wanted []asked
	for part := range strings.SplitSeq(header, ",") {
		tag, parameters, _ := strings.Cut(part, ";")
		tag, weight := strings.TrimSpace(tag), 1.0
		for parameter := range strings.SplitSeq(parameters, ";") {
			if name, value, ok := strings.Cut(strings.TrimSpace(parameter), "="); ok && strings.EqualFold(strings.TrimSpace(name), "q") {
				if parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil {
					weight = parsed
				}
			}
		}
		if tag != "" && weight > 0 {
			wanted = append(wanted, asked{tag, weight})
		}
	}
	slices.SortStableFunc(wanted, func(a, b asked) int {
		switch {
		case a.weight > b.weight:
			return -1
		case a.weight < b.weight:
			return 1
		}
		return 0
	})
	for _, want := range wanted {
		if found, ok := tagLanguage(want.tag); ok {
			return found
		}
	}
	return english
}

// languageOf is the language of a page for the request, and whether the person chose it with this request (?lang=), which
// is when the gateway remembers it. A choice that is no language of the pages is not one.
func languageOf(request *http.Request) (chosen language, asked bool) {
	if found, ok := tagLanguage(request.URL.Query().Get("lang")); ok {
		return found, true
	}
	if cookie, err := request.Cookie(languageCookie); err == nil {
		if found, ok := tagLanguage(cookie.Value); ok {
			return found, false
		}
	}
	return acceptedLanguage(request.Header.Get("Accept-Language")), false
}

// rememberLanguage is the cookie that keeps a choice. It is Secure as the other cookie of the gateway is (the browsers send
// it back over plain HTTP to a loopback address). It is not HttpOnly: the web interface, which the gateway serves, reads it
// as the language of its own page and writes it when the person chooses one there (mygo/web/src/page-language.ts), so that
// the pages of the gateway and the interface are in one language. It holds the name of a language and nothing else.
func rememberLanguage(chosen language) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // G124: the web interface reads it, and it holds nothing but the name of a language.
		Name:     languageCookie,
		Value:    string(chosen),
		Path:     "/",
		MaxAge:   int(languageLife.Seconds()),
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
}
