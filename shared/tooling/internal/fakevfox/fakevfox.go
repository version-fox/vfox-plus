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

// Package fakevfox is a stand-in for vfox that replays the captured outputs
// of shared/fixtures, replacing shared/fixtures/fake-vfox.sh.
//
// It answers the read-only commands with the captures of vfox-1.1.1 (or of
// $VFOX_PLUS_FIXTURES), pretends to install versions with a progress bar on
// standard error, and fails like vfox when `vfox use` runs without the hook
// environment. It also checks what the CLI contract requires of the caller:
// NO_COLOR=1, no __VFOX_PID of an activated shell and the root of the file
// system as the working directory (/ on Unix, the root of the system drive,
// such as C:\, on Windows) for commands that are not about a project. It keeps
// no state unless VFOX_PLUS_FAKE_STATE names a file (see state.go): then what it
// is asked to add, remove, install and uninstall is in the output of `vfox
// list`, and what it is asked to use and unuse globally in that of `vfox
// current`; without the variable installing a version does not add it to them.
//
// It also replays the searches and the plugin information of the plugins that vfox-plus
// knows more about, every official one. Those of java (`search java`, `search java tem`,
// `search java all`) have an argument. VFOX_PLUS_FAKE_INVENTORY=profiles makes `list`
// and `current` answer for a machine that has Java and Flutter installed next to
// Node.js, as the development container of the pictures and the computer that the
// memory of the phone app is measured against have. VFOX_PLUS_FAKE_INVENTORY=python
// answers for that machine with Python installed as well, which the screens of Python
// need. VFOX_PLUS_FAKE_INVENTORY=system answers for a machine that has SDKs of its own:
// `link --detect` finds some of them and leaves others out, mvn2 cannot look, and
// `doctor --json` finds a Flutter that upgraded itself, a linked one that changed, a
// version without a receipt and a link to a folder that is gone.
// VFOX_PLUS_FAKE_INVENTORY=official answers for the machine of every official plugin
// with several versions (see official.go). Without it, `link --detect` finds nothing.
//
// VFOX_PLUS_FAKE_LOG names a file that every invocation is appended to, with the folder
// that it ran in and its arguments (see calls.go): that is how a scenario sees what the
// application asked it to change, and in which folder, which the state does not say (it
// holds only what `vfox list` shows, and not what `vfox use` does).
//
// VFOX_PLUS_FIXTURES is the fixture directory, by default the vfox-1.1.1
// directory next to the running executable.
package fakevfox

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// exit codes for the caller contract violations, matching fake-vfox.sh.
const (
	exitNoColor    = 90
	exitPIDLeaked  = 91
	exitNotAtRoot  = 92
	exitUnexpected = 2
)

// Run replays one fake vfox invocation. It exits the process with the same
// status the shell script would produce (90, 91, 92, 1 or 2 on failure)
// because the vfxtool entry point maps every returned error to exit 1.
func Run(args []string) error {
	if code := runCommand(args, os.Stdout, os.Stderr); code != 0 {
		os.Exit(code)
	}
	return nil
}

// hasProjectFile reports whether the folder is that of a project, which has the
// .vfox.toml that `vfox current` reads there.
func hasProjectFile(folder string) bool {
	return isFile(filepath.Join(folder, ".vfox.toml"))
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// ProjectFileNext is the file that a scenario writes in the folder of a project to say what its .vfox.toml is once the next `vfox use
// --project` there is done. vfox writes the version into that file before it ends, and the application reads it there at once (see
// VfoxTask.Wrote of mygo/state); the fake vfox writes no project file, so it does where the scenario says what the file is then.
const ProjectFileNext = ".vfox.toml.next"

// runCommand executes the fake vfox command with args, writing standard
// output to out and standard error to errOut, and returns the exit code the
// invocation produces.
func runCommand(args []string, out, errOut io.Writer) int {
	recordCall(args)
	if os.Getenv("NO_COLOR") != "1" {
		fmt.Fprintln(out, "NO_COLOR is not set")
		return exitNoColor
	}
	if os.Getenv("__VFOX_PID") != "" {
		fmt.Fprintln(out, "__VFOX_PID leaked")
		return exitPIDLeaked
	}
	// Commands that are not about a project run in the filesystem root: / on
	// Unix, the root of the system drive on Windows, where the application
	// uses C:\ (see the contract).
	// Only an exact "/" in PWD is trusted: like bash, which overwrites an
	// invalid PWD with the working directory on startup, anything else that
	// leaked in through the environment is replaced with the ground truth.
	// Go sets no PWD itself, so without this the value that the launcher
	// happened to have would decide. Windows has no PWD, and the working
	// directory decides there.
	first := ""
	if len(args) > 0 {
		first = args[0]
	}
	wd := os.Getenv("PWD")
	if wd != "/" {
		if cwd, err := os.Getwd(); err == nil {
			wd = cwd
		}
	}
	// `current --json` is how the application asks about a folder, which may
	// have version files other than a .vfox.toml.
	asksFolder := first == "current" && len(args) == 2 && args[1] == "--json"
	aboutProject := first == "use" || first == "unuse" || asksFolder || first == "current" && hasProjectFile(wd)
	if !isRoot(wd) && !aboutProject {
		fmt.Fprintln(out, "not run in the root of the file system: "+wd)
		return exitNotAtRoot
	}

	fixtures := fixturesDir()
	reply := func(name string) int {
		showFile(filepath.Join(fixtures, name+".stdout"), out)
		showFile(filepath.Join(fixtures, name+".stderr"), errOut)
		return 0
	}

	// The dispatch table mirrors the case statement of fake-vfox.sh, which
	// matches on "$*" with the arguments joined by spaces.
	joined := strings.Join(args, " ")
	inventory := os.Getenv("VFOX_PLUS_FAKE_INVENTORY")
	if asksFolder {
		return currentJSON(wd, fixtures, inventory, out)
	}
	// What `vfox list` says is the capture of the machine, with the changes made to it that are remembered where the fake
	// remembers any (see state.go): it is the same for the machine of every inventory.
	if joined == "list" {
		return list(inventory, fixtures, reply, out, errOut)
	}
	if inventory == officialInventory {
		if code, answered := official(args, wd, fixtures, reply, out); answered {
			return code
		}
	}
	switch {
	case len(args) == 2 && args[0] == "migrate":
		fmt.Fprintln(out, "Migrated SDK install root and updated storage.sdkPath.")
		fmt.Fprintln(out, "Retargeted global, current project, and session links. In other projects, rerun `vfox use` to relink.")
		return 0
	case len(args) == 2 && (args[0] == "include-path" || args[0] == "lib-path"):
		name, version, _ := strings.Cut(args[1], "@")
		fmt.Fprintf(out, "/tmp/vfox-sb/home/.vfox/cache/%s/v-%s/%s\n", name, version, strings.TrimSuffix(args[0], "-path"))
		return 0
	case joined == "--version":
		return reply("version")
	case joined == "current":
		names, ok := currentFixtures[inventory]
		if !ok {
			names = currentFixtures[""]
		}
		return current(fixtures, names[0], reply, out, errOut)
	case joined == "available":
		return reply("available")
	case joined == "config --list":
		return reply("config-list")
	case strings.HasPrefix(joined, "config "):
		return 0
	case joined == "search maven":
		return reply("search-maven-installed")
	case joined == "search nodejs":
		return reply("search-nodejs")
	case joined == "search java":
		return reply("search-java")
	case joined == "search java tem":
		return reply("search-java-tem")
	case joined == "search java all":
		return reply("search-java-all")
	case joined == "search flutter":
		return reply("search-flutter")
	case joined == "search python":
		return reply("search-python")
	case len(args) == 2 && args[0] == "search" && profileFixtures[args[1]]:
		return reply("search-" + args[1])
	case strings.HasPrefix(joined, "search "):
		fmt.Fprint(out, "Available versions:\n - 2.1.0 (LTS) [tool 2.1]\n - 2.0.0\n - 1.0.0\n")
		return 0
	case strings.HasPrefix(joined, "info nodejs --format "):
		return reply("info")
	case strings.HasPrefix(joined, "info java --format "):
		return reply("info-java")
	case strings.HasPrefix(joined, "info flutter --format "):
		return reply("info-flutter")
	case strings.HasPrefix(joined, "info python --format "):
		return reply("info-python")
	case strings.HasPrefix(joined, "info maven --format "):
		return reply("info-maven")
	case strings.HasPrefix(joined, "info --json "):
		return reply("info-json")
	case len(args) == 4 && args[0] == "info" && args[2] == "--format" && profileFixtures[args[1]]:
		return reply("info-" + args[1])
	case isInfoFormat(joined):
		// Plugin information for plugins without a captured fixture.
		sdk := args[1]
		fmt.Fprintf(out, "%s\x1f%s\x1f%s\x1f%s\x1f%s",
			sdk, "0.1.2", "https://github.com/version-fox/vfox-"+sdk, "/tmp", sdk+" runtime environment.")
		return 0
	case strings.HasPrefix(joined, "info ") && strings.Contains(joined[len("info "):], "@"):
		return reply("info-version-path")
	case joined == "doctor":
		return reply("doctor")
	case (joined == "doctor --json" || strings.HasPrefix(joined, "doctor --json ")) && inventory == "system":
		// vfox exits with 1 for the link to a folder that is gone, which is an
		// error.
		if os.Getenv("__VFOX_SHELL") == "" {
			reply("doctor-json-system-not-activated")
		} else {
			reply("doctor-json-system")
		}
		return 1
	case joined == "doctor --json" || strings.HasPrefix(joined, "doctor --json "):
		// vfox finds that a caller outside of an activated shell is not activated,
		// and exits with 1 for it.
		if os.Getenv("__VFOX_SHELL") == "" {
			reply("doctor-json-not-activated")
			return 1
		}
		return reply("doctor-json")
	case joined == "doctor --adopt" || strings.HasPrefix(joined, "doctor --adopt "):
		fmt.Fprintln(out, "Adopted the current state.")
		return 0
	case joined == "alias list" || strings.HasPrefix(joined, "alias list "):
		return reply("alias-list")
	case strings.HasPrefix(joined, "alias set ") && len(args) >= 5:
		fmt.Fprintf(out, "%s@%s now stands for %s@%s.\n", args[2], args[3], args[2], args[4])
		return 0
	case strings.HasPrefix(joined, "alias unset ") && len(args) >= 4:
		fmt.Fprintf(out, "Removed the alias %s@%s.\n", args[2], args[3])
		return 0
	case len(args) == 3 && strings.HasPrefix(joined, "link --detect ") && inventory == "system" && isSystemDetection(args[2]):
		reply("detect-system-" + args[2])
		return systemDetections[args[2]]
	case len(args) >= 3 && strings.HasPrefix(joined, "link --detect "):
		_, _ = fmt.Fprintf(out, "No new %s installations found.\n", args[len(args)-1])
		return 0
	case strings.HasPrefix(joined, "link ") && len(args) >= 3:
		what := args[len(args)-2]
		fmt.Fprintf(out, "Linked %s -> %s\n", what, args[len(args)-1])
		return 0
	case strings.HasPrefix(joined, "install --yes ") && len(args) >= 3:
		what := args[len(args)-1]
		fmt.Fprintf(out, "Preinstalling %s...\n", what)
		// A copy is installed under its own name.
		installed := what
		if i := slices.Index(args, "--as"); i >= 0 && i+1 < len(args) {
			name, _, _ := strings.Cut(what, "@")
			installed = name + "@" + args[i+1]
		}
		for _, percent := range []int{10, 45, 80, 100} {
			fmt.Fprintf(errOut, "\rDownloading... %3d%% [=====>    ]\r", percent)
			time.Sleep(fakeDelay())
		}
		// A version is installed once it has been downloaded: one that is cancelled on the way is not.
		if code := remember(args, errOut); code != 0 {
			return code
		}
		fmt.Fprintf(out, "Install %s success!\n", installed)
		return 0
	case strings.HasPrefix(joined, "uninstall ") && len(args) >= 2:
		if code := remember(args, errOut); code != 0 {
			return code
		}
		fmt.Fprintf(out, "Uninstalled %s successfully!\n", args[1])
		return 0
	case (strings.HasPrefix(joined, "use --global ") || strings.HasPrefix(joined, "use --project ")) && len(args) >= 3:
		// vfox refuses to use a version outside of an activated shell.
		if os.Getenv("__VFOX_SHELL") == "" {
			reply("use-without-hook")
			return 1
		}
		if args[1] == "--project" {
			if next := filepath.Join(wd, ProjectFileNext); isFile(next) {
				if err := os.Rename(next, filepath.Join(wd, ".vfox.toml")); err != nil {
					fmt.Fprintln(errOut, err)
					return 1
				}
			}
		}
		if code := remember(args, errOut); code != 0 {
			return code
		}
		fmt.Fprintf(out, "Now using %s.\n", args[2])
		return 0
	case strings.HasPrefix(joined, "unuse ") && len(args) >= 3:
		if code := remember(args, errOut); code != 0 {
			return code
		}
		fmt.Fprintf(out, "Unset %s successfully.\n", args[2])
		return 0
	case strings.HasPrefix(joined, "add ") && len(args) >= 2:
		// A plugin is added once it has been fetched: one that is cancelled on the way is not.
		time.Sleep(addDelay())
		if code := remember(args, errOut); code != 0 {
			return code
		}
		fmt.Fprintf(out, "Plugin %s added successfully!\n", args[len(args)-1])
		return 0
	case strings.HasPrefix(joined, "remove --yes ") && len(args) >= 3:
		if code := remember(args, errOut); code != 0 {
			return code
		}
		fmt.Fprintf(out, "Remove %s plugin successfully!\n", args[2])
		return 0
	case strings.HasPrefix(joined, "update ") && len(args) >= 2:
		fmt.Fprintf(out, "Update %s plugin successfully!\n", args[1])
		return 0
	default:
		fmt.Fprintf(errOut, "unexpected command: %s\n", joined)
		return exitUnexpected
	}
}

// isRoot reports whether dir is the root of a file system: the one directory
// that is its own parent. That is "/" on Unix and the root of a drive, such as
// C:\, on Windows, where the contract has the application run the commands
// that are not about a project. The relative "." is its own parent too, and is
// no root.
func isRoot(dir string) bool {
	return dir != "." && filepath.Dir(dir) == dir
}

// systemDetections are the exit codes of `link --detect` of the machine of
// VFOX_PLUS_FAKE_INVENTORY=system, which has a capture of each of these plugins.
var systemDetections = map[string]int{"flutter": 1, "golang": 1, "java": 1, "maven": 0, "mvn2": 1, "nodejs": 1}

func isSystemDetection(sdk string) bool {
	_, ok := systemDetections[sdk]
	return ok
}

// profileFixtures are the plugins of the profiles whose searches and plugin information vfxtool capture
// captures with -plugins and -official, so that the fake replays those captures for them.
var profileFixtures = map[string]bool{
	"etcd": true, "erlang": true, "deno": true, "groovy": true,
	"scala": true, "zig": true, "clang": true, "elixir": true,
	"cmake": true, "dart": true, "dotnet": true, "golang": true,
	"gradle": true, "kotlin": true, "php": true,
}

// isInfoFormat reports whether joined matches the shell pattern
// `info * --format *`: the info command with a --format option and a value.
func isInfoFormat(joined string) bool {
	if !strings.HasPrefix(joined, "info ") {
		return false
	}
	rest := joined[len("info "):]
	i := strings.Index(rest, " --format ")
	return i >= 0 && i+len(" --format ") <= len(rest)
}

// fixturesDir returns the fixture directory: $VFOX_PLUS_FIXTURES, or the
// vfox-1.1.1 directory next to the running executable.
func fixturesDir() string {
	if dir := os.Getenv("VFOX_PLUS_FIXTURES"); dir != "" {
		return dir
	}
	exe, err := os.Executable()
	if err != nil {
		return "vfox-1.1.1"
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Join(filepath.Dir(exe), "vfox-1.1.1")
}

// showFile writes the captured file to w, decoding the \xHH and \\
// escapes back into the bytes vfox printed, like `printf %b` does in
// fake-vfox.sh.
func showFile(path string, w io.Writer) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	_, _ = w.Write(DecodePercentB(string(data)))
}

// AddDelayVariable is how long the fake vfox takes to add a plugin, in seconds (none where it is not set), for a scenario that has
// to see the task run: what the application says as it ends stays for seconds, and a check that reads the screen of a slow emulator
// has to be reading it by then (phone-flows.sh).
const AddDelayVariable = "VFOX_PLUS_FAKE_ADD_DELAY"

// addDelay is what AddDelayVariable asks for: none where it says no number, or one below zero.
func addDelay() time.Duration {
	f, err := strconv.ParseFloat(os.Getenv(AddDelayVariable), 64)
	if err != nil || f <= 0 {
		return 0
	}
	return time.Duration(f * float64(time.Second))
}

// fakeDelay returns how long to pause between install progress updates,
// from $VFOX_PLUS_FAKE_DELAY in seconds (default 0.2).
func fakeDelay() time.Duration {
	s := os.Getenv("VFOX_PLUS_FAKE_DELAY")
	if s == "" {
		s = "0.2"
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		f = 0.2
	}
	return time.Duration(f * float64(time.Second))
}

// DecodePercentB expands backslash escapes the way printf %b does: \a, \b,
// \e, \f, \n, \r, \t, \v, \\, \ooo octal, \xHH, \uHHHH and \UHHHHHHHH become
// the characters they denote, \c ends the output, and any other escape keeps
// both characters. Decoding runs in a single pass from left to right, so \\n
// decodes to a backslash followed by n rather than a newline.
func DecodePercentB(s string) []byte {
	out := make([]byte, 0, len(s))
	i := 0
	for i < len(s) {
		c := s[i]
		if c != '\\' {
			out = append(out, c)
			i++
			continue
		}
		i++
		if i >= len(s) {
			out = append(out, '\\')
			break
		}
		e := s[i]
		i++
		switch e {
		case 'a':
			out = append(out, '\a')
		case 'b':
			out = append(out, '\b')
		case 'c':
			return out
		case 'e', 'E':
			out = append(out, 0x1b)
		case 'f':
			out = append(out, '\f')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'v':
			out = append(out, '\v')
		case '\\':
			out = append(out, '\\')
		case '\'', '"':
			out = append(out, e)
		case 'x':
			n, v := hexDigits(s, i, 2)
			if n == 0 {
				out = append(out, '\\', 'x')
			} else {
				out = append(out, byte(v&0xff))
				i += n
			}
		case 'u', 'U':
			width := 4
			if e == 'U' {
				width = 8
			}
			n, v := hexDigits(s, i, width)
			if n == 0 {
				out = append(out, '\\', e)
			} else {
				out = append(out, string(rune(v))...) //nolint:gosec // A number that is no code point gives U+FFFD, as it should.
				i += n
			}
		default:
			if e >= '0' && e <= '7' {
				v := int(e - '0')
				for k := 0; k < 2 && i < len(s) && s[i] >= '0' && s[i] <= '7'; k++ {
					v = v*8 + int(s[i]-'0')
					i++
				}
				out = append(out, byte(v&0xff))
			} else {
				out = append(out, '\\', e)
			}
		}
	}
	return out
}

// hexDigits parses up to max hexadecimal digits at s[start:], returning how
// many were consumed and their value.
func hexDigits(s string, start, max int) (int, int) {
	n, v := 0, 0
	for n < max && start+n < len(s) {
		d := hexVal(s[start+n])
		if d < 0 {
			break
		}
		v = v*16 + d
		n++
	}
	return n, v
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	default:
		return -1
	}
}
