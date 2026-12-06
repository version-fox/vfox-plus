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

package vfox

import (
	"slices"
	"strings"
)

// ActivationKind says how an Activation is carried out.
type ActivationKind string

// The kinds of activations.
const (
	// ActivationStartup: the command is a line for the startup file of the shell.
	ActivationStartup ActivationKind = "startup"
	// ActivationOnce: the command is run once in the shell, and changes its startup
	// file itself.
	ActivationOnce ActivationKind = "once"
	// ActivationScript: the command shows a directory, into which the script at URL
	// goes.
	ActivationScript ActivationKind = "script"
)

// Activation is how a shell comes to use the versions that vfox selects, as the
// quick start of vfox says it (<https://vfox.dev/guides/quick-start.html>).
type Activation struct {
	// Shell is the name that `vfox activate` knows the shell by.
	Shell string `json:"shell"`
	// Name is what the shell is called.
	Name string `json:"name"`
	// Kind says what the command is for.
	Kind ActivationKind `json:"kind"`
	// File is the startup file of an ActivationStartup.
	File string `json:"file,omitempty"`
	// Command is the line or the command.
	Command string `json:"command"`
	// URL is the script of an ActivationScript.
	URL string `json:"url,omitempty"`
}

// activations are the shells that `vfox activate` knows, by name.
var activations = map[string]Activation{
	"bash": {Shell: "bash", Name: "Bash", Kind: ActivationStartup, File: "~/.bashrc", Command: `eval "$(vfox activate bash)"`},
	"zsh":  {Shell: "zsh", Name: "Zsh", Kind: ActivationStartup, File: "~/.zshrc", Command: `eval "$(vfox activate zsh)"`},
	"fish": {Shell: "fish", Name: "fish", Kind: ActivationStartup, File: "~/.config/fish/config.fish", Command: "vfox activate fish | source"},
	"pwsh": {Shell: "pwsh", Name: "PowerShell", Kind: ActivationStartup, File: "$PROFILE", Command: `Invoke-Expression "$(vfox activate pwsh)"`},
	"nushell": {
		Shell: "nushell", Name: "Nushell", Kind: ActivationOnce,
		Command: "vfox activate nushell $nu.default-config-dir | save --append $nu.config-path",
	},
	"clink": {
		Shell: "clink", Name: "Clink", Kind: ActivationScript, Command: "clink info | findstr scripts",
		URL: "https://github.com/version-fox/vfox/blob/main/internal/shell/clink_vfox.lua",
	},
}

// ActivationOf is how the shell that `vfox activate` calls shell is activated,
// as the quick start says it: its File is written as there, such as ~/.bashrc.
// Package shells finds the shells of a machine and their files.
func ActivationOf(shell string) (Activation, bool) {
	activation, ok := activations[shell]
	return activation, ok
}

// Calling is the activation that runs the vfox at executable, a whole path on a
// machine of goos, instead of `vfox` by its name. A new shell finds vfox by its
// name only where its folder is on PATH, which is not so for the folder of the
// user that the application installs vfox into; the hooks that `vfox activate`
// prints call vfox by the path that it was started by, so the line that starts
// them is all that has to say where vfox is. The path is quoted as the shell
// reads a word: Bash and Zsh take a path of Windows (Git Bash) with slashes, as
// vfox writes it into its hooks. An executable that is not a path that fits on
// a line, and the script of Clink, leave the activation as it is.
func (a Activation) Calling(executable, goos string) Activation {
	call, ok := callOf(a.Shell, executable, goos)
	if !ok || a.Kind == ActivationScript {
		return a
	}
	a.Command = strings.Replace(a.Command, "vfox activate ", call+" activate ", 1)
	return a
}

// callOf is how the shell that `vfox activate` calls shell runs the program at
// executable.
func callOf(shell, executable, goos string) (string, bool) {
	if executable == "" || strings.ContainsAny(executable, "\r\n\x00") {
		return "", false
	}
	switch shell {
	case "bash", "zsh":
		if goos == "windows" {
			executable = strings.ReplaceAll(executable, `\`, "/")
		}
		return quoted(executable), true
	case "fish":
		return "'" + strings.NewReplacer(`\`, `\\`, "'", `\'`).Replace(executable) + "'", true
	case "pwsh":
		// Typographic single quotes close a string of PowerShell, too.
		return "& '" + strings.NewReplacer("'", "''", "‘", "‘‘", "’", "’’",
			"‚", "‚‚", "‛", "‛‛").Replace(executable) + "'", true
	case "nushell":
		// A string with single quotes is raw, and holds no single quote.
		if !strings.Contains(executable, "'") {
			return "^'" + executable + "'", true
		}
		return `^"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(executable) + `"`, true
	}
	return "", false
}

// quoted is word as a word of a shell of the family of sh, in single quotes.
func quoted(word string) string {
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

// Activations are the ways to activate vfox in the shells of an operating system,
// as runtime.GOOS names it. The first is the one to offer: the shell that the
// environment names in SHELL, or the usual one of the system (PowerShell on
// Windows, Zsh on macOS and Bash elsewhere).
func Activations(goos string, environment map[string]string) []Activation {
	var shells []string
	switch goos {
	case "windows":
		shells = []string{"pwsh", "bash", "clink", "nushell"}
	case "darwin":
		shells = []string{"zsh", "bash", "fish", "nushell", "pwsh"}
	default:
		shells = []string{"bash", "zsh", "fish", "nushell", "pwsh"}
	}
	if own := shellName(environment["SHELL"]); slices.Contains(shells, own) {
		shells = slices.Insert(slices.DeleteFunc(shells, func(shell string) bool { return shell == own }), 0, own)
	}
	result := make([]Activation, len(shells))
	for i, shell := range shells {
		result[i] = activations[shell]
	}
	return result
}

// shellName is the name that `vfox activate` knows the shell at path by, such as
// `/usr/bin/nu` for nushell, or what the file is called for any other.
func shellName(path string) string {
	name := path[strings.LastIndexAny(path, `/\`)+1:]
	name = strings.TrimSuffix(strings.ToLower(name), ".exe")
	if name == "nu" {
		return "nushell"
	}
	return name
}
