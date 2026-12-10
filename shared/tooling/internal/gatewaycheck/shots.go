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

package gatewaycheck

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/chrome"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/interrupt"
)

// `vfxtool gateway-shots` takes the pictures of the pages of the gateway for the documentation. It does what
// `gateway-check` does, with a browser in the place of the person's: the end-to-end build of the application with
// "other devices" switched on, the program of the gateway, and a headless Chrome that pairs
// itself with the gateway, pastes the link of the application, compares the fingerprint and uses the interface.
// The pictures are what that Chrome shows at each step. The pages are in one language at a time, so each is taken in
// English and in Simplified Chinese (the names of the Chinese ones begin with zh-), in the light theme or, with --dark,
// the dark one, as wide as a column or, with --width, as a phone.

const shotsUsage = "Usage: gateway-shots --binary FILE --output DIR [--chrome FILE] [--no-sandbox] [--dark] [--width PIXELS] <application command...>"

// documentationAddress is the address of the computer in the pictures of the documentation: the address that
// the end-to-end build of the application is told to give (VFOX_PLUS_E2E_ADDRESSES, the same as the
// desktop pictures of `vfxtool sandbox screenshots` show) and that the gateway really reaches the application
// at, so the computer has to have it: the command asks for a network namespace of its own that gives it to its
// loopback interface (see requireAddress). It is an address of the kind that a home network has, the same at
// every run, and the address of no machine.
const documentationAddress = "192.168.1.20"

// The sizes of the pictures: the pages of the gateway are a column of 42 rem in a pane, which 760 pixels holds with room
// beside it (--width makes it narrower, for a phone), and the interface of the application that it shows is a window of a
// desktop.
const (
	pageWidth  = 760
	pageMargin = 40 // pixels under the last card of a page.
	appWidth   = 1280
	appHeight  = 800
)

// How long the run may take, how long a page may take to show what a step waits for, and how long the
// interface of the application is given to draw itself after it has said that it is ready.
const (
	shotsTimeout = 5 * time.Minute
	pageWait     = 30 * time.Second
	appSettle    = 500 * time.Millisecond
	// foldSettle is how long the row that folds the form that pairs again takes to open: its spring (the default spatial
	// one) settles in 487 ms, and a picture is of the row at rest.
	foldSettle = 700 * time.Millisecond
)

// shotPrefix begins the name of every picture: gateway-intro.png, gateway-home.png, ...
const shotPrefix = "gateway-"

// namespaceAdvice is what a person who lacks the address of the documentation runs: a network namespace of its own,
// in which they are root, with the address on its loopback interface.
const namespaceAdvice = "unshare -rn sh -c 'ip link set lo up && ip addr add " + documentationAddress +
	"/32 dev lo && xvfb-run -a dbus-run-session -- vfxtool gateway-shots ...'"

// interfaceAddrs is the addresses of the computer; the tests give another list.
var interfaceAddrs = net.InterfaceAddrs

// requireAddress sees that the computer has the address that the pictures show. The application would say that
// it has it all the same, and the gateway would not reach it there: the picture of the page that asks to
// compare the fingerprint would be a page that says that the application cannot be reached.
func requireAddress(address string) error {
	addresses, err := interfaceAddrs()
	if err != nil {
		return fmt.Errorf("reading the addresses of this computer: %w", err)
	}
	for _, found := range addresses {
		if network, ok := found.(*net.IPNet); ok && network.IP.String() == address {
			return nil
		}
	}
	return fmt.Errorf("this computer has no address %s, which the pictures show and which the gateway reaches the application at: "+
		"run the command in a network namespace that has it, as root of its own user namespace:\n  %s", address, namespaceAdvice)
}

// Shots implements `gateway-shots --binary FILE --output DIR [--chrome FILE] <application command...>`. The
// application command is the end-to-end build of the application, which needs a display that the caller
// provides (xvfb-run), as it does for `gateway-check`.
func Shots(args []string) error {
	flags := flag.NewFlagSet("gateway-shots", flag.ContinueOnError)
	binaryFlag := flags.String("binary", "", "the program of the gateway (go build ./cmd/vfox-plus-gateway in mygo); it listens on port 8080 of this computer")
	outputFlag := flags.String("output", "", "the directory that gets the pictures")
	chromeFlag := flags.String("chrome", "", "the Chrome to drive (default: $CHROME_BIN, then one in PATH)")
	noSandboxFlag := flags.Bool("no-sandbox", false, "start Chrome without its sandbox, on a computer that does not let it have one "+
		"(as root and in a container it goes without by itself)")
	darkFlag := flags.Bool("dark", false, "take the pictures of the pages in the dark theme, as a browser that prefers it shows them")
	widthFlag := flags.Int("width", pageWidth, "the width of the pictures of the pages, in pixels (360 is a phone)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	command := flags.Args()
	if *binaryFlag == "" || *outputFlag == "" || len(command) == 0 || *widthFlag < 200 {
		return errors.New(shotsUsage)
	}
	if err := requireAddress(documentationAddress); err != nil {
		return err
	}
	browser, err := chrome.Find(*chromeFlag)
	if err != nil {
		return err
	}
	program, err := filepath.Abs(*binaryFlag)
	if err != nil {
		return err
	}
	output, err := filepath.Abs(*outputFlag)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(output, 0o755); err != nil {
		return err
	}
	// What the run makes is removed when it returns, and when a SIGINT or a SIGTERM interrupts it (see package interrupt).
	return interrupt.Guard("gateway-shots", func(steps *interrupt.Cleanups) error {
		dir, err := os.MkdirTemp("", "vfox-plus-gateway-shots-")
		if err != nil {
			return err
		}
		steps.Add(func() { _ = os.RemoveAll(dir) })
		gateways := &binary{path: program, home: filepath.Join(dir, "gateway-home")}
		steps.Add(gateways.cleanup)
		root, err := appsession.FindRepoRoot()
		if err != nil {
			return err
		}
		taker := &shots{
			check:   &check{program: gateways, linkFile: filepath.Join(dir, "link.txt")},
			browser: browser, noSandbox: *noSandboxFlag, output: output, dark: *darkFlag, width: *widthFlag, steps: steps,
		}
		return appsession.RunScenario(appsession.Config{
			Name: "gateway-shots", Command: command, Fixtures: appsession.FixturesDir(root),
			// The settings that a person switches on: other devices, on the port that vfox-plus has until it is
			// changed, which the pictures show.
			Settings: map[string]any{"webRemote": true},
			Env:      []string{"VFOX_PLUS_E2E_LINK=" + taker.linkFile, "VFOX_PLUS_E2E_ADDRESSES=" + documentationAddress},
			// Ends the application also where the run is interrupted while it starts.
			Cleanup: steps.Add,
		}, "gateway-shots", taker.scenario)
	})
}

// shots is one run: the application and the gateway of a check, and the browser that takes the pictures.
type shots struct {
	*check
	browser   string // the Chrome to drive.
	noSandbox bool   // whether it goes without its sandbox.
	output    string // where the pictures go.
	dark      bool   // whether the browser prefers the dark theme.
	width     int    // how wide the pictures of the pages of the gateway are.

	steps *interrupt.Cleanups // what removes what the run made, the browser among it.
}

// scenario starts the application and the gateway the way the check does, and takes the pictures.
func (c *shots) scenario(s *appsession.Session) {
	c.Session = s
	defer func() {
		recovered := recover()
		if recovered != nil && c.gateway != nil {
			appsession.Report("the gateway printed:\n%s", strings.TrimSpace(c.gateway.output()))
		}
		c.cleanup()
		if recovered != nil {
			panic(recovered)
		}
	}()
	c.pairWithTheApplication()
	c.Check(len(c.web.Addresses) == 1 && c.web.Addresses[0] == documentationAddress,
		"the application names the address of the documentation, and no other, for the devices that connect to it")
	c.startTheGateway()
	remote, err := c.app.remoteLink(documentationAddress)
	if err != nil {
		c.Fail("the application made no link for other devices: %v", err)
	}
	c.Step("take the pictures")
	if err := c.take(remote); err != nil {
		c.Fail("%v", err)
	}
}

// is says that the page is a page of the gateway of the kind, in the state if it has one. The body says which in no
// language, since the words of a page are for a person and are in one of two.
func is(page, state string) string {
	expression := fmt.Sprintf("document.body.dataset.page === %q", page)
	if state != "" {
		expression += fmt.Sprintf(" && document.body.dataset.state === %q", state)
	}
	return expression
}

// shows says that the page shows the fingerprint to compare, whole, in the box that it has for it.
func shows(fingerprint string) string {
	return fmt.Sprintf(`[...document.querySelectorAll("code.fingerprint")].some((code) => code.textContent === %q)`, fingerprint)
}

// speaks says that the document of the page is in the language that the tag names.
func speaks(tag string) string { return fmt.Sprintf("document.documentElement.lang === %q", tag) }

// pairButton is the button of the page of a pairing link of the gateway, which posts the link and pairs the browser that
// shows the page: opening the link pairs nothing.
const pairButton = `form[action^="/auth/connect/"] button`

// take drives a headless Chrome through the pages that a person sees, in the order that the user guide
// tells them: a browser that is not paired, the page of its pairing link, a browser that is paired, the link pasted,
// the fingerprint to compare, the interface of the application in both its languages, the page of a gateway that is
// paired, the question before it forgets what it is paired with, the link of another browser and the page of a link
// that does not work. Each page of the gateway is taken in English and in Simplified Chinese: the person chooses the
// language with the buttons that the page has, or with the link that says it.
func (c *shots) take(remote string) error {
	ctx, cancel := context.WithTimeout(context.Background(), shotsTimeout)
	defer cancel()
	tab, closeBrowser := openBrowser(ctx, c.steps, c.browser, c.noSandbox)
	defer closeBrowser()
	p := &pages{tab: tab, base: "https://" + c.gateway.address(), dir: c.output, wait: pageWait, width: c.width}

	says := func(text string) string { return fmt.Sprintf("document.body.innerText.includes(%q)", text) }
	const english, chinese = "en", "zh-CN"
	return p.run(
		p.scheme(c.dark),
		// A browser that is not paired is told how to pair and which fingerprint to compare. The interface of the application
		// chooses its language from what the browser keeps for the address of the gateway: English first.
		p.speak("en"), p.until("the page of the gateway", is("intro", "")+" && "+speaks(english)+" && "+shows(c.printed)), p.language("en"), p.shot("intro"),
		p.speak("zh"), p.until("the page of the gateway in Chinese", is("intro", "")+" && "+speaks(chinese)), p.shot("zh-intro"),
		p.speak("en"), p.until("the page of the gateway in English again", speaks(english)),
		// The link that the gateway printed opens a page that asks whether to pair the browser, in the language of the page
		// and in the other one, by the link that the page has for it. Its button pairs the browser, once, and takes it to the
		// page of a gateway that is paired with nothing.
		p.visit(c.path), p.until("the page of the pairing link", is("connect", "")+" && "+speaks(english)+" && "+shows(c.printed)), p.shot("connect"),
		p.visit(c.path+"?lang=zh"), p.until("the page of the pairing link in Chinese", is("connect", "")+" && "+speaks(chinese)), p.shot("zh-connect"),
		p.visit(c.path+"?lang=en"), p.until("the page of the pairing link in English again", is("connect", "")+" && "+speaks(english)),
		p.press(pairButton), p.until("the form for the link", is("home", "unpaired")+` && !!document.getElementById("link")`), p.shot("home"),
		p.speak("zh"), p.until("the form for the link in Chinese", is("home", "unpaired")+" && "+speaks(chinese)), p.shot("zh-home"),
		p.fill("#link", remote), p.shot("zh-link"),
		p.speak("en"), p.until("the form for the link in English again", speaks(english)), p.fill("#link", remote), p.shot("link"),
		// The gateway shows the fingerprint of the application, which is the one that the settings show. The person who reads
		// Chinese can choose it there: the page is shown again, in Chinese, with the same fingerprint and nothing paired.
		p.press(`form[action="/gateway/connect"] button`),
		p.until("the page that asks to compare the fingerprint", is("trust", "")+" && "+speaks(english)+" && "+shows(c.web.Fingerprint)), p.shot("trust"),
		p.press(`form.langs button[lang="zh-CN"]`),
		p.until("the page that asks to compare the fingerprint, in Chinese", is("trust", "")+" && "+speaks(chinese)+" && "+shows(c.web.Fingerprint)), p.shot("zh-trust"),
		p.press(`form.langs button[lang="en"]`), p.until("the page that asks to compare the fingerprint, in English again", is("trust", "")+" && "+speaks(english)),
		// What is trusted is the interface of the application, which a window of a desktop shows whole, in English and then
		// in Simplified Chinese. The home page is whole when its last part, the health of vfox, has been asked for and says
		// that there is nothing to report.
		p.press(`form[action="/gateway/trust"] button`),
		p.size(appWidth, appHeight), p.until("the interface of the application", says("Nothing needs attention.")), p.pause(appSettle), p.window("app"),
		p.language("zh"), p.reload(), p.until("the interface of the application in Chinese", says("没有需要处理的事项。")), p.pause(appSettle), p.window("zh-app"),
		// The page of a gateway that is paired: it does not repeat the form that pairs, which is folded away under a row of its
		// own, and a press on the row opens it.
		p.speak("en"), p.until("the page of a gateway that is paired", is("home", "paired")+" && "+speaks(english)+" && "+shows(c.web.Fingerprint)), p.shot("paired"),
		p.press("details > summary"), p.until("the form that pairs again, opened", `document.querySelector("details").open`), p.pause(foldSettle), p.shot("another"),
		p.speak("zh"), p.until("the page of a gateway that is paired, in Chinese", is("home", "paired")+" && "+speaks(chinese)), p.shot("zh-paired"),
		p.press("details > summary"), p.until("the form that pairs again, opened, in Chinese", `document.querySelector("details").open`), p.pause(foldSettle), p.shot("zh-another"),
		// The gateway asks before it forgets what it is paired with, and says what happens. The pictures leave it paired.
		p.visit("/gateway/forget?lang=zh"), p.until("the question before the gateway forgets, in Chinese", is("forget", "")+" && "+speaks(chinese)), p.shot("zh-forget"),
		p.visit("/gateway/forget?lang=en"), p.until("the question before the gateway forgets", is("forget", "")+" && "+speaks(english)), p.shot("forget"),
		// The link of another browser, in English and then in Chinese.
		p.visit("/"), p.until("the page of a gateway that is paired", is("home", "paired")),
		p.press(`form[action="/gateway/invite"] button`), p.until("the link of another browser", is("invite", "")+" && "+speaks(english)), p.shot("invite"),
		p.press(`form.langs button[lang="zh-CN"]`), p.until("the link of another browser, in Chinese", is("invite", "")+" && "+speaks(chinese)), p.shot("zh-invite"),
		// A link that does not work is a page of the gateway, with what to do.
		p.visit(c.path), p.until("the page of a link that does not work", is("error", "")+" && "+speaks(chinese)), p.shot("zh-error"),
		p.visit(c.path+"?lang=en"), p.until("the page of a link that does not work, in English", is("error", "")+" && "+speaks(english)), p.shot("error"),
	)
}

// openBrowser starts the throw-away Chrome that takes the pictures, and gives its tab. The gateway serves a
// certificate that nobody signed, which a person trusts by its fingerprint, and which the first picture
// shows next to the one that the gateway printed: the browser is not asked to verify it. The gateway is the program
// that the run started, on the loopback interface of this computer, and the browser goes nowhere else. It keeps its
// sandbox, unless it cannot have it here or noSandbox asks it to go without. closeBrowser closes it as a person
// does (chrome.Close), so that it does not leave the directory of its singleton socket in the temporary directory;
// it may be called more than once. steps closes it too where the run is interrupted, and has it from its start on.
// Where the browser does not start, the first command of the tab says why.
func openBrowser(ctx context.Context, steps *interrupt.Cleanups, binary string, noSandbox bool) (tab context.Context, closeBrowser func()) {
	weaker := []chrome.Option{chrome.IgnoringCertificateErrors()}
	if noSandbox {
		weaker = append(weaker, chrome.WithoutSandbox())
	}
	allocator, stopAllocator := chromedp.NewExecAllocator(ctx, chrome.Options(binary, pageWidth, appHeight, weaker...)...)
	tab, closeTab := chromedp.NewContext(allocator)
	closeBrowser = sync.OnceFunc(func() {
		chrome.Close(tab)
		closeTab()
		stopAllocator()
	})
	// The browser starts here, so that no interrupt comes between its start and the note of how to close it: one that
	// comes while it starts closes it once it has.
	if err := steps.Make(func() (func(), error) {
		_ = chromedp.Do(tab) // What fails, the first command of the tab says again.
		return closeBrowser, nil
	}); err != nil {
		closeBrowser() // The run is ending: nothing was started.
	}
	return tab, closeBrowser
}

// pages is the tab of the browser and what the steps of the pictures do to it.
type pages struct {
	tab   context.Context
	base  string        // the address of the gateway, with no path.
	dir   string        // where the pictures go.
	wait  time.Duration // how long a page may take to show what a step waits for.
	width int           // how wide the picture of a page is, pageWidth when it is 0.
}

// column is how wide the picture of a page of the gateway is.
func (p *pages) column() int64 {
	if p.width > 0 {
		return int64(p.width)
	}
	return pageWidth
}

// A step is one thing that a person does, or one picture that they take.
type step func() error

// run does the steps one after the other, and stops at the first that fails.
func (p *pages) run(steps ...step) error {
	for _, do := range steps {
		if err := do(); err != nil {
			return err
		}
	}
	return nil
}

// evaluate runs a JavaScript expression in the page and decodes its value into T.
func evaluate[T any](p *pages, expression string) (T, error) {
	return chromedp.Run(p.tab, chromedp.Evaluate[T](expression))
}

// visit opens an address of the gateway, following what it redirects to.
func (p *pages) visit(path string) step {
	return func() error {
		if err := chromedp.Do(p.tab, chromedp.Navigate(p.base+path)); err != nil {
			return fmt.Errorf("cannot open %s: %w", path, err)
		}
		return nil
	}
}

// until waits for a JavaScript expression to be true: the page shows what the next step needs. An evaluation
// that fails, as one does while a page is loading, is tried again.
func (p *pages) until(what, expression string) step {
	return func() error {
		for deadline := time.Now().Add(p.wait); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
			if ready, err := evaluate[bool](p, expression); err == nil && ready {
				return nil
			}
		}
		return fmt.Errorf("timed out waiting for %s", what)
	}
}

// pause waits a moment, for what the page draws after it has said that it is ready.
func (p *pages) pause(d time.Duration) step {
	return func() error {
		time.Sleep(d)
		return nil
	}
}

// act runs a JavaScript expression that does something to an element and says whether the element is there.
func (p *pages) act(what, expression string) error {
	found, err := evaluate[bool](p, expression)
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if !found {
		return fmt.Errorf("%s: the page has no such element", what)
	}
	return nil
}

// fill types a text into a field, as pasting it does.
func (p *pages) fill(selector, text string) step {
	expression := fmt.Sprintf(`(() => { const field = document.querySelector(%q); if (!field) return false;
		field.focus(); field.value = %q; field.dispatchEvent(new Event("input", {bubbles: true})); return true; })()`, selector, text)
	return func() error { return p.act("fill "+selector, expression) }
}

// speak asks the gateway for its first page in the language, the way the link of the page that says the language does:
// the gateway keeps the choice, and the pages that follow are in it.
func (p *pages) speak(code string) step { return p.visit("/?lang=" + code) }

// scheme makes the browser prefer the dark theme, as the system of a person may, before a page is opened.
func (p *pages) scheme(dark bool) step {
	return func() error {
		if !dark {
			return nil
		}
		params := emulation.SetEmulatedMediaParams{Features: []*emulation.MediaFeature{{Name: "prefers-color-scheme", Value: "dark"}}}
		if _, err := chromedp.Call(p.tab, emulation.SetEmulatedMedia, params); err != nil {
			return fmt.Errorf("making the browser prefer the dark theme: %w", err)
		}
		return nil
	}
}

// languageCookie is where the pages of the browser keep the language that the person chose: the gateway reads it for its
// own pages (mygo/gateway/language.go), and the web interface reads it as it starts and writes it when the person chooses
// (mygo/web/src/page-language.ts).
const languageCookie = "vfox-plus-gateway-language"

// language has the pages that are loaded next take the language, as a person's choice does: the cookie of the language,
// with the attributes that the web interface gives it. The key in the storage of the browser where the interface kept the
// choice before goes, so that it is not taken for a choice.
func (p *pages) language(code string) step {
	expression := fmt.Sprintf(`(() => {
		localStorage.removeItem("vfox-plus-lang");
		document.cookie = %q + "=" + %q + "; Path=/; Max-Age=31536000; SameSite=Lax" + (location.protocol === "https:" ? "; Secure" : "");
		return true;
	})()`, languageCookie, code)
	return func() error { return p.act("choose the language "+code, expression) }
}

// reload loads the page again.
func (p *pages) reload() step {
	return func() error { return chromedp.Do(p.tab, chromedp.Reload()) }
}

// press clicks a button. The page that the click leads to is waited for by the next step.
func (p *pages) press(selector string) step {
	expression := fmt.Sprintf(`(() => { const button = document.querySelector(%q); if (!button) return false; button.click(); return true; })()`, selector)
	return func() error { return p.act("press "+selector, expression) }
}

// size makes the window as big as a desktop's, or as a column.
func (p *pages) size(width, height int) step {
	return func() error {
		return chromedp.Do(p.tab, chromedp.EmulateViewport(int64(width), int64(height)))
	}
}

// shot takes the picture of a page of the gateway: as high as the page, its content and a margin, with no
// empty space under it.
func (p *pages) shot(name string) step {
	return func() error {
		// The page is as high as its layout makes it, which depends on its width: it is as wide as the picture before it is
		// measured, and not as wide as the window was for the picture before.
		if err := chromedp.Do(p.tab, chromedp.EmulateViewport(p.column(), appHeight)); err != nil {
			return err
		}
		height, err := evaluate[float64](p, `Math.ceil(document.querySelector("main").getBoundingClientRect().bottom + window.scrollY)`)
		if err != nil {
			return fmt.Errorf("measuring the page %s: %w", name, err)
		}
		if err := chromedp.Do(p.tab, chromedp.EmulateViewport(p.column(), int64(math.Ceil(height))+pageMargin)); err != nil {
			return err
		}
		return p.capture(name)
	}
}

// window takes the picture of the window as it is.
func (p *pages) window(name string) step {
	return func() error { return p.capture(name) }
}

// capture writes the picture of the page to the directory.
func (p *pages) capture(name string) error {
	image, err := chromedp.Run(p.tab, chromedp.CaptureScreenshot())
	if err != nil {
		return fmt.Errorf("taking the picture %s: %w", name, err)
	}
	file := filepath.Join(p.dir, shotPrefix+name+".png")
	if err := os.WriteFile(file, image, 0o644); err != nil { //nolint:gosec // A picture for the documentation.
		return err
	}
	appsession.Report("took %s", file)
	return nil
}
