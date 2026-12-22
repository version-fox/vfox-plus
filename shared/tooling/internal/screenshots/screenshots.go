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

// Package screenshots ports shared/tools/screenshots.sh: it starts the application
// against the fake vfox once for each run (plain, with a slow fake vfox, with projects,
// with other environments, with Java and Flutter installed next to Node.js, and so
// on), drives it to every page through the automation plugin (see package
// appsession), and captures the screen at each page: the window with its title bar and its
// shadow, on the wallpaper, as it looks on Ubuntu 26.04 (see capture.go).
package screenshots

import (
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/automation"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/interrupt"
)

// shooter captures the screen when a page has settled.
type shooter struct {
	dir    string
	screen screen
}

// parkPointer moves the pointer to the corner of the window. The pointer of the display rests in the middle of the
// screen, and the window that opens under it takes it as over it: what lies there would light up, and the scroll bar of
// its page show, which a page that is chosen next can keep.
func (c shooter) parkPointer(s *appsession.Session) {
	if err := s.Client().Input(automation.Event{Type: "pointerMove", X: 1, Y: 1}); err != nil {
		s.Fail("move the pointer to the corner of the window: %v", err)
	}
}

// shot parks the pointer, waits for the page to settle, and captures the window with the margin around it (see take).
func (c shooter) shot(s *appsession.Session, name string) {
	c.parkPointer(s)
	s.Settle()
	s.Pause(1500 * time.Millisecond)
	taken, err := c.take(s.Home, filepath.Join(c.dir, name+".png"))
	if err != nil {
		s.Fail("capture screenshot %s: %v", name, err)
	}
	if taken {
		fmt.Println(name + ".png")
	}
}

// A run of the application: what the fake vfox plays (its environment), the
// settings that it starts with besides the language and the vfox executable, and the
// scenario that shows the pages.
type run struct {
	name     string
	env      []string
	settings map[string]any
	// opens is what the application says when it is ready for the first picture, "In use" unless set, as on the
	// overview of a computer with vfox.
	opens string
	// setup prepares the home directory of the application, as appsession.Config.Setup does.
	setup    func(home string) ([]string, error)
	scenario func(*appsession.Session, shooter)
}

// documentationAddress is the address of the computer in the pictures of the settings of other devices: the
// one that the end-to-end build is told (VFOX_PLUS_E2E_ADDRESSES), an address of the kind that a home
// network has, the same at every run, and the address of no machine.
const documentationAddress = "192.168.1.20"

// official is the machine of every official plugin of vfox, with several versions of each (the files named `*-official`
// of shared/fixtures), which every picture shows but those of the settings of other devices, which show none of it.
const official = "VFOX_PLUS_FAKE_INVENTORY=official"

// otherTools has that machine have the SDKs that other tools installed too, such as nvm, SDKMAN!, pyenv and apt (those
// of mygo/internal/fakemachine), which the application lists by SDK with those that its plugins find.
const otherTools = "VFOX_PLUS_E2E_MACHINE=1"

// What the overview of the machine of the pictures says that vfox does not manage: with the SDKs of other tools on the
// computer, and without them in a distribution of WSL, where only the plugins find some.
const (
	unmanagedOnComputer     = "34"
	unmanagedInDistribution = "5"
)

// The windows of the pictures of that machine, whose lists are long: taller than the 1280 by 820 dp that the
// application opens in, and the compact one, narrower than 600 dp (and as wide as the emblem of the wallpaper, which
// would show around a narrower one, see TestTheCompactWindowHidesTheEmblemOfTheWallpaper). Screen is the monitor of the
// shell that the pictures are taken on, as `vfxtool gnome-session --monitor` takes it: it shows the tallest window whole,
// with its title bar, under the panel of the shell, and with the margin of a picture around it.
const (
	tallWindow    = "VFOX_PLUS_E2E_WINDOW=1280x1120"
	compactWindow = "VFOX_PLUS_E2E_WINDOW=540x960"
	Screen        = "1440x1300"
)

// demoDirectory holds the fake vfox and the folders of the projects of the pictures: the pictures show their paths, so
// they are the same at every run.
func demoDirectory() string { return filepath.Join(os.TempDir(), "vfox-plus-demo") }

// demoProject is a folder of a project of the pictures, with the versions that its .vfox.toml asks for, each written as
// the plugin and the version.
type demoProject struct {
	name  string
	tools []string
}

// file is the .vfox.toml of the project.
func (p demoProject) file() string {
	content := "[tools]\n"
	for _, tool := range p.tools {
		plugin, version, _ := strings.Cut(tool, " ")
		content += plugin + " = \"" + version + "\"\n"
	}
	return content
}

// The machines of the fake vfox that have projects of the pictures, by their inventory (VFOX_PLUS_FAKE_INVENTORY).
const (
	officialMachine = "official"
	profilesMachine = "profiles"
)

// demoMachines are the projects of each machine, in the order that the application lists them in.
var demoMachines = map[string][]demoProject{
	// The pictures: a project that asks for every official plugin and misses four versions, installed versions standing
	// for two of them (cmake 4.2 and java 21), and projects that use a few that are installed.
	officialMachine: {
		{"polyglot-monorepo", []string{
			"clang 22.1.3", "cmake 4.2", "dart 3.11.0", "deno 2.9.7", "dotnet 10.0.0-rc.2", "elixir 1.19.4-otp-28",
			"erlang 29.1.3", "etcd 3.6.7", "flutter 3.47.9-x64", "golang 1.27.0", "gradle 8.14.3", "groovy 4.0.29",
			"java 21", "kotlin 2.2.21", "maven 3.9.16", "nodejs 22.21.0", "php 8.2", "python 3.14.4", "scala 2.13.17",
			"zig 0.16.0",
		}},
		{"payments-api", []string{"java 21.0.12.1+1-tem", "maven 3.9.16", "nodejs 24.11.1"}},
		{"mobile-app", []string{"dart 3.10.4", "flutter 3.47.9-x64", "gradle 8.14.3", "kotlin 2.2.21", "nodejs 20.19.5"}},
		{"ml-research", []string{"clang 23.1.6", "cmake 4.2.1", "python 3.16.0a2"}},
		{"legacy-services", []string{"dotnet 8.0.22", "groovy 4.0.29", "java 17-system", "php 8.3.28", "scala 2.13.17"}},
	},
	// The machine that has Node.js, Java and Flutter, which the memory of the paired phone app is measured on: a
	// project that asks for Maven too, and one that uses what is installed.
	profilesMachine: {
		{"payments-api", []string{"java 21.0.12.1+1-tem", "maven 3.9.16", "nodejs 24.11.1"}},
		{"mobile-app", []string{"flutter 3.47.7-x64", "nodejs 24.11.1"}},
	},
}

// demoFolder is the folder of a project of the pictures.
func demoFolder(name string) string { return filepath.Join(demoDirectory(), name) }

// demoSettings are the settings that list the projects of the machine of the pictures.
func demoSettings() map[string]any {
	var folders []string
	for _, project := range demoMachines[officialMachine] {
		folders = append(folders, demoFolder(project.name))
	}
	return map[string]any{"projects": folders}
}

// environment is an environment that the end-to-end build plays (VFOX_PLUS_E2E_ENVIRONMENTS).
type environment struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Detail    string `json:"detail,omitempty"`
	Project   string `json:"project,omitempty"`
	Running   bool   `json:"running"`
	Inventory string `json:"inventory,omitempty"`
}

// withoutVfox are the settings of a computer whose vfox, the one that the person chose, is not there, as on one that has
// none: the application then says so, and offers to install it. The sandbox of the pictures has a vfox of its own, which
// the application would else find.
func withoutVfox() map[string]any {
	settings := demoSettings()
	settings["vfoxExecutable"] = "/opt/vfox/vfox"
	return settings
}

// withSSHHost are demoSettings with an SSH host that the person added, which the end-to-end build plays, and which the
// pictures of the environments show not connected.
func withSSHHost() map[string]any {
	settings := demoSettings()
	settings["sshHosts"] = []map[string]string{{"id": "ssh:build", "name": "build-server", "destination": "dev@build.example.com"}}
	return settings
}

// demoHome gives the application a home directory of the pictures, so that the folder that vfox would be installed into is
// the same at every run, with the settings where the session wrote them.
func demoHome(home string) ([]string, error) {
	directory := filepath.Join(demoDirectory(), "home")
	return []string{"HOME=" + directory, "XDG_CONFIG_HOME=" + filepath.Join(home, ".config")}, os.MkdirAll(directory, 0o755)
}

// latestVfox answers as GitHub does about the latest release of vfox, which the application reads where the end-to-end
// build is told (VFOX_PLUS_E2E_VFOX_RELEASES): the pictures ask what installing it would do, and download nothing.
func latestVfox(response http.ResponseWriter, request *http.Request) {
	// The release of a version is asked for by its tag, /tags/v1.1.0, as GitHub is; the latest is 1.1.1.
	version := "1.1.1"
	if _, tag, ok := strings.Cut(request.URL.Path, "/tags/v"); ok && tag != "" {
		version = tag
	}
	var assets []map[string]string
	for _, arch := range []string{"x86_64", "aarch64"} {
		name := "vfox_" + version + "_linux_" + arch + ".tar.gz"
		assets = append(assets, map[string]string{
			"name": name, "digest": "sha256:" + strings.Repeat("0", 64),
			"browser_download_url": "https://github.com/version-fox/vfox/releases/download/v" + version + "/" + name,
		})
	}
	_ = json.NewEncoder(response).Encode(map[string]any{
		"tag_name": "v" + version, "html_url": "https://github.com/version-fox/vfox/releases/tag/v" + version, "assets": assets,
	})
}

// demoEnvironments are the environments of their pictures: two distributions of WSL, one of which does not run, and
// the development container of a project.
func demoEnvironments() string {
	list, err := json.Marshal([]environment{
		{Kind: "wsl", Name: "Ubuntu-26.04", Running: true, Inventory: officialMachine},
		{Kind: "wsl", Name: "Debian"},
		{Kind: "container", Name: "payments-api", Detail: "mcr.microsoft.com/devcontainers/java:21", Running: true,
			Project: demoFolder("payments-api"), Inventory: profilesMachine},
	})
	if err != nil {
		panic(err)
	}
	return string(list)
}

var runs = []run{
	// The toolchain and the versions that can be downloaded, in both themes.
	{name: "toolchain", env: []string{official, otherTools, tallWindow}, settings: demoSettings(), scenario: toolchainPages},
	// The registry of the plugins and the settings, in the window that the application opens in.
	{name: "plugins and settings", env: []string{official, otherTools}, settings: demoSettings(), scenario: settingsPages},
	// A slow fake vfox, so that an installation is in progress, and stays so while others are queued behind it, long
	// enough for the pictures: each of the four steps of its download takes that many seconds.
	{name: "installing", env: []string{official, otherTools, tallWindow, "VFOX_PLUS_FAKE_DELAY=20"}, settings: demoSettings(), scenario: installing},
	// The overview and the projects.
	{name: "projects", env: []string{official, otherTools, tallWindow}, settings: demoSettings(), scenario: projects},
	// The findings of the doctor, the SDKs of the computer, and the shells of Windows.
	{name: "findings and shells", env: []string{official, otherTools, tallWindow, "VFOX_PLUS_E2E_SHELLS=windows"}, settings: demoSettings(),
		scenario: findings},
	// The distributions of WSL and a development container beside the machine.
	{name: "environments", env: []string{official, otherTools, tallWindow, "VFOX_PLUS_E2E_ENVIRONMENTS=" + demoEnvironments()},
		settings: withSSHHost(), scenario: environments},
	// A computer without vfox, which the application offers to install, in the window that it opens in. It has what the
	// ways to install vfox in a terminal need: the install script of vfox, Homebrew and apt.
	{name: "without vfox",
		env:      []string{official, otherTools, "VFOX_PLUS_E2E_COMMANDS=apt-get=/usr/bin/apt-get,brew=/usr/bin/brew,bash=/usr/bin/bash,curl=/usr/bin/curl"},
		settings: withoutVfox(), opens: "vfox is not installed", setup: demoHome, scenario: installingVfox},
	// The pages of the plugins that have a profile.
	{name: "profiles", env: []string{official, otherTools, tallWindow}, settings: demoSettings(), scenario: profiles},
	// Python has a profile too: its options, and the filter of the GraalPy builds.
	{name: "python", env: []string{official, otherTools, tallWindow}, settings: demoSettings(), scenario: pythonPages},
	// The compact layout is that of a window less than 600 dp wide.
	{name: "compact pages", env: []string{official, otherTools, compactWindow}, settings: demoSettings(), scenario: compactPages},
	{name: "compact profiles", env: []string{official, otherTools, compactWindow}, settings: demoSettings(), scenario: compactProfiles},
	// The settings of other devices: they are off at first, as a person finds them, and the computer has an address to pair
	// a phone with. The pictures for the guide in Simplified Chinese are the same in that language, which the run chooses first,
	// as a person does.
	{name: "web interface", env: []string{"VFOX_PLUS_E2E_ADDRESSES=" + documentationAddress},
		scenario: webInterface(english)},
	{name: "web interface in Simplified Chinese", env: []string{"VFOX_PLUS_E2E_ADDRESSES=" + documentationAddress},
		scenario: webInterface(chinese)},
}

// Run implements `screenshots <output-dir> <app command...>`,
// mirroring shared/tools/screenshots.sh.
func Run(args []string) error {
	if len(args) < 2 {
		return errors.New("Usage: screenshots <output directory> <application command...>")
	}
	outputDir, command := args[0], args[1:]
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return err
	}
	root, err := appsession.FindRepoRoot()
	if err != nil {
		return err
	}
	// What the run makes is removed when it returns, and when a SIGINT or a SIGTERM interrupts it (see package interrupt):
	// the application of the run that is going on and its sandbox, then the folders of the projects, which would else
	// stop the next run.
	return interrupt.Guard("screenshots", func(steps *interrupt.Cleanups) error {
		demo := demoDirectory()
		if err := steps.Make(func() (func(), error) {
			if err := makeDemoProjects(demo, demoMachines[officialMachine]); err != nil {
				return nil, err
			}
			return func() { _ = os.RemoveAll(demo) }, nil
		}); err != nil {
			return err
		}
		return takeRuns(steps, root, demo, outputDir, command)
	})
}

// takeRuns takes the pictures of each of the runs, with the folders of the projects in demo.
func takeRuns(steps *interrupt.Cleanups, root, demo, outputDir string, command []string) error {
	releases := httptest.NewServer(http.HandlerFunc(latestVfox))
	defer releases.Close()
	sh, err := openScreen()
	if err != nil {
		return err
	}
	defer func() { _ = sh.close() }()
	for _, r := range runs {
		env := append(slices.Clone(r.env), "VFOX_PLUS_E2E_VFOX_RELEASES="+releases.URL+"/latest")
		config := appsession.Config{Name: "screenshots", Command: command, Fixtures: appsession.FixturesDir(root), Env: env, Settings: r.settings,
			FakeVfoxDirectory: filepath.Join(demo, "bin"), Make: steps.Make, Setup: func(home string) ([]string, error) {
				if err := sh.link(home); err != nil {
					return nil, err
				}
				if r.setup == nil {
					return nil, nil
				}
				return r.setup(home)
			}}
		err := appsession.RunScenario(config, r.name, func(s *appsession.Session) {
			// The startup overlay fades out after vfox is found; the first shot must
			// wait for it, or the overview is still dimmed.
			s.WaitForText(cmp.Or(r.opens, "In use"))
			s.WaitUntil("the startup overlay to go away", 30*time.Second, func(t automation.Tree) bool { return !t.Shows("Looking for vfox…") })
			c := shooter{dir: outputDir, screen: sh}
			c.parkPointer(s)
			r.scenario(s, c)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// makeDemoProjects makes the folders of the projects, with their .vfox.toml, and refuses to touch a folder that is
// there already.
func makeDemoProjects(directory string, projects []demoProject) error {
	if err := os.Mkdir(directory, 0o755); err != nil {
		return fmt.Errorf("make the folders of the projects of the pictures (remove %s if an earlier run left it): %w",
			directory, err)
	}
	for _, project := range projects {
		folder := filepath.Join(directory, project.name)
		if err := os.Mkdir(folder, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte(project.file()), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// projectsOf makes the folders of the projects in the directory, which must not be there, and gives them in the order
// that the application lists them in.
func projectsOf(directory string, projects []demoProject) ([]string, error) {
	if err := makeDemoProjects(directory, projects); err != nil {
		return nil, err
	}
	folders := make([]string, 0, len(projects))
	for _, project := range projects {
		folders = append(folders, filepath.Join(directory, project.name))
	}
	return folders, nil
}

// OfficialProjects makes the folders of the five projects of the machine of every official plugin in the directory, which
// must not be there, and gives them in the order that the application lists them in: the settings list them for a run
// against that machine, as `vfxtool web-check` makes one.
func OfficialProjects(directory string) ([]string, error) {
	return projectsOf(directory, demoMachines[officialMachine])
}

// demoUsage is the command line of demo-projects, as its errors print it.
const demoUsage = "Usage: demo-projects [--machine official|profiles] <directory> <settings file>"

// DemoProjects implements `demo-projects [--machine official|profiles] <directory> <settings file>`: it makes the folders
// of the projects of a machine of the fake vfox in the directory, which must not be there, and writes the settings of the
// application that list them to a new file, for the pictures that `screenshots` does not take, as those of the phone
// app. The machine is that of every official plugin, which the pictures show, unless --machine says profiles.
func DemoProjects(args []string) error {
	flags := flag.NewFlagSet("demo-projects", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	machine := flags.String("machine", officialMachine, "the machine of the projects: official or profiles")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("%w\n%s", err, demoUsage)
	}
	projects, known := demoMachines[*machine]
	if flags.NArg() != 2 || !known {
		return errors.New(demoUsage)
	}
	directory, settings := flags.Arg(0), flags.Arg(1)
	folders, err := projectsOf(directory, projects)
	if err != nil {
		return err
	}
	content, err := json.Marshal(map[string][]string{"projects": folders})
	if err != nil {
		return err
	}
	file, err := os.OpenFile(settings, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // The argument names the file.
	if err != nil {
		return err
	}
	_, err = file.Write(content)
	return errors.Join(err, file.Close())
}

// toolchainPages shows the toolchain and the versions of Node.js that can be downloaded, the overview with the labels of
// the navigation, and the versions of Java, in the light theme and in the dark.
func toolchainPages(s *appsession.Session, c shooter) {
	choose(s, "nodejs")
	s.WaitForText("Node.js runtime environment.")
	c.shot(s, "toolchain")
	s.ClickButton("Add version")
	s.WaitForText("26.15.0")
	c.shot(s, "download")

	s.Navigate(appsession.Settings)
	s.PressKey("dark")
	s.ClickButton("Show labels")
	s.Navigate(appsession.Overview)
	showMap(s)
	c.shot(s, "dark-expanded")
	choose(s, "java")
	s.WaitForText("17-system")
	c.shot(s, "dark-toolchain")
	choose(s, "nodejs")
	s.WaitForText("Node.js runtime environment.")
	s.ClickButton("Add version")
	s.WaitForText("26.15.0")
	c.shot(s, "dark-download")
}

// settingsPages shows the registry of the plugins, the dialog that adds one from its source, and the settings, in
// English and in Simplified Chinese.
func settingsPages(s *appsession.Session, c shooter) {
	s.OpenRegistry()
	s.WaitForText("dotnet")
	c.shot(s, "plugins")
	s.ClickButton("Add from source…")
	s.WaitForText("Add a plugin from source")
	c.shot(s, "dialog")
	s.TapDialog(false)
	s.Navigate(appsession.Settings)
	s.WaitForText("Plugin registry")
	c.shot(s, "settings")

	s.PressKey("simplifiedChinese")
	s.Navigate(appsession.Settings)
	s.WaitForText("插件仓库")
	c.shot(s, "zh-settings")
}

// scrollTo moves the page so that the element with the key is in view: a page that is longer than
// the window shows its top, and the picture of what is further down needs the page moved first.
func scrollTo(s *appsession.Session, key string) {
	bringIntoView(s, "the element with the key "+key, func(n automation.Node) bool { return n.KeyText() == key })
}

// scrollToEnd moves the page to its end, where what says the text is. Assistive technology, and so
// the scenarios, finds what takes no press, such as an item without one, only by what it says.
func scrollToEnd(s *appsession.Session, text string) {
	last := bringIntoView(s, fmt.Sprintf("the text %q", text), func(n automation.Node) bool { return n.Label == text })
	// Over the text, which is within the page, and then the pointer leaves for the corner of the window.
	wheel := automation.Event{
		Type: "wheel", X: last.Bounds.X + last.Bounds.Width/2, Y: last.Bounds.Y + last.Bounds.Height/2, DY: 100_000, Precise: true,
	}
	if err := s.Client().Input(wheel, automation.Event{Type: "pointerMove", X: 1, Y: 1}); err != nil {
		s.Fail("scroll to the end: %v", err)
	}
	s.Settle()
}

// scrollToTop moves the page to its top, where its title is: the title alone is brought into view first, which leaves the
// room above it out of the window, and the wheel takes the page the rest of the way.
func scrollToTop(s *appsession.Session) {
	title := bringIntoView(s, "the title of the page", func(n automation.Node) bool { return n.Role == "heading" })
	wheel := automation.Event{
		Type: "wheel", X: title.Bounds.X + title.Bounds.Width/2, Y: title.Bounds.Y + title.Bounds.Height/2, DY: -100_000, Precise: true,
	}
	if err := s.Client().Input(wheel, automation.Event{Type: "pointerMove", X: 1, Y: 1}); err != nil {
		s.Fail("scroll to the top: %v", err)
	}
	s.Settle()
}

// bringIntoView moves the page so that the first element that match takes, what names it, is in view,
// and returns it as it then is.
func bringIntoView(s *appsession.Session, what string, match func(automation.Node) bool) automation.Node {
	var found automation.Node
	find := func() {
		s.WaitUntil(what, 30*time.Second, func(t automation.Tree) bool {
			node, ok := t.Find(match)
			found = node
			return ok
		})
	}
	find()
	if err := s.Client().Act(found.ID, automation.ScrollIntoView, ""); err != nil {
		s.Fail("scroll to %s: %v", what, err)
	}
	s.Settle()
	find()
	return found
}

// pluginRow is the start of the key of the row of a plugin in the list of the toolchain, and in the list of what is in
// use, before the name of the plugin.
const pluginRow = "sdk:"

// choose opens the toolchain and the plugin in its list, which it scrolls until the row of the plugin shows whole, as a
// person does: a list of every official plugin is longer than the window, and builds only the rows near what it shows.
func choose(s *appsession.Session, plugin string) {
	s.Navigate(appsession.Toolchain)
	row := pluginRow + plugin
	// From the end, which shows the last plugins of the alphabet, such as Node.js, among those around them, and up to
	// the rows above.
	turnList(s, 100_000)
	for range 100 {
		if wholly(s, row) {
			s.PressKey(row)
			return
		}
		turnList(s, -200)
	}
	s.Fail("the list of the toolchain does not show %s", plugin)
}

// rows are the rows of the list of the toolchain that the window shows whole, from the top one down.
func rows(s *appsession.Session) []automation.Node {
	windows, err := s.Client().Windows()
	if err != nil || len(windows) == 0 {
		s.Fail("the window of the application: %v", err)
	}
	height := windows[0].ContentBounds.Height
	found := s.Tree().Filter(func(n automation.Node) bool {
		return n.Role == "listItem" && strings.HasPrefix(n.KeyText(), pluginRow) && !n.Has("offscreen") &&
			n.Bounds.Y >= 0 && n.Bounds.Y+n.Bounds.Height <= height
	})
	slices.SortFunc(found, func(a, b automation.Node) int { return cmp.Compare(a.Bounds.Y, b.Bounds.Y) })
	return found
}

// wholly reports whether the window shows the row with the key whole.
func wholly(s *appsession.Session, key string) bool {
	return slices.ContainsFunc(rows(s), func(n automation.Node) bool { return n.KeyText() == key })
}

// turnList turns the wheel over the list of the toolchain by dy DIPs, down when dy is positive.
func turnList(s *appsession.Session, dy float64) {
	var found []automation.Node
	s.WaitFor("a plugin in the list", 30*time.Second, func() bool {
		found = rows(s)
		return len(found) > 0
	})
	// Over a row in the middle of them, which is within the list whatever is above or below it. The pointer leaves for
	// the corner of the window afterwards, so that no row shows that it is under it.
	row := found[len(found)/2]
	wheel := automation.Event{
		Type: "wheel", X: row.Bounds.X + row.Bounds.Width/2, Y: row.Bounds.Y + row.Bounds.Height/2, DY: dy, Precise: true,
	}
	if err := s.Client().Input(wheel, automation.Event{Type: "pointerMove", X: 1, Y: 1}); err != nil {
		s.Fail("scroll the list of the toolchain: %v", err)
	}
	s.Settle()
}

// overview waits until the overview has what it asks vfox for: the findings of the doctor, the SDKs that vfox does not
// manage, and what the projects miss, when it has them: those of the computer, or else of a distribution of WSL.
//
// The overview lists the five worst notices that are new (errors, then warnings, then notices), so the SDKs that vfox does
// not manage, which are a notice, are below them: they are listed once the button under the notices lists them all. It waits
// for them with all the notices listed, which fixes the count that the button says, and folds the list again, so that the
// picture is of the list that the overview starts with.
func overview(s *appsession.Session, projects bool) {
	unmanaged := unmanagedInDistribution
	if projects {
		unmanaged = unmanagedOnComputer
	}
	listed := func(t automation.Tree, key string) bool {
		_, ok := t.Find(func(n automation.Node) bool { return n.KeyText() == key })
		return ok
	}
	found := func(t automation.Tree) bool {
		_, ok := t.Find(func(n automation.Node) bool {
			return n.KeyText() == "system-found" && strings.HasPrefix(n.Label, unmanaged+" ")
		})
		return ok
	}
	s.WaitUntil("what the overview shows", 30*time.Second, func(t automation.Tree) bool {
		return listed(t, "findings-all") && listed(t, "missing:"+demoFolder("polyglot-monorepo")) == projects
	})
	if listed(s.Tree(), "system-found") {
		s.WaitUntil("what the overview says of the SDKs that vfox does not manage", 30*time.Second, found)
		return
	}
	s.PressKey("findings-all")
	s.WaitUntil("what the overview says of the SDKs that vfox does not manage", 30*time.Second, found)
	s.PressKey("findings-all")
	s.WaitUntil("the list of the notices folded again", 10*time.Second, func(t automation.Tree) bool { return !listed(t, "system-found") })
	// The page was longer while the list was open, and pressing the button may have moved it: it is as a person finds it, at its
	// top, once the list is folded (the Chinese picture was taken with its title half out of the window).
	scrollToTop(s)
}

// showMap waits for the overview, with the projects, and scrolls it to the map of what is in use.
func showMap(s *appsession.Session) {
	overview(s, true)
	scrollTo(s, "atlas")
}

// words are what the scenario of the web interface waits for and clicks, in the language of the run, and the
// prefix of the names of its pictures.
type words struct {
	prefix                                  string
	language                                string // the key of the button that chooses the language, or "" to keep English.
	section, allow, pair, showCode, newCode string
}

var (
	english = words{"", "", "Other devices", "Allow other devices?", "Pair a phone", "Show code", "New code"}
	chinese = words{"zh-", "simplifiedChinese", "其他设备", "允许其他设备？", "配对手机", "显示二维码", "换一个二维码"}
)

// webInterface shows what the settings say of other devices, as a person goes through them: the
// switch that is on and the address that serves, the dialog that asks before other devices may connect,
// the settings that come with them, and the code that pairs a phone.
func webInterface(w words) func(*appsession.Session, shooter) {
	return func(s *appsession.Session, c shooter) {
		s.Navigate(appsession.Settings)
		if w.language != "" {
			s.PressKey(w.language)
		}
		s.WaitForText(w.section)
		// The first two pictures are of the page as a person finds it, at its top. The group of other devices is short
		// while they are not allowed, and a page that is scrolled down to it shows, under the group of vfox, the section of
		// the updates, whose check says what a sandbox with no network can say of it: the error of the lookup, with the
		// address of the resolver of the machine that took the picture.
		c.shot(s, w.prefix+"web-interface")

		s.PressKey("web-remote")
		s.WaitForText(w.allow)
		c.shot(s, w.prefix+"web-allow")
		s.TapDialog(true)
		s.WaitForText(w.pair)
		s.PressKey("lightweight")
		scrollTo(s, "web-quit-button")
		c.shot(s, w.prefix+"web-remote")

		s.ClickButton(w.showCode)
		s.WaitForText(w.newCode)
		c.shot(s, w.prefix+"web-pair")
	}
}

// installing shows an installation in progress, the conveyor of the overview with others waiting behind it, and the
// list of the tasks, with one that has ended before them.
func installing(s *appsession.Session, c shooter) {
	choose(s, "nodejs")
	// A task that ends at once, which the list of the tasks shows after those that run and wait.
	s.ClickButtonNear("22.21.0", "Use")
	s.WaitForTask("Use nodejs@22.21.0")
	s.WaitForTextGone("Use nodejs@22.21.0: done")
	s.ClickButton("Add version")
	s.WaitForText("26.15.0")
	s.ClickButtonNear("26.12.0", "Install")
	s.WaitUntil("the download to start", 30*time.Second, func(t automation.Tree) bool {
		percent, _ := t.Downloading()
		return percent > 0
	})
	c.shot(s, "installing")
	// Others wait behind it: another release of Node.js, one of Python, and what the project that asks for every plugin
	// misses and only installing puts right. The overview names the next two and counts the rest.
	s.Fill("Filter versions", "24.11.0", false)
	s.WaitForText("24.11.0")
	s.ClickButtonNear("24.11.0", "Install")
	choose(s, "python")
	s.ClickButton("Add version")
	s.WaitForText("3.15.1")
	s.ClickButtonNear("3.15.1", "Install")
	s.Navigate(appsession.Overview)
	s.PressKey("install:" + demoFolder("polyglot-monorepo"))
	s.WaitForText("2 more queued")
	scrollTo(s, "refresh")
	// Taken as the download has just gone on, so that the conveyor has caught up with it before it goes on again, while
	// the others wait.
	last := -1
	s.WaitUntil("the download on the conveyor to go on", 30*time.Second, func(t automation.Tree) bool {
		percent, _ := t.Downloading()
		went := last > 0 && percent > last && percent < 100 && t.ShowsContaining("Queued")
		last = percent
		return went
	})
	c.shot(s, "conveyor")
	s.OpenTasks()
	// A click on the row of a task shows what vfox printed.
	s.ClickItem("Install nodejs@26.12.0")
	c.shot(s, "tasks")
}

// projects shows the projects of the pictures, and the overview: what needs attention, and the map of what is in use,
// in both themes and languages. The overview is as a person finds it, at its top, with the title of the page.
func projects(s *appsession.Session, c shooter) {
	s.Navigate(appsession.Projects)
	// The first one, which asks for every plugin and misses versions of some.
	s.WaitForText("erlang 29.1.3")
	s.WaitForTextGone("Asking vfox…")
	c.shot(s, "projects")
	s.Navigate(appsession.Overview)
	overview(s, true)
	c.shot(s, "overview")
	s.Navigate(appsession.Settings)
	s.PressKey("dark")
	s.Navigate(appsession.Overview)
	overview(s, true)
	c.shot(s, "dark-overview")
	s.Navigate(appsession.Settings)
	s.PressKey("light")
	s.PressKey("simplifiedChinese")
	s.Navigate(appsession.Overview)
	s.WaitForText("在用版本")
	overview(s, true)
	c.shot(s, "zh-overview")
	s.Navigate(appsession.Projects)
	s.WaitForText("erlang 29.1.3")
	c.shot(s, "zh-projects")
}

// findings shows the overview of a computer with SDKs of its own, with all that the doctor finds, what a version that
// changed says, the page that links the SDKs, the shells of Windows, one of them opened, and those that it lacks.
func findings(s *appsession.Session, c shooter) {
	overview(s, true)
	s.PressKey("findings-all")
	s.WaitForText("flutter@system changed")
	scrollTo(s, "refresh")
	c.shot(s, "system-overview")
	s.ClickItem("flutter@3.47.7-x64 changed")
	s.WaitForText("What changed")
	c.shot(s, "finding-drift")
	s.ClickButton("Close")
	s.WaitForTextGone("What changed")
	s.ClickButton("View")
	s.WaitForText("Ready to link")
	s.WaitForTextGone("Looking with the plugins…")
	c.shot(s, "system")
	s.Navigate(appsession.Overview)
	s.PressKey("details:windows-powershell")
	scrollTo(s, "shell:wsl:Ubuntu")
	c.shot(s, "terminals")
	// The shells that the computer lacks, with where to get them.
	s.PressKey("more")
	// To the end of the page, where the command that installs the last of them is.
	scrollToEnd(s, "winget install --id chrisant996.Clink -e")
	c.shot(s, "terminals-more")
}

// installingVfox shows what a computer without vfox says, and what installing it would do, with the other ways to install
// it in a terminal, those that need no administrator and, opened, those that need one, in English and in Simplified Chinese.
func installingVfox(s *appsession.Session, c shooter) {
	c.shot(s, "vfox-missing")
	s.ClickButton("Install vfox")
	s.WaitForTextContaining("goes to")
	c.shot(s, "install-vfox")
	s.ClickButton("Details")
	s.ClickButton("More ways, which need an administrator")
	s.WaitForTextContaining("its packages are not signed")
	c.shot(s, "install-vfox-more")
	// The choice of the version, with a version typed, which the dialog then plans.
	s.ClickButton("Advanced")
	s.WaitUntil("the field of the version", 30*time.Second, func(t automation.Tree) bool {
		for _, node := range t.Nodes {
			if node.Role == "textField" && node.Label == "Version" {
				return true
			}
		}
		return false
	})
	c.shot(s, "install-vfox-advanced")
	s.Fill("Version", "1.1.1", true)
	s.WaitForTextContaining("vfox 1.1.1 from")
	c.shot(s, "install-vfox-chosen")
	s.TapDialog(false)
	s.Navigate(appsession.Settings)
	s.PressKey("simplifiedChinese")
	s.Navigate(appsession.Overview)
	s.ClickButton("安装 vfox")
	s.WaitForTextContaining("安装到")
	c.shot(s, "zh-install-vfox")
	s.ClickButton("高级")
	s.WaitUntil("the field of the version", 30*time.Second, func(t automation.Tree) bool {
		for _, node := range t.Nodes {
			if node.Role == "textField" && node.Label == "版本" {
				return true
			}
		}
		return false
	})
	c.shot(s, "zh-install-vfox-advanced")
}

// environments shows the distributions of WSL and the development container beside the machine: the overview of a
// distribution, and the list of them all, which starts the one that does not run.
func environments(s *appsession.Session, c shooter) {
	s.PressKey("switcher")
	s.WaitForText("Environments")
	s.PressKey("environment:wsl:Ubuntu-26.04")
	s.WaitForTextGone("Environments")
	s.WaitForText("In use")
	overview(s, false)
	// To the header of the terminals, under the map: the title of the page is then out of view, not cut in half.
	scrollTo(s, "shells-refresh")
	c.shot(s, "environment")
	s.PressKey("switcher")
	s.WaitForText("Environments")
	c.shot(s, "environments")
}

// profiles shows what vfox-plus offers for the plugins that it knows: the
// distributions of Java, the filter chips of its versions and of Flutter's, the
// installation by name, the options of Node.js, and its aliases and the link of an SDK.
func profiles(s *appsession.Session, c shooter) {
	choose(s, "java")
	s.WaitForText("Support for multiple JDK distributions, such as: Oracle, Graalvm, Eclipse & more.")
	s.WaitForText("Liberica · JavaFX")
	c.shot(s, "java-installed")
	s.ClickButton("Add version")
	waitForVersions(s)
	c.shot(s, "java-available")
	s.ClickButton("Distribution: OpenJDK")
	s.WaitForText("Distribution")
	c.shot(s, "java-choose")
	before := versionsNow(s)
	s.ClickItem("Temurin")
	before = waitForVersionsOtherThan(s, before)
	s.ClickButton("LTS")
	waitForVersionsOtherThan(s, before)
	c.shot(s, "java-temurin")
	s.ClickButton("Install by name…")
	s.WaitForText("Install java by name")
	s.ClickButton("21-tem")
	s.WaitForText("The newest Temurin 21")
	c.shot(s, "java-install-name")
	s.TapDialog(false)
	s.ClickButton("Distribution: Temurin")
	s.WaitForText("Distribution")
	before = versionsNow(s)
	s.ClickItem("All distributions")
	waitForVersionsOtherThan(s, before)
	c.shot(s, "java-all")
	// The choice is kept, so Java would list every distribution again at the next visit:
	// take it back to the default, as a user does.
	s.ClickButton("Distribution: All distributions")
	s.WaitForText("Distribution")
	s.ClickItem("OpenJDK")
	waitForVersions(s)

	choose(s, "flutter")
	s.ClickButton("Add version")
	before = waitForVersionsOtherThan(s, "")
	s.ClickButton("stable")
	waitForVersionsOtherThan(s, before)
	c.shot(s, "flutter-available")

	choose(s, "nodejs")
	s.ClickButton("Options")
	s.WaitForText("Download mirror")
	c.shot(s, "options")
	s.ClickButton("Change")
	s.WaitForText("Address")
	s.ClickButton("npmmirror")
	c.shot(s, "options-mirror")
	s.TapDialog(false)

	s.Navigate(appsession.Settings)
	s.PressKey("simplifiedChinese")
	s.Navigate(appsession.Toolchain)
	s.WaitForText("下载镜像")
	c.shot(s, "zh-options")
	choose(s, "java")
	s.ClickButton("添加版本")
	waitForVersions(s)
	c.shot(s, "zh-java-available")

	// What vfox 1.1.0 adds to a plugin: its aliases, the dialog that names one, and the dialog that links an
	// SDK that is already on the machine. In English again: the pictures above are in Simplified Chinese, and the
	// page of the options was not scrolled when they were taken.
	s.Navigate(appsession.Settings)
	s.PressKey("english")
	choose(s, "nodejs")
	s.ClickButton("Options")
	scrollTo(s, "alias-set")
	c.shot(s, "options-aliases")
	s.ClickButton("Name alias…")
	s.WaitForText("Name an alias for nodejs")
	c.shot(s, "alias-set")
	s.TapDialog(false)
	choose(s, "nodejs")
	s.ClickButton("Versions (4)")
	s.ChooseMenuItem("More ways to add", "Link one on this computer…")
	s.ClickButton("Choose a folder…")
	s.WaitForText("Link nodejs at a directory")
	c.shot(s, "link-manual")
	s.TapDialog(false)
}

// compactPages shows the overview, scrolled to the map of what is in use, and the versions of Node.js in a window of the
// compact layout, where the navigation is at the bottom.
func compactPages(s *appsession.Session, c shooter) {
	showMap(s)
	c.shot(s, "compact-overview")
	// The versions in use on the overview lead to their plugin, in the list that shows what the map does.
	s.ClickButton("List")
	s.PressKey(pluginRow + "nodejs")
	s.WaitForText("Node.js runtime environment.")
	c.shot(s, "compact-detail")
}

// pythonPages are the options of Python and its versions: the dialog of the install method, the filter of the GraalPy
// builds, and the options in the dark theme, which the settings switch.
func pythonPages(s *appsession.Session, c shooter) {
	choose(s, "python")
	s.WaitForText("Python language support for CPython and GraalPy, https://www.python.org")
	s.ClickButton("Options")
	s.WaitForText("Version used from legacy files")
	c.shot(s, "python-options")
	s.PressKey("change:VFOX_PYTHON_USE_UV_BUILD")
	s.ClickButton("uv-build only")
	c.shot(s, "python-install-method")
	s.ClickButton("Save")
	s.WaitForText("uv-build only · 1")
	s.ClickButton("Add version")
	before := versionsNow(s)
	s.ClickButton("GraalPy Community")
	waitForVersionsOtherThan(s, before)
	// The message that the option is saved leaves the picture of the versions.
	s.WaitForTextGone("Saved")
	c.shot(s, "python-graalpy-community")

	s.Navigate(appsession.Settings)
	s.PressKey("dark")
	choose(s, "python")
	s.ClickButton("Options")
	s.WaitForText("Version used from legacy files")
	c.shot(s, "dark-python-options")
	s.Navigate(appsession.Settings)
	s.PressKey("light")
}

// compactProfiles shows the distributions of Java in a window of the compact layout.
func compactProfiles(s *appsession.Session, c shooter) {
	// The button that shows the list is pressed when the overview has what it asks vfox for: a press before that was lost once in
	// three runs, and the list never came.
	overview(s, true)
	s.ClickButton("List")
	s.PressKey(pluginRow + "java")
	s.ClickButton("Add version")
	waitForVersions(s)
	s.ClickButton("Distribution: OpenJDK")
	before := versionsNow(s)
	s.ClickItem("Temurin")
	waitForVersionsOtherThan(s, before)
	c.shot(s, "compact-java")
}

// versionCount is the count that the list of the versions of an SDK says of itself, such as "75 versions".
var versionCount = regexp.MustCompile(`^[\d,]+ (versions|个版本)$`)

// waitForVersions waits until the list of the versions of Java has its count, whatever the registry lists that day: the
// plugin is the released one, whose versions are those of the day, so no count is written here.
func waitForVersions(s *appsession.Session) {
	s.WaitUntil("the count of the versions", 60*time.Second, func(t automation.Tree) bool {
		for _, node := range t.Nodes {
			if versionCount.MatchString(node.Label) {
				return true
			}
		}
		return false
	})
}

// versionsNow is the count that the list of versions says now, "" where it says none.
func versionsNow(s *appsession.Session) string {
	var found string
	s.WaitUntil("a look at the count of the versions", 5*time.Second, func(t automation.Tree) bool {
		found = ""
		for _, node := range t.Nodes {
			if versionCount.MatchString(node.Label) {
				found = node.Label
			}
		}
		return true
	})
	return found
}

// waitForVersionsOtherThan waits until the list says a count other than before, and returns it.
func waitForVersionsOtherThan(s *appsession.Session, before string) string {
	var found string
	s.WaitUntil("a count of the versions other than "+before, 60*time.Second, func(t automation.Tree) bool {
		for _, node := range t.Nodes {
			if versionCount.MatchString(node.Label) && node.Label != before {
				found = node.Label
				return true
			}
		}
		return false
	})
	return found
}
