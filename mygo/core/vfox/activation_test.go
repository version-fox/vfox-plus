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

package vfox_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

func shells(activations []vfox.Activation) []string {
	var result []string
	for _, activation := range activations {
		result = append(result, activation.Shell)
	}
	return result
}

func TestActivationsOfferTheShellOfThePersonFirst(t *testing.T) {
	for _, test := range []struct {
		goos, shell string
		want        []string
	}{
		{"linux", "", []string{"bash", "zsh", "fish", "nushell", "pwsh"}},
		{"linux", "/usr/bin/zsh", []string{"zsh", "bash", "fish", "nushell", "pwsh"}},
		{"linux", "/usr/local/bin/fish", []string{"fish", "bash", "zsh", "nushell", "pwsh"}},
		{"linux", "/home/user/.cargo/bin/nu", []string{"nushell", "bash", "zsh", "fish", "pwsh"}},
		{"linux", "/bin/dash", []string{"bash", "zsh", "fish", "nushell", "pwsh"}},
		{"freebsd", "", []string{"bash", "zsh", "fish", "nushell", "pwsh"}},
		{"darwin", "", []string{"zsh", "bash", "fish", "nushell", "pwsh"}},
		{"darwin", "/bin/bash", []string{"bash", "zsh", "fish", "nushell", "pwsh"}},
		{"windows", "", []string{"pwsh", "bash", "clink", "nushell"}},
		{"windows", `C:\Program Files\Git\usr\bin\bash.exe`, []string{"bash", "pwsh", "clink", "nushell"}},
		{"windows", "/usr/bin/fish", []string{"pwsh", "bash", "clink", "nushell"}},
	} {
		environment := map[string]string{"SHELL": test.shell}
		if got := shells(vfox.Activations(test.goos, environment)); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s with SHELL=%q: got %v, want %v", test.goos, test.shell, got, test.want)
		}
	}
}

// Every activation says what its kind needs, and the commands are those of the quick
// start of vfox.
func TestActivationsAreComplete(t *testing.T) {
	seen := map[string]vfox.Activation{}
	for _, goos := range []string{"linux", "darwin", "windows"} {
		for _, activation := range vfox.Activations(goos, nil) {
			seen[activation.Shell] = activation
		}
	}
	for shell, activation := range seen {
		if activation.Name == "" || activation.Command == "" {
			t.Errorf("%s: %#v lacks a name or a command", shell, activation)
		}
		if (activation.Kind == vfox.ActivationStartup) != (activation.File != "") {
			t.Errorf("%s: only a line for a startup file names one: %#v", shell, activation)
		}
		if (activation.Kind == vfox.ActivationScript) != strings.HasPrefix(activation.URL, "https://") {
			t.Errorf("%s: only a script has an address: %#v", shell, activation)
		}
		if activation.Kind != vfox.ActivationScript && !strings.Contains(activation.Command, "vfox activate "+shell) {
			t.Errorf("%s: %q activates another shell", shell, activation.Command)
		}
	}
	if got := seen["pwsh"].Command; got != `Invoke-Expression "$(vfox activate pwsh)"` {
		t.Errorf("got %q", got)
	}
}

// A new shell finds vfox by its name only where its folder is on PATH. Where it is
// not, each activation runs the program by its whole path, quoted as the shell
// reads a word, and says nothing else differently.
func TestActivationsCallVfoxByItsPath(t *testing.T) {
	for _, test := range []struct {
		shell, goos, executable, want string
	}{
		{"bash", "linux", "/home/u/.local/bin/vfox", `eval "$('/home/u/.local/bin/vfox' activate bash)"`},
		{"zsh", "darwin", "/Users/u/.local/bin/vfox", `eval "$('/Users/u/.local/bin/vfox' activate zsh)"`},
		{"fish", "linux", "/home/u/.local/bin/vfox", `'/home/u/.local/bin/vfox' activate fish | source`},
		{"pwsh", "linux", "/home/u/.local/bin/vfox", `Invoke-Expression "$(& '/home/u/.local/bin/vfox' activate pwsh)"`},
		{
			"pwsh", "windows", `C:\Users\u\AppData\Local\Programs\vfox\vfox.exe`,
			`Invoke-Expression "$(& 'C:\Users\u\AppData\Local\Programs\vfox\vfox.exe' activate pwsh)"`,
		},
		// Git Bash takes a path of Windows with slashes, as vfox writes it into its hooks.
		{
			"bash", "windows", `C:\Users\u\AppData\Local\Programs\vfox\vfox.exe`,
			`eval "$('C:/Users/u/AppData/Local/Programs/vfox/vfox.exe' activate bash)"`,
		},
		{
			"nushell", "linux", "/home/u/.local/bin/vfox",
			`^'/home/u/.local/bin/vfox' activate nushell $nu.default-config-dir | save --append $nu.config-path`,
		},
		// A folder with a space, and one with a quote, each the way its shell has it.
		{"bash", "linux", "/home/my user/bin/vfox", `eval "$('/home/my user/bin/vfox' activate bash)"`},
		{"bash", "linux", "/home/o'neil/bin/vfox", `eval "$('/home/o'\''neil/bin/vfox' activate bash)"`},
		{"fish", "linux", `/home/o'neil/b\in/vfox`, `'/home/o\'neil/b\\in/vfox' activate fish | source`},
		{"pwsh", "windows", `C:\Users\o'neil\vfox.exe`, `Invoke-Expression "$(& 'C:\Users\o''neil\vfox.exe' activate pwsh)"`},
		{"pwsh", "windows", "C:\\Users\\o\u2019neil\\vfox.exe", "Invoke-Expression \"$(& 'C:\\Users\\o\u2019\u2019neil\\vfox.exe' activate pwsh)\""},
		{
			"nushell", "linux", "/home/o'neil/bin/vfox",
			`^"/home/o'neil/bin/vfox" activate nushell $nu.default-config-dir | save --append $nu.config-path`,
		},
	} {
		activation, ok := vfox.ActivationOf(test.shell)
		if !ok {
			t.Fatalf("no activation of %s", test.shell)
		}
		called := activation.Calling(test.executable, test.goos)
		if called.Command != test.want {
			t.Errorf("%s on %s: got %q, want %q", test.shell, test.goos, called.Command, test.want)
		}
		// Nothing but the command changes.
		called.Command = activation.Command
		if called != activation {
			t.Errorf("%s on %s: %#v is not %#v", test.shell, test.goos, called, activation)
		}
	}
}

// What cannot be written on a line, and what is no line, is left as vfox says it.
func TestActivationsThatCannotCallVfoxByItsPathStayAsTheyAre(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish", "pwsh", "nushell", "clink"} {
		activation, _ := vfox.ActivationOf(shell)
		for _, executable := range []string{"", "/home/u/new\nline/vfox", "/home/u/\rvfox", "/home/u/nul\x00/vfox"} {
			if got := activation.Calling(executable, "linux"); got != activation {
				t.Errorf("%s with %q: got %#v", shell, executable, got)
			}
		}
	}
	clink, _ := vfox.ActivationOf("clink")
	if got := clink.Calling(`C:\Users\u\vfox.exe`, "windows"); got != clink {
		t.Errorf("the script of Clink: got %#v", got)
	}
}
