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

// Package runtask runs one task inside a sandbox container of the mygo
// implementation, replacing mygo/sandbox/run-task.sh and
// shared/sandbox/task-lib.sh.
//
// The steps mirror the jobs of .github/workflows/mygo.yml; keep them in sync.
//
// The repository is mounted read-only at /src and the results directory at
// /out. A task works on a private copy of the repository as the
// unprivileged user tester, so the only thing that reaches the host is what
// it copies to /out.
package runtask

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/display"
)

const usage = "Usage: runtask <task>"

// Runtime dependencies of the release binary on Ubuntu 26.04; the
// installation test checks that they are complete. The executable is linked
// to the C library alone: mygo loads GTK 3, which brings GLib, Pango, Cairo
// and the rest, when it starts (see docs/en/dev/architecture.md#dependencies).
// Fonts: Ubuntu Sans, or any other sans-serif font of the desktop.
const Depends = "libc6, libgtk-3-0t64, libglib2.0-0t64, libpango-1.0-0, libpangoft2-1.0-0, libcairo2, libgdk-pixbuf-2.0-0, fontconfig, fonts-ubuntu | fonts-noto-core"

// Chinese text needs a CJK font, the file choosers go through the desktop
// portal where there is one, and links open in the browser. The icon that
// stands for the application in the tray, while it runs without its window,
// needs no library of its own: the application speaks the protocol of the
// panels over the session bus, and the panel of the desktop draws the icon.
const Recommends = "fonts-noto-cjk, xdg-desktop-portal, xdg-utils"

// tasks are the valid first arguments, mirroring the case of the old
// run-task.sh.
var tasks = []string{
	"deps",
	"check",
	"build",
	"e2e",
	"measure",
	"screenshots-build",
	"package",
	"install-test",
	"shell",
	"print-depends",
	"print-recommends",
}

// CensusGroups are the groups in which the census of the screens is taken, one job each, in this order: CI and the sandbox run them
// alike. censusTests are their tests, as `go test -run` takes them, the same patterns as the matrix of mygo.yml. Every screen and
// every size of text of the census has to be in one group, once: TestTheCensusGroupsTakeEachScreenOnce holds that.
var CensusGroups = []string{"census", "widest", "sweep-wide", "sweep-rest"}

var censusTests = map[string]string{
	"census":     `TestTheScreensAreWithinTheBudgets$|TestTheScreensAreWithinTheBudgetsInTheFontsThatTheSystemChooses|TestTheScreensAreWithinTheBudgetsInATextThatIsWider`,
	"widest":     `TestTheScreensAreWithinTheBudgetsInTheWidestFontsThatTheSystemHas`,
	"sweep-wide": `TestTheScreensAreWithinTheBudgetsAtEverySizeOfText/\.wide-`,
	"sweep-rest": `TestTheScreensAreWithinTheBudgetsAtEverySizeOfText/\.(narrow|compact|medium)-`,
}

// CensusTask is the task that takes the census of a group in the sandbox.
func CensusTask(group string) string { return "census-" + group }

func init() {
	for _, group := range CensusGroups {
		tasks = append(tasks, CensusTask(group))
	}
}

// ValidTask reports whether name is a task runtask knows.
func ValidTask(name string) bool {
	for _, task := range tasks {
		if name == task {
			return true
		}
	}
	return false
}

// env holds the container paths of task-lib.sh: the read-only repository,
// the results directory and the working copy. Each may be overridden by the
// environment of the same name.
type env struct {
	src  string
	out  string
	work string
}

func loadEnv() env {
	return env{
		orDefault(os.Getenv("SRC"), "/src"),
		orDefault(os.Getenv("OUT"), "/out"),
		orDefault(os.Getenv("WORK"), "/home/tester/work"),
	}
}

func orDefault(value, def string) string {
	if value == "" {
		return def
	}
	return value
}

// goOffline is the prefix of the Go commands of every task but deps: with
// GOPROXY=off a missing module is an error rather than an attempt to
// download it.
var goOffline = []string{"env", "GOPROXY=off", "GOFLAGS=-mod=readonly"}

// copyExcludes are what a task neither sees nor spends time copying: what
// the host may have built or downloaded in the copied directories, and what
// the build generates.
var copyExcludes = []string{
	"--exclude-vcs",
	"--exclude=.idea",
	"--exclude=*.iml",
	"--exclude=./mygo/build",
	"--exclude=./mygo/coverage.out",
	"--exclude=./mygo/coverage.race.out",
	"--exclude=./mygo/coverage.plain.out",
	"--exclude=./mygo/assets/i18n",
	"--exclude=./mygo/assets/icons",
	"--exclude=./mygo/assets/icons.json",
	"--exclude=./mygo/assets/licenses.txt",
}

// offlineEnv carries the offline Go settings to inner tool calls: with
// GOPROXY=off a missing module is an error rather than an attempt to
// download it.
var offlineEnv = []string{"GOPROXY=off", "GOFLAGS=-mod=readonly"}

// tool runs a vfxtool subcommand as tester in a directory, with HOME set
// like asTester. The binary re-executes itself: under `go run` os.Executable
// is the compiled copy, which accepts the same subcommands.
// alreadyTester reports whether the process already runs as tester. Only
// root may use runuser, so when the container entrypoint has switched user
// itself, commands run directly instead of through runuser again.
func alreadyTester() bool {
	u, err := user.Lookup("tester")
	if err != nil {
		return false
	}
	return strconv.Itoa(os.Getuid()) == u.Uid
}

// testerCommand builds a command that runs as tester with HOME set, through
// runuser when the process runs as root and directly when it already runs
// as tester.
func testerCommand(args ...string) *exec.Cmd {
	full := append([]string{"env", "HOME=/home/tester"}, args...)
	if !alreadyTester() {
		full = append([]string{"runuser", "-u", "tester", "--"}, full...)
	}
	return exec.Command(full[0], full[1:]...)
}

func tool(directory string, env []string, subcommand string, args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	argv := append([]string{}, env...)
	argv = append(argv, exe, subcommand)
	argv = append(argv, args...)
	cmd := testerCommand(argv...)
	cmd.Dir = directory
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// Run runs one task inside a sandbox container. args are the command line
// without the program name: runtask <task>.
func Run(args []string) error {
	task := ""
	if len(args) > 0 {
		task = args[0]
	}
	switch task {
	case "print-depends":
		fmt.Println(Depends)
		return nil
	case "print-recommends":
		fmt.Println(Recommends)
		return nil
	}
	if !ValidTask(task) {
		return fmt.Errorf("Unknown task: %s. Use vfxtool sandbox.", task)
	}
	e := loadEnv()
	app := filepath.Join(e.work, "mygo")
	binary := "/home/tester/build/vfox-plus"

	prepare := func() error {
		if err := e.copyRepository("mygo"); err != nil {
			return err
		}
		return tool(app, offlineEnv, "prepare", "--root", app)
	}
	prepareLight := func() error {
		if err := e.copyRepository("mygo"); err != nil {
			return err
		}
		return tool(app, append(append([]string{}, offlineEnv...), "MYGO_SKIP_LICENSES=1"), "prepare", "--root", app)
	}
	build := func(kind, output string) error {
		if err := run("install", "-d", "-o", "tester", "-g", "tester", filepath.Dir(output)); err != nil {
			return err
		}
		buildArgs := []string{"build", "--root", app}
		if kind == "e2e" {
			buildArgs = []string{"build", "--e2e", "--root", app}
		}
		return tool(app, offlineEnv, buildArgs[0], append(buildArgs[1:], output)...)
	}

	if group, ok := strings.CutPrefix(task, "census-"); ok {
		if err := prepareLight(); err != nil {
			return err
		}
		return census(os.Stdout, app, group)
	}

	switch task {
	case "deps":
		if err := e.copyRepository("mygo"); err != nil {
			return err
		}
		download := []string{"env"}
		if proxy := os.Getenv("SANDBOX_GOPROXY"); proxy != "" {
			download = append(download, "GOPROXY="+proxy)
		}
		if err := asTester(app, append(download, "go", "mod", "download")...); err != nil {
			return err
		}
		// The container runs every task through `go run` of the vfxtool,
		// so its modules belong in the shared module cache too.
		if err := asTester(filepath.Join(e.work, "shared", "tooling"), append(download, "go", "mod", "download")...); err != nil {
			return err
		}
		// The offline tasks prepare the assets, which needs the npm package of
		// the icons: it goes into the cache volume now.
		var registry []string
		if mirror := os.Getenv("SANDBOX_NPM_REGISTRY"); mirror != "" {
			registry = []string{"VFOX_PLUS_NPM_REGISTRY=" + mirror}
		}
		return tool(app, registry, "prepare", "--fetch", "--root", app)

	case "check":
		if err := prepareLight(); err != nil {
			return err
		}
		offline := func(args ...string) []string {
			return append(append([]string{}, goOffline...), args...)
		}
		for _, step := range [][]string{
			offline("go", "mod", "verify"),
			offline("golangci-lint", "fmt", "--diff"),
			offline("golangci-lint", "run"),
			offline("golangci-lint", "run", "--build-tags", "e2e"),
			offline("go", "vet", "./..."),
			// The tests with the race detector, which needs the C compiler (the application is built without), where code
			// starts goroutines, and without it where none does, as the job unit of CI runs them. They have half an hour each.
			offline("../shared/scripts/test-mygo.sh"),
			// The census of the screens is taken by the census tasks, each in a job of its own (see CensusGroups).
		} {
			if err := asTester(app, step...); err != nil {
				return err
			}
		}
		if err := tool(app, offlineEnv, "coverage", "coverage.out", "85"); err != nil {
			return err
		}
		// The vfxtool sources the task runs.
		tooling := filepath.Join(e.work, "shared", "tooling")
		if out, err := asTesterOutput(tooling, append(goOffline, "gofmt", "-l", ".")...); err != nil {
			return err
		} else if strings.TrimSpace(out) != "" {
			return fmt.Errorf("files need gofmt:\n%s", out)
		}
		return asTester(tooling, append(goOffline, "go", "test", "./...")...)

	case "build":
		if err := prepare(); err != nil {
			return err
		}
		return build("release", binary)

	case "e2e":
		if err := prepareLight(); err != nil {
			return err
		}
		if err := build("e2e", binary); err != nil {
			return err
		}
		d, err := startDisplay("1280x800x24")
		if err != nil {
			return err
		}
		defer d.Stop()
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		if err := inDisplay("VFOX_PLUS_E2E_TIMEOUT=300", exe, "e2e-run", "fake", binary); err != nil {
			return err
		}
		if err := inDisplay("VFOX_PLUS_E2E_TIMEOUT=300", exe, "e2e-run", "python", binary); err != nil {
			return err
		}
		return inDisplay("VFOX_PLUS_E2E_TIMEOUT=300", "VFOX_PLUS_E2E_VFOX=/usr/local/bin/vfox", exe, "e2e-run", "real", binary)

	case "measure":
		if err := prepare(); err != nil {
			return err
		}
		if err := build("e2e", binary); err != nil {
			return err
		}
		d, err := startDisplay("1280x800x24")
		if err != nil {
			return err
		}
		defer d.Stop()
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		out, err := inDisplayOutput(exe, "measure", binary)
		if err != nil {
			return err
		}
		// Like `tee /tmp/measure.log`: the output goes to the log and to
		// the console.
		fmt.Print(out)
		if err := os.WriteFile("/tmp/measure.log", []byte(out), 0o644); err != nil {
			return err
		}
		var memory strings.Builder
		for _, line := range strings.Split(out, "\n") {
			if strings.HasPrefix(line, "memory") {
				memory.WriteString(line + "\n")
			}
		}
		if err := os.WriteFile("/tmp/memory.txt", []byte(memory.String()), 0o644); err != nil {
			return err
		}
		return e.publish("/tmp/memory.txt")

	case "screenshots-build":
		// What the pictures are taken with, which is built here, where Go is, and not in the image that takes them (see
		// shared/sandbox/gnome.Dockerfile: it has the GNOME Shell of Ubuntu and no toolchain): the end-to-end build of the
		// application, and a static vfxtool, which runs the scenarios and plays the fake vfox. The host mounts them there.
		if err := prepare(); err != nil {
			return err
		}
		published := "/home/tester/screenshots-build"
		application := published + "/vfox-plus-e2e"
		if err := build("e2e", application); err != nil {
			return err
		}
		tooling := filepath.Join(e.work, "shared", "tooling")
		if err := asTester(tooling, append(append([]string{}, goOffline...),
			"env", "CGO_ENABLED=0", "go", "build", "-o", published+"/vfxtool", "./cmd/vfxtool")...); err != nil {
			return err
		}
		return e.publish(application, published+"/vfxtool")

	case "package":
		if err := prepare(); err != nil {
			return err
		}
		if err := build("release", binary); err != nil {
			return err
		}
		if err := smokeTest(binary); err != nil {
			return err
		}
		// The Windows executables cross-compile on Linux: mygo needs no C
		// compiler. They are packaged as unsigned MSIX below.
		for _, arch := range []string{"amd64", "arm64"} {
			output := "/home/tester/stage-windows-" + arch + "/vfox-plus.exe"
			if err := run("install", "-d", "-o", "tester", "-g", "tester", filepath.Dir(output)); err != nil {
				return err
			}
			if err := tool(app, offlineEnv, "build", "--root", app, "--goos", "windows", "--goarch", arch, output); err != nil {
				return err
			}
		}
		if err := run("install", "-d", "-o", "tester", "-g", "tester", "/home/tester/stage", "/home/tester/dist"); err != nil {
			return err
		}
		if err := run("install", "-o", "tester", "-m", "755", binary, "/home/tester/stage/vfox-plus"); err != nil {
			return err
		}
		// A static vfxtool for the installation test, which runs in a
		// clean container without a Go toolchain. It is published next
		// to the .deb and mounted as /pkg.
		tooling := filepath.Join(e.work, "shared", "tooling")
		if err := asTester(tooling, append(append([]string{}, goOffline...),
			"env", "CGO_ENABLED=0", "go", "build", "-o", "/home/tester/dist/vfxtool", "./cmd/vfxtool")...); err != nil {
			return err
		}
		versionData, err := os.ReadFile(filepath.Join(app, "VERSION"))
		if err != nil {
			return err
		}
		version := strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			return r
		}, string(versionData))
		epoch := strings.TrimSpace(os.Getenv("SOURCE_DATE_EPOCH"))
		if epoch == "" {
			epoch = fmt.Sprint(time.Now().Unix())
		}
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		if err := asTester(app,
			"SOURCE_DATE_EPOCH="+epoch,
			exe, "build-deb",
			"--package", "vfox-plus",
			"--version", version,
			"--stage", "/home/tester/stage",
			"--executable", "vfox-plus",
			"--technology", "mygo",
			"--depends", Depends,
			"--recommends", Recommends,
			"--notice", filepath.Join(app, "assets", "licenses.txt"),
			"/home/tester/dist"); err != nil {
			return err
		}
		if err := run("desktop-file-validate", filepath.Join(e.work, "shared", "packaging", "linux", "dev.vfox.VfoxPlus.desktop")); err != nil {
			return err
		}
		debs, err := filepath.Glob("/home/tester/dist/*.deb")
		if err != nil {
			return err
		}
		if len(debs) == 0 {
			return fmt.Errorf("no .deb in /home/tester/dist")
		}
		if err := asTester(app, append([]string{
			"lintian", "--fail-on", "error",
			"--suppress-tags", "malformed-contact,bogus-mail-host-in-debian-changelog",
		}, debs...)...); err != nil {
			return err
		}
		// The Linux arm64 packages, as release.yml and mygo.yml build them: the
		// same program cross-compiled, and packaged in directories of their own.
		// The install test installs every .deb of /home/tester/dist, and an arm64
		// package does not install in this amd64 container.
		arm64Stage := "/home/tester/stage-linux-arm64"
		if err := run("install", "-d", "-o", "tester", "-g", "tester", arm64Stage, "/home/tester/dist-arm64"); err != nil {
			return err
		}
		if err := tool(app, offlineEnv, "build", "--root", app, "--goos", "linux", "--goarch", "arm64", arm64Stage+"/vfox-plus"); err != nil {
			return err
		}
		if err := asTester(app,
			"SOURCE_DATE_EPOCH="+epoch,
			exe, "build-deb",
			"--package", "vfox-plus",
			"--version", version,
			"--goarch", "arm64",
			"--stage", arm64Stage,
			"--executable", "vfox-plus",
			"--technology", "mygo",
			"--depends", Depends,
			"--recommends", Recommends,
			"--notice", filepath.Join(app, "assets", "licenses.txt"),
			"/home/tester/dist-arm64"); err != nil {
			return err
		}
		arm64Debs, err := filepath.Glob("/home/tester/dist-arm64/*.deb")
		if err != nil {
			return err
		}
		if len(arm64Debs) == 0 {
			return fmt.Errorf("no arm64 .deb in /home/tester/dist-arm64")
		}
		if err := asTester(app, append([]string{
			"lintian", "--fail-on", "error",
			"--suppress-tags", "malformed-contact,bogus-mail-host-in-debian-changelog",
		}, arm64Debs...)...); err != nil {
			return err
		}
		if err := asTester(app,
			"SOURCE_DATE_EPOCH="+epoch,
			exe, "build-msix",
			"--package", "vfox-plus",
			"--version", version,
			"--stage-x64", "/home/tester/stage-windows-amd64",
			"--stage-arm64", "/home/tester/stage-windows-arm64",
			"--executable", "vfox-plus.exe",
			"/home/tester/dist"); err != nil {
			return err
		}
		if err := asTester(app, exe, "validate-msix", "/home/tester/dist"); err != nil {
			return err
		}
		// The inputs of `vfxtool sign-msix`, which signs on the user's Windows
		// machine: the loose executables, and a Windows vfxtool, which
		// rebuilds the packages with the self-signed publisher.
		if err := run("install", "-d", "-o", "tester", "-g", "tester",
			"/home/tester/dist/stage-x64", "/home/tester/dist/stage-arm64"); err != nil {
			return err
		}
		if err := run("install", "-o", "tester", "-m", "644",
			"/home/tester/stage-windows-amd64/vfox-plus.exe",
			"/home/tester/dist/stage-x64/vfox-plus.exe"); err != nil {
			return err
		}
		if err := run("install", "-o", "tester", "-m", "644",
			"/home/tester/stage-windows-arm64/vfox-plus.exe",
			"/home/tester/dist/stage-arm64/vfox-plus.exe"); err != nil {
			return err
		}
		if err := asTester(tooling, append(append([]string{}, goOffline...),
			"env", "CGO_ENABLED=0", "GOOS=windows", "GOARCH=amd64",
			"go", "build", "-o", "/home/tester/dist/vfxtool.exe", "./cmd/vfxtool")...); err != nil {
			return err
		}
		files, err := filepath.Glob("/home/tester/dist/*")
		if err != nil {
			return err
		}
		return e.publish(files...)

	case "install-test":
		// Runs in a clean Ubuntu container, with the .deb mounted at /pkg.
		return installDebTest("vfox-plus", "/usr/lib/vfox-plus/vfox-plus")

	case "shell":
		if err := prepare(); err != nil {
			return err
		}
		shell := testerCommand("bash")
		shell.Dir = app
		shell.Stdin = os.Stdin
		shell.Stdout = os.Stdout
		shell.Stderr = os.Stderr
		return shell.Run()

	default:
		return fmt.Errorf("Unknown task: %s. Use vfxtool sandbox.", task)
	}
}

// goTest starts the `go test` of the census, as tester. It is a variable so that a test can
// stand in for it.
var goTest = testerCommand

// census takes the census of the screens of a group in the directory of the application, as the
// job of mygo.yml does: without the race detector, with the sizes of text too
// (VFOX_PLUS_CENSUS_SWEEP), and with -v, so that it can tell that a screen was drawn. What go test says
// goes to out. A pattern that matches no test, or no subtest of the tests that it matches, passes
// without one, and a group that drew none has not taken the census.
func census(out io.Writer, app, group string) error {
	pattern := censusTests[group]
	watch := &screenWatch{out: out}
	cmd := goTest(append(append([]string{}, goOffline...), "env", "VFOX_PLUS_CENSUS_SWEEP=1",
		"go", "test", "./ui", "-run", pattern, "-count=1", "-timeout", "40m", "-v")...)
	cmd.Dir = app
	cmd.Stdin = os.Stdin
	cmd.Stdout = watch
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	if !watch.seen {
		return fmt.Errorf("the pattern of the group %s runs no screen: %s", group, pattern)
	}
	return nil
}

// screenWatch passes on the output of `go test -v` of the census, and looks in it for the line that says
// that a screen was begun: `=== RUN   TestName/screen`, the line of a subtest, where
// .github/workflows/mygo.yml looks for `=== RUN .*/`.
type screenWatch struct {
	out     io.Writer
	partial []byte
	seen    bool
}

func (w *screenWatch) Write(p []byte) (int, error) {
	n, err := w.out.Write(p)
	data := append(w.partial, p[:n]...)
	for {
		end := bytes.IndexByte(data, '\n')
		if end < 0 {
			break
		}
		if rest, ok := bytes.CutPrefix(data[:end], []byte("=== RUN ")); ok && bytes.Contains(rest, []byte("/")) {
			w.seen = true
		}
		data = data[end+1:]
	}
	w.partial = append([]byte(nil), data...)
	return n, err
}

// asTester runs a command as tester in a directory, with HOME set like
// as_tester in task-lib.sh.
func asTester(directory string, args ...string) error {
	cmd := testerCommand(args...)
	cmd.Dir = directory
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// asTesterOutput is asTester with stdout captured instead of attached.
func asTesterOutput(directory string, args ...string) (string, error) {
	cmd := testerCommand(args...)
	cmd.Dir = directory
	cmd.Stdin = os.Stdin
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return stdout.String(), nil
}

// copyRepository copies the shared resources, the license, the docs, the
// workflows (which tests of the tooling read, as the release reads those that
// it asks for) and the given top-level directories of the repository to the
// working directory, without what the host has built in them. The extraction
// runs as tester, like the piped tar of copy_repository in task-lib.sh.
func (e env) copyRepository(directories ...string) error {
	if err := run("install", "-d", "-o", "tester", "-g", "tester", e.work); err != nil {
		return err
	}
	members := []string{"./shared", "./LICENSE", "./docs", "./.github"}
	for _, directory := range directories {
		members = append(members, "./"+directory)
	}
	createArgs := append([]string{"-C", e.src, "--create"}, copyExcludes...)
	createArgs = append(createArgs, members...)
	create := exec.Command("tar", createArgs...)
	create.Stderr = os.Stderr
	extract := testerCommand("tar", "-C", e.work, "--extract")
	extract.Stderr = os.Stderr
	pipe, err := create.StdoutPipe()
	if err != nil {
		return err
	}
	extract.Stdin = pipe
	if err := extract.Start(); err != nil {
		return err
	}
	if err := create.Run(); err != nil {
		_ = extract.Wait()
		return err
	}
	return extract.Wait()
}

// publish copies results to /out for the user on the host.
func (e env) publish(paths ...string) error {
	if err := run("cp", append([]string{"-r"}, append(paths, e.out+"/")...)...); err != nil {
		return err
	}
	// Only set with a rootful Docker daemon; under rootless Docker, root in
	// the container already is the user on the host.
	if owner := os.Getenv("OUT_OWNER"); owner != "" {
		return run("chown", "-R", owner, e.out)
	}
	return nil
}

// startDisplay starts a virtual display and a session bus, and exports
// DISPLAY and DBUS_SESSION_BUS_ADDRESS for the applications started
// afterwards. screen is the -screen argument of Xvfb, e.g. 1280x800x24.
// The bus daemon runs as tester, so that the applications of the tasks,
// which run as tester, can connect to it.
func startDisplay(screen string) (*display.Display, error) {
	d, err := display.Start(screen, func() ([]byte, error) {
		return testerCommand("dbus-launch", "--sh-syntax").Output()
	})
	if err != nil {
		return nil, err
	}
	if err := os.Setenv("DISPLAY", d.Name); err != nil {
		d.Stop()
		return nil, err
	}
	if err := os.Setenv("DBUS_SESSION_BUS_ADDRESS", d.BusAddress); err != nil {
		d.Stop()
		return nil, err
	}
	return d, nil
}

// inDisplay runs a command as tester on the virtual display.
func inDisplay(args ...string) error {
	prefix := []string{"env", "DISPLAY=" + os.Getenv("DISPLAY"), "DBUS_SESSION_BUS_ADDRESS=" + os.Getenv("DBUS_SESSION_BUS_ADDRESS")}
	return asTester(loadEnv().work, append(prefix, args...)...)
}

// inDisplayOutput is inDisplay with stdout captured instead of attached.
func inDisplayOutput(args ...string) (string, error) {
	prefix := []string{"env", "DISPLAY=" + os.Getenv("DISPLAY"), "DBUS_SESSION_BUS_ADDRESS=" + os.Getenv("DBUS_SESSION_BUS_ADDRESS")}
	return asTesterOutput(loadEnv().work, append(prefix, args...)...)
}

// smokeTest starts the application on a virtual display and checks that it
// still runs 15 seconds later.
func smokeTest(executable string) error {
	return display.SmokeTest(executable, display.Options{
		LogPath:   "/tmp/vfox-plus.log",
		Prefix:    testerHead(),
		LaunchBus: dbusLauncher(),
	})
}

// testerHead is the command prefix that runs what follows as tester.
func testerHead() []string {
	if alreadyTester() {
		return []string{"env", "HOME=/home/tester"}
	}
	return []string{"runuser", "-u", "tester", "--", "env", "HOME=/home/tester"}
}

// dbusLauncher starts a session bus with the rights the applications need:
// as tester, like the settings daemon above.
func dbusLauncher() func() ([]byte, error) {
	return func() ([]byte, error) {
		return testerCommand("dbus-launch", "--sh-syntax").Output()
	}
}

// installDebTest runs in a clean Ubuntu container with the .deb mounted at
// /pkg: the declared dependencies must be all the application needs. It
// checks the shared libraries of the executables, which may be patterns
// that are expanded after the installation, the desktop integration, starts
// the application and removes the package again.
func installDebTest(pkg string, patterns ...string) error {
	if mirror := os.Getenv("UBUNTU_MIRROR"); mirror != "" {
		if err := run("sed", "-i",
			"s#http://archive.ubuntu.com/ubuntu/#"+mirror+"#g; s#http://security.ubuntu.com/ubuntu/#"+mirror+"#g",
			"/etc/apt/sources.list.d/ubuntu.sources"); err != nil {
			return err
		}
	}
	aptEnv := os.Environ()
	aptEnv = append(aptEnv, "DEBIAN_FRONTEND=noninteractive")
	apt := func(args ...string) error {
		cmd := exec.Command("apt-get", args...)
		cmd.Env = aptEnv
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	if err := apt("update", "-qq"); err != nil {
		return err
	}
	debs, err := filepath.Glob("/pkg/" + pkg + "_*.deb")
	if err != nil {
		return err
	}
	if len(debs) == 0 {
		return fmt.Errorf("no .deb for %s in /pkg", pkg)
	}
	installArgs := append([]string{"install", "-y", "-qq", "--no-install-recommends"}, debs...)
	if err := apt(installArgs...); err != nil {
		return err
	}
	// The patterns are expanded now that the package is installed.
	var files []string
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return err
		}
		if len(matches) == 0 {
			matches = []string{pattern}
		}
		files = append(files, matches...)
	}
	ldd := exec.Command("ldd", files...)
	var lddOut bytes.Buffer
	ldd.Stdout = &lddOut
	ldd.Stderr = os.Stderr
	_ = ldd.Run()
	if strings.Contains(lddOut.String(), "not found") {
		fmt.Fprint(os.Stderr, lddOut.String())
		return fmt.Errorf("The dependencies of the package miss the libraries above.")
	}
	for _, path := range []string{"/usr/bin/vfox-plus"} {
		st, err := os.Stat(path)
		if err != nil || st.Mode()&0o111 == 0 {
			return fmt.Errorf("%s is not executable", path)
		}
	}
	for _, path := range []string{
		"/usr/share/applications/dev.vfox.VfoxPlus.desktop",
		"/usr/share/icons/hicolor/scalable/apps/dev.vfox.VfoxPlus.svg",
		"/usr/share/metainfo/dev.vfox.VfoxPlus.metainfo.xml",
	} {
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("%s is missing: %w", path, err)
		}
	}
	if err := apt("install", "-y", "-qq", "--no-install-recommends", "xvfb", "xauth", "dbus-x11"); err != nil {
		return err
	}
	// Like `|| true`: tester may already exist in the image.
	_ = run("useradd", "--create-home", "tester")
	if err := smokeTest("/usr/bin/vfox-plus"); err != nil {
		return err
	}
	if err := apt("remove", "-y", "-qq", pkg); err != nil {
		return err
	}
	if _, err := os.Stat("/usr/bin/vfox-plus"); !os.IsNotExist(err) {
		return fmt.Errorf("/usr/bin/vfox-plus still exists after removing %s", pkg)
	}
	fmt.Println("The package installs, starts and uninstalls cleanly.")
	return nil
}

// run executes a command with the standard streams attached.
func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
