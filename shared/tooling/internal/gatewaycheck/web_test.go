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
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/chrome"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/chrometest"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/interrupt"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/webheap"
)

func TestTheWebCheckNeedsTheGatewayAndTheApplication(t *testing.T) {
	for _, args := range [][]string{nil, {"--binary", "vfox-plus-gateway"}, {"build/vfox-plus-e2e"}} {
		if err := Web(args); err == nil || err.Error() != webUsage {
			t.Errorf("web-check %q: %v, want the usage", args, err)
		}
	}
}

// refusedRequest is what Chrome writes to the console of a page for a request that its server refused.
func refusedRequest(path string, status int, phrase string) chromedp.ConsoleMessage {
	return chromedp.ConsoleMessage{
		Type: chromedp.ConsoleError, Source: "network", URL: "https://127.0.0.1:8080" + path,
		Text: "Failed to load resource: the server responded with a status of " + strconv.Itoa(status) + " " + phrase,
	}
}

// The console keeps the errors that no step expects, with the tab and what the run did when they came, and a step lets the
// requests that it makes fail on purpose fail, while it runs.
func TestTheConsoleKeepsTheErrorsThatNoStepExpects(t *testing.T) {
	c := &consoleWatch{}
	c.during("take the census of overview-en-light-360x800")
	c.note("the first tab", chromedp.ConsoleMessage{Type: chromedp.ConsoleLog, Text: "a log"})
	c.note("the first tab", chromedp.ConsoleMessage{Type: chromedp.ConsoleWarning, Text: "a warning"})
	c.note("the first tab", chromedp.ConsoleMessage{Type: chromedp.ConsoleError, Text: "written by the page", URL: "https://127.0.0.1:8080/app", Line: 41})
	c.note("the first tab", chromedp.ConsoleMessage{Type: chromedp.ConsoleException, Text: "Uncaught TypeError: x is undefined"})
	c.note("the first tab", chromedp.ConsoleMessage{Type: "assert", Text: "Assertion failed"})

	c.during("answer an installation with the page of a proxy")
	done := c.expect("/api/tasks", "status of 502")
	c.note("the first tab", refusedRequest("/api/tasks", 502, "(Bad Gateway)"))
	// Another status, another path, and the same words written by the page, are no request that the step expects to fail.
	c.note("the first tab", refusedRequest("/api/tasks", 500, "(Internal Server Error)"))
	c.note("the first tab", refusedRequest("/api/inventory", 502, "(Bad Gateway)"))
	c.note("the first tab", chromedp.ConsoleMessage{Type: chromedp.ConsoleError, URL: "https://127.0.0.1:8080/api/tasks", Text: "a status of 502"})
	done()
	c.note("the second tab", refusedRequest("/api/tasks", 502, "(Bad Gateway)"))

	found := c.unexpected()
	want := []string{
		"error in the first tab, while the run was to take the census of overview-en-light-360x800: written by the page (https://127.0.0.1:8080/app:42)",
		"exception in the first tab, while the run was to take the census of overview-en-light-360x800: Uncaught TypeError: x is undefined",
		"assert in the first tab, while the run was to take the census of overview-en-light-360x800: Assertion failed",
		"error in the first tab, while the run was to answer an installation with the page of a proxy: Failed to load resource: the server responded with a status of 500 (Internal Server Error) (https://127.0.0.1:8080/api/tasks)",
		"error in the first tab, while the run was to answer an installation with the page of a proxy: Failed to load resource: the server responded with a status of 502 (Bad Gateway) (https://127.0.0.1:8080/api/inventory)",
		"error in the first tab, while the run was to answer an installation with the page of a proxy: a status of 502 (https://127.0.0.1:8080/api/tasks)",
		"error in the second tab, while the run was to answer an installation with the page of a proxy: Failed to load resource: the server responded with a status of 502 (Bad Gateway) (https://127.0.0.1:8080/api/tasks)",
	}
	if !slices.Equal(found, want) {
		t.Errorf("the console kept\n  %s\nwant\n  %s", strings.Join(found, "\n  "), strings.Join(want, "\n  "))
	}
}

// repository is a file of the repository, from the directory of this package.
func repository(t *testing.T, path ...string) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(append([]string{"..", "..", "..", ".."}, path...)...))
	if err != nil {
		t.Fatal(err)
	}
	return content
}

// The flows compare what the page says with its own words: they are those of its catalogues.
func TestTheFlowsReadThePageInItsOwnWords(t *testing.T) {
	entry := func(catalog []byte, key string) string {
		found := regexp.MustCompile(`(?m)^\s*` + key + `: "([^"]*)",$`).FindSubmatch(catalog)
		if found == nil {
			t.Fatalf("no %s in the catalogue", key)
		}
		return string(found[1])
	}
	for language, file := range map[string]string{"en": "i18n-en.ts", "zh": "i18n-zh.ts"} {
		catalog := repository(t, "mygo", "web", "src", file)
		if said := strings.ReplaceAll(entry(catalog, "failedStatus"), "{status}", "502"); said != failedStatus[language] {
			t.Errorf("the page says %q of an answer of 502 in %s, and the flow looks for %q", said, language, failedStatus[language])
		}
		if language == "en" && entry(catalog, "statusDone") != statusDone {
			t.Errorf("the list of the tasks says %q of a task that succeeded, and the flow looks for %q", entry(catalog, "statusDone"), statusDone)
		}
		// What the flows of webflows.go read and press: the plan, the notes of an update, the groups and the backup.
		for key, want := range words[language] {
			if got := entry(catalog, key); got != want {
				t.Errorf("the page says %q for %s in %s, and the flows look for %q", got, key, language, want)
			}
		}
	}
}

// The flows find the elements of the page by the identifiers, classes and attributes that it has.
func TestTheFlowsUseWhatThePagesHave(t *testing.T) {
	app := repository(t, "mygo", "gateway", "webapp.html")
	for _, word := range []string{
		`id="pages"`, `id="error"`, `id="offline"`, "inUseList", "vfox-atlas", "sdkList", "data-sdk", "sdkDetail", "t-title-l",
		"addVersionButton", "vSearch", "vList", "vrow", "data-install", "taskList", "taskrow", "data-open", "tstatus", "loader",
		// The command palette, the sheets, the menu and the snack bars that the flows of webflows.go press and read.
		"paletteRail", "paletteTop", "paletteBody", "paletteInput", `id="sheet"`, "sheetTitle", `id="menu"`, `id="snacks"`, "snackclose",
		// The plan, the notes of an update, the groups of projects and the backup.
		"pluginList", "pcard", "planText", "planScope", "planPreview", "planBody", "aboutCard", "aboutList", "aboutRelease", "releaseNotes",
		"noteline", "notegap", "groupName", "groupPlugin", "groupVersion", "groupList", "rowopen", "groupMembers", "groupVersions",
		"backupCard", "backupFile", "backupDifferences",
	} {
		if !bytes.Contains(app, []byte(word)) {
			t.Errorf("the flows look for %q, which webapp.html does not have", word)
		}
	}
	gateway := repository(t, "mygo", "gateway", "pages.html")
	for _, word := range []string{`id="link"`, `action="/gateway/connect"`, `action="/gateway/trust"`, `action="/gateway/forget"`} {
		if !bytes.Contains(gateway, []byte(word)) {
			t.Errorf("the flows look for %q, which the pages of the gateway do not have", word)
		}
	}
	for _, scene := range censusScenes {
		if !slices.Contains(webheap.Scenes(), scene) {
			t.Errorf("the census takes the scene %q, which webheap does not have", scene)
		}
	}
}

// browserFor starts the Chrome of the tests on the server, or ends the test on a machine without a Chrome (chrometest.Require).
func browserFor(t *testing.T, handler http.Handler) (tab context.Context, base string) {
	t.Helper()
	binary := chrometest.Require(t, chrome.Find)
	ownTemporaryDirectory(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	// The tests open pages of their own, on computers (CI, containers) that may not let Chrome have its sandbox.
	tab, closeBrowser := openBrowser(ctx, &interrupt.Cleanups{}, binary, true)
	t.Cleanup(closeBrowser)
	return tab, server.URL
}

// The request that starts a task is answered with the page of a proxy, and nothing else is, until the interception stops.
func TestTheRequestOfATaskIsAnsweredWithThePageOfAProxy(t *testing.T) {
	var posted atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<!doctype html><title>tasks</title><link rel="icon" href="data:,">`))
	})
	mux.HandleFunc("/api/tasks", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posted.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[]"))
	})
	tab, base := browserFor(t, mux)
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	stop, err := interceptTasks(tab)
	if err != nil {
		t.Fatal(err)
	}
	const ask = `(async () => {
		const answer = async (method) => { const r = await fetch("/api/tasks", {method, body: method === "POST" ? "{}" : undefined}); return r.status + " " + r.headers.get("Content-Type") + " " + (await r.text()); };
		return [await answer("POST"), await answer("GET")];
	})()`
	answers, err := chromedp.Run(tab, chromedp.Evaluate[[]string](ask, chromedp.EvalAwaitPromise))
	if err != nil {
		t.Fatal(err)
	}
	if want := "502 text/html " + proxyPage; len(answers) != 2 || answers[0] != want {
		t.Errorf("the request that starts a task was answered %q, want %q", answers, want)
	}
	if len(answers) == 2 && answers[1] != "200 application/json []" {
		t.Errorf("the list of the tasks was answered %q, want the server's", answers[1])
	}
	if posted.Load() != 0 {
		t.Errorf("the server got %d requests that start a task, want none", posted.Load())
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	after, err := chromedp.Run(tab, chromedp.Evaluate[int](`fetch("/api/tasks", {method: "POST", body: "{}"}).then((r) => r.status)`, chromedp.EvalAwaitPromise))
	if err != nil || after != 200 || posted.Load() != 1 {
		t.Errorf("once the interception stopped, the request was answered %d (%v), and the server got %d, want 200 and 1", after, err, posted.Load())
	}
}

// The watch of the console sees what a page writes there, what it throws, and the requests that fail, but for those that a
// step expects.
func TestTheConsoleWatchSeesWhatThePageWrites(t *testing.T) {
	// The page, and nothing else: /expected and /missing are not found.
	mux := http.NewServeMux()
	mux.HandleFunc("/{$}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<!doctype html><title>console</title><link rel="icon" href="data:,"><script>
console.error("written by the page");
setTimeout(() => { throw new Error("thrown by the page"); });
fetch("/expected").then(() => fetch("/missing"));
</script>`))
	})
	tab, base := browserFor(t, mux)
	c := &consoleWatch{}
	c.during("open a page")
	if err := c.watch(tab, "the tab"); err != nil {
		t.Fatal(err)
	}
	defer c.expect("/expected", "status of 404")()
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	var found []string
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if found = c.unexpected(); len(found) >= 3 {
			break
		}
	}
	all := strings.Join(found, "\n")
	for _, want := range []string{"written by the page", "thrown by the page", "/missing"} {
		if !strings.Contains(all, want) {
			t.Errorf("the watch did not see %q:\n%s", want, all)
		}
	}
	if strings.Contains(all, "/expected") || len(found) != 3 {
		t.Errorf("the watch kept %d errors, want the 3 that no step expects:\n%s", len(found), all)
	}
}

// Every page and every scene of the census is held to every budget, and a screen in Chinese to those of the layout. The scene of
// the SDKs of the computer (system) was held to those of the layout only, in English too, while the second line of a row of the
// web interface was 12 px: its 15 small lines of four words or more failed nothing.
func TestEveryScreenIsHeldToTheBudgetsOfItsLanguage(t *testing.T) {
	var census webheap.Census
	census.Helpers, census.HelperLines = 15, []string{"4: /usr · apt · Shared folder"}
	census.Contrast.Failing, census.Contrast.Worst = 1, []webheap.Contrast{{Ratio: 2.5, Text: "Link", At: "button.btn"}}
	contrast := `1 texts under the contrast of WCAG AA (4.5:1, 3:1 for large text): 2.50:1 "Link" at button.btn`
	helpers := "15 small lines of four words or more, where 3 may be: 4: /usr · apt · Shared folder"
	want := map[string][]string{"en": {contrast, helpers}, "zh": {contrast}}
	pages := append(webheap.Tabs(), censusScenes...)
	if !slices.Contains(pages, "system") {
		t.Fatalf("the census takes no scene system: %q", pages)
	}
	for _, page := range pages {
		for _, language := range censusLanguages {
			shot := screen{page: page, language: language, window: window{width: 360, height: 800}}
			if over := budgetsOver(shot, census); !slices.Equal(over, want[language]) {
				t.Errorf("%s is over %q, want %q", shot, over, want[language])
			}
		}
	}
}

// The language that the flows and the census choose is the one that the pages keep: the cookie that the gateway reads for
// its pages and the web interface reads as it starts. Before, the flows wrote the key in the storage of the browser where the
// interface kept the choice before the cookie was the place of it, which the interface takes only where there is no cookie:
// the half of the census in Chinese stayed in English, and timed out.
func TestTheFlowsChooseTheLanguageWhereThePagesKeepIt(t *testing.T) {
	for _, source := range []struct {
		path    []string
		pattern string
	}{
		{[]string{"mygo", "web", "src", "page-language.ts"}, `export const languageCookie = "([^"]+)";`},
		{[]string{"mygo", "gateway", "language.go"}, `const languageCookie = "([^"]+)"`},
	} {
		found := regexp.MustCompile(source.pattern).FindSubmatch(repository(t, source.path...))
		if found == nil {
			t.Fatalf("%s names no cookie of the language", filepath.Join(source.path...))
		}
		if string(found[1]) != languageCookie {
			t.Errorf("%s keeps the language in the cookie %q, and the flows write %q", filepath.Join(source.path...), found[1], languageCookie)
		}
	}
}

// A page whose text fades in, as a row of a list does as it arrives: while it does, its text is as faint as the fade, and the
// census counts the opacity of what a text stands under. The page has the markup that the check waits for (the page of the
// navigation that is shown).
func fadingPage(fade string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/{$}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<!doctype html><title>census</title><link rel="icon" href="data:,">
<style>
  body { margin: 0; background: #fff; color: #000; font: 16px/24px sans-serif; }
  @keyframes arrive { from { opacity: 0.3; } to { opacity: 1; } }
  #row { padding: 8px 16px; ` + fade + ` }
</style>
<div id="pages"><div class="page active" id="page-overview"><p id="row">A row that comes in, and what it says</p></div></div>`))
	})
	return mux
}

// A screen that is over a budget because its page still moves when it is measured is measured again once it stands still, and
// holds then: the text that fades in is no text that cannot be read.
func TestAScreenThatStillMovedIsMeasuredAgainOnceItStandsStill(t *testing.T) {
	tab, base := browserFor(t, fadingPage("animation: arrive 3s linear;"))
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	shot := screen{page: "overview", language: "en", window: window{width: 800, height: 600}}
	// What the census says of the page while it fades in: this is what the second measure is for.
	census, _, err := webheap.TakeCensus(tab)
	if err != nil {
		t.Fatal(err)
	}
	if over := budgetsOver(shot, census); len(over) == 0 {
		t.Fatalf("the page was not over a budget while its text faded in (%+v): the test measures nothing", census.Contrast)
	}
	w := &webCheck{}
	if over := w.take(tab, shot, nil); over {
		t.Errorf("the screen is over a budget, with %q, where its page stands still", w.problems)
	}
	if len(w.problems) != 0 {
		t.Errorf("the screen noted the problems %q, where its page stands still", w.problems)
	}
}

// A screen that is over a budget while its page stands still fails, with what it is over; the second measure does not let it
// off.
func TestAScreenThatIsOverABudgetWhereItsPageStandsStillFails(t *testing.T) {
	tab, base := browserFor(t, fadingPage("opacity: 0.1;"))
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	shot := screen{page: "overview", language: "en", window: window{width: 800, height: 600}}
	w := &webCheck{}
	if over := w.take(tab, shot, nil); !over {
		t.Fatal("the screen holds the budgets, with a text that is almost as light as the page")
	}
	if len(w.problems) != 1 || !strings.Contains(w.problems[0], "overview-en-light-800x600: 1 texts under the contrast of WCAG AA") {
		t.Errorf("the screen noted %q, want the one text under the contrast, with the name of the screen", w.problems)
	}
}
