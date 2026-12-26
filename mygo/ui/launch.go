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

// What the application starts on the computer of the person, outside of vfox: a terminal in the environment of a
// version (`vfox exec`) and the editor of the person on a project (docs/en/dev/ui-spec.md#exec-and-the-editor).

package ui

import (
	"errors"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
)

// launch is a program with its arguments, as the system starts it.
type launch struct {
	name string
	args []string
}

// startProgram starts the program without waiting for it; it is a variable so that the tests see what would run.
var startProgram = func(l launch, directory string) error {
	command := exec.Command(l.name, l.args...) //nolint:gosec // The terminal and the editor of the person, with what they named.
	command.Dir = directory
	if err := command.Start(); err != nil {
		return err
	}
	go func() { _ = command.Wait() }()
	return nil
}

// lookPath finds a program on the PATH of the application; it is a variable so that the tests choose what is installed.
var lookPath = exec.LookPath

// plainWord is a word that a shell reads as the characters that it has, and nothing more.
var plainWord = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// cmdSpecials are the characters that cmd.exe reads as more than text in a command line: the operators that join, redirect and
// group commands, its escape, the quote, and the two that it expands even between quotes, the percent sign and, where it is on,
// the delayed expansion.
const cmdSpecials = "&|^<>()%!\""

// quoteWord writes word as one word of a command line of the shell of goos, as it is written where it is copied to: single quotes
// where the shell is one of Unix, and double quotes where it is cmd.exe, which the other shells of Windows read the same for the
// words that are quoted by it (a word with a $ or a backtick is not one of them, which the versions that vfox takes have none of).
func quoteWord(goos, word string) string {
	if goos == "windows" {
		return quoteForCmd(word)
	}
	if word != "" && plainWord.MatchString(word) {
		return word
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

// quoteForCmd writes word as one word of a command line of cmd.exe: as it is where it has nothing that cmd reads as more than
// text, and between double quotes where it has, which hold the operators of cmd back. A quote in it is written twice, as every
// shell of Windows reads a pair of them between quotes as one. What is between quotes is taken as it is, so that the caret is not
// written twice as it is outside of them; and the percent sign cannot be held back from a command line that is typed, which is why
// a word that has one is never started with (unsafeForCmd), only quoted for the person to read where it is copied.
func quoteForCmd(word string) string {
	if word != "" && plainWord.MatchString(word) && !strings.ContainsAny(word, cmdSpecials) {
		return word
	}
	return `"` + strings.ReplaceAll(word, `"`, `""`) + `"`
}

// unsafeForCmd says whether word has what cmd.exe reads as more than text, and that the quoting that Go does for a program (which
// is that of CommandLineToArgvW, not of cmd) does not hold back: the operators, the escape, the percent sign, the delayed
// expansion, the quote, and the line breaks. The parentheses are not among them: they end nothing where no operator comes
// before them, and a path of Program Files (x86) is one that people have.
func unsafeForCmd(word string) bool {
	return strings.ContainsFunc(word, func(r rune) bool { return r < ' ' || strings.ContainsRune("&|^<>%!\"", r) })
}

// execArguments are the arguments of `vfox exec` that run what follows them in the environment of the version.
func execArguments(sdk, version string) []string { return []string{"exec", sdk + "@" + version, "--"} }

// execCommandLine is the command line that runs a command in the environment of the version of the plugin, which the
// person types after it: `vfox exec nodejs@22.21.0 -- `.
func execCommandLine(goos, sdk, version string) string {
	words := []string{"vfox"}
	for _, argument := range execArguments(sdk, version) {
		words = append(words, quoteWord(goos, argument))
	}
	return strings.Join(words, " ") + " "
}

// terminalPrograms are the terminals that Linux has, in the order that they are tried, with how each takes the program that
// it runs: after the flag, or, with none, as it is.
var terminalPrograms = []struct{ name, flag string }{
	{"x-terminal-emulator", "-e"}, {"gnome-terminal", "--"}, {"konsole", "-e"}, {"xfce4-terminal", "-x"},
	{"kitty", ""}, {"alacritty", "-e"}, {"xterm", "-e"},
}

// terminalLaunch is how the terminal of goos is started to run the program with its arguments: the simplest way of each
// system, and false where there is none, or where the words would be read by the shell that starts them as more than they say
// (windows). found says which programs are there, and program is what the terminal runs.
func terminalLaunch(goos string, found func(name string) bool, program []string) (launch, bool) {
	switch goos {
	case "windows":
		// cmd reads the line before the program does, and Go quotes the words for the program, so that a word with an operator of
		// cmd in it, such as the version of a plugin that was named &calc, would be a command of its own: nothing is started with
		// it, and the command is left to be copied.
		if slices.ContainsFunc(program, unsafeForCmd) {
			return launch{}, false
		}
		// start opens a console of its own for the program, which is the shell of the environment.
		return launch{name: "cmd", args: append([]string{"/c", "start", "vfox exec"}, program...)}, true
	case "darwin":
		words := make([]string, len(program))
		for i, word := range program {
			words[i] = quoteWord(goos, word)
		}
		script := strings.ReplaceAll(strings.ReplaceAll(strings.Join(words, " "), `\`, `\\`), `"`, `\"`)
		return launch{name: "osascript", args: []string{
			"-e", `tell application "Terminal" to do script "` + script + `"`, "-e", `tell application "Terminal" to activate`,
		}}, true
	}
	for _, terminal := range terminalPrograms {
		if !found(terminal.name) {
			continue
		}
		args := program
		if terminal.flag != "" {
			args = append([]string{terminal.flag}, program...)
		}
		return launch{name: terminal.name, args: args}, true
	}
	return launch{}, false
}

// shellOfPerson is the program of the shell that opens in the terminal of an environment.
func shellOfPerson(goos string) string {
	if goos == "windows" {
		return "cmd"
	}
	if shell := os.Getenv("SHELL"); shell != "" {
		return shell
	}
	return "sh"
}

// openTerminalIn starts a terminal whose shell runs in the environment of the version of the plugin, with vfox as the
// executable names it. It says why it could not.
func openTerminalIn(goos, executable, sdk, version, directory string) error {
	program := append([]string{executable}, execArguments(sdk, version)...)
	program = append(program, shellOfPerson(goos))
	started, ok := terminalLaunch(goos, func(name string) bool { _, err := lookPath(name); return err == nil }, program)
	if !ok {
		return errors.New("no terminal was found")
	}
	return startProgram(started, directory)
}

// splitCommand splits the command of the editor into words, as a shell does for the simple cases: spaces separate the
// words, and quotes, single or double, keep one together.
func splitCommand(text string) ([]string, error) {
	var words []string
	var word strings.Builder
	var quote rune
	started := false
	for _, r := range text {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, started = r, true
		case r == ' ' || r == '\t':
			if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
		default:
			word.WriteRune(r)
			started = true
		}
	}
	if quote != 0 {
		return nil, errors.New("a quote is not closed")
	}
	if started {
		words = append(words, word.String())
	}
	return words, nil
}

// editorLaunch is how the editor named by command opens the folder: the folder is its last argument.
func editorLaunch(command, folder string) (launch, error) {
	words, err := splitCommand(command)
	if err != nil {
		return launch{}, err
	}
	if len(words) == 0 {
		return launch{}, errors.New("no editor is set")
	}
	return launch{name: words[0], args: append(words[1:], folder)}, nil
}
