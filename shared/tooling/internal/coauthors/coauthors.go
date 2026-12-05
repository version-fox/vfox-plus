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

// Package coauthors implements `vfxtool check-coauthors`, the check of the repository workflow that refuses a commit
// whose message names an AI agent or tool as its co-author (AGENTS.md).
//
// It matches the names and the addresses that the tools write in the trailer Co-authored-by, whole, so that a person
// whose name or address holds the name of a tool is not taken for one: Claude Martin, Devin Smith, Gemini Chen, or an
// address at raider.example.org.
package coauthors

import (
	"errors"
	"flag"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"
)

const usage = "Usage: check-coauthors [--root DIR] <revision range>"

// toolAddresses are the addresses that AI agents and tools write in the trailer, in lowercase.
var toolAddresses = []string{
	"noreply@anthropic.com",                          // Claude Code, whatever model it names
	"81847+claude@users.noreply.github.com",          // Claude, the account of Anthropic
	"noreply@openai.com",                             // Codex
	"codex@openai.com",                               // Codex
	"267193182+codex@users.noreply.github.com",       // Codex, the account of OpenAI
	"noreply@opencode.ai",                            // opencode
	"cursoragent@cursor.com",                         // Cursor
	"199161495+cursoragent@users.noreply.github.com", // Cursor, its account
	"copilot@github.com",                             // GitHub Copilot, in VS Code and in its command line
	"noreply@aider.chat",                             // aider
	"gemini-code-assist@google.com",                  // Gemini
	"gemini-cli-agent@google.com",                    // Gemini CLI
}

// toolBots are the accounts of GitHub of the apps and bots of those tools, whose addresses are
// ID+LOGIN@users.noreply.github.com, in lowercase.
var toolBots = []string{
	"chatgpt-codex-connector[bot]",
	"claude[bot]",
	"copilot",
	"copilot[bot]",
	"copilot-swe-agent[bot]",
	"cursor[bot]",
	"devin-ai-integration[bot]",
	"gemini-code-assist[bot]",
	"google-labs-jules[bot]",
	"opencode-agent[bot]",
}

// toolNames are the names that the tools write, in lowercase. A name that a person has, such as Claude, Devin or
// Gemini, is not one of them.
var toolNames = append([]string{
	"aider",
	"claude code",
	"codex",
	"copilot app",
	"copilot autofix powered by ai",
	"cursor",
	"cursor agent",
	"gemini cli",
	"gemini-cli",
	"gemini-code-assist",
	"github copilot",
	"opencode",
}, toolBots...)

// modelName is a name that a tool writes with the model that it used: aider (gpt-4o), Claude Opus 4.5.
var modelName = regexp.MustCompile(`^(aider \(.*\)|claude (fable|haiku|opus|sonnet) [0-9].*)$`)

// trailer is a line that names a co-author, as git reads it at the start of a line of the message.
var trailer = regexp.MustCompile(`(?i)^co-authored-by[ \t]*:(.*)$`)

// botAddress is the address that GitHub gives an account for its commits.
var botAddress = regexp.MustCompile(`^(?:[0-9]+\+)?(.+)@users\.noreply\.github\.com$`)

// Run implements `check-coauthors [--root DIR] <revision range>`: it reads the messages of the commits of the range,
// writes an annotation for each line that names an AI agent or tool as a co-author, and fails when there is one.
func Run(args []string) error {
	flags := flag.NewFlagSet("check-coauthors", flag.ContinueOnError)
	root := flags.String("root", ".", "the checkout")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 || strings.HasPrefix(flags.Arg(0), "-") {
		return errors.New(usage)
	}
	// Each commit starts with a NUL, then its object name and a line break, then its message.
	command := exec.Command("git", "-C", *root, "log", "--format=%x00%H%n%B", flags.Arg(0), "--") //nolint:gosec // The range that the argument names, which is no option.
	out, err := command.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return fmt.Errorf("git log %s: %s", flags.Arg(0), strings.TrimSpace(string(exit.Stderr)))
		}
		return fmt.Errorf("git log %s: %w", flags.Arg(0), err)
	}
	named := 0
	for _, commit := range strings.Split(string(out), "\x00") {
		hash, message, _ := strings.Cut(commit, "\n")
		for _, line := range Find(message) {
			named++
			fmt.Printf("::error::the commit %s names an AI agent or tool as its co-author: %s\n", hash, line)
		}
	}
	if named > 0 {
		return errors.New("a commit names an AI agent or tool as its co-author: a commit carries the people who wrote and reviewed it")
	}
	return nil
}

// Find returns the lines of a commit message that name an AI agent or tool as a co-author.
func Find(message string) []string {
	var found []string
	for _, line := range strings.Split(message, "\n") {
		line = strings.TrimRight(line, "\r")
		match := trailer.FindStringSubmatch(line)
		if match != nil && namesATool(match[1]) {
			found = append(found, line)
		}
	}
	return found
}

// namesATool reports whether the value of the trailer, a name with an address in angle brackets, names an AI agent or
// tool.
func namesATool(value string) bool {
	name, address := splitCoauthor(value)
	if slices.Contains(toolAddresses, address) {
		return true
	}
	if bot := botAddress.FindStringSubmatch(address); bot != nil && slices.Contains(toolBots, bot[1]) {
		return true
	}
	return slices.Contains(toolNames, name) || modelName.MatchString(name)
}

// splitCoauthor reads the name and the address of a co-author, both in lowercase: "Name <address>", or an address
// without its brackets, as a tool that writes the trailer by hand may leave them out.
func splitCoauthor(value string) (name, address string) {
	value = strings.ToLower(strings.TrimSpace(value))
	if open := strings.LastIndexByte(value, '<'); open >= 0 {
		address, _, _ = strings.Cut(value[open+1:], ">")
		name = value[:open]
	} else {
		var words []string
		for _, word := range strings.Fields(value) {
			if strings.Contains(word, "@") {
				address = word
				continue
			}
			words = append(words, word)
		}
		name = strings.Join(words, " ")
	}
	return strings.Join(strings.Fields(name), " "), strings.TrimSpace(address)
}
