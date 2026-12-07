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
	"crypto/rand"
	_ "embed"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// The pages the gateway serves itself, one template (pages.html) with a part for each. They are forms that post to the
// gateway, drawn with the tokens and the components of the web interface (pages.css) in one language at a time (texts.go,
// language.go): the page of a browser that is not paired, the question that the pairing link of a browser asks before it
// pairs it, the page of one that is paired, with the browsers that are paired, the fingerprint of a certificate that
// nobody vouches for, the link of another browser, the question before the gateway forgets its instance, and every answer
// that refuses one of these with a reason. The only script that they have shows the buttons that copy (pages.js).
const (
	pageIntro   = "intro"   // a browser that is not paired with the gateway.
	pageConnect = "connect" // the pairing link of a browser, which asks before it pairs it.
	pageHome    = "home"    // a paired browser: to which instance the gateway is paired, and the form to pair it.
	pageTrust   = "trust"   // the fingerprint of a certificate that nobody vouches for, to be compared.
	pageInvite  = "invite"  // the pairing link of another browser.
	pageForget  = "forget"  // the question before the gateway lets go of its instance.
	pageError   = "error"   // a request that is refused, with why and what to do.
)

// What the page of a paired browser says of the gateway. A tool that drives the page finds it in data-state of the body.
const (
	stateUnpaired = "unpaired" // paired with no instance.
	stateEnded    = "ended"    // the instance is known, and the session at it is gone.
	statePaired   = "paired"   // the gateway holds a session at its instance.
)

// The parts of the pages, which the template puts in its three places.
var (
	//go:embed pages.css
	pageCSS string
	//go:embed pages.js
	pageJS string
	//go:embed pages.svg
	pageSprite string
	//go:embed pages.html
	pageSource string
)

// logo is the mark of the application, the favicon inlined, as the web interface has it at the head of its navigation.
var logo = template.HTML(`<img class="mark" src="` + faviconURI + `" alt="" width="40" height="40">`) //nolint:gosec // The favicon is a constant of this program.

// pageTemplate is the template of the pages, with their style, their script and their icons where it has put them. The
// comments of the style, of the script and of the icons (their license and their notes) are for those who read their files:
// the template drops them from a page when it writes it, as TestAPageDoesNotCarryTheCommentsOfItsSource holds.
var pageTemplate = template.Must(template.New("pages").Parse(
	strings.NewReplacer("/*css*/", pageCSS, "/*js*/", pageJS, "/*sprite*/", pageSprite).Replace(pageSource)))

// view is what a page shows.
type view struct {
	Page string
	// State is what the page of a paired browser says of the gateway (home only).
	State string
	// Code is the key of the texts of an error page (the part of "e.CODE.title" between the dots), and Status the status that
	// it answers with, which it shows.
	Code   string
	Status int
	// Fingerprint is the certificate of the gateway (the intro and the pairing link of a browser) or of the instance (the
	// page to trust it).
	Fingerprint string
	// Action is where the button of the pairing link of a browser posts: the path of the link.
	Action string
	// Address is the instance that the gateway is paired with or is to be paired with.
	Address string
	// Trusted is the fingerprint of the certificate of the instance that was trusted. On the page that asks about a certificate
	// that changed, it is the one that was trusted before.
	Trusted string
	// Changed says that the certificate at the address is not the one that was trusted before.
	Changed bool
	// Link is the pairing link of the instance, carried by the page that asks for the fingerprint to be compared and kept in the
	// field of the form that pairs, or, in the page of a link for another browser, that link.
	Link string
	// Problem is what went wrong with the last thing asked.
	Problem *problem
	// Browsers are the browsers that are paired with the gateway, the one that paired first first (home only).
	Browsers []browserRow
	// Switch says how the person changes the language on a page that is the answer to a form: with the form that shows the same
	// page again (language.go). On a page that can be asked for again the language is chosen by a link to the page itself, to
	// which Here is the path.
	Switch *switchForm
	Here   string

	// What render sets.
	Lang    language
	Nonce   string
	Favicon template.HTML
	Logo    template.HTML
}

// browserRow is a browser that is paired with the gateway, as the page of a paired browser lists it.
type browserRow struct {
	// ID names it in the form that revokes it; Name and Address are what the gateway knows it by: the browser and the
	// system that its User-Agent said, in every language the same, and where it paired from.
	ID, Name, Address string
	// Paired and Seen are how long ago it paired, and asked for something last.
	Paired, Seen time.Duration
	// Current marks the browser that asks, which signs out where the others are revoked.
	Current bool
}

// Ago says how long ago something was that happened d ago, in the language of the page: in minutes within an hour, and
// else in hours, as a session of a browser lasts a day.
func (v *view) Ago(d time.Duration) string {
	switch minutes := int(d / time.Minute); {
	case minutes < 1:
		return v.text("agoNow")
	case minutes == 1:
		return v.text("agoMinute")
	case minutes < 60:
		return strings.ReplaceAll(v.text("agoMinutes"), "{n}", strconv.Itoa(minutes))
	case minutes < 120:
		return v.text("agoHour")
	default:
		return strings.ReplaceAll(v.text("agoHours"), "{n}", strconv.Itoa(minutes/60))
	}
}

// switchForm is the form that changes the language of a page that cannot be asked for again, which is the answer to a form: it
// posts what the page needs to show itself again, and nothing that does anything.
type switchForm struct {
	Fields []formField
}

// formField is a field of a form that the person does not see.
type formField struct{ Name, Value string }

// hero is the icon of a page and the shape that it stands on: the shapes of the avatars of the web interface, and for what
// went wrong the container of errors.
type hero struct{ Icon, Class string }

// shown is a text that the page lets a person compare or copy: a fingerprint or a link, with the button that copies it.
type shown struct {
	V    *view
	Kind string
	Text string
}

// HTMLLang is the language of the page, as its lang attribute says it.
func (v *view) HTMLLang() string { return v.Lang.tag() }

// Languages are the languages that the person may choose from.
func (v *view) Languages() []languageChoice { return choices(v.Lang) }

// text is a text of the catalogue in the language of the page, English where the other has none.
func (v *view) text(key string) string {
	if found, ok := texts[v.Lang][key]; ok {
		return found
	}
	return texts[english][key]
}

// T is a text of the catalogue in the language of the page, with the values that it names put in, escaped.
func (v *view) T(key string, params ...string) template.HTML {
	text := v.text(key)
	if len(params) > 1 {
		pairs := make([]string, 0, len(params))
		for i := 0; i+1 < len(params); i += 2 {
			pairs = append(pairs, "{"+params[i]+"}", template.HTMLEscapeString(params[i+1]))
		}
		text = strings.NewReplacer(pairs...).Replace(text)
	}
	return template.HTML(text) //nolint:gosec // The catalogue is the program's own, and the values in it are escaped.
}

// Say is the sentence about what went wrong.
func (v *view) Say(p *problem) template.HTML { return v.T("p."+p.Code, p.Params...) }

// SayHint is the second sentence about it, for what to do.
func (v *view) SayHint(p *problem) template.HTML { return v.T("p."+p.Hint, p.Params...) }

// Key is the key of a text of the error page.
func (v *view) Key(part string) string { return "e." + v.Code + "." + part }

// HasTodo says whether the error page tells what to do.
func (v *view) HasTodo() bool {
	_, ok := texts[english][v.Key("todo")]
	return ok
}

// Heading is the title of the page, which is its heading and the name of its tab: text with no markup.
func (v *view) Heading() string {
	switch v.Page {
	case pageIntro:
		return v.text("introTitle")
	case pageConnect:
		return v.text("connectTitle")
	case pageHome:
		switch v.State {
		case statePaired:
			return v.text("pairedTitle")
		case stateEnded:
			return v.text("endedTitle")
		}
		return v.text("unpairedTitle")
	case pageTrust:
		return v.text("trustTitle")
	case pageInvite:
		return v.text("inviteTitle")
	case pageForget:
		return v.text("forgetPageTitle")
	}
	return v.text(v.Key("title"))
}

// Hero is the icon of the page, and the shape that it stands on.
func (v *view) Hero() hero {
	switch v.Page {
	case pageIntro:
		return hero{"i-link", "s0"}
	case pageConnect:
		return hero{"i-devices", "s0"}
	case pageHome:
		switch v.State {
		case statePaired:
			return hero{"i-check-circle", "good s2"}
		case stateEnded:
			return hero{"i-warning", "bad s3"}
		}
		return hero{"i-link", "s1"}
	case pageTrust:
		if v.Changed {
			return hero{"i-warning", "bad s3"}
		}
		return hero{"i-lock", "s4"}
	case pageInvite:
		return hero{"i-devices", "s7"}
	case pageForget:
		return hero{"i-warning", "bad s6"}
	}
	return hero{"i-error", "bad s3"}
}

// Show is a fingerprint (kind "fingerprint") or a link (kind "link") for the page to show with its button of copying.
func (v *view) Show(kind, text string) shown { return shown{V: v, Kind: kind, Text: text} }

// Groups are the lines of a fingerprint: four groups of eight bytes, each with the colon that goes on to the next, so that the
// text put together is the fingerprint that the settings show, and the page breaks it between groups and nowhere else.
func (s shown) Groups() []string {
	parts := strings.Split(s.Text, ":")
	var groups []string
	for len(parts) > 0 {
		size := min(8, len(parts))
		group := strings.Join(parts[:size], ":")
		if parts = parts[size:]; len(parts) > 0 {
			group += ":"
		}
		groups = append(groups, group)
	}
	return groups
}

// policy is the Content-Security-Policy of a page: nothing is loaded, and what runs is the style and the script that carry
// the nonce of the answer, which is made for it and used by nothing else, so that nothing that a page is made to say can add
// its own. The forms post to the gateway, the pages are never framed and the icon is inlined.
func policy(nonce string) string {
	return "default-src 'none'; style-src 'nonce-" + nonce + "'; script-src 'nonce-" + nonce + "'; img-src data:; " +
		"form-action 'self'; frame-ancestors 'none'; base-uri 'none'"
}

// here is where a page can be asked for again, for the link that changes its language: the page itself when a browser asks
// for it, and the first page when the page is the answer to a form.
func here(request *http.Request) string {
	path := request.URL.EscapedPath()
	if (request.Method != http.MethodGet && request.Method != http.MethodHead) || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return "/"
	}
	return path
}

// remember keeps the language that the person chose with this request, if they did.
func remember(writer http.ResponseWriter, request *http.Request) {
	if chosen, asked := languageOf(request); asked {
		http.SetCookie(writer, rememberLanguage(chosen))
	}
}

// render writes a page, in the language of the request. The pages carry nothing that may be kept, and say what they may not be
// framed by.
func render(writer http.ResponseWriter, request *http.Request, status int, page view) {
	chosen, _ := languageOf(request)
	page.Lang = chosen
	page.Nonce = rand.Text()
	page.Status = status
	page.Favicon = template.HTML(faviconLink) //nolint:gosec // The favicon link is a constant of this program.
	page.Logo = logo
	if page.Here == "" {
		page.Here = here(request)
	}
	header := writer.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Content-Language", chosen.tag())
	header.Set("Vary", "Accept-Language, Cookie")
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", policy(page.Nonce))
	remember(writer, request)
	writer.WriteHeader(status)
	_ = pageTemplate.ExecuteTemplate(writer, "page", &page)
}

// refusePage answers a request that the gateway refuses with a page that says why and what to do (the keys "e.CODE" of the
// catalogue), as the answers of /api/* say it in JSON.
func refusePage(writer http.ResponseWriter, request *http.Request, status int, code string) {
	render(writer, request, status, view{Page: pageError, Code: code})
}
