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
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/chrome"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/interrupt"
)

func TestTheShotsNeedTheProgramTheDirectoryAndTheApplication(t *testing.T) {
	for name, args := range map[string][]string{
		"nothing":                   {},
		"the application only":      {"app"},
		"a program without the app": {"--binary", "gateway", "--output", "pictures"},
		"no directory":              {"--binary", "gateway", "app"},
		"no program":                {"--output", "pictures", "app"},
	} {
		if err := Shots(args); err == nil || !strings.Contains(err.Error(), "Usage:") {
			t.Errorf("%s: %v, want the usage", name, err)
		}
	}
}

func TestTheShotsNeedTheAddressOfTheDocumentation(t *testing.T) {
	defer func(real func() ([]net.Addr, error)) { interfaceAddrs = real }(interfaceAddrs)
	cases := map[string]struct {
		addrs   []net.Addr
		err     error
		wantErr string // what the error says; empty if the address is there.
	}{
		"the address is there": {addrs: []net.Addr{
			&net.IPNet{IP: net.ParseIP("127.0.0.1"), Mask: net.CIDRMask(8, 32)},
			&net.IPNet{IP: net.ParseIP(documentationAddress), Mask: net.CIDRMask(32, 32)},
		}},
		"another address of the same network": {
			addrs:   []net.Addr{&net.IPNet{IP: net.ParseIP("192.168.1.21"), Mask: net.CIDRMask(24, 32)}},
			wantErr: "no address " + documentationAddress,
		},
		"an address that is no network": {
			addrs:   []net.Addr{&net.IPAddr{IP: net.ParseIP(documentationAddress)}},
			wantErr: "no address " + documentationAddress,
		},
		"no address at all": {wantErr: "unshare -rn"},
		"no list of them":   {err: errors.New("no interfaces"), wantErr: "no interfaces"},
	}
	for name, c := range cases {
		interfaceAddrs = func() ([]net.Addr, error) { return c.addrs, c.err }
		err := requireAddress(documentationAddress)
		switch {
		case c.wantErr == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)):
			t.Errorf("%s: %v, want an error that says %q", name, err, c.wantErr)
		}
	}
	// The command stops before it starts anything when the computer lacks the address, and says what to do.
	interfaceAddrs = func() ([]net.Addr, error) { return nil, nil }
	err := Shots([]string{"--binary", "gateway", "--output", t.TempDir(), "app"})
	if err == nil || !strings.Contains(err.Error(), "ip addr add "+documentationAddress) {
		t.Errorf("without the address: %v, want the advice of a network namespace", err)
	}
}

// The steps of the pictures are tried against a small page that does what a page of the gateway does: a field that
// a script reads, a button that changes the page, and a card (the main element) that the picture is as high as.
const shotsPage = `<!doctype html><html lang="en"><meta charset="utf-8"><title>test</title>
<style>body{margin:0;padding:24px 16px;background:#fff} main{height:500px} h1{margin:0}
@media (max-width:400px){main{height:900px}}
@media (prefers-color-scheme:dark){body{background:#000}}</style>
<body data-page="intro" data-state="unpaired"><main><h1>This is the gateway of vfox+</h1>
<code class="fingerprint"><span>2E:66:</span><span>1D:4C</span></code>
<input type="text" id="link"><button id="go" type="button"
 onclick="document.getElementById('out').textContent = 'pasted ' + document.getElementById('link').value">Pair</button>
<p id="out"></p></main></body></html>`

// tab starts the Chrome of the tests on a page served over HTTPS with a certificate that nobody signed, as the
// gateway serves its own, or ends the test on a machine without a Chrome.
func tab(t *testing.T) *pages {
	t.Helper()
	binary, err := chrome.Find("")
	if err != nil {
		t.Skip("no Chrome to drive: set CHROME_BIN")
	}
	ownTemporaryDirectory(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(shotsPage))
	}))
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	// The tests open pages of their own, on computers (CI, containers) that may not let Chrome have its sandbox.
	page, closeBrowser := openBrowser(ctx, &interrupt.Cleanups{}, binary, true)
	t.Cleanup(closeBrowser)
	return &pages{tab: page, base: server.URL, dir: t.TempDir(), wait: 300 * time.Millisecond}
}

// The browser of the pictures takes the certificate of the gateway, which nobody signed, and goes without its sandbox
// only where it is asked to or cannot have it. A fake Chrome says what it was started with, and fails to start.
func TestTheBrowserOfThePicturesTakesTheCertificateOfTheGatewayAndKeepsItsSandboxUnlessAsked(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake browser is a shell script")
	}
	for _, noSandbox := range []bool{false, true} {
		directory := t.TempDir()
		binary, arguments := filepath.Join(directory, "chrome"), filepath.Join(directory, "arguments.txt")
		script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + arguments + "'\nexit 3\n"
		if err := os.WriteFile(binary, []byte(script), 0o755); err != nil { //nolint:gosec // A script of the test.
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		page, closeBrowser := openBrowser(ctx, &interrupt.Cleanups{}, binary, noSandbox)
		err := chromedp.Do(page)
		closeBrowser()
		cancel()
		if err == nil {
			t.Fatal("a Chrome that fails to start was started")
		}
		content, err := os.ReadFile(arguments) //nolint:gosec // A file of this test.
		if err != nil {
			t.Fatal(err)
		}
		started := strings.Split(strings.TrimSpace(string(content)), "\n")
		if !slices.Contains(started, "--ignore-certificate-errors") {
			t.Errorf("--no-sandbox %v: Chrome was started with %q, want --ignore-certificate-errors", noSandbox, started)
		}
		if noSandbox && !slices.Contains(started, "--no-sandbox") {
			t.Errorf("--no-sandbox: Chrome was started with %q, want --no-sandbox", started)
		}
	}
}

// ownTemporaryDirectory gives the browser of a test a temporary directory of the test's own, which the test removes, and
// returns it: what the browser leaves there, as a download of the updater of its components that it had begun, does not
// stay. The name is short, because Chrome makes a socket below it, whose path may not be longer than about 100 bytes.
func ownTemporaryDirectory(t *testing.T) string {
	t.Helper()
	temporary, err := os.MkdirTemp("", "gc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(temporary) })
	t.Setenv("TMPDIR", temporary)
	return temporary
}

// The browser of the pictures and of web-check closes as a person closes it (chrome.Close), and so it leaves neither its
// profile nor the directory of its singleton socket in the temporary directory: killed, as it was, it left that one.
func TestTheBrowserOfThePicturesLeavesNothingInTheTemporaryDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the temporary directory is TMP there")
	}
	binary, err := chrome.Find("")
	if err != nil {
		t.Skip("no Chrome to drive: set CHROME_BIN")
	}
	temporary := ownTemporaryDirectory(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	page, closeBrowser := openBrowser(ctx, &interrupt.Cleanups{}, binary, true)
	err = chromedp.Do(page, chromedp.Navigate("about:blank"))
	closeBrowser()
	if err != nil {
		t.Fatal(err)
	}
	// (A download that the updater of its components had begun can stay either way, as
	// com.google.Chrome.chrome_chrome_url_fetcher_.*.)
	for _, pattern := range []string{"chromedp-runner*", filepath.Join("com.google.Chrome.*", "SingletonSocket")} {
		left, err := filepath.Glob(filepath.Join(temporary, pattern))
		if err != nil || len(left) != 0 {
			t.Errorf("the browser left %v in the temporary directory (%v)", left, err)
		}
	}
}

func TestThePicturesAreAsHighAsThePageAndItsMargin(t *testing.T) {
	p := tab(t)
	if err := p.run(
		p.visit("/"), p.until("the page", is("intro", "unpaired")), p.shot("page"),
		p.size(appWidth, appHeight), p.window("window"),
	); err != nil {
		t.Fatal(err)
	}
	// 24 pixels of padding and 500 of main: the picture ends a margin under it, and is as wide as a column.
	for name, want := range map[string][2]int{"page": {pageWidth, 24 + 500 + pageMargin}, "window": {appWidth, appHeight}} {
		file, err := os.Open(filepath.Join(p.dir, shotPrefix+name+".png")) //nolint:gosec // A picture of this test.
		if err != nil {
			t.Fatal(err)
		}
		size, err := png.DecodeConfig(file)
		_ = file.Close()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if size.Width != want[0] || size.Height != want[1] {
			t.Errorf("%s is %dx%d, want %dx%d", name, size.Width, size.Height, want[0], want[1])
		}
	}
}

// The picture of a page is as wide as the column that was asked for, so that the pages are shown as a phone shows them, and as
// high as the page is at that width: a page is higher in a narrow column than in a wide one, and a picture that was
// measured before the window was made narrow would cut it off.
func TestAPictureOfAPageIsAsWideAsTheWidthThatWasAskedForAndAsHighAsThePageIsThere(t *testing.T) {
	p := tab(t)
	p.width = 360
	// The window is as wide as the columns of the other pictures when the page is measured: 900 pixels of main is the page at
	// 360, and 500 is the page at the width that the window had.
	if err := p.run(p.visit("/"), p.until("the page", is("intro", "")), p.shot("phone")); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(filepath.Join(p.dir, shotPrefix+"phone.png")) //nolint:gosec // A picture of this test.
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	size, err := png.DecodeConfig(file)
	if err != nil || size.Width != 360 || size.Height != 24+900+pageMargin {
		t.Errorf("the picture is %dx%d (%v), want 360x%d", size.Width, size.Height, err, 24+900+pageMargin)
	}
}

// What the steps wait for is said in no language: the kind of page and its state, the language of the document, and the
// fingerprint that a box shows, whole, whatever way it is broken into elements.
func TestWhatTheStepsWaitForIsSaidInNoLanguage(t *testing.T) {
	p := tab(t)
	if err := p.run(
		p.visit("/"),
		p.until("the kind of page", is("intro", "")), p.until("its state", is("intro", "unpaired")),
		p.until("the language of the document", speaks("en")), p.until("the fingerprint in its box", shows("2E:66:1D:4C")),
	); err != nil {
		t.Fatal(err)
	}
	for name, expression := range map[string]string{
		"another kind of page": is("home", ""), "another state": is("intro", "ended"),
		"another language": speaks("zh-CN"), "another fingerprint": shows("00:11"),
	} {
		if err := p.until(name, expression)(); err == nil {
			t.Errorf("%s was found", name)
		}
	}
}

// A browser that prefers the dark theme is one: the page answers as it does to one.
func TestTheBrowserMayPreferTheDarkTheme(t *testing.T) {
	p := tab(t)
	if err := p.run(p.scheme(true), p.visit("/"), p.until("the dark theme", `window.matchMedia("(prefers-color-scheme: dark)").matches`)); err != nil {
		t.Fatal(err)
	}
	// Left alone, the browser is as it was: it prefers the light one.
	q := tab(t)
	if err := q.run(q.scheme(false), q.visit("/"), q.until("the light theme", `window.matchMedia("(prefers-color-scheme: light)").matches`)); err != nil {
		t.Fatal(err)
	}
}

// The first page is asked for in a language by the link that says it, which the gateway answers and remembers.
func TestTheFirstPageIsAskedForInALanguageByItsLink(t *testing.T) {
	var asked []string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RequestURI())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(shotsPage))
	}))
	t.Cleanup(server.Close)
	p := tab(t)
	p.base = server.URL
	if err := p.speak("zh")(); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0] != "/?lang=zh" {
		t.Errorf("the page was asked for as %v", asked)
	}
}

func TestAStepFillsAFieldAndPressesAButton(t *testing.T) {
	p := tab(t)
	if err := p.run(
		p.visit("/"), p.until("the field", `!!document.getElementById("link")`),
		p.fill("#link", "https://192.168.1.20:8369/auth/connect/abc"), p.press("#go"),
		p.until("what the button did", `document.getElementById("out").textContent === "pasted https://192.168.1.20:8369/auth/connect/abc"`),
	); err != nil {
		t.Fatal(err)
	}
}

// The browser is paired by the button of the page of the pairing link, as a person pairs it: opening the link shows the page,
// and the button posts the link from the page itself, which the gateway takes from no other site.
func TestTheButtonOfThePageOfAPairingLinkPostsTheLinkFromThePage(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.Method+" "+r.URL.Path+" "+r.Header.Get("Sec-Fetch-Site"))
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch {
		case r.URL.Path == "/auth/connect/abc" && r.Method == http.MethodPost:
			http.Redirect(w, r, "/", http.StatusSeeOther)
		case r.URL.Path == "/auth/connect/abc":
			_, _ = w.Write([]byte(`<!doctype html><html lang="en"><title>Pair this browser?</title><body data-page="connect">` +
				`<form method="post" action="/auth/connect/abc"><button class="btn primary" type="submit">Pair this browser</button></form>` +
				`<a class="btn outline" href="/">Cancel</a></body></html>`))
		default:
			_, _ = w.Write([]byte(`<!doctype html><html lang="en"><title>home</title><body data-page="home" data-state="unpaired"><input id="link"></body></html>`))
		}
	}))
	t.Cleanup(server.Close)
	p := tab(t)
	p.base = server.URL
	p.wait = 10 * time.Second
	if err := p.run(
		p.visit("/auth/connect/abc"), p.until("the page of the link", is("connect", "")),
		p.press(pairButton), p.until("the page of the gateway", is("home", "unpaired")),
	); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Contains(asked, "GET /auth/connect/abc none") || !slices.Contains(asked, "POST /auth/connect/abc same-origin") {
		t.Errorf("the gateway was asked %q, want the page of the link and then its button, from the page", asked)
	}
}

func TestAStepChoosesTheLanguageThatThePageKeeps(t *testing.T) {
	p := tab(t)
	if err := p.run(
		p.visit("/"), p.until("the page", `!!document.getElementById("link")`),
		p.language("zh"), p.reload(), p.until("the page, loaded again", `document.cookie.split("; ").includes("vfox-plus-gateway-language=zh") && localStorage.getItem("vfox-plus-lang") === null`),
	); err != nil {
		t.Fatal(err)
	}
}

func TestAStepSaysWhatIsMissing(t *testing.T) {
	p := tab(t)
	if err := p.run(p.visit("/"), p.until("the field", `!!document.getElementById("link")`)); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		step step
		want string
	}{
		"a field that is not there":  {p.fill("#nothing", "x"), "fill #nothing: the page has no such element"},
		"a button that is not there": {p.press("#nothing"), "press #nothing: the page has no such element"},
		"a page that never says it":  {p.until("a word that is never said", "false"), "timed out waiting for a word that is never said"},
	} {
		if err := c.step(); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	if err := p.run(p.visit("/"), p.fill("#nothing", "x"), p.shot("never")); err == nil {
		t.Error("a run went on after a step that failed")
	}
	if _, err := os.Stat(filepath.Join(p.dir, shotPrefix+"never.png")); err == nil {
		t.Error("a picture was taken after a step that failed")
	}
}

func TestAStepFailsWhenThePageCannotBeOpened(t *testing.T) {
	p := tab(t)
	p.base = "https://127.0.0.1:1"
	if err := p.visit("/")(); err == nil || !strings.Contains(err.Error(), "cannot open /") {
		t.Errorf("an address nothing listens on: %v", err)
	}
}
