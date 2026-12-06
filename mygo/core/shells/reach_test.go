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

package shells_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/shells"
)

// Where the application puts vfox for the user, a folder that no PATH has.
const (
	unixVfox    = "/home/me/.local/bin/vfox"
	windowsVfox = `C:\Users\me\AppData\Local\Programs\vfox\vfox.exe`
)

// The line that activates each shell with vfox called by its path.
const (
	bashPathLine       = `eval "$('/home/me/.local/bin/vfox' activate bash)"`
	zshPathLine        = `eval "$('/home/me/.local/bin/vfox' activate zsh)"`
	fishPathLine       = `'/home/me/.local/bin/vfox' activate fish | source`
	powerShellPathLine = `Invoke-Expression "$(& '/home/me/.local/bin/vfox' activate pwsh)"`
	nushellPathCommand = `^'/home/me/.local/bin/vfox' activate nushell $nu.default-config-dir | save --append $nu.config-path`
)

// unixWith is a machine with Unix whose vfox is at vfox, and whose PATH is path.
func unixWith(vfox, path string) *unix {
	u := newUnix("linux")
	u.machine.Vfox = vfox
	if path != "" {
		u.machine.Environment["PATH"] = path
	}
	return u
}

// A new shell finds vfox by its name where its folder is on PATH. The line that is
// shown, and written, calls it by name then, as vfox documents it, and by its path
// everywhere else: for the folder that the application installs vfox into, which no
// PATH has.
func TestTheLineCallsVfoxByItsPathWhereNewShellsDoNotFindItByName(t *testing.T) {
	const system = "/usr/local/bin:/usr/bin:/bin"
	bare := map[string]string{
		"bash:/usr/bin/bash": bashLine, "zsh:/bin/zsh": zshLine, "fish:/usr/bin/fish": fishLine,
		"pwsh:/usr/local/bin/pwsh":  powerShellLine,
		"nushell:/usr/local/bin/nu": "vfox activate nushell $nu.default-config-dir | save --append $nu.config-path",
	}
	path := map[string]string{
		"bash:/usr/bin/bash": bashPathLine, "zsh:/bin/zsh": zshPathLine, "fish:/usr/bin/fish": fishPathLine,
		"pwsh:/usr/local/bin/pwsh": powerShellPathLine, "nushell:/usr/local/bin/nu": nushellPathCommand,
	}
	for _, c := range []struct {
		name, vfox, path string
		want             map[string]string
	}{
		{"a folder on no PATH", unixVfox, system, path},
		{"the folder of the user on PATH", unixVfox, "/home/me/.local/bin:" + system, bare},
		{"at the end of PATH", unixVfox, system + ":/home/me/.local/bin", bare},
		{"written another way", unixVfox, system + ":/home/me/.local//bin/", bare},
		{"a folder of the system", "/usr/local/bin/vfox", system, bare},
		// The terminals of a person have the folders of the package managers on their PATH, which an
		// application that a Mac's Finder started does not.
		{"Homebrew, for an application of the desktop", "/opt/homebrew/bin/vfox", "/usr/bin:/bin:/usr/sbin:/sbin", bare},
		{"Linuxbrew", "/home/linuxbrew/.linuxbrew/bin/vfox", "/usr/bin:/bin", bare},
		{"a package of the system", "/usr/bin/vfox", "/home/me/bin", bare},
		{"a folder of the user that PATH lacks", "/home/me/bin/vfox", system, map[string]string{
			"bash:/usr/bin/bash": `eval "$('/home/me/bin/vfox' activate bash)"`,
		}},
		{"where vfox is not known", "", system, bare},
		{"a folder that PATH lacks, of a system", "/opt/vfox/bin/vfox", system, map[string]string{
			"bash:/usr/bin/bash": `eval "$('/opt/vfox/bin/vfox' activate bash)"`,
		}},
		// Only a program that is called vfox is found by that name.
		{"another name", "/usr/local/bin/vfox-1.1.0", system, map[string]string{
			"bash:/usr/bin/bash": `eval "$('/usr/local/bin/vfox-1.1.0' activate bash)"`,
		}},
		{"a folder that looks like one of PATH", unixVfox, "/home/me/.local/bin2:/home/me/.local:" + system, path},
		{"an entry that is not a folder", unixVfox, ":relative:" + system, path},
	} {
		t.Run(c.name, func(t *testing.T) {
			found := detect(t, unixWith(c.vfox, c.path).machine)
			for id, want := range c.want {
				if got := shellOf(t, found, id).Command; got != want {
					t.Errorf("%s: got %q, want %q", id, got, want)
				}
			}
		})
	}
}

// The line that a person is asked to run in a terminal, and the one in the dialog that
// asks whether to activate, are the line that is written.
func TestActivatingWritesTheLineThatNewShellsRun(t *testing.T) {
	for _, c := range []struct {
		name, vfox, path, id, file, line string
	}{
		{"Bash", unixVfox, "", "bash:/usr/bin/bash", "/home/me/.bashrc", bashPathLine},
		{"Zsh", unixVfox, "", "zsh:/bin/zsh", "/home/me/.zshrc", zshPathLine},
		{"fish", unixVfox, "", "fish:/usr/bin/fish", "/home/me/.config/fish/config.fish", fishPathLine},
		{
			"PowerShell", unixVfox, "", "pwsh:/usr/local/bin/pwsh",
			"/home/me/.config/powershell/Microsoft.PowerShell_profile.ps1", powerShellPathLine,
		},
		{"Bash, vfox on PATH", unixVfox, "/home/me/.local/bin:/usr/bin:/bin", "bash:/usr/bin/bash", "/home/me/.bashrc", bashLine},
		{"Zsh, vfox of the system", "/usr/bin/vfox", "", "zsh:/bin/zsh", "/home/me/.zshrc", zshLine},
	} {
		t.Run(c.name, func(t *testing.T) {
			u := unixWith(c.vfox, c.path)
			shell := shellOf(t, detect(t, u.machine), c.id)
			if shell.Command != c.line || !shell.CanActivate() {
				t.Fatalf("got %+v", shell)
			}
			// Nothing that is passed in is written.
			shell.Command = "rm -rf /"
			result := activate(t, u.machine, shell)
			if want := marker + "\n" + c.line + "\n"; !result.Changed || u.disk.content(c.file) != want {
				t.Errorf("wrote %q, want %q (%+v)", u.disk.content(c.file), want, result)
			}
			if result.Shell.State != shells.StateActive || result.Shell.ActivatedIn != c.file || len(result.Shell.Notes) != 0 {
				t.Errorf("got %+v", result.Shell)
			}
			// What was written is what finding shells says is activated, and activating
			// again changes nothing.
			after := shellOf(t, detect(t, u.machine), c.id)
			if after.State != shells.StateActive || after.ActivatedIn != c.file || len(after.Notes) != 0 || after.Command != c.line {
				t.Errorf("after: %+v", after)
			}
			if again := activate(t, u.machine, after); again.Changed || u.disk.content(c.file) != marker+"\n"+c.line+"\n" {
				t.Errorf("again: %+v %q", again, u.disk.content(c.file))
			}
		})
	}
}

// A line that calls vfox by its name does not activate it where no new shell finds it by that
// name, as the first of these lines, which an earlier version of the application wrote
// for a vfox that it had just installed, shows. Nothing in a startup file is changed.
func TestALineThatCallsVfoxByAnUnknownNameDoesNotActivateIt(t *testing.T) {
	const rc = "/home/me/.bashrc"
	system := "/usr/local/bin:/usr/bin:/bin"
	for _, c := range []struct {
		name, vfox, path string
		files            map[string]string
		active           bool
	}{
		{"the line that was written", unixVfox, system, map[string]string{rc: bashLine}, false},
		{"vfox on PATH", unixVfox, "/home/me/.local/bin:" + system, map[string]string{rc: bashLine}, true},
		{"vfox that is not known", "", system, map[string]string{rc: bashLine}, true},
		{"a line with the path", unixVfox, system, map[string]string{rc: bashPathLine}, true},
		{"a line with the path, unquoted", unixVfox, system, map[string]string{rc: `eval "$(~/.local/bin/vfox activate bash)"`}, true},
		{"a line with the path of Windows", unixVfox, system, map[string]string{rc: `eval "$(C:\bin\vfox activate bash)"`}, true},
		{"both", unixVfox, system, map[string]string{rc: bashLine + "\n" + bashPathLine}, true},
		{"the folder is put on PATH before", unixVfox, system, map[string]string{
			rc: "export PATH=\"$HOME/.local/bin:$PATH\"\n" + bashLine,
		}, true},
		{"the folder is put on PATH, written out", unixVfox, system, map[string]string{
			rc: "PATH=$PATH:/home/me/.local/bin\n" + bashLine,
		}, true},
		{"the folder is put on PATH, with a tilde", unixVfox, system, map[string]string{rc: "PATH=~/.local/bin:$PATH\n" + bashLine}, true},
		{"the folder is put on PATH, with braces", unixVfox, system, map[string]string{rc: "PATH=\"${HOME}/.local/bin:$PATH\"\n" + bashLine}, true},
		{"the folder is put on PATH by a file of the system", unixVfox, system, map[string]string{
			rc: bashLine, "/etc/bash.bashrc": "export PATH=$PATH:/home/me/.local/bin\n",
		}, true},
		{"the folder is only said in a comment", unixVfox, system, map[string]string{rc: "# PATH=$HOME/.local/bin\n" + bashLine}, false},
		{"another folder is put on PATH", unixVfox, system, map[string]string{
			rc: "PATH=$HOME/.local/bin2:$PATH\n" + bashLine,
		}, false},
		{"the folder is no PATH", unixVfox, system, map[string]string{rc: "cd ~/.local/bin\n" + bashLine}, false},
		// A file that the shell does not read does not count.
		{"the folder is put on PATH by a file that is not read", unixVfox, system, map[string]string{
			rc: bashLine, "/home/me/.profile": "PATH=$HOME/.local/bin:$PATH\n",
		}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			u := unixWith(c.vfox, c.path)
			for file, content := range c.files {
				u.disk.set(file, content)
			}
			shell := shellOf(t, detect(t, u.machine), "bash:/usr/bin/bash")
			if c.active {
				if shell.State != shells.StateActive || shell.ActivatedIn != rc || len(shell.Notes) != 0 {
					t.Fatalf("got %+v", shell)
				}
				return
			}
			note, ok := shell.NoteOf(shells.NoteNotOnPath)
			if shell.State != shells.StateInactive || shell.ActivatedIn != rc || !ok || !shell.Blocked() || shell.CanActivate() {
				t.Fatalf("got %+v", shell)
			}
			if note.File != rc || note.Command != bashPathLine || note.Value != "/home/me/.local/bin" || len(shell.Notes) != 1 {
				t.Errorf("got %+v", shell.Notes)
			}
			// It is left as it is, with the note that says why, as the shell that found it
			// has it.
			before := u.disk.content(rc)
			result := activate(t, u.machine, shell)
			if result.Changed || result.Shell.State != shells.StateInactive || u.disk.content(rc) != before ||
				len(result.Shell.Notes) != 1 || result.Shell.Notes[0] != note {
				t.Errorf("got %+v", result)
			}
			// The person puts the line that the note gives in its place, and it is active.
			u.disk.set(rc, strings.ReplaceAll(before, bashLine, note.Command))
			if fixed := shellOf(t, detect(t, u.machine), "bash:/usr/bin/bash"); fixed.State != shells.StateActive || len(fixed.Notes) != 0 {
				t.Errorf("fixed: %+v", fixed)
			}
		})
	}
}

// The note says it for the shell that has the line, of each kind.
func TestEachShellSaysWhenItsLineCallsVfoxByAnUnknownName(t *testing.T) {
	for _, c := range []struct {
		id, file, line, want string
	}{
		{"zsh:/bin/zsh", "/home/me/.zshrc", zshLine, zshPathLine},
		{"fish:/usr/bin/fish", "/home/me/.config/fish/config.fish", fishLine, fishPathLine},
		{
			"pwsh:/usr/local/bin/pwsh", "/home/me/.config/powershell/Microsoft.PowerShell_profile.ps1",
			powerShellLine, powerShellPathLine,
		},
	} {
		u := unixWith(unixVfox, "/usr/bin:/bin")
		u.disk.set(c.file, c.line+"\n")
		shell := shellOf(t, detect(t, u.machine), c.id)
		note, ok := shell.NoteOf(shells.NoteNotOnPath)
		if shell.State != shells.StateInactive || !ok || note.Command != c.want || note.File != c.file {
			t.Errorf("%s: got %+v", c.id, shell)
		}
		// A line that calls vfox by its path is active.
		u.disk.set(c.file, c.want+"\n")
		if shell := shellOf(t, detect(t, u.machine), c.id); shell.State != shells.StateActive || len(shell.Notes) != 0 {
			t.Errorf("%s with the path: got %+v", c.id, shell)
		}
	}
	// What Nushell reads calls vfox by the path that vfox wrote into it.
	u := unixWith(unixVfox, "/usr/bin:/bin")
	u.disk.set("/home/me/.config/nushell/config.nu", "# vfox configuration\n"+nuLine+"\n")
	u.disk.set("/home/me/.config/nushell/vfox.nu", "")
	if shell := shellOf(t, detect(t, u.machine), "nushell:/usr/local/bin/nu"); shell.State != shells.StateActive || len(shell.Notes) != 0 {
		t.Errorf("Nushell: got %+v", shell)
	}
}

// A file that another file of the shell activates vfox in, is judged by its own line.
func TestTheLineOfAnotherFileThatCallsVfoxByAnUnknownName(t *testing.T) {
	u := unixWith(unixVfox, "/usr/bin:/bin")
	u.disk.set("/etc/bash.bashrc", bashLine+"\n")
	shell := shellOf(t, detect(t, u.machine), "bash:/usr/bin/bash")
	note, ok := shell.NoteOf(shells.NoteNotOnPath)
	if !ok || note.File != "/etc/bash.bashrc" || shell.State != shells.StateInactive || shell.ActivatedIn != "/etc/bash.bashrc" {
		t.Fatalf("got %+v", shell)
	}
	// Activating is no better: that line is not the application's to change.
	shell.State = shells.StateInactive
	shell.Notes = nil
	shell.ActivatedIn = "/etc/bash.bashrc"
	result := activate(t, u.machine, shell)
	if result.Changed || result.Shell.State != shells.StateInactive || len(result.Shell.Notes) != 1 || u.disk.content("/home/me/.bashrc") != "(missing)" {
		t.Errorf("got %+v", result)
	}
	// One that has its own line calls it by the path.
	u.disk.set("/home/me/.bashrc", bashPathLine+"\n")
	if shell := shellOf(t, detect(t, u.machine), "bash:/usr/bin/bash"); shell.State != shells.StateActive || shell.ActivatedIn != "/home/me/.bashrc" {
		t.Errorf("got %+v", shell)
	}
}

// A vfox that a person chose by a file of another name is run by its path, and the line
// that does is known again when the shells are found: activating it once is enough.
func TestAnExecutableOfAnotherNameIsActivatedOnce(t *testing.T) {
	t.Run("Unix", func(t *testing.T) {
		u := unixWith("/opt/tools/vfox-1.1.0", "")
		shell := shellOf(t, detect(t, u.machine), "bash:/usr/bin/bash")
		line := `eval "$('/opt/tools/vfox-1.1.0' activate bash)"`
		if shell.Command != line {
			t.Fatalf("got %q", shell.Command)
		}
		activate(t, u.machine, shell)
		after := shellOf(t, detect(t, u.machine), "bash:/usr/bin/bash")
		if after.State != shells.StateActive || after.ActivatedIn != "/home/me/.bashrc" || len(after.Notes) != 0 {
			t.Errorf("got %+v", after)
		}
		if again := activate(t, u.machine, after); again.Changed || u.disk.content("/home/me/.bashrc") != marker+"\n"+line+"\n" {
			t.Errorf("again: %+v %q", again, u.disk.content("/home/me/.bashrc"))
		}
		// Another program than the one that is run is not what it is.
		u.disk.set("/home/me/.bashrc", `eval "$(vfox-1.2.0 activate bash)"`+"\n")
		if got := shellOf(t, detect(t, u.machine), "bash:/usr/bin/bash"); got.State != shells.StateInactive || got.ActivatedIn != "" {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("Windows", func(t *testing.T) {
		w := newWindows()
		w.machine.Vfox = `C:\Tools\vfox-1.1.0.exe`
		shell := shellOf(t, detect(t, w.machine), pwshID)
		line := `Invoke-Expression "$(& 'C:\Tools\vfox-1.1.0.exe' activate pwsh)"`
		if shell.Command != line {
			t.Fatalf("got %q", shell.Command)
		}
		activate(t, w.machine, shell)
		if after := shellOf(t, detect(t, w.machine), pwshID); after.State != shells.StateActive || after.ActivatedIn != profileOf("PowerShell") {
			t.Errorf("got %+v", after)
		}
	})
}

// On Windows, PowerShell calls vfox by its path as Windows writes it, and Git Bash with
// slashes, as vfox writes them into its hooks.
func TestTheLinesOfWindowsCallVfoxByItsPath(t *testing.T) {
	const (
		powerShellPath = `Invoke-Expression "$(& 'C:\Users\me\AppData\Local\Programs\vfox\vfox.exe' activate pwsh)"`
		gitBashPath    = `eval "$('C:/Users/me/AppData/Local/Programs/vfox/vfox.exe' activate bash)"`
		nushellPath    = `^'C:\Users\me\AppData\Local\Programs\vfox\vfox.exe' activate nushell $nu.default-config-dir | save --append $nu.config-path`
	)
	for _, c := range []struct {
		name, path string
		want       map[string]string
	}{
		{"a folder that no PATH has", "", map[string]string{
			pwshID: powerShellPath, "windows-powershell": powerShellPath, gitBashID: gitBashPath, nushellID: nushellPath,
			"cmd": "clink info | findstr scripts",
		}},
		// Windows tells no case apart, and writes a folder with or without a backslash.
		{"the folder is on Path", `;C:\USERS\me\appdata\local\programs\vfox\;`, map[string]string{
			pwshID: powerShellLine, gitBashID: bashLine,
			nushellID: "vfox activate nushell $nu.default-config-dir | save --append $nu.config-path",
		}},
		{"the folder is on Path, quoted", `;"C:\Users\me\AppData\Local\Programs\vfox";`, map[string]string{pwshID: powerShellLine}},
		{"the folder is on Path, with slashes", `;C:/Users/me/AppData/Local/Programs/vfox;`, map[string]string{pwshID: powerShellLine}},
		{"another folder is on Path", `;C:\Users\me\AppData\Local\Programs\vfox2;C:\Users\me\AppData\Local\Programs`, map[string]string{
			pwshID: powerShellPath,
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWindows()
			w.machine.Vfox = windowsVfox
			w.machine.Environment["Path"] += c.path
			found := detect(t, w.machine)
			for id, want := range c.want {
				if got := shellOf(t, found, id).Command; got != want {
					t.Errorf("%s: got %q, want %q", id, got, want)
				}
			}
		})
	}
}

// What the installers of Windows put on the PATH of the machine or of the user, which an application that was started
// before them does not have, is found by name: Program Files, the shims of Scoop and the aliases of the Store; the folder of
// the user that the application installs into, and any other, is asked of the PATH of the machine.
func TestTheFoldersOfTheInstallersOfWindowsAreFoundByName(t *testing.T) {
	for _, c := range []struct {
		vfox   string
		byName bool
	}{
		{`C:\Program Files\vfox\vfox.exe`, true},
		{`C:\Program Files (x86)\vfox\vfox.exe`, true},
		{`c:\program files\vfox\bin\vfox.exe`, true},
		{`C:\Users\me\scoop\shims\vfox.exe`, true},
		{`C:\Users\me\AppData\Local\Microsoft\WindowsApps\vfox.exe`, true},
		{`C:\Program Files2\vfox\vfox.exe`, false},
		{`C:\Users\me\AppData\Local\Programs\vfox\vfox.exe`, false},
		{`D:\tools\vfox.exe`, false},
		{`C:\Users\me\scoop\apps\vfox\current\vfox.exe`, false},
	} {
		w := newWindows()
		w.machine.Vfox = c.vfox
		got := shellOf(t, detect(t, w.machine), pwshID).Command == powerShellLine
		if got != c.byName {
			t.Errorf("%s: found by name %v, want %v", c.vfox, got, c.byName)
		}
	}
}

// A line that calls vfox by its name stays active for a vfox that a package manager installed, whatever the PATH of an
// application of the desktop is.
func TestAPackageManagersVfoxKeepsItsLineActive(t *testing.T) {
	u := unixWith("/opt/homebrew/bin/vfox", "/usr/bin:/bin:/usr/sbin:/sbin")
	u.disk.set("/home/me/.zshrc", zshLine+"\n")
	if shell := shellOf(t, detect(t, u.machine), "zsh:/bin/zsh"); shell.State != shells.StateActive || len(shell.Notes) != 0 || shell.Command != zshLine {
		t.Errorf("got %+v", shell)
	}
}

func TestActivatingOnWindowsWritesTheLineWithThePath(t *testing.T) {
	const powerShellPath = `Invoke-Expression "$(& 'C:\Users\me\AppData\Local\Programs\vfox\vfox.exe' activate pwsh)"`
	const gitBashPath = `eval "$('C:/Users/me/AppData/Local/Programs/vfox/vfox.exe' activate bash)"`
	w := newWindows()
	w.machine.Vfox = windowsVfox
	for _, c := range []struct {
		id, file, line, newline string
	}{
		{pwshID, profileOf("PowerShell"), powerShellPath, "\r\n"},
		{"windows-powershell", profileOf("WindowsPowerShell"), powerShellPath, "\r\n"},
		{gitBashID, windowsHome + `\.bashrc`, gitBashPath, "\n"},
	} {
		shell := shellOf(t, detect(t, w.machine), c.id)
		result := activate(t, w.machine, shell)
		if want := marker + c.newline + c.line + c.newline; !result.Changed || w.disk.content(c.file) != want {
			t.Errorf("%s: wrote %q, want %q (%+v)", c.id, w.disk.content(c.file), want, result)
		}
		after := shellOf(t, detect(t, w.machine), c.id)
		if after.State != shells.StateActive || after.ActivatedIn != c.file || after.Command != c.line {
			t.Errorf("%s after: %+v", c.id, after)
		}
	}
	// A profile that an earlier version wrote.
	earlier := newWindows()
	earlier.machine.Vfox = windowsVfox
	earlier.disk.set(profileOf("PowerShell"), marker+"\r\n"+powerShellLine+"\r\n")
	shell := shellOf(t, detect(t, earlier.machine), pwshID)
	note, ok := shell.NoteOf(shells.NoteNotOnPath)
	if shell.State != shells.StateInactive || !ok || note.Command != powerShellPath || note.Value != `C:\Users\me\AppData\Local\Programs\vfox` {
		t.Errorf("got %+v", shell)
	}
	// A line that names the folder on PATH is run by a new shell.
	earlier.disk.set(profileOf("PowerShell"), "$env:Path += \";$env:LOCALAPPDATA\\Programs\\vfox\"\r\n"+powerShellLine+"\r\n")
	if shell := shellOf(t, detect(t, earlier.machine), pwshID); shell.State != shells.StateActive || len(shell.Notes) != 0 {
		t.Errorf("got %+v", shell)
	}
}

// The ways that a startup file names the folder of vfox, which are not the ones that
// vfox documents for it.
func TestTheWaysThatAStartupFileNamesTheFolderOfVfox(t *testing.T) {
	for _, line := range []string{
		`export PATH="$HOME/.local/bin:$PATH"`,
		`export PATH="${HOME}/.local/bin:${PATH}"`,
		`export PATH=~/.local/bin:$PATH`,
		`set -gx PATH ~/.local/bin $PATH`,
		`fish_add_path /home/me/.local/bin`,
		`path add /home/me/.local/bin`,
		`PATH=$PATH:/home/me/.local/bin # for vfox`,
		`  case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) PATH="$HOME/.local/bin:$PATH";; esac`,
	} {
		u := unixWith(unixVfox, "/usr/bin:/bin")
		u.disk.set("/home/me/.bashrc", line+"\n"+bashLine+"\n")
		if shell := shellOf(t, detect(t, u.machine), "bash:/usr/bin/bash"); shell.State != shells.StateActive {
			t.Errorf("%q: got %+v", line, shell)
		}
	}
	for _, line := range []string{
		`export PATH="$HOME/.local/bin2:$PATH"`,
		`export PATH="$HOME/.local/binary:$PATH"`,
		`export PATH="$HOME/.local/bin.old:$PATH"`,
		`export PATH="/other/home/me/.local/bin:$PATH"`,
		`export PATH="$HOME/bin:$PATH"`,
		`export LOCAL_BIN="$HOME/.local/bin"`,
		`ls /home/me/.local/bin`,
	} {
		u := unixWith(unixVfox, "/usr/bin:/bin")
		u.disk.set("/home/me/.bashrc", line+"\n"+bashLine+"\n")
		if shell := shellOf(t, detect(t, u.machine), "bash:/usr/bin/bash"); shell.State != shells.StateInactive || !slices.Contains(notes(shell), shells.NoteNotOnPath) {
			t.Errorf("%q: got %+v", line, shell)
		}
	}
}
