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
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/chrome"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/fakevfox"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/interrupt"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/screenshots"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/webheap"
)

// `vfxtool web-check` drives the web interface in a headless Chrome, as a person does, against the end-to-end build of the
// application and the program of the gateway, both on this computer. The fake DOM of the unit tests of the page has no layout,
// no colours and no browser around it; this has them:
//
//   - it pairs the browser with the gateway, and the gateway with the application, on the pages of the gateway;
//   - it installs a version, and sees the task succeed in the list of the tasks;
//   - it answers the request of an installation with the page of HTML of a proxy, and sees the page say the error in its own
//     words, in English and in Chinese;
//   - it drives what the pages got last as a person does (webflows.go): the plan, from the registry and from the command
//     palette; the notes of a newer release, and the settings where GitHub cannot be reached; the groups of projects, one that
//     is deleted and put back; and the backup, with the preview of an import and its undo;
//   - it records every frame that follows a click on the steps of the sheet of the plan and on the groups of projects as they
//     are made and deleted (webmotion.go), and sees the parts move on the springs of the page, and not move where the browser
//     asks for less motion;
//   - it takes the census of the pages of the navigation and of the scenes of webheap (webheap.Census: the contrast, the
//     cuts, the overflow, the sizes of the targets and of the type) in five windows, in both languages and both colour
//     schemes, and holds each screen to the budgets of the design system (one that reads as over a budget is measured once
//     more after its page has stood still, and the second measure counts);
//   - it ends the session of the browser from another tab, by making the gateway forget the application, and sees the page
//     go to where the browser pairs again;
//   - and it fails on an error that the page writes to the console of the browser, or that the browser writes there for it,
//     but for the failed requests that a step causes on purpose.
//
// The application plays the machine of every official plugin of the fixtures, with the SDKs of other tools and the five
// projects of the pictures, so that the pages are as full as a person's. Its fake vfox remembers what it installs, uninstalls,
// adds and removes (VFOX_PLUS_FAKE_STATE): a version that a flow installs is on the machine afterwards, and the undo of the
// plan takes back what the plan did.

const webUsage = "Usage: web-check --binary FILE [--output DIR] [--chrome FILE] [--no-sandbox] <application command...>"

// webTimeout is how long the browser may take for everything. The census of 400 screens takes its four blocks at once, and what
// they do is mostly wait for the pages, so that the four cores of a runner of CI take about as long as sixteen: the whole run,
// with the flows of webflows.go, took 270 to 300 s on four cores (the census of the 300 screens that came before the flows, 160).
const webTimeout = 25 * time.Minute

// sceneWait is how long a scene may take to reach its screen, and settleWait how long a page may take to have its content
// and end its motion.
const (
	sceneWait  = 45 * time.Second
	settleWait = 30 * time.Second
	// settlePause is a moment after a page has settled, for what it draws once its motion has ended.
	settlePause = 300 * time.Millisecond
	// stillPause is how long a screen that was measured over a budget stands still before it is measured again (see take).
	stillPause = time.Second
	// leaveWait is how long the page of a session that ended from outside may take to leave: the stream of the events ends
	// with the session, and the page asks whether it holds then.
	leaveWait = 20 * time.Second
)

// A window is the size of the page, in pixels of CSS.
type window struct{ width, height int }

func (w window) String() string { return fmt.Sprintf("%dx%d", w.width, w.height) }

// censusWindows are the windows that every page is taken in: a phone 360 and 412 px wide, the second on its side, the
// browser of a phone in landscape, which leaves the page 360 px of height, and a desktop.
var censusWindows = []window{{360, 800}, {412, 915}, {915, 412}, {740, 360}, {1280, 800}}

// censusLanguages are the languages of the page.
var censusLanguages = []string{"en", "zh"}

// censusScenes are the scenes of webheap that the census takes besides the pages of the navigation: the details of a project
// and of a plugin, a dialog of a list, a dialog with a field, the dialog with the code that pairs a phone, a sheet, the SDKs
// of the computer and a shell opened; and the sheets of what the pages got last: the preview of a plan, the command palette
// asked for it, the notes of a newer release, a group of projects, and the preview of an import. They choose nothing that the
// application keeps (a distribution, a mirror, an alias), so that a screen is the same whatever was taken before it; those
// that open what the flows of webflows.go left (the notes of the newer release that GitHub says, and the groups) come after
// them.
var censusScenes = []string{"project", "java-choose", "options", "alias-set", "connections-pair", "finding", "system", "terminals",
	"plan-preview", "palette-plan", "release-notes", "group-sheet", "backup-preview"}

// installed is the version that the flow of the installation installs: one that the machine of every official plugin does
// not have, and that the versions of Node.js that can be downloaded list. The fake vfox remembers it (VFOX_PLUS_FAKE_STATE), so
// that the machine has it from then on and the page offers no installation of it.
const installed = "24.11.0"

// refused is the version that the flows of the refusal try to install, after the flow of the installation has installed the
// other: one that the machine does not have either, that the versions that can be downloaded list, and that no other flow
// installs (nothing is installed of it: the request is answered by the page of a proxy).
const refused = "24.10.0"

// webApplicationEnv is what the application of a web check is given besides its sandbox: the file that it writes the link that
// pairs it to, the machine of every official plugin, with the SDKs of other tools, the file that its fake vfox remembers what it
// installs and adds in (so that the undo of a plan takes back what the plan did), the temporary directory that it makes the
// folders of those SDKs in, and the address that it asks for its newest release, which is GitHub's in no run
// (mygo/updates_e2e.go).
func webApplicationEnv(linkFile, state, temporary, updateAPI string) []string {
	return []string{
		"VFOX_PLUS_E2E_LINK=" + linkFile, "VFOX_PLUS_FAKE_INVENTORY=official", "VFOX_PLUS_E2E_MACHINE=1", "TMPDIR=" + temporary,
		fakevfox.StateVariable + "=" + state, "VFOX_PLUS_E2E_UPDATE_API=" + updateAPI,
	}
}

// statusDone is what the list of the tasks says of a task that succeeded, in English: statusDone of
// mygo/web/src/i18n-en.ts.
const statusDone = "Done"

// failedStatus is what the page says of an answer that is not the JSON of the application, by its status, in each of its
// languages: failedStatus of mygo/web/src/i18n-en.ts and i18n-zh.ts.
var failedStatus = map[string]string{"en": "Request failed (502).", "zh": "请求失败（502）。"}

// proxyPage is what a reverse proxy in front of the application answers when the application does not: its own page of HTML,
// which is no words for the page to show.
const proxyPage = "<html>\r\n<head><title>502 Bad Gateway</title></head>\r\n<body>\r\n<center><h1>502 Bad Gateway</h1></center>\r\n<hr><center>nginx</center>\r\n</body>\r\n</html>\r\n"

// Web implements `web-check --binary FILE [--output DIR] [--chrome FILE] [--no-sandbox] <application command...>`. The
// application command is the end-to-end build of the application, which needs a display that the caller provides
// (xvfb-run), as it does for `gateway-check`.
func Web(args []string) error {
	flags := flag.NewFlagSet("web-check", flag.ContinueOnError)
	binaryFlag := flags.String("binary", "", "the program of the gateway (go build ./cmd/vfox-plus-gateway in mygo); it listens on port 8080 of this computer")
	outputFlag := flags.String("output", "", "a directory that gets the census of every screen, the pictures of the screens that are over a budget and of a step that failed, and summary.txt")
	chromeFlag := flags.String("chrome", "", "the Chrome to drive (default: $CHROME_BIN, then one in PATH)")
	noSandboxFlag := flags.Bool("no-sandbox", false, "start Chrome without its sandbox, on a computer that does not let it have one "+
		"(as root and in a container it goes without by itself)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	command := flags.Args()
	if *binaryFlag == "" || len(command) == 0 {
		return errors.New(webUsage)
	}
	browser, err := chrome.Find(*chromeFlag)
	if err != nil {
		return err
	}
	program, err := filepath.Abs(*binaryFlag)
	if err != nil {
		return err
	}
	output := ""
	if *outputFlag != "" {
		if output, err = filepath.Abs(*outputFlag); err != nil {
			return err
		}
		if err := os.MkdirAll(output, 0o755); err != nil {
			return err
		}
	}
	return interrupt.Guard("web-check", func(steps *interrupt.Cleanups) error {
		var dir, temporary string
		var projects []string
		// What the run itself makes in the directory is made with it: a removal that came while it was made would leave it.
		if err := steps.Make(func() (func(), error) {
			made, err := os.MkdirTemp("", "vfox-plus-web-check-")
			if err != nil {
				return nil, err
			}
			dir = made
			remove := func() { _ = os.RemoveAll(made) }
			if projects, err = screenshots.OfficialProjects(filepath.Join(dir, "projects")); err != nil {
				return remove, err
			}
			// The end-to-end build makes the folders of the SDKs of other tools in its temporary directory, and leaves them
			// there (mygo/installs_e2e.go): it gets one of the run, which goes with it.
			temporary = filepath.Join(dir, "tmp")
			return remove, os.Mkdir(temporary, 0o700)
		}); err != nil {
			return err
		}
		gateways := &binary{path: program, home: filepath.Join(dir, "gateway-home")}
		if err := steps.Add(gateways.cleanup); err != nil {
			return err
		}
		// GitHub, as the application asks it for its newest release: the flows of the notes of an update say what it answers.
		github := newReleases()
		if err := steps.Add(github.close); err != nil {
			github.close()
			return err
		}
		root, err := appsession.FindRepoRoot()
		if err != nil {
			return err
		}
		port, err := freePort()
		if err != nil {
			return err
		}
		w := &webCheck{
			check:   &check{program: gateways, linkFile: filepath.Join(dir, "link.txt")},
			browser: browser, noSandbox: *noSandboxFlag, output: output, steps: steps, github: github,
		}
		// Not RunScenario, whose time for a scenario is less than the census takes: the browser has webTimeout.
		session, err := appsession.Start(appsession.Config{
			Name: "web-check", Command: command, Fixtures: appsession.FixturesDir(root),
			// The settings that a person switches on: other devices, on a port of their own; and the projects of the pictures.
			Settings: map[string]any{"webRemote": true, "webPort": port, "projects": projects},
			// The state of the fake vfox is a file of the directory of the run, which goes with it.
			Env: webApplicationEnv(w.linkFile, filepath.Join(dir, "vfox-state.jsonl"), temporary, github.address()),
			// Ends the application also where the run is interrupted while it starts.
			Make: steps.Make,
		})
		if err != nil {
			return err
		}
		return session.Run("web-check", w.scenario)
	})
}

// webCheck is one run: the application and the gateway of a check, and the browser that drives the page.
type webCheck struct {
	*check
	browser   string // the Chrome to drive.
	noSandbox bool   // whether it goes without its sandbox.
	output    string // where the census and the pictures go; nothing is written without it.

	steps *interrupt.Cleanups // what removes what the run made, the browser among it.

	github  *releases     // GitHub, as the application asks it for the newest release.
	base    string        // the address of the gateway, with no path.
	console *consoleWatch // what the browser writes to its console.

	mu       sync.Mutex // the census takes screens at once.
	problems []string   // what failed, which the run says at its end.
}

// problem notes what failed.
func (w *webCheck) problem(format string, args ...any) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.problems = append(w.problems, fmt.Sprintf(format, args...))
}

// scenario starts the application and the gateway as the check does, and drives the page.
func (w *webCheck) scenario(s *appsession.Session) {
	w.Session = s
	defer func() {
		recovered := recover()
		if recovered != nil && w.gateway != nil {
			appsession.Report("the gateway printed:\n%s", strings.TrimSpace(w.gateway.output()))
		}
		w.cleanup()
		if recovered != nil {
			panic(recovered)
		}
	}()
	w.pairWithTheApplication()
	w.startTheGateway()
	w.base = "https://" + w.gateway.address()

	ctx, cancel := context.WithTimeout(context.Background(), webTimeout)
	defer cancel()
	tab, closeBrowser := openBrowser(ctx, w.steps, w.browser, w.noSandbox)
	defer closeBrowser()
	w.console = &consoleWatch{}
	if err := w.console.watch(tab, "the first tab"); err != nil {
		w.Fail("the browser does not start: %v", err)
	}

	started := time.Now()
	w.doing("pair the browser with the gateway, and the gateway with the application, on the pages of the gateway")
	if err := w.pair(tab); err != nil {
		w.picture(tab, "flow-pair")
		w.Fail("%v", err)
	}
	w.flow(tab, "install a version, and see the task succeed", "flow-install", func() error { return w.install(tab) })
	for _, language := range censusLanguages {
		w.flow(tab, "answer an installation with the page of a proxy, in "+language, "flow-refusal-"+language,
			func() error { return w.refusal(tab, language) })
	}
	// What the pages got last: the plan, the notes of an update, the groups of projects and the backup (webflows.go). The groups
	// before the backup, which exports them, and all of them before the census, whose scenes open what they leave: the notes of
	// the newer release, and the groups.
	for _, language := range censusLanguages {
		w.flow(tab, "open the plan from the command palette, in "+language, "flow-palette-"+language,
			func() error { return w.palette(tab, language) })
	}
	w.flow(tab, "add a plugin to the plan, preview what may stand in the way, apply the plan, and undo it", "flow-plan",
		func() error { return w.plan(tab) })
	w.flow(tab, "ask for the newest release where GitHub cannot be reached, and see the settings say nothing of it", "flow-update-offline",
		func() error { return w.updateOffline(tab) })
	w.flow(tab, "read the notes of a newer release that are markup, and see them shown as text that runs nothing", "flow-update-notes",
		func() error { return w.updateNotes(tab) })
	// Before the groups, which this makes and deletes where there are none (webmotion.go): the section that holds them is seen to come
	// and to go, and what is left is what the flows after it, and the census, find.
	w.flow(tab, "record the plan going to its preview and back, and groups of projects made, filled and deleted, frame by frame", "flow-motion",
		func() error { return w.motion(tab) })
	w.flow(tab, "see the pictures of the overview ask for no frame at rest, for frames while touched, and for none while the tab is hidden or the motion reduced", "flow-awake",
		func() error { return w.awake(tab) })
	// What the pictures are drawn in once the theme is chosen in the settings, which fades every colour of the page (webtheme.go): the
	// choice that the browser kept is put back, so that the flows after it load their pages as they would have.
	w.flow(tab, "choose the dark theme in the settings and then the one that the browser kept, and see the map of the overview drawn in the colours of its page each time", "flow-theme",
		func() error { return w.theme(tab) })
	w.flow(tab, "make two groups of projects, delete the first, and put it back whole, in its place", "flow-groups",
		func() error { return w.groups(tab) })
	w.flow(tab, "export the settings, change a group, and import the file: its preview, its undo", "flow-backup",
		func() error { return w.backup(tab) })
	w.doing("take the census of the pages")
	took := time.Now()
	screens, over, err := w.census(ctx, tab)
	if err != nil {
		w.problem("the census: %v", err)
	}
	appsession.Report("the census took %d screens in %d s; %d of them are over a budget", screens, int(time.Since(took).Seconds()+0.5), over)
	// Last: the browser has no session afterwards.
	w.flow(tab, "end the session of the browser from another tab, and see the page go where it pairs again", "flow-session-ends",
		func() error { return w.sessionEnds(tab) })
	for _, message := range w.console.unexpected() {
		w.problem("the console: %s", message)
	}
	w.writeSummary()
	if len(w.problems) > 0 {
		w.Fail("%d problems in %d s:\n  %s", len(w.problems), int(time.Since(started).Seconds()+0.5), strings.Join(w.problems, "\n  "))
	}
}

// flow runs one flow of the page, and notes what failed, with a picture of the page, instead of ending the run: the flows
// that follow and the census are still taken.
func (w *webCheck) flow(tab context.Context, what, picture string, run func() error) {
	w.doing(what)
	if err := run(); err != nil {
		appsession.Report("FAILED: %v", err)
		w.problem("%s: %v", what, err)
		w.picture(tab, picture)
	}
}

// doing says what the run does now, in its report and in what it says of an error of the console.
func (w *webCheck) doing(what string) {
	w.Step(what)
	w.console.during(what)
}

// pages is the driver of the steps for the tab.
func (w *webCheck) pages(tab context.Context) *pages {
	return &pages{tab: tab, base: w.base, dir: w.output, wait: pageWait}
}

// pair pairs the browser with the link that the gateway printed, by the button of the page of the link, and the gateway with
// a link that the application makes for other devices, on the pages of the gateway: it pastes the link, compares the
// fingerprint that the page shows with the one that the application shows, and trusts it. The page then shows the interface.
// The gateway reaches the application at one of the addresses that it names, not always the first: each is tried until the
// gateway reaches one.
func (w *webCheck) pair(tab context.Context) error {
	p := w.pages(tab)
	if err := p.run(
		p.visit(w.path), p.until("the page of the pairing link, which asks whether to pair the browser", is("connect", "")+" && "+shows(w.printed)),
		p.press(pairButton), p.until("the page of the gateway, with the form for the link", is("home", "unpaired")+` && !!document.getElementById("link")`),
	); err != nil {
		return err
	}
	var tried []string
	for _, host := range w.program.hosts(w.web.Addresses) {
		made, err := w.app.remoteLink(host)
		if err != nil {
			return fmt.Errorf("the application made no link for other devices: %w", err)
		}
		err = p.run(
			p.fill("#link", withHost(made, host)), p.press(`form[action="/gateway/connect"] button`),
			p.until("the page that asks to compare the fingerprint, or what went wrong", is("trust", "")+` || !!document.querySelector('[role="alert"]')`),
		)
		if err != nil {
			return err
		}
		if trusting, _ := evaluate[bool](p, is("trust", "")); trusting {
			appsession.Report("the gateway reaches the application at %s", host)
			return p.run(
				p.until("the fingerprint of the application on the page", shows(w.web.Fingerprint)),
				p.press(`form[action="/gateway/trust"] button`),
				p.until("the interface of the application", `location.pathname === "/app" && `+overviewReady),
			)
		}
		said, _ := evaluate[string](p, `document.querySelector('[role="alert"]').innerText`)
		tried = append(tried, host+": "+strings.Join(strings.Fields(said), " "))
		if err := p.run(p.until("the form for the link again", `!!document.getElementById("link")`)); err != nil {
			return err
		}
	}
	return fmt.Errorf("the gateway reaches the application at none of its addresses:\n  %s", strings.Join(tried, "\n  "))
}

// overviewReady is true once the overview, which the interface opens with, shows the versions in use: their map, or their
// list with no spinner in its place.
const overviewReady = `(() => { if (document.querySelector("vfox-atlas")) return true; const list = document.querySelector("#inUseList"); return !!list && list.children.length > 0 && !list.querySelector(".loader"); })()`

// settled is true once the page that is shown has its content and has ended its motion: no spinner on it, and no animation
// that ends running (a spinner and the waves of a task in progress run for ever). page is the page of the navigation that
// must be the one shown, or empty for a scene, which ends where it ends.
func settled(page string) string {
	shown := "true"
	if page != "" {
		shown = fmt.Sprintf("current.id === %q", "page-"+page)
	}
	return fmt.Sprintf(`(() => {
		const current = document.querySelector("#pages > .page.active");
		if (!current || !(%s) || current.querySelector(".loader")) return false;
		return document.getAnimations().every((motion) => motion.playState !== "running" || motion.effect?.getComputedTiming().endTime === Infinity);
	})()`, shown)
}

// load opens the interface anew at the page of the route, in the language and the colour scheme: the scheme is set before the
// page is loaded, so that the page has it from its first frame (turned dark once it is open, every colour of the page runs a
// transition from the light one), and the language is the one that the page keeps for the address of the gateway. The
// interface is left first: an address that differs from the one shown by its fragment alone would not load it again.
func (w *webCheck) load(tab context.Context, route, language string, dark bool) error {
	media := emulation.SetEmulatedMediaParams{Features: []*emulation.MediaFeature{{Name: "prefers-color-scheme", Value: scheme(dark)}}}
	if _, err := chromedp.Call(tab, emulation.SetEmulatedMedia, media); err != nil {
		return fmt.Errorf("making the browser prefer the %s scheme: %w", scheme(dark), err)
	}
	p := w.pages(tab)
	ready := settled(route)
	if route == "overview" {
		ready += " && " + overviewReady
	}
	return p.run(
		p.language(language),
		func() error { return chromedp.Do(tab, chromedp.Navigate("about:blank")) },
		p.visit("/app#/"+route),
		p.until("the interface in "+language, fmt.Sprintf("document.documentElement.lang.startsWith(%q) && ", language)+ready),
	)
}

// install installs a version of Node.js as a person does, from the versions that can be downloaded, and waits for the task to
// succeed in the list of the tasks. (The fake vfox remembers it: the machine has the version afterwards, as a person's does.)
func (w *webCheck) install(tab context.Context) error {
	if err := w.load(tab, "toolchain", "en", false); err != nil {
		return err
	}
	p := w.pages(tab)
	return p.run(append(w.versions(p, installed),
		p.press(fmt.Sprintf(`#vList [data-install=%q]`, installed)),
		p.script(`location.hash = "#/tasks"`),
		// A row starts with its status while the task waits, runs or failed, and with the avatar of its plugin once it is done.
		p.until("the task to end in the list of the tasks", fmt.Sprintf(`!!document.querySelector("#taskList .tstatus.failed") || `+
			`[...document.querySelectorAll("#taskList .taskrow[data-open]")].some((row) => !row.querySelector(".tstatus") && row.querySelector(".grow .muted")?.textContent === %q)`, statusDone)),
		p.check("the task succeeded", `!document.querySelector("#taskList .tstatus.failed")`),
	)...)
}

// versions opens the versions of Node.js that can be downloaded, and finds the one that a flow is to install, which the page
// offers to install where the machine does not have it.
func (w *webCheck) versions(p *pages, version string) []step {
	return []step{
		p.until("the plugin nodejs in the toolchain", `!!document.querySelector('#sdkList [data-sdk="nodejs"]')`),
		p.press(`#sdkList [data-sdk="nodejs"]`),
		p.until("the details of nodejs", `document.querySelector("#sdkDetail .t-title-l code")?.textContent === "nodejs" && !!document.getElementById("addVersionButton")`),
		p.press("#addVersionButton"),
		p.until("the versions that can be downloaded", `!!document.querySelector("#vSearch") && !!document.querySelector("#vList .vrow")`),
		p.fill("#vSearch", version),
		p.until("the version "+version, fmt.Sprintf(`!!document.querySelector('#vList [data-install=%q]')`, version)),
	}
}

// refusal answers the request that installs a version with the page of HTML of a proxy, as nginx answers when the application
// does not, and sees the page say so in its own words, in its language, and show nothing of the page of the proxy.
func (w *webCheck) refusal(tab context.Context, language string) (err error) {
	stop, err := interceptTasks(tab)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, stop()) }()
	expected := w.console.expect("/api/tasks", "status of 502")
	defer expected()
	if err := w.load(tab, "toolchain", language, false); err != nil {
		return err
	}
	p := w.pages(tab)
	if err := p.run(append(w.versions(p, refused), p.press(fmt.Sprintf(`#vList [data-install=%q]`, refused)))...); err != nil {
		return err
	}
	if err := p.run(p.until("the error of the installation", `getComputedStyle(document.getElementById("error")).display !== "none" && document.getElementById("error").textContent !== ""`)); err != nil {
		return err
	}
	said, err := evaluate[string](p, `document.getElementById("error").textContent`)
	if err != nil {
		return err
	}
	if said != failedStatus[language] {
		return fmt.Errorf("the page says %q of the page of a proxy, want %q", said, failedStatus[language])
	}
	return nil
}

// interceptTasks answers every request that starts a task (POST /api/tasks) with the page of a proxy, until stop is called;
// any other request goes on as it is.
func interceptTasks(tab context.Context) (stop func() error, err error) {
	listening, cancel := context.WithCancel(tab)
	paused := chromedp.Events(listening, fetch.RequestPaused)
	if _, err := chromedp.Call(tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/api/tasks*"}}}); err != nil {
		cancel()
		return nil, fmt.Errorf("intercepting the requests of the tasks: %w", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for event, err := range paused {
			if err != nil {
				return
			}
			if event.Request.Method != "POST" || !strings.HasSuffix(pathOf(event.Request.URL), "/api/tasks") {
				_, _ = chromedp.Call(tab, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: event.RequestID})
				continue
			}
			_, _ = chromedp.Call(tab, fetch.FulfillRequest, fetch.FulfillRequestParams{
				RequestID: event.RequestID, ResponseCode: 502,
				ResponseHeaders: []*fetch.HeaderEntry{{Name: "Content-Type", Value: "text/html"}, {Name: "Server", Value: "nginx"}},
				Body:            []byte(proxyPage),
			})
		}
	}()
	return func() error {
		_, err := chromedp.Call(tab, fetch.Disable, struct{}{})
		cancel()
		<-done
		return err
	}, nil
}

// pathOf is the path of an address, or the address where it is none.
func pathOf(address string) string {
	if u, err := url.Parse(address); err == nil {
		return u.Path
	}
	return address
}

// sessionEnds makes the gateway forget the application from another tab, as a person does on its page, while the first tab
// shows the interface, and sees the first tab go to the page of the gateway, where the browser pairs again, and not stay
// on the interface that says that it reconnects.
func (w *webCheck) sessionEnds(tab context.Context) error {
	if err := w.load(tab, "overview", "en", false); err != nil {
		return err
	}
	first := w.pages(tab)
	// The stream of the events is open, which is what ends with the session.
	if err := first.run(first.until("the events of the application", `document.getElementById("offline")?.hidden === true`), first.pause(time.Second)); err != nil {
		return err
	}
	// The page asks whether its session holds, and the gateway answers 401; and the stream of the events, which the gateway
	// ends with the pairing, is cut as it ends it (Chrome says ERR_HTTP2_PROTOCOL_ERROR of a stream that HTTP/2 resets).
	refused, cut := w.console.expect("/api/", "status of 401"), w.console.expect("/api/events", "net::ERR_")
	defer refused()
	defer cut()
	other, closeOther := chromedp.NewContext(tab)
	defer closeOther()
	if err := w.console.watch(other, "the second tab"); err != nil {
		return err
	}
	second := w.pages(other)
	if err := second.run(
		second.visit("/gateway/forget"), second.until("the question before the gateway forgets", is("forget", "")),
		second.press(`form[action="/gateway/forget"] button`), second.until("the page of a gateway paired with nothing", is("home", "unpaired")),
	); err != nil {
		return err
	}
	leaving := *first
	leaving.wait = leaveWait
	return leaving.run(leaving.until("the interface to go to the page of the gateway", `location.pathname === "/" && `+is("home", "unpaired")))
}

// census takes the census of every page of the navigation and of every scene of censusScenes, in every window, language and
// colour scheme, and notes the screens that are over a budget. It says how many screens it took and how many are over. The four
// blocks of a language and a colour scheme are taken at once, each in a tab of a browser context of its own, which keeps the
// language of its page from the others and has the session of the browser with the gateway: one screen after the other, the
// census took nine minutes, most of them waiting for the pages.
func (w *webCheck) census(ctx, tab context.Context) (screens, over int, err error) {
	session, err := chromedp.Call(tab, network.GetCookies, network.GetCookiesParams{URLs: []string{w.base}})
	if err != nil {
		return 0, 0, fmt.Errorf("reading the session of the browser: %w", err)
	}
	type taken struct {
		screens, over int
		err           error
	}
	results := make(chan taken)
	blocks := 0
	for _, language := range censusLanguages {
		for _, dark := range []bool{false, true} {
			blocks++
			go func() {
				screens, over, err := w.censusBlock(ctx, tab, session.Cookies, language, dark)
				results <- taken{screens, over, err}
			}()
		}
	}
	var failed []error
	for range blocks {
		block := <-results
		screens, over, failed = screens+block.screens, over+block.over, append(failed, block.err)
	}
	return screens, over, errors.Join(failed...)
}

// censusBlock takes the census of the screens of a language and a colour scheme, in a tab of a browser context of its own
// that has the cookies of the session. Every screen starts from what a person who opens the page in that window sees: the
// pages of the navigation from the page loaded anew in the window, and each scene from a page of its own, as what a scene opens
// stays open in the page (a shell that is opened, the tab of the details of a plugin).
func (w *webCheck) censusBlock(ctx, tab context.Context, cookies []*network.Cookie, language string, dark bool) (screens, over int, err error) {
	name := fmt.Sprintf("the tab of the census in %s, %s", language, scheme(dark))
	block, closeBlock := chromedp.NewContext(tab, chromedp.WithNewBrowserContext())
	defer closeBlock()
	if err := w.console.watch(block, name); err != nil {
		return 0, 0, fmt.Errorf("%s: %w", name, err)
	}
	session := make([]*network.CookieParam, len(cookies))
	for i, cookie := range cookies {
		session[i] = &network.CookieParam{Name: cookie.Name, Value: cookie.Value, URL: w.base, Path: cookie.Path,
			Secure: cookie.Secure, HTTPOnly: cookie.HTTPOnly, SameSite: cookie.SameSite}
	}
	if _, err := chromedp.Call(block, network.SetCookies, network.SetCookiesParams{Cookies: session}); err != nil {
		return 0, 0, fmt.Errorf("%s: giving it the session of the browser: %w", name, err)
	}
	// A page of the gateway, where the page keeps its language.
	if err := chromedp.Do(block, chromedp.Navigate(w.base+"/app")); err != nil {
		return 0, 0, fmt.Errorf("%s: %w", name, err)
	}
	started := time.Now()
	for _, size := range censusWindows {
		if err := chromedp.Do(block, chromedp.EmulateViewport(int64(size.width), int64(size.height))); err != nil {
			return screens, over, fmt.Errorf("%s: %w", name, err)
		}
		take := func(page string, reach func() error) {
			shot := screen{page: page, language: language, dark: dark, window: size}
			w.console.duringIn(name, "take the census of "+shot.String())
			screens++
			if w.take(block, shot, reach()) {
				over++
			}
		}
		for i, page := range webheap.Tabs() {
			take(page, func() error {
				if i == 0 {
					if err := w.load(block, page, language, dark); err != nil {
						return err
					}
				}
				return w.open(block, page)
			})
		}
		for _, scene := range censusScenes {
			take(scene, func() error {
				if err := w.load(block, "overview", language, dark); err != nil {
					return err
				}
				return w.play(ctx, block, scene)
			})
		}
	}
	appsession.Report("%s, %s: %d screens in %d s", language, scheme(dark), screens, int(time.Since(started).Seconds()+0.5))
	return screens, over, nil
}

// screen is one screen of the census: a page or a scene, in a language, a colour scheme and a window.
type screen struct {
	page     string
	language string
	dark     bool
	window   window
}

func (s screen) String() string {
	return strings.Join([]string{s.page, s.language, scheme(s.dark), s.window.String()}, "-")
}

// scheme is the name of a colour scheme, as prefers-color-scheme says it.
func scheme(dark bool) string {
	if dark {
		return "dark"
	}
	return "light"
}

// open opens a page of the navigation by its address, and waits for it to settle.
func (w *webCheck) open(tab context.Context, page string) error {
	p := w.pages(tab)
	p.wait = settleWait
	return p.run(p.script(fmt.Sprintf(`location.hash = "#/%s"`, page)), p.until("the page "+page+" to settle", settled(page)), p.pause(settlePause))
}

// play plays a scene, and waits for its screen to settle.
func (w *webCheck) play(ctx, tab context.Context, scene string) error {
	playing, cancel := context.WithTimeout(ctx, sceneWait)
	defer cancel()
	if err := webheap.Play(playing, tab, scene); err != nil {
		return err
	}
	p := w.pages(tab)
	p.wait = settleWait
	return p.run(p.until("the scene "+scene+" to settle", settled("")), p.pause(settlePause))
}

// take takes the census of the screen that reached is the error of reaching, and notes what it is over, with its picture.
// It says whether the screen is over a budget, or could not be taken.
//
// A screen that is over a budget is measured once more, after its page has stood still for a moment, and what the second
// measure says counts. The census counts the opacity of everything above a text, so a text on a row that fades in is as faint
// as the fade; a row can arrive after the page has settled (as it can on a computer that is busy), and what a person sees of
// that is a row that is coming, and no text that cannot be read. A screen that is over a budget while its page stands still is
// over it for them as well, and fails the run.
func (w *webCheck) take(tab context.Context, shot screen, reached error) bool {
	if reached != nil {
		w.problem("%s: the screen was not reached: %v", shot, reached)
		w.picture(tab, "over-"+shot.String())
		return true
	}
	census, written, err := webheap.TakeCensus(tab)
	if err != nil {
		w.problem("%s: %v", shot, err)
		return true
	}
	over := budgetsOver(shot, census)
	if len(over) > 0 {
		again, text, err := w.measureAgain(tab, shot)
		if err != nil {
			appsession.Report("%s: the screen could not be measured again (%v), and is held to the first measure", shot, err)
		} else {
			still := budgetsOver(shot, again)
			if len(still) == 0 {
				appsession.Report("%s: over a budget while its page still moved (%s), and not once it stood still", shot, over[0])
			}
			written, over = text, still
		}
	}
	w.write(filepath.Join("census", shot.String()+".json"), []byte(written+"\n"))
	if len(over) == 0 {
		return false
	}
	for _, budget := range over {
		w.problem("%s: %s", shot, budget)
	}
	w.picture(tab, "over-"+shot.String())
	return true
}

// measureAgain takes the census of the screen once more, when its page has ended its motion again and stood still for a moment.
func (w *webCheck) measureAgain(tab context.Context, shot screen) (webheap.Census, string, error) {
	page := ""
	if slices.Contains(webheap.Tabs(), shot.page) {
		page = shot.page
	}
	p := w.pages(tab)
	p.wait = settleWait
	if err := p.run(p.until("the screen "+shot.String()+" to stand still", settled(page)), p.pause(stillPause)); err != nil {
		return webheap.Census{}, "", err
	}
	return webheap.TakeCensus(tab)
}

// budgetsOver are the budgets of the design system that the screen is over. Every page and every scene is held to all of
// them; a screen in Chinese is held to those of the layout, as webheap.Census.Over says.
func budgetsOver(shot screen, census webheap.Census) []string {
	return census.Over(shot.language == "zh")
}

// picture keeps what the page shows, whole, when there is a directory for it.
func (w *webCheck) picture(tab context.Context, name string) {
	if w.output == "" {
		return
	}
	image, err := chromedp.Run(tab, chromedp.FullScreenshot(100))
	if err != nil {
		appsession.Report("no picture of %s: %v", name, err)
		return
	}
	w.write(filepath.Join("pictures", name+".png"), image)
}

// write writes a file of the output, when there is a directory for it.
func (w *webCheck) write(name string, content []byte) {
	if w.output == "" {
		return
	}
	file := filepath.Join(w.output, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		appsession.Report("cannot write %s: %v", file, err)
		return
	}
	if err := os.WriteFile(file, content, 0o644); err != nil { //nolint:gosec // What the check found, for a person to read.
		appsession.Report("cannot write %s: %v", file, err)
	}
}

// writeSummary writes what failed to summary.txt, a line each, or that nothing did.
func (w *webCheck) writeSummary() {
	summary := "Nothing failed.\n"
	if len(w.problems) > 0 {
		summary = strings.Join(w.problems, "\n") + "\n"
	}
	w.write("summary.txt", []byte(summary))
}

// ---- the steps of the page that pages lacks

// script runs a JavaScript statement in the page.
func (p *pages) script(statement string) step {
	return func() error {
		_, err := evaluate[chromedp.Void](p, statement)
		return err
	}
}

// check fails unless a JavaScript expression is true.
func (p *pages) check(what, expression string) step {
	return func() error {
		if holds, err := evaluate[bool](p, expression); err != nil || !holds {
			return fmt.Errorf("%s does not hold (%v)", what, err) //nolint:errorlint // err is nil where the expression is false
		}
		return nil
	}
}

// ---- the console of the browser

// consoleWatch keeps what the tabs of the browser write to their console that is an error: a call of console.error or
// console.assert, an exception that nothing caught or a promise that nothing awaited that failed, an error of the browser for
// the page, as what a policy refused, and a request of the page that failed or that its server refused, which the console of
// DevTools shows as an error too. The requests that a step makes fail on purpose are expected, for the time that the step
// expects them.
type consoleWatch struct {
	mu       sync.Mutex
	step     string            // what the run does, which an error is said with,
	steps    map[string]string // and what it does in a tab, by the name of the tab, where that is said.
	expected []expectedFailure
	found    []string
}

// expectedFailure is a request that may fail: its path begins so, and the browser says this of it.
type expectedFailure struct {
	path string
	said string
}

// during notes what the run does from now on.
func (c *consoleWatch) during(step string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.step = step
}

// duringIn notes what the run does in a tab from now on.
func (c *consoleWatch) duringIn(tab, step string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.steps == nil {
		c.steps = map[string]string{}
	}
	c.steps[tab] = step
}

// watch keeps the errors of the console of the tab, which it names in what it says of them, until the tab closes. The
// requests are read from the network of the tab: the browser writes no message of its own to the console for a request of a
// script that its server refused, and the console of DevTools makes one of what the network says.
func (c *consoleWatch) watch(tab context.Context, name string) error {
	messages := chromedp.Console(tab)
	// The browser and the tab start with the first command, which the iterator above sends; a check that it answers.
	if _, err := chromedp.Run(tab, chromedp.Evaluate[bool]("true")); err != nil {
		return err
	}
	go func() {
		for message, err := range messages {
			if err != nil {
				return
			}
			// What the browser says of a request is said once, from the network.
			if message.Source != "network" {
				c.note(name, message)
			}
		}
	}()
	// The addresses of the requests, by their identifiers, for those that fail: the events of the network come in order
	// to the function, on the goroutine that reads the tab, which alone uses the map.
	addresses := map[network.RequestID]string{}
	return chromedp.Listen(tab, func(event any) {
		switch e := event.(type) {
		case *network.EventRequestWillBeSent:
			addresses[e.RequestID] = e.Request.URL
		case *network.EventResponseReceived:
			if e.Response.Status >= 400 {
				c.note(name, failedRequest(e.Response.URL, fmt.Sprintf("the server responded with a status of %d (%s)",
					e.Response.Status, cmp.Or(e.Response.StatusText, http.StatusText(int(e.Response.Status))))))
			}
		case *network.EventLoadingFinished:
			delete(addresses, e.RequestID)
		case *network.EventLoadingFailed:
			// What the page or a navigation cancelled did not fail.
			if !e.Canceled && e.ErrorText != "net::ERR_ABORTED" {
				c.note(name, failedRequest(addresses[e.RequestID], e.ErrorText))
			}
			delete(addresses, e.RequestID)
		}
	})
}

// failedRequest is what the console of DevTools says of a request that failed: its address, and why.
func failedRequest(address, why string) chromedp.ConsoleMessage {
	return chromedp.ConsoleMessage{Type: chromedp.ConsoleError, Source: "network", URL: address, Text: "Failed to load resource: " + why}
}

// note keeps a message of the console of a tab when it is an error that no step expects.
func (c *consoleWatch) note(tab string, message chromedp.ConsoleMessage) {
	switch message.Type {
	case chromedp.ConsoleError, chromedp.ConsoleException, "assert":
	default:
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, expected := range c.expected {
		if expected.covers(message) {
			return
		}
	}
	where := message.URL
	if where != "" && message.Line > 0 {
		where = fmt.Sprintf("%s:%d", where, message.Line+1)
	}
	step := c.step
	if in, said := c.steps[tab]; said {
		step = in
	}
	text := fmt.Sprintf("%s in %s, while the run was to %s: %s", message.Type, tab, step, strings.TrimSpace(message.Text))
	if where != "" {
		text += " (" + where + ")"
	}
	c.found = append(c.found, text)
}

// covers says whether the message is the failure of a request that is expected to fail: the browser says it, of the address
// of the request.
func (e expectedFailure) covers(message chromedp.ConsoleMessage) bool {
	return message.Source == "network" && strings.HasPrefix(pathOf(message.URL), e.path) && strings.Contains(message.Text, e.said)
}

// expect lets the requests whose path begins with path fail as the browser says it with said, until the function that it
// returns is called.
func (c *consoleWatch) expect(path, said string) (done func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	expected := expectedFailure{path: path, said: said}
	c.expected = append(c.expected, expected)
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		for i, other := range c.expected {
			if other == expected {
				c.expected = append(c.expected[:i], c.expected[i+1:]...)
				return
			}
		}
	}
}

// unexpected are the errors that the tabs wrote that no step expected.
func (c *consoleWatch) unexpected() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.found...)
}
