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
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// The pages that the gateway serves itself are read by people, in the language they read, and by tools, by what their body
// says of them. These tests read them both ways.

var (
	tagPattern   = regexp.MustCompile(`(?s)<[^>]*>`)
	blockPattern = regexp.MustCompile(`(?s)<(?:script|style|svg)\b.*?</(?:script|style|svg)>`)
	// foreignPattern is an element that is marked as being in a language of its own: the name of the other language, and what a
	// system said that the pages cannot translate. They are leaves.
	foreignPattern = regexp.MustCompile(`(?s)<(?:a|button|code|span)\b[^>]*\blang="[^"]*"[^>]*>.*?</(?:a|button|code|span)>`)
	// englishRun is a run of three words or more in English, which is a sentence in it: a page in Chinese has the words of
	// products and of commands in it, one or two together, and no more.
	englishRun = regexp.MustCompile(`\b[A-Za-z]{2,}(?: [A-Za-z]{2,}){2,}\b`)
	// fingerprintBox is what a page shows of a fingerprint to compare.
	fingerprintBox = regexp.MustCompile(`(?s)<code class="fingerprint">(.*?)</code>`)
)

// plainText is what a page says, as a person reads it: without its markup, its script, its style and its icons, with its
// entities decoded and its white space put together. A tag is a space, so that the words of two things are two words.
func plainText(page string) string {
	page = blockPattern.ReplaceAllString(page, " ")
	page = tagPattern.ReplaceAllString(page, " ")
	return strings.Join(strings.Fields(html.UnescapeString(page)), " ")
}

// visibleText is plainText of what the page says in its own language: what is marked as being in another is left out.
func visibleText(page string) string {
	return plainText(foreignPattern.ReplaceAllString(page, " "))
}

// fingerprintsOf are the fingerprints that a page shows to compare, each as the text that a person selects in it.
func fingerprintsOf(page string) []string {
	var found []string
	for _, match := range fingerprintBox.FindAllStringSubmatch(page, -1) {
		found = append(found, html.UnescapeString(tagPattern.ReplaceAllString(match[1], "")))
	}
	return found
}

func hasHan(text string) bool {
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// getWith asks for a path with other headers than the session.
func (b *browser) getWith(path string, headers map[string]string) (*http.Response, string) {
	b.t.Helper()
	response := b.send(http.MethodGet, path, nil, headers)
	return response, readAll(b.t, response)
}

// form posts a form from the page of the gateway, with other headers.
func (b *browser) form(path string, values url.Values, headers map[string]string) (*http.Response, string) {
	b.t.Helper()
	sent := map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Origin": b.base}
	for name, value := range headers {
		sent[name] = value
	}
	response := b.send(http.MethodPost, path, strings.NewReader(values.Encode()), sent)
	return response, readAll(b.t, response)
}

// in is the header of a browser that asks for a language.
func in(language string) map[string]string { return map[string]string{"Accept-Language": language} }

const (
	askEnglish = "en-US,en;q=0.9"
	askChinese = "zh-CN,zh;q=0.9,en;q=0.8"
)

// The same fingerprint as the application prints, for the pages that the tests show without a certificate.
const sampleFingerprint = "2E:66:1D:4C:EA:A5:CB:2F:0C:3C:42:A6:6D:86:05:64:8C:E1:F8:9C:2B:2B:07:2A:8C:73:47:48:4D:7C:4B:BC"

// pageCase is a page of the gateway, asked for in a language.
type pageCase struct {
	name   string
	status int
	// page is what its body says of it (data-page), and state what it says of the gateway (data-state), if it does.
	page, state string
	ask         func(t *testing.T, language string) (*http.Response, string)
}

// pageCases are the pages that the gateway serves itself, the ways that it refuses a request among them. Each makes the gateway
// it needs.
func pageCases() []pageCase {
	// ready is a gateway with a browser that is paired with it.
	ready := func(t *testing.T) (*Gateway, *browser) {
		g, server := serveGateway(t, Options{})
		g.served = &servedCertificate{fingerprint: sampleFingerprint}
		return g, pairedBrowser(t, g, server)
	}
	// paired is one that is paired with a fake instance as well.
	paired := func(t *testing.T) (*Gateway, *browser, *fakeInstance) {
		g, b := ready(t)
		instance := startFakeInstance(t)
		pairGateway(t, b, instance.link())
		return g, b, instance
	}
	return []pageCase{
		{"the intro", 200, "intro", "", func(t *testing.T, language string) (*http.Response, string) {
			g, server := serveGateway(t, Options{})
			g.served = &servedCertificate{fingerprint: sampleFingerprint}
			return unpaired(t, server).getWith("/", in(language))
		}},
		{"the pairing link of a browser", 200, "connect", "", func(t *testing.T, language string) (*http.Response, string) {
			g, server := serveGateway(t, Options{})
			g.served = &servedCertificate{fingerprint: sampleFingerprint}
			return unpaired(t, server).getWith(pairingPath+g.NewToken(), in(language))
		}},
		{"a gateway that is paired with nothing", 200, "home", "unpaired", func(t *testing.T, language string) (*http.Response, string) {
			_, b := ready(t)
			return b.getWith("/", in(language))
		}},
		{"a link that is not one", 400, "home", "unpaired", func(t *testing.T, language string) (*http.Response, string) {
			_, b := ready(t)
			return b.form("/gateway/connect", url.Values{"link": {"hello"}}, in(language))
		}},
		{"an instance that cannot be reached", 502, "home", "unpaired", func(t *testing.T, language string) (*http.Response, string) {
			_, b := ready(t)
			return b.form("/gateway/connect", url.Values{"link": {"https://127.0.0.1:1" + pairingPath + "abcdef0123456789"}}, in(language))
		}},
		{"a gateway that is paired", 200, "home", "paired", func(t *testing.T, language string) (*http.Response, string) {
			_, b, _ := paired(t)
			return b.getWith("/", in(language))
		}},
		{"a gateway whose session ended", 200, "home", "ended", func(t *testing.T, language string) (*http.Response, string) {
			_, b, instance := paired(t)
			instance.endSessions()
			b.get("/api/echo")
			return b.getWith("/", in(language))
		}},
		{"the certificate to compare", 200, "trust", "", func(t *testing.T, language string) (*http.Response, string) {
			_, b := ready(t)
			return b.form("/gateway/connect", url.Values{"link": {startSecureInstance(t, t.TempDir(), 0).link()}}, in(language))
		}},
		{"the link of another browser", 200, "invite", "", func(t *testing.T, language string) (*http.Response, string) {
			_, b := ready(t)
			return b.form("/gateway/invite", url.Values{}, in(language))
		}},
		{"the question before the gateway forgets", 200, "forget", "", func(t *testing.T, language string) (*http.Response, string) {
			_, b, _ := paired(t)
			return b.getWith("/gateway/forget", in(language))
		}},
		{"a pairing link that does not work", 403, "error", "", func(t *testing.T, language string) (*http.Response, string) {
			_, server := serveGateway(t, Options{})
			return unpaired(t, server).getWith(pairingPath+"nothing", in(language))
		}},
		{"a browser that is not paired", 401, "error", "", func(t *testing.T, language string) (*http.Response, string) {
			_, server := serveGateway(t, Options{})
			return unpaired(t, server).form("/gateway/connect", url.Values{"link": {"x"}}, in(language))
		}},
		{"another site", 403, "error", "", func(t *testing.T, language string) (*http.Response, string) {
			_, b := ready(t)
			return b.form("/gateway/connect", url.Values{"link": {"x"}}, map[string]string{"Origin": "https://evil.example", "Accept-Language": language})
		}},
		{"a form that is too large", 413, "error", "", func(t *testing.T, language string) (*http.Response, string) {
			_, b := ready(t)
			return b.form("/gateway/connect", url.Values{"link": {strings.Repeat("a", 2*maxForm)}}, in(language))
		}},
		{"a page that is not there", 404, "error", "", func(t *testing.T, language string) (*http.Response, string) {
			_, server := serveGateway(t, Options{})
			return unpaired(t, server).getWith("/nothing-here", in(language))
		}},
		{"a method that a form takes only", 405, "error", "", func(t *testing.T, language string) (*http.Response, string) {
			_, b := ready(t)
			return b.getWith("/gateway/connect", in(language))
		}},
	}
}

// Every page is in one language, the one that the browser asks for, whole: its document says which, and no sentence of the
// other is in it. The name of the other language, which the switch has, and what a system said, which the page cannot
// translate, are marked as being in theirs.
func TestEveryPageIsInOneLanguageAtATime(t *testing.T) {
	for _, c := range pageCases() {
		t.Run(c.name, func(t *testing.T) {
			for _, want := range []struct{ ask, tag string }{{askEnglish, "en"}, {askChinese, "zh-CN"}} {
				response, body := c.ask(t, want.ask)
				if response.StatusCode != c.status {
					t.Fatalf("%s: got %d, want %d: %.200s", want.tag, response.StatusCode, c.status, body)
				}
				if !strings.HasPrefix(body, "<!doctype html>\n<html lang=\""+want.tag+"\">") {
					t.Errorf("%s: the document is not in its language: %.80q", want.tag, body)
				}
				if got := response.Header.Get("Content-Language"); got != want.tag {
					t.Errorf("%s: Content-Language is %q", want.tag, got)
				}
				if !strings.Contains(body, `data-page="`+c.page+`"`) || (c.state != "" && !strings.Contains(body, `data-state="`+c.state+`"`)) {
					t.Errorf("%s: the body does not say that it is the page %s %s: %.300s", want.tag, c.page, c.state, body)
				}
				seen := visibleText(body)
				switch want.tag {
				case "en":
					if hasHan(seen) {
						t.Errorf("a page in English has Chinese in it: %s", seen)
					}
				default:
					if !hasHan(seen) {
						t.Errorf("a page in Chinese has no Chinese in it: %s", seen)
					}
					if run := englishRun.FindString(seen); run != "" {
						t.Errorf("a page in Chinese has a sentence in English in it, %q: %s", run, seen)
					}
				}
				// The tab is named by the page, in the language of the page.
				suffix := map[string]string{"en": " · vfox+ gateway", "zh-CN": " · vfox+ 网关"}[want.tag]
				if title := regexp.MustCompile(`<title>(.*?)</title>`).FindStringSubmatch(body); title == nil || !strings.HasSuffix(html.UnescapeString(title[1]), suffix) {
					t.Errorf("%s: the name of the tab: %v", want.tag, title)
				}
			}
		})
	}
}

func TestTheLanguageIsWhatTheBrowserAsksForFirst(t *testing.T) {
	for header, want := range map[string]language{
		"":                                   english,
		"en":                                 english,
		"en-US,en;q=0.9":                     english,
		"zh":                                 chinese,
		"zh-CN,zh;q=0.9,en;q=0.8":            chinese,
		"zh-TW":                              chinese,
		"zh-Hant-HK,zh;q=0.8":                chinese,
		"en-US,en;q=0.9,zh;q=0.8":            english,
		"en;q=0.5,zh;q=0.9":                  chinese,
		"fr-CH, fr;q=0.9, en;q=0.8, *;q=0.5": english,
		"fr, de":                             english,
		"ja,zh;q=0.5":                        chinese,
		"*":                                  english,
		"en;q=0,zh":                          chinese,
		";;;,,,":                             english,
		"zh;q=abc,en":                        chinese,
		" ZH-cn ":                            chinese,
	} {
		if got := acceptedLanguage(header); got != want {
			t.Errorf("Accept-Language %q: %s, want %s", header, got, want)
		}
	}
}

// A person who chooses a language is not asked again: the gateway remembers it in a cookie that says nothing else, and the
// choice wins over what the browser asks for. Nothing is remembered that was not chosen.
func TestTheLanguageThatAPersonChoseIsRememberedAndNothingElseIs(t *testing.T) {
	g, server := serveGateway(t, Options{})
	b := pairedBrowser(t, g, server)

	// What the browser asks for is not remembered.
	response, _ := b.getWith("/", in(askChinese))
	if len(response.Cookies()) != 0 {
		t.Errorf("the gateway remembered what the browser asked for: %v", response.Cookies())
	}

	// A choice is, and wins.
	response, body := b.getWith("/?lang=en", in(askChinese))
	if !strings.Contains(body, `<html lang="en">`) {
		t.Errorf("the choice of English did not win over Accept-Language: %.100s", body)
	}
	var kept *http.Cookie
	for _, cookie := range response.Cookies() {
		if cookie.Name == languageCookie {
			kept = cookie
		}
	}
	// The web interface reads it, as the language of its page, and writes it: it is no HttpOnly cookie.
	if kept == nil || kept.Value != "en" || !kept.Secure || kept.HttpOnly || kept.SameSite != http.SameSiteLaxMode || kept.Path != "/" || kept.MaxAge != int(languageLife.Seconds()) {
		t.Fatalf("the cookie of the choice: %+v", kept)
	}
	if kept.Name == b.cookie || len(response.Cookies()) != 1 {
		t.Errorf("the choice is kept in the cookie of a session, or with something else: %v", response.Cookies())
	}

	// The cookie is what the next page is in, whatever the browser asks for; a choice made later replaces it.
	with := func(language string) map[string]string {
		return map[string]string{"Cookie": b.cookie + "=" + b.session + "; " + languageCookie + "=" + language, "Accept-Language": askEnglish}
	}
	if _, body := b.getWith("/", with("zh")); !strings.Contains(body, `<html lang="zh-CN">`) {
		t.Errorf("the cookie was not followed: %.100s", body)
	}
	response, body = b.getWith("/?lang=en", with("zh"))
	if !strings.Contains(body, `<html lang="en">`) || len(response.Cookies()) != 1 || response.Cookies()[0].Value != "en" {
		t.Errorf("a new choice does not replace the old: %.100s %v", body, response.Cookies())
	}

	// A choice that is no language of the pages is none, and neither is a cookie that says one.
	response, body = b.getWith("/?lang=klingon", in(askChinese))
	if !strings.Contains(body, `<html lang="zh-CN">`) || len(response.Cookies()) != 0 {
		t.Errorf("a language that the pages do not have was taken: %.100s %v", body, response.Cookies())
	}
	if _, body := b.getWith("/", with("klingon")); !strings.Contains(body, `<html lang="en">`) {
		t.Errorf("a cookie that is no language was taken: %.100s", body)
	}

	// The pages are asked for in a language, and are not kept for a browser that asks for another.
	if vary := response.Header.Get("Vary"); !strings.Contains(vary, "Accept-Language") || !strings.Contains(vary, "Cookie") {
		t.Errorf("Vary = %q", vary)
	}
}

// The choice of a language is made on the page, by a link where the page can be asked for again, and by the form that shows it
// again where it cannot, since it is the answer to a form; the name of each language is in that language.
func TestEveryPageOffersTheOtherLanguageInItsOwnWords(t *testing.T) {
	for _, c := range pageCases() {
		t.Run(c.name, func(t *testing.T) {
			for _, want := range []struct {
				ask     string
				current string
			}{{askEnglish, "en"}, {askChinese, "zh"}} {
				_, body := c.ask(t, want.ask)
				if !strings.Contains(body, `lang="en"`) || !strings.Contains(body, `lang="zh-CN"`) || !strings.Contains(body, ">English<") || !strings.Contains(body, ">简体中文<") {
					t.Fatalf("the page does not offer both languages, each in its own: %.600s", body)
				}
				marked := map[string]string{"en": `lang="en"`, "zh": `lang="zh-CN"`}
				for code, tag := range marked {
					// The one that the page is in is marked as the current one, and the other is not.
					item := regexp.MustCompile(`<(?:a|button)[^>]*` + tag + `[^>]*>`).FindString(body)
					current := strings.Contains(item, `aria-current="true"`) || strings.Contains(item, `aria-pressed="true"`)
					if current != (code == want.current) {
						t.Errorf("the page in %s marks %s as current: %t (%s)", want.current, code, current, item)
					}
				}
				switch {
				case strings.Contains(body, `<form class="langs"`):
					if !strings.Contains(body, `formaction="/gateway/language?lang=zh"`) || !strings.Contains(body, `formaction="/gateway/language?lang=en"`) {
						t.Errorf("the switch of a page that answers a form posts nowhere: %.600s", body)
					}
				default:
					if !strings.Contains(body, `?lang=zh"`) || !strings.Contains(body, `?lang=en"`) {
						t.Errorf("the switch of a page has no link to the other language: %.600s", body)
					}
				}
			}
		})
	}
}

// A page that is the answer to a form can be shown in the other language without doing again what the form did: the page that
// compares a fingerprint pairs nothing and the page of a link for another browser makes no other link.
func TestAPageThatAnswersAFormIsShownInTheOtherLanguageWithoutDoingItAgain(t *testing.T) {
	instance := startSecureInstance(t, t.TempDir(), 0)
	g, server := serveGateway(t, Options{})
	b := pairedBrowser(t, g, server)
	link := instance.link()

	_, trust := b.form("/gateway/connect", url.Values{"link": {link}}, in(askEnglish))
	if !strings.Contains(visibleText(trust), "Trust this vfox+?") {
		t.Fatalf("the page to compare: %.300s", trust)
	}
	// The form that the switch is carries what the page needs, and the person's choice goes in its address.
	for _, want := range []string{`name="page" value="trust"`, `name="link" value="` + link + `"`, `name="fingerprint" value="` + instance.fingerprint + `"`} {
		if !strings.Contains(trust, want) {
			t.Errorf("the switch of the page does not carry %s", want)
		}
	}
	response, shown := b.form("/gateway/language?lang=zh", url.Values{"page": {"trust"}, "link": {link}, "fingerprint": {instance.fingerprint}}, in(askEnglish))
	if response.StatusCode != http.StatusOK || !strings.Contains(shown, `<html lang="zh-CN">`) || !strings.Contains(visibleText(shown), "信任此 vfox+ 吗？") ||
		strings.Join(fingerprintsOf(shown), "") != instance.fingerprint {
		t.Errorf("the page to compare in Chinese: %d %.400s", response.StatusCode, shown)
	}
	if g.Status().Address != "" || g.Status().Connected {
		t.Errorf("changing the language paired the gateway: %+v", g.Status())
	}
	if remembered := response.Cookies(); len(remembered) != 1 || remembered[0].Name != languageCookie || remembered[0].Value != "zh" {
		t.Errorf("the choice was not remembered: %v", remembered)
	}
	// What the page says, in the choice that was made, is what the person pairs with, once: the link was not used up.
	if answer, body := b.trust(link, instance.fingerprint); answer.StatusCode != http.StatusSeeOther {
		t.Errorf("trusting after the language was changed: %d %.200s", answer.StatusCode, body)
	}

	// The link of another browser is shown again as it was, and no other is made.
	_, invite := b.form("/gateway/invite", url.Values{}, in(askEnglish))
	shownLink := regexp.MustCompile(`<code class="link">(.*?)</code>`).FindStringSubmatch(invite)
	if shownLink == nil {
		t.Fatalf("the page has no link: %.400s", invite)
	}
	before := g.browsers.Links()
	response, again := b.form("/gateway/language?lang=zh", url.Values{"page": {"invite"}, "link": {shownLink[1]}}, in(askEnglish))
	if again2 := regexp.MustCompile(`<code class="link">(.*?)</code>`).FindStringSubmatch(again); response.StatusCode != http.StatusOK ||
		again2 == nil || again2[1] != shownLink[1] || !strings.Contains(again, `<html lang="zh-CN">`) {
		t.Errorf("the link of another browser, in Chinese: %d %.400s", response.StatusCode, again)
	}
	if after := g.browsers.Links(); after != before {
		t.Errorf("changing the language made %d links", after-before)
	}

	// A page that cannot be shown again again is the first page, in the language that was chosen: the pages that carry nothing, a
	// link that is not of this gateway, a certificate that is nobody's.
	for name, form := range map[string]url.Values{
		"no page":                 {},
		"the page of the home":    {"page": {"home"}},
		"a link of another host":  {"page": {"invite"}, "link": {"https://evil.example" + pairingPath + "abcdefgh12345678"}},
		"a link that is a script": {"page": {"invite"}, "link": {"javascript:alert(1)"}},
		"no fingerprint":          {"page": {"trust"}, "link": {link}},
		"a link that is not one":  {"page": {"trust"}, "link": {"x"}, "fingerprint": {"AA"}},
	} {
		response, _ := b.form("/gateway/language?lang=zh", form, nil)
		if response.StatusCode != http.StatusSeeOther || response.Header.Get("Location") != "/" || len(response.Cookies()) != 1 || response.Cookies()[0].Value != "zh" {
			t.Errorf("%s: got %d to %q with %v, want the first page in Chinese", name, response.StatusCode, response.Header.Get("Location"), response.Cookies())
		}
	}
	// And a browser that is not paired, or another site, gets nothing of it.
	if response, body := unpaired(t, server).form("/gateway/language?lang=zh", url.Values{"page": {"invite"}}, nil); response.StatusCode != http.StatusUnauthorized ||
		!strings.Contains(body, `data-page="error"`) {
		t.Errorf("a browser that is not paired: %d", response.StatusCode)
	}
	if response, _ := b.form("/gateway/language?lang=zh", url.Values{}, map[string]string{"Origin": "https://evil.example"}); response.StatusCode != http.StatusForbidden {
		t.Errorf("another site: %d", response.StatusCode)
	}
}

// What a person is refused is a page of the gateway, with the status that says it, why, and what to do about it: in the
// language of the person, and with a way back. What the web interface asks of the API is refused in JSON, as it was.
func TestAnErrorIsAPageWithTheRightStatusAndWhatToDo(t *testing.T) {
	titles := map[string][2]string{
		"a pairing link that does not work": {"This pairing link does not work", "这个配对链接无法使用"},
		"a browser that is not paired":      {"This browser is not paired", "此浏览器尚未配对"},
		"another site":                      {"That request came from another site", "这个请求来自另一个网站"},
		"a form that is too large":          {"That is too much to send", "发送的内容太多了"},
		"a page that is not there":          {"There is no such page", "没有这个页面"},
		"a method that a form takes only":   {"That address is for forms", "这个地址只供表单使用"},
	}
	for _, c := range pageCases() {
		want, ok := titles[c.name]
		if !ok {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			for i, ask := range []string{askEnglish, askChinese} {
				response, body := c.ask(t, ask)
				if response.StatusCode != c.status || !strings.Contains(body, "<h1>"+want[i]+"</h1>") {
					t.Errorf("got %d %.300s, want %d and the title %q", response.StatusCode, body, c.status, want[i])
				}
				if !strings.Contains(body, `<span class="status">`+strconv.Itoa(c.status)+`</span>`) {
					t.Errorf("the page does not say the status that it answers with: %.300s", body)
				}
				if !strings.Contains(body, `<a class="btn primary" href="/">`) {
					t.Errorf("the page has no way back: %.300s", body)
				}
				if header := response.Header; !strings.HasPrefix(header.Get("Content-Type"), "text/html") || header.Get("Cache-Control") != "no-store" {
					t.Errorf("headers = %v", header)
				}
			}
		})
	}
	// The pages that explain what to do say it.
	for name, todo := range map[string]string{
		"a pairing link that does not work": "docker restart",
		"a browser that is not paired":      "docker logs",
		"another site":                      "Open the page of the gateway yourself",
		"a form that is too large":          "check what was pasted",
	} {
		for _, c := range pageCases() {
			if c.name == name {
				if _, body := c.ask(t, askEnglish); !strings.Contains(plainText(body), "What to do") || !strings.Contains(plainText(body), todo) {
					t.Errorf("%s: the page does not say what to do (%q): %.600s", name, todo, plainText(body))
				}
			}
		}
	}
}

// A form that cannot be read, and one whose body does not arrive in time, are refused with a page too, each with the status that says
// it (400 and 408), and what the person asked for was not done.
func TestAFormThatCannotBeReadOrIsLateIsRefusedWithAPage(t *testing.T) {
	g, server := serveGateway(t, Options{limits: quick})
	b := pairedBrowser(t, g, server)
	address := server.Listener.Addr().String()
	post := func(headers, body string, length int) (*http.Response, string) {
		conn, reader := rawConn(t, address)
		_, _ = fmt.Fprintf(conn, "POST /gateway/connect HTTP/1.1\r\nHost: x\r\nCookie: %s=%s\r\nAccept-Language: zh\r\nContent-Type: application/x-www-form-urlencoded\r\nContent-Length: %d\r\n%s\r\n%s",
			b.cookie, b.session, length, headers, body)
		if err := conn.SetReadDeadline(time.Now().Add(answerTime)); err != nil {
			t.Fatal(err)
		}
		response, err := http.ReadResponse(reader, nil)
		if err != nil {
			t.Fatalf("no answer within %v: %v", answerTime, err)
		}
		defer func() { _ = response.Body.Close() }()
		page, _ := io.ReadAll(response.Body)
		return response, string(page)
	}

	// An escape that is no escape: the form cannot be read.
	response, page := post("", "link=%zz", len("link=%zz"))
	if response.StatusCode != http.StatusBadRequest || !strings.Contains(page, "<h1>网关无法读取这个请求</h1>") || !strings.Contains(page, `<span class="status">400</span>`) {
		t.Errorf("a form that cannot be read: %d %s", response.StatusCode, plainText(page))
	}
	// A body that stops half way is waited for as long as the limits say, and the page says that it was late.
	response, page = post("", "link=", 100)
	if response.StatusCode != http.StatusRequestTimeout || !strings.Contains(page, "<h1>请求送达得太慢了</h1>") || !strings.Contains(page, `<span class="status">408</span>`) {
		t.Errorf("a body that is late: %d %s", response.StatusCode, plainText(page))
	}
	if g.Status().Address != "" {
		t.Errorf("the gateway was paired by a form that was refused: %+v", g.Status())
	}
}

// The routes of /api/ are the API's, and what it refuses is what the interface reads in JSON, a page that was answered with
// the right status and not.
func TestWhatTheAPIRefusesIsStillJSONAndWhatIsNotAPageIsStillWhatItWas(t *testing.T) {
	g, server := serveGateway(t, Options{})
	b := pairedBrowser(t, g, server)
	stranger := unpaired(t, server)
	refused(t, "a browser that is not paired", stranger.send(http.MethodGet, "/api/inventory", nil, in(askChinese)), http.StatusUnauthorized, pair.CodeNotPaired)
	refused(t, "a gateway paired with nothing", b.send(http.MethodGet, "/api/inventory", nil, nil), http.StatusUnauthorized, pair.CodeGatewayNotPaired)
	// An unknown route of the API is the instance's to answer, and a gateway that has none says that it is paired with none.
	refused(t, "an unknown route of the API", b.send(http.MethodGet, "/api/nothing", nil, nil), http.StatusUnauthorized, pair.CodeGatewayNotPaired)
	// The manifest is fetched by the browser, not read: it keeps its plain answer.
	response := b.send(http.MethodPost, "/manifest.webmanifest", nil, map[string]string{"Origin": b.base})
	if body := readAll(t, response); response.StatusCode != http.StatusMethodNotAllowed || response.Header.Get("Allow") != "GET, HEAD" || strings.Contains(body, "<html") {
		t.Errorf("the manifest answers %d (Allow %q) %.100s", response.StatusCode, response.Header.Get("Allow"), body)
	}
	// And a page that the gateway has no more of is the page of the intro for a browser that is not paired.
	if response := stranger.send(http.MethodGet, "/app", nil, nil); response.StatusCode != http.StatusFound || response.Header.Get("Location") != "/" {
		t.Errorf("/app answers %d to %q", response.StatusCode, response.Header.Get("Location"))
	}
}

// The gateway asks before it forgets its instance: the question is a page that says what happens and changes nothing, and
// the form on it does the forgetting. Nothing acts on the first click.
func TestTheGatewayAsksBeforeItForgetsItsInstance(t *testing.T) {
	instance := startFakeInstance(t)
	dir := t.TempDir()
	g, server := serveGateway(t, Options{Dir: dir})
	b := pairedBrowser(t, g, server)
	pairGateway(t, b, instance.link())

	// The button of the page of the gateway is a link to the question, and no form of that page forgets.
	_, home := b.get("/")
	if !strings.Contains(home, `href="/gateway/forget"`) || strings.Contains(home, `action="/gateway/forget"`) {
		t.Errorf("the page of the gateway forgets without asking, or has no way to the question: %.1500s", home)
	}

	response, question := b.getWith("/gateway/forget", in(askEnglish))
	text := plainText(question)
	address := mustURL(t, instance.server.URL).String()
	if response.StatusCode != http.StatusOK || !strings.Contains(question, `data-page="forget"`) || !strings.Contains(text, "Forget this vfox+?") ||
		!strings.Contains(text, address) {
		t.Fatalf("the question: %d %s", response.StatusCode, text)
	}
	// It says what happens: to the browsers that are paired, and to vfox+, which is not told.
	for _, said := range []string{"will forget vfox+ at", "its address, its session and the certificate that you trusted", "Browsers that are paired with the gateway stay paired", "vfox+ is not told", "Paired devices"} {
		if !strings.Contains(text, said) {
			t.Errorf("the question does not say %q: %s", said, text)
		}
	}
	// And it offers the answer, as a form that posts, and a way back that does nothing.
	if !strings.Contains(question, `<form method="post" action="/gateway/forget"><button class="btn danger" type="submit">Forget</button></form>`) ||
		!strings.Contains(question, `<a class="btn outline" href="/">Cancel</a>`) {
		t.Errorf("the question does not offer to forget or to cancel: %.1500s", question)
	}
	// Looking at the question changed nothing, however often it is looked at.
	b.get("/gateway/forget")
	if status := g.Status(); !status.Connected || loadState(dir).Upstream == "" {
		t.Fatalf("the question forgot the instance: %+v", status)
	}
	// In Chinese, with the glossary of the application.
	if _, zh := b.getWith("/gateway/forget", in(askChinese)); !strings.Contains(visibleText(zh), "忘记此 vfox+ 吗？") || !strings.Contains(visibleText(zh), "已配对设备") {
		t.Errorf("the question in Chinese: %s", visibleText(zh))
	}

	// A request of another site does not answer it, and neither does a browser that is not paired.
	if response, _ := b.form("/gateway/forget", url.Values{}, map[string]string{"Origin": "https://evil.example"}); response.StatusCode != http.StatusForbidden || !g.Status().Connected {
		t.Errorf("another site forgot the instance: %d", response.StatusCode)
	}
	stranger := unpaired(t, server)
	if status, body := stranger.get("/gateway/forget"); status != http.StatusUnauthorized || !strings.Contains(body, `data-page="error"`) {
		t.Errorf("a browser that is not paired is asked: %d", status)
	}
	if response, _ := stranger.post("/gateway/forget", url.Values{}); response.StatusCode != http.StatusUnauthorized || !g.Status().Connected {
		t.Errorf("a browser that is not paired forgot the instance: %d", response.StatusCode)
	}

	// The answer forgets, and the person is taken to the first page, which says that the gateway is paired with nothing.
	response, _ = b.post("/gateway/forget", url.Values{})
	if response.StatusCode != http.StatusSeeOther || response.Header.Get("Location") != "/" || g.Status() != (Status{}) {
		t.Fatalf("the answer: %d to %q, status %+v", response.StatusCode, response.Header.Get("Location"), g.Status())
	}
	// There is nothing to ask about then.
	if response := b.send(http.MethodGet, "/gateway/forget", nil, nil); response.StatusCode != http.StatusSeeOther || response.Header.Get("Location") != "/" {
		t.Errorf("the question about nothing: %d to %q", response.StatusCode, response.Header.Get("Location"))
	}
}

// The page of a gateway that is paired does not repeat the form that pairs it: it is folded away under a row of its own, and
// open for the gateway that has none or whose session ended, which needs it, and for the person whose link did not work.
func TestThePageOfAPairedGatewayFoldsTheFormThatPairsAgain(t *testing.T) {
	g, server := serveGateway(t, Options{})
	b := pairedBrowser(t, g, server)
	form := regexp.MustCompile(`(?s)<details( open)?>.*?<form class="pairing" method="post" action="/gateway/connect">.*?</details>`)

	// Paired with nothing: the form is the page, and nothing is folded.
	_, body := b.get("/")
	if strings.Contains(body, "<details") || !strings.Contains(body, `<form class="pairing" method="post" action="/gateway/connect">`) || !strings.Contains(body, `id="link"`) {
		t.Errorf("a gateway that is paired with nothing has its form folded or none: %.1200s", body)
	}

	instance := startFakeInstance(t)
	pairGateway(t, b, instance.link())
	_, body = b.get("/")
	if match := form.FindStringSubmatch(body); match == nil || match[1] != "" {
		t.Errorf("the form of a gateway that is paired is not folded away: %.1500s", body)
	}
	if !strings.Contains(plainText(body), "Pair with another vfox+") || strings.Count(body, `id="link"`) != 1 {
		t.Errorf("the fold has no row, or the form is twice in the page: %s", plainText(body))
	}

	// A link that does not work opens it, with the reason, and keeps the link for the person to correct.
	bad := "http://192.168.1.2:8369" + pairingPath + "abcdef0123456789"
	response, body := b.connect(bad)
	if response.StatusCode != http.StatusBadRequest || !strings.Contains(body, `<details open>`) || !strings.Contains(body, `role="alert"`) ||
		!strings.Contains(body, `>`+bad+`</textarea>`) {
		t.Errorf("the form does not open for a link that does not work, with the link: %d %.1500s", response.StatusCode, body)
	}

	// A session that ended: the form is the page again, since pairing again is what the person has to do.
	instance.endSessions()
	b.get("/api/echo")
	_, body = b.get("/")
	if strings.Contains(body, "<details") || !strings.Contains(body, `data-state="ended"`) || !strings.Contains(body, `id="link"`) {
		t.Errorf("the form of a gateway whose session ended is folded: %.1200s", body)
	}
}

// What the page says when the session at vfox+ ended is what happens now: the gateway renews its session while it runs, and the
// person can revoke it in the list of the paired devices of vfox+.
func TestWhatThePageSaysWhenTheSessionEndedIsWhatHappens(t *testing.T) {
	instance := startFakeInstance(t)
	g, server := serveGateway(t, Options{})
	b := pairedBrowser(t, g, server)
	pairGateway(t, b, instance.link())
	instance.endSessions()
	b.get("/api/echo")

	_, english := b.getWith("/", in(askEnglish))
	_, chinese := b.getWith("/", in(askChinese))
	said, saidZH := plainText(english), plainText(chinese)
	for _, want := range []string{"The session at " + instance.server.URL + " has ended", "renews its session while it runs",
		"quits or starts again", "revoked in vfox+", "Settings → Other devices → Paired devices", "Pair the gateway again with a new link"} {
		if !strings.Contains(said, want) {
			t.Errorf("the page does not say %q: %s", want, said)
		}
	}
	for _, old := range []string{"a session lasts a day", "ends with vfox+"} {
		if strings.Contains(said, old) {
			t.Errorf("the page says what is not so: %q", old)
		}
	}
	for _, want := range []string{"会话已结束", "自动给会话续期", "撤销了这个网关", "设置 → 其他设备 → 已配对设备", "重新配对"} {
		if !strings.Contains(saidZH, want) {
			t.Errorf("the page in Chinese does not say %q: %s", want, saidZH)
		}
	}
}

// A fingerprint is what a person compares with another that is written somewhere else, and copies: it is four lines of eight
// bytes, whole where it is copied, and the button that copies it says so to a screen reader.
func TestAFingerprintIsEasyToCompareAndToCopy(t *testing.T) {
	g, server := serveGateway(t, Options{})
	g.served = &servedCertificate{fingerprint: sampleFingerprint}
	_, body := unpaired(t, server).getWith("/", in(askEnglish))

	boxes := fingerprintBox.FindAllStringSubmatch(body, -1)
	if len(boxes) != 1 {
		t.Fatalf("the page has %d fingerprints", len(boxes))
	}
	if groups := strings.Count(boxes[0][1], `<span class="group">`); groups != 4 {
		t.Errorf("the fingerprint is in %d groups, want four of eight bytes", groups)
	}
	if got := fingerprintsOf(body); len(got) != 1 || got[0] != sampleFingerprint {
		t.Errorf("what a person selects is %q, want the fingerprint whole", got)
	}
	// The button copies it whole, says that it did, and shows itself only where there is a script to work it.
	button := regexp.MustCompile(`<button type="button" class="iconbtn" data-copy="([^"]*)" data-done="([^"]*)" aria-label="([^"]*)" title="([^"]*)" hidden>`).FindStringSubmatch(body)
	if button == nil || button[1] != sampleFingerprint || len(button[1]) != 95 || button[2] != "Copied" || button[3] != "Copy" || button[4] != "Copy" {
		t.Errorf("the button that copies: %q", button)
	}
	if !strings.Contains(body, `role="status" data-status`) {
		t.Error("the copy is not said to a screen reader")
	}
	_, zh := unpaired(t, server).getWith("/", in(askChinese))
	if !strings.Contains(zh, `data-done="已复制" aria-label="复制" title="复制"`) {
		t.Errorf("the button in Chinese: %.1500s", zh)
	}
	// A click on the text selects it whole where there is no script.
	if !strings.Contains(pageCSS, "user-select:all") {
		t.Error("the text of a fingerprint does not select whole")
	}
}

// The files of the style and of the script are written for those who read them, with their comments and their license, and a page,
// which is not kept, carries none of it.
func TestAPageDoesNotCarryTheCommentsOfItsSource(t *testing.T) {
	_, server := serveGateway(t, Options{})
	_, body := unpaired(t, server).getWith("/", nil)
	for _, comment := range []string{"/*", "*/", "Copyright", "Licensed under", "SPDX", "// ", "<!--"} {
		if strings.Contains(body, comment) {
			t.Errorf("the page carries %q, which is in a comment of its source", comment)
		}
	}
	if !strings.Contains(body, "--m3-primary:#88521c") || !strings.Contains(body, `querySelectorAll("button[data-copy]")`) {
		t.Error("what the comments were taken from is not in the page")
	}
	// The comments are most of what the style says, in the file: the page is as small as it can be without being made hard to read.
	if len(body) > len(pageCSS)+len(pageJS)+len(pageSprite)+len(pageSource) {
		t.Errorf("the page is %d bytes, more than the parts that it is made of", len(body))
	}
}

// The pages let their own style and their one script run, and nothing that a page could be made to say: both carry a nonce that
// is made for the answer, and the policy allows no other and no style of an attribute.
func TestThePagesLetOnlyTheirOwnStyleAndScriptRun(t *testing.T) {
	nonces := map[string]bool{}
	for _, c := range pageCases() {
		response, body := c.ask(t, askEnglish)
		policy := response.Header.Get("Content-Security-Policy")
		match := regexp.MustCompile(`style-src 'nonce-([A-Za-z0-9]+)'; script-src 'nonce-([A-Za-z0-9]+)'`).FindStringSubmatch(policy)
		if match == nil || match[1] != match[2] || len(match[1]) < 20 {
			t.Fatalf("%s: the policy has no nonce of its own: %s", c.name, policy)
		}
		if nonces[match[1]] {
			t.Errorf("%s: the nonce was used before", c.name)
		}
		nonces[match[1]] = true
		for _, want := range []string{"default-src 'none'", "img-src data:", "form-action 'self'", "frame-ancestors 'none'", "base-uri 'none'"} {
			if !strings.Contains(policy, want) {
				t.Errorf("%s: the policy lacks %s: %s", c.name, want, policy)
			}
		}
		if strings.Contains(policy, "unsafe-") {
			t.Errorf("%s: the policy is not strict: %s", c.name, policy)
		}
		// Everything that runs carries the nonce, and there is one style and one script.
		for _, element := range []string{"style", "script"} {
			tags := regexp.MustCompile(`<`+element+`\b[^>]*>`).FindAllString(body, -1)
			if len(tags) != 1 || tags[0] != `<`+element+` nonce="`+match[1]+`">` {
				t.Errorf("%s: the %s elements are %q, want one with the nonce %s", c.name, element, tags, match[1])
			}
		}
		// And nothing that a policy with a nonce would refuse.
		for _, attribute := range []*regexp.Regexp{regexp.MustCompile(`\sstyle="`), regexp.MustCompile(`\son[a-z]+="`), regexp.MustCompile(`javascript:`)} {
			if found := attribute.FindString(body); found != "" {
				t.Errorf("%s: the page has %q, which the policy refuses", c.name, found)
			}
		}
	}

	// The pages load nothing and go nowhere but to the gateway: no address that is not a data URI, a place in the page or a path.
	g, server := serveGateway(t, Options{})
	b := pairedBrowser(t, g, server)
	pairGateway(t, b, startFakeInstance(t).link())
	_, body := b.get("/")
	for _, reference := range regexp.MustCompile(`(?:src|href|action|formaction)="([^"]*)"`).FindAllStringSubmatch(body, -1) {
		address := html.UnescapeString(reference[1])
		if !strings.HasPrefix(address, "/") && !strings.HasPrefix(address, "#") && !strings.HasPrefix(address, "data:") {
			t.Errorf("the page loads or goes to %q", address)
		}
	}
}

// The response of a page that is refused to a browser that is not paired is the same for a path that the gateway has and for one
// that it has not: nothing that is paired is told by it.
func TestAPageThatIsRefusedTellsNothingOfTheGateway(t *testing.T) {
	instance := startFakeInstance(t)
	g, server := serveGateway(t, Options{})
	pairGateway(t, pairedBrowser(t, g, server), instance.link())
	stranger := unpaired(t, server)
	for _, path := range []string{"/gateway/forget", "/nothing", pairingPath + "nothing"} {
		_, body := stranger.get(path)
		if strings.Contains(body, instance.server.Listener.Addr().String()) || strings.Contains(body, "Forget this vfox+") {
			t.Errorf("%s tells a browser that is not paired about the instance: %s", path, plainText(body))
		}
	}
}
