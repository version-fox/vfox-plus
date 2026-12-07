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
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

var (
	placeholderPattern = regexp.MustCompile(`\{[a-zA-Z]+\}`)
	markupPattern      = regexp.MustCompile(`</?[a-z]+>`)
)

func keysOf(table map[string]string) []string {
	keys := make([]string, 0, len(table))
	for key := range table {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// The two languages say the same things: the same texts, naming the same values and marked up the same way. What one of them
// has and the other lacks would be a page that falls back to the other language, which is what the pages do not do.
func TestTheTextsOfTheTwoLanguagesAgree(t *testing.T) {
	en, zh := texts[english], texts[chinese]
	for _, key := range keysOf(en) {
		other, ok := zh[key]
		if !ok {
			t.Errorf("%s has no text in Chinese", key)
			continue
		}
		counts := func(text string, pattern *regexp.Regexp) string {
			found := pattern.FindAllString(text, -1)
			sort.Strings(found)
			return strings.Join(found, " ")
		}
		if got, want := counts(other, placeholderPattern), counts(en[key], placeholderPattern); got != want {
			t.Errorf("%s names the values %q in Chinese and %q in English", key, got, want)
		}
		if got, want := counts(other, markupPattern), counts(en[key], markupPattern); got != want {
			t.Errorf("%s is marked up as %q in Chinese and %q in English", key, got, want)
		}
		if hasHan(en[key]) || !hasHan(other) {
			t.Errorf("%s: the text in English has Chinese in it (%t) or the text in Chinese has none (%t)", key, hasHan(en[key]), !hasHan(other))
		}
	}
	for _, key := range keysOf(zh) {
		if _, ok := en[key]; !ok {
			t.Errorf("%s has no text in English", key)
		}
	}
}

// The Chinese is written as the rest of the product is (docs/en/dev/i18n.md): full-width punctuation, and a space between
// Chinese and the Latin letters or the numbers that are next to it.
func TestTheChineseOfThePagesIsWrittenInTheStyleOfTheProduct(t *testing.T) {
	spaced := regexp.MustCompile(`\p{Han}[A-Za-z0-9]|[A-Za-z0-9+]\p{Han}`)
	ascii := regexp.MustCompile(`\p{Han}[,.:;?!()]`)
	for _, key := range keysOf(texts[chinese]) {
		text := markupPattern.ReplaceAllString(texts[chinese][key], "")
		text = placeholderPattern.ReplaceAllString(text, "")
		for _, found := range spaced.FindAllString(text, -1) {
			t.Errorf("%s: no space between Chinese and what is next to it, %q", key, found)
		}
		for _, found := range ascii.FindAllString(text, -1) {
			t.Errorf("%s: punctuation of Latin text after Chinese, %q", key, found)
		}
	}
}

// Only the markup that the pages mean to have: code and emphasis, closed.
func TestTheTextsHoldNothingButCodeAndEmphasis(t *testing.T) {
	for language, table := range texts {
		for _, key := range keysOf(table) {
			text := table[key]
			for _, tag := range []string{"code", "strong"} {
				if opened, closed := strings.Count(text, "<"+tag+">"), strings.Count(text, "</"+tag+">"); opened != closed {
					t.Errorf("%s in %s: %d <%s> and %d closing", key, language, opened, tag, closed)
				}
			}
			if rest := markupPattern.ReplaceAllStringFunc(text, func(tag string) string {
				if strings.Trim(tag, "</>") == "code" || strings.Trim(tag, "</>") == "strong" {
					return ""
				}
				return tag
			}); strings.ContainsAny(rest, "<>&") {
				t.Errorf("%s in %s has markup or a character that is not text: %s", key, language, text)
			}
		}
	}
}

// errorPages are the keys of the pages that refuse a request (the part of "e.CODE.title" between the dots), and whether each tells
// what to do. problemCodes are the sentences about what went wrong, and their second sentences.
var (
	errorPages = map[string]bool{
		"linkInvalid": true, "notPaired": true, "crossSite": true, "tooLarge": true, "invalidRequest": true, "tooSlow": true,
		"notFound": false, "methodNotAllowed": false,
	}
	problemCodes = []string{
		problemLinkNotALink, problemLinkScheme, problemLinkHost, problemLinkIP, problemLinkPort, problemLinkPlainHTTP, problemLinkRefused,
		problemPairingAnswer, problemPairingNone, problemTrustNotHTTPS, problemTrustChanged, problemTrustNoNames, problemFailed,
		pair.CodeInstanceUnreachable, pair.CodeInstanceCertificate, problemLoopbackHint,
	}
)

// Every text that a page says is in the catalogue, and every text of the catalogue is said by a page: the catalogue is not a place
// to forget what nothing says.
func TestEveryTextThatAPageSaysIsInTheCatalogueAndNoOtherIs(t *testing.T) {
	used := map[string]bool{}
	for _, m := range regexp.MustCompile(`\.T "([A-Za-z.]+)"`).FindAllStringSubmatch(pageSource, -1) {
		used[m[1]] = true
	}
	for _, page := range append(heroPages(), view{Page: pageForget}) {
		for _, language := range []language{english, chinese} {
			page.Lang = language
			if page.Heading() == "" {
				t.Errorf("the page %s %s has no heading in %s", page.Page, page.State, language)
			}
		}
	}
	for _, key := range []string{"introTitle", "connectTitle", "unpairedTitle", "endedTitle", "pairedTitle", "trustTitle", "inviteTitle", "forgetPageTitle"} {
		used[key] = true
	}
	// The times that the list of the browsers says, which Ago chooses by how long ago a thing was, in both languages.
	for key, ago := range map[string]time.Duration{
		"agoNow": 59 * time.Second, "agoMinute": time.Minute, "agoMinutes": 5 * time.Minute, "agoHour": 119 * time.Minute, "agoHours": 5 * time.Hour,
	} {
		for _, language := range []language{english, chinese} {
			if got, want := (&view{Lang: language}).Ago(ago), strings.ReplaceAll(texts[language][key], "{n}", "5"); got != want {
				t.Errorf("%v ago is %q in %s, want %q, the text %s", ago, got, language, want, key)
			}
		}
		used[key] = true
	}
	for code, todo := range errorPages {
		used["e."+code+".title"], used["e."+code+".body"] = true, true
		view := view{Code: code}
		if view.HasTodo() != todo {
			t.Errorf("the page %s says what to do: %t, want %t", code, view.HasTodo(), todo)
		}
		if todo {
			used["e."+code+".todo"] = true
		}
	}
	for _, code := range problemCodes {
		used["p."+code] = true
	}
	for _, key := range keysOf(texts[english]) {
		if !used[key] {
			t.Errorf("%s is in the catalogue, and no page says it", key)
		}
	}
	for key := range used {
		if _, ok := texts[english][key]; !ok {
			t.Errorf("a page says %s, which the catalogue lacks", key)
		}
	}
}

// What a page puts in a text is text: the values are escaped, and a value that looks like another is not put in again.
func TestTheValuesOfATextAreEscapedAndPutInOnce(t *testing.T) {
	page := &view{Lang: english}
	got := string(page.T("p.linkHost", "host", "<script>alert('{host}')</script>"))
	if strings.Contains(got, "<script>") || !strings.Contains(got, "&lt;script&gt;") || strings.Count(got, "{host}") != 1 {
		t.Errorf("a value is put in unescaped, or twice: %s", got)
	}
	chinese := &view{Lang: chinese}
	if got := string(chinese.T("p.linkPort", "port", "99999")); !strings.Contains(got, "<code>99999</code>") || !hasHan(got) {
		t.Errorf("the sentence in Chinese: %s", got)
	}
	// A text that a language does not have is the English one, and one that nothing has is empty: a page never shows a key.
	if got := (&view{Lang: "xx"}).T("pair"); got != "Pair" {
		t.Errorf("the fallback is %q", got)
	}
	if got := page.T("no.such.key"); got != "" {
		t.Errorf("a text that is nowhere is %q", got)
	}
}
