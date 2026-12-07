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

// Windows PowerShell 5.1 reads a profile that has no byte order mark in the code page of the system. The line
// that activates vfox calls it by its path where the folder of vfox is on no PATH, as it is right after
// "Install vfox", in the folder of the user: with a letter outside ASCII in the name of the user, that line is
// read as other letters, and fails in every new shell, while the application reads the file as UTF-8 and says
// that vfox is activated. None of these tests can run Windows PowerShell: they check the bytes that are written.

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/shells"
)

// userOf is the variables of a user whose profile is in home, as Windows sets them.
func userOf(home string) map[string]string {
	return map[string]string{
		"USERPROFILE": home, "LOCALAPPDATA": home + `\AppData\Local`, "APPDATA": home + `\AppData\Roaming`,
		// The folder of vfox is on no PATH.
		"Path": `C:\Windows\System32`,
	}
}

// asciiOnly fails the test for the first byte of text that is not ASCII, which a file without a byte order mark
// does not carry across the code pages of Windows.
func asciiOnly(t *testing.T, what, text string) {
	t.Helper()
	for i := 0; i < len(text); i++ {
		if text[i] >= 0x80 {
			t.Fatalf("byte %d of %s is %#x, which Windows PowerShell 5.1 reads in the code page of the system: %q", i, what, text[i], text)
		}
	}
}

func TestTheLineOfAWindowsPowerShellProfileIsASCIIWhateverTheNameOfTheUserIs(t *testing.T) {
	const home = `C:\Users\José`
	for _, c := range []struct {
		name, vfox  string
		environment map[string]string
		// call is what follows `& ` in the line.
		call string
	}{
		{
			"a letter with an accent, in the folder of the programs of the user", home + `\AppData\Local\Programs\vfox\vfox.exe`, userOf(home),
			`($env:LOCALAPPDATA + '\Programs\vfox\vfox.exe')`,
		},
		{
			"Chinese characters", `C:\Users\李雷\AppData\Local\Programs\vfox\vfox.exe`, userOf(`C:\Users\李雷`),
			`($env:LOCALAPPDATA + '\Programs\vfox\vfox.exe')`,
		},
		{
			"the folder of the profile of the user", home + `\tools\vfox.exe`, userOf(home),
			`($env:USERPROFILE + '\tools\vfox.exe')`,
		},
		{
			// The program that the person chose, which the application finds in the line by its name.
			"a program that is not called vfox", home + `\bin\vfox-cli.exe`, userOf(home),
			`($env:USERPROFILE + '\bin\vfox-cli.exe')`,
		},
		{
			"a path that Windows writes with the case of the variable other", `c:\users\josé\appdata\local\Programs\vfox\vfox.exe`, userOf(home),
			`($env:LOCALAPPDATA + '\Programs\vfox\vfox.exe')`,
		},
		{
			"a folder that no variable names", `D:\工具\vfox\vfox.exe`, userOf(home),
			`('D:\' + [char]0x5DE5 + [char]0x5177 + '\vfox\vfox.exe')`,
		},
		{
			"a letter after the name of the user", home + `\工具\vfox.exe`, userOf(home),
			`($env:USERPROFILE + '\' + [char]0x5DE5 + [char]0x5177 + '\vfox.exe')`,
		},
		{
			"a quote", `D:\O'Brien\José\vfox.exe`, userOf(home),
			`('D:\O''Brien\Jos' + [char]0x00E9 + '\vfox.exe')`,
		},
		{
			// Two letters in a row would be added as numbers, if no string came before them.
			"a path that starts with such a letter", `工具\vfox.exe`, userOf(home),
			`('' + [char]0x5DE5 + [char]0x5177 + '\vfox.exe')`,
		},
		{
			"a letter that takes two units of UTF-16", `D:\😀\vfox.exe`, userOf(home),
			`('D:\' + [char]0xD83D + [char]0xDE00 + '\vfox.exe')`,
		},
		{
			"the typographic quotes that PowerShell reads as quotes", `D:\‘q’\vfox.exe`, userOf(home),
			`('D:\' + [char]0x2018 + 'q' + [char]0x2019 + '\vfox.exe')`,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWindows()
			w.machine.Vfox = c.vfox
			for name, value := range c.environment {
				w.machine.Environment[name] = value
			}
			line := `Invoke-Expression "$(& ` + c.call + ` activate pwsh)"`
			shell := shellOf(t, detect(t, w.machine), "windows-powershell")
			// What a person copies is what the application writes.
			if shell.Command != line {
				t.Errorf("the line is %q, want %q", shell.Command, line)
			}
			asciiOnly(t, "the line", shell.Command)
			result := activate(t, w.machine, shell)
			profile := profileOf("WindowsPowerShell")
			// A new profile, whose lines end as PowerShell ends them on Windows.
			if want := marker + "\r\n" + line + "\r\n"; !result.Changed || w.disk.content(profile) != want {
				t.Errorf("the profile holds %q, want %q (%+v)", w.disk.content(profile), want, result)
			}
			asciiOnly(t, "the profile", w.disk.content(profile))
			// The application finds its own line again, and does not add it twice.
			after := shellOf(t, detect(t, w.machine), "windows-powershell")
			if after.State != shells.StateActive || after.ActivatedIn != profile || len(after.Notes) != 0 {
				t.Errorf("after: %+v", after)
			}
			if again := activate(t, w.machine, after); again.Changed || w.disk.content(profile) != marker+"\r\n"+line+"\r\n" {
				t.Errorf("again: %+v %q", again, w.disk.content(profile))
			}
		})
	}
}

// A path of ASCII is written as it always was, and so are the lines of the shells that read bytes: the fix is
// for the shell that reads a file by the code page of the system.
func TestTheLineIsAsItWasForAPathOfASCIIAndForOtherShells(t *testing.T) {
	w := newWindows()
	w.machine.Vfox = `C:\Users\me\AppData\Local\Programs\vfox\vfox.exe`
	w.machine.Environment["Path"] = `C:\Windows\System32`
	if got := shellOf(t, detect(t, w.machine), "windows-powershell").Command; got != `Invoke-Expression "$(& 'C:\Users\me\AppData\Local\Programs\vfox\vfox.exe' activate pwsh)"` {
		t.Errorf("a path of ASCII: %q", got)
	}

	const home = `C:\Users\José`
	w = newWindows()
	w.machine.Vfox = home + `\AppData\Local\Programs\vfox\vfox.exe`
	for name, value := range userOf(home) {
		w.machine.Environment[name] = value
	}
	found := detect(t, w.machine)
	if got, want := shellOf(t, found, gitBashID).Command, `eval "$('C:/Users/José/AppData/Local/Programs/vfox/vfox.exe' activate bash)"`; got != want {
		t.Errorf("Git Bash: %q, want %q", got, want)
	}
	// And a PowerShell of the machine of another system keeps the path as it is: it reads UTF-8.
	elsewhere := shells.Machine{OS: "linux", Vfox: "/home/josé/.vfox/vfox", Environment: map[string]string{"PATH": "/usr/bin"}}
	if got := elsewhere.ActivationLine("pwsh"); got != `Invoke-Expression "$(& '/home/josé/.vfox/vfox' activate pwsh)"` {
		t.Errorf("PowerShell elsewhere: %q", got)
	}
}

// What a profile holds, in whatever encoding, stays as it is, and what is added to it is ASCII, which every
// encoding that a profile may have reads alike.
func TestTheLineOfANonASCIIPathIsAppendedToAnyProfileAsASCII(t *testing.T) {
	const home = `C:\Users\José`
	line := `Invoke-Expression "$(& ($env:LOCALAPPDATA + '\Programs\vfox\vfox.exe') activate pwsh)"`
	profile := profileOf("WindowsPowerShell")
	for _, c := range []struct{ name, before, added string }{
		// What Windows PowerShell wrote in the code page of the system, a letter of Windows-1252 among it.
		{"the code page of the system", "# caf\xe9\r\n", "\r\n" + marker + "\r\n" + line + "\r\n"},
		{"UTF-8 without a mark", "# café\r\n", "\r\n" + marker + "\r\n" + line + "\r\n"},
		{"UTF-8 with a mark", "\ufeff# café\r\n", "\r\n" + marker + "\r\n" + line + "\r\n"},
		{"an empty file", "", marker + "\r\n" + line + "\r\n"},
		{"UTF-16", utf16Text("# café\r\n", binary.LittleEndian, []byte{0xFF, 0xFE}),
			utf16Text("\r\n"+marker+"\r\n"+line+"\r\n", binary.LittleEndian, nil)},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWindows()
			w.machine.Vfox = home + `\AppData\Local\Programs\vfox\vfox.exe`
			for name, value := range userOf(home) {
				w.machine.Environment[name] = value
			}
			w.disk.set(profile, c.before)
			activate(t, w.machine, shellOf(t, detect(t, w.machine), "windows-powershell"))
			got := w.disk.content(profile)
			if got != c.before+c.added {
				t.Errorf("got %q, want %q", got, c.before+c.added)
			}
			if !strings.HasPrefix(got, c.before) {
				t.Error("what the profile held was changed")
			}
			if strings.HasPrefix(c.name, "UTF-16") {
				return
			}
			asciiOnly(t, "what was added", got[len(c.before):])
		})
	}
}
