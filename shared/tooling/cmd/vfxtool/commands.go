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

package main

import (
	"github.com/version-fox/vfox-plus/shared/tooling/internal/appicon"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/build"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/builddeb"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/buildmsix"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/capture"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/coauthors"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/coverage"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/docscheck"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/e2erun"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/fakevfox"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/fetch"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/gatewaycheck"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/gnomesession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/golicenses"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/installpkgs"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/measure"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/measureapk"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/measurelightweight"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/memoryreport"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/msixinstall"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/phoneframe"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/phonelink"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/prepare"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/profiles"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/release"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/runtask"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/sandbox"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/screenshots"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/signmsix"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/smoketest"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/validatemsix"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/webheap"
)

// command is a subcommand of vfxtool.
type command struct {
	name string
	// run runs the command with the arguments that follow its name.
	run func(args []string) error
	// summary is the line of the command in the list of the commands.
	summary string
	// usage is how the command is called, which `vfxtool <name> --help` prints. A command that reads its arguments
	// with a flag.FlagSet, which prints how it is called and its flags when it is asked for help and then returns
	// flag.ErrHelp, has none: it is asked for its help instead, and does nothing else.
	usage string
}

// commands are the subcommands of vfxtool, in the order of the list that usage prints. A request for help (see
// isHelp) never reaches the run of a command that has a usage: such a command takes its first argument for an operand,
// as appicon took --help for the directory to write the icons to.
var commands = []command{
	{name: "golicenses", run: golicenses.Run, summary: "collect Go module licenses (replaces shared/tools/go_licenses.py)"},
	{name: "build", run: build.Run, summary: "build the mygo application (replaces mygo/tools/build.sh)"},
	{name: "prepare", run: prepare.Run, summary: "collect the embedded assets (replaces mygo/tools/prepare.sh)"},
	{name: "profile", run: profiles.Run, summary: "lint the plugin profiles, and index the online directory",
		usage: "profile lint [--root DIR] [--plugin DIR] [--strict] [FILE...] | profile index [--root DIR]\n\n" +
			"`vfxtool profile lint --help` and `vfxtool profile index --help` print their options."},
	{name: "coverage", run: coverage.Run, summary: "gate unit-test coverage (replaces mygo/tools/coverage.sh)",
		usage: "coverage PROFILE [minimum percent of core and state, 88 by default]"},
	{name: "measure", run: measure.Run, summary: "measure memory use (replaces shared/tools/measure.sh)"},
	{name: "measure-lightweight", run: measurelightweight.Run, summary: "measure the memory use of the application in the lightweight mode"},
	{name: "measure-apk", run: measureapk.Run, summary: "measure the memory use of the phone app on an emulator, cold and paired (with --pair-link-file, drives the paired session)"},
	{name: "phone-link", run: phonelink.Run, summary: "pair with the end-to-end build of the desktop application and write a pairing link for the phone's emulator"},
	{name: "appicon", run: appicon.Run, summary: "write the icons of the phone app (icon.png, icon-foreground.png) into a directory",
		usage: "appicon <directory>"},
	{name: "webheap", run: webheap.Run, summary: "screenshot the web interface, with its JavaScript heap for local diagnosis (replaces shared/tooling/webheap/check.cjs)"},
	{name: "screenshots", run: screenshots.Run, summary: "capture page screenshots (replaces shared/tools/screenshots.sh)",
		usage: "screenshots <output directory> <application command...>"},
	{name: "demo-projects", run: screenshots.DemoProjects, summary: "make the projects of the pictures, and the settings of the application that list them",
		usage: "demo-projects [--machine official|profiles] <directory> <settings file>"},
	{name: "smoke-test", run: smoketest.Run, summary: "start a graphical application and check that it stays up"},
	{name: "e2e-run", run: e2erun.Run, summary: "run an end-to-end scenario (replaces shared/e2e/run.sh)",
		usage: "e2e-run <fake|real|python|plugins|tray|tray-gnome> <application command...>"},
	{name: "gateway-check", run: gatewaycheck.Run, summary: "check the gateway (the Docker image vfox-plus-gateway) against the application"},
	{name: "gateway-shots", run: gatewaycheck.Shots, summary: "take the pictures of the pages of the gateway for the documentation, in a headless Chrome"},
	{name: "web-check", run: gatewaycheck.Web, summary: "drive the web interface in a headless Chrome against the application and the gateway: its flows, and the census of its pages held to the budgets"},
	{name: "frame-phone", run: phoneframe.Run, summary: "frame the screenshot of a phone for the documentation: rounded corners and a grey border"},
	{name: "gnome-session", run: gnomesession.Run, summary: "run a command inside a headless GNOME Shell session, with the AppIndicator extension"},
	{name: "capture", run: capture.Run, summary: "capture vfox CLI fixtures (replaces shared/fixtures/capture.sh)"},
	{name: "fake-vfox", run: fakevfox.Run, summary: "replay captured vfox output (replaces shared/fixtures/fake-vfox.sh)",
		usage: "fake-vfox <the arguments of vfox...>\n\n" +
			"It answers as vfox does from the captured output of shared/fixtures, as the program does when it is started under the name vfox."},
	{name: "build-deb", run: builddeb.Run, summary: "package a .deb and .tar.gz (replaces shared/packaging/linux/build-deb.sh)",
		usage: "build-deb --package NAME --version VERSION --stage DIRECTORY --executable PATH --depends LIST --technology TEXT\n" +
			"                 [--recommends LIST] [--goarch amd64|arm64] [--notice FILE] <output directory>"},
	{name: "build-msix", run: buildmsix.Run, summary: "package .msix and .msixbundle for Windows 11, unsigned unless --publisher names a certificate (see shared/packaging/windows)",
		usage: "build-msix --package NAME --version VERSION [--stage-x64 DIRECTORY] [--stage-arm64 DIRECTORY] [--executable FILE]\n" +
			"                  [--identity ID] [--publisher PUBLISHER] [--display-name NAME] [--publisher-display-name NAME]\n" +
			"                  [--description TEXT] <output directory>"},
	{name: "rebundle", run: buildmsix.RunRebundle, summary: "put signed .msix packages into their .msixbundle again, after the signing"},
	{name: "sign-msix", run: signmsix.Run, summary: "self-sign the .msix and .msixbundle files and install the bundle on Windows 11 (replaces shared/packaging/windows/Sign-Msix.ps1)"},
	{name: "validate-msix", run: validatemsix.Run, summary: "validate .msix and .msixbundle files without the Windows SDK (--publisher: the publisher of their certificate)",
		usage: "validate-msix [--self-sign] [--publisher PUBLISHER] <directory>"},
	{name: "docs-check", run: docscheck.Run, summary: "verify every Markdown document has a Chinese counterpart",
		usage: "docs-check [--root DIR]"},
	{name: "sandbox", run: sandbox.Run, summary: "host side of the Docker sandbox (replaces mygo/sandbox/sandbox.sh + shared/sandbox/sandbox-lib.sh)",
		usage: "sandbox [--impl IMPL] [--repo DIR] <command>\n\n`vfxtool sandbox help` lists its commands."},
	{name: "runtask", run: runtask.Run, summary: "one sandbox task in a container (replaces mygo/sandbox/run-task.sh + shared/sandbox/task-lib.sh)",
		usage: "runtask <task>\n\nIt runs in a container of the sandbox, which `vfxtool sandbox` starts."},
	{name: "fetch", run: fetch.Run, summary: "fetch one apt archive (replaces .github/actions/install-linux-packages/fetch.sh)",
		usage: "fetch <archive directory> <size> <file name> <hash> <address...>"},
	{name: "installpkgs", run: installpkgs.Run, summary: "install Ubuntu packages with a prefetch (replaces .../install-linux-packages/install.sh)",
		usage: "installpkgs <package...>"},
	{name: "memory-report", run: memoryreport.Run, summary: "comment the memory use on a pull request (replaces .github/scripts/memory_report.py)"},
	{name: "check-version", run: release.CheckVersionRun, summary: "the version of a release run, checked before anything is built (see release.yml)"},
	{name: "set-version", run: release.SetVersionRun, summary: "write the version of a release into the files that carry it"},
	{name: "check-version-commit", run: release.CheckVersionCommitRun, summary: "check that the commit that a release pushes to main is the one that set-version makes (see release.yml)"},
	{name: "check-ci", run: release.CheckCIRun, summary: "check that the workflows that test the code have passed for the released commit"},
	{name: "check-coauthors", run: coauthors.Run, summary: "refuse a commit that names an AI agent or tool as its co-author"},
	{name: "check-assets", run: release.CheckAssetsRun, summary: "check the files that a release uploads, and print them"},
	{name: "check-settings", run: release.CheckSettingsRun, summary: "check the settings of the repository on GitHub that the release relies on (see docs/en/dev/repository-settings.md)"},
	{name: "install-check", run: msixinstall.Run, summary: "install the packages of a release on Windows and check the install and the removal (replaces the PowerShell steps of mygo.yml)"},
}

// lookup is the command of the name, if vfxtool has one.
func lookup(name string) (command, bool) {
	for _, c := range commands {
		if c.name == name {
			return c, true
		}
	}
	return command{}, false
}
