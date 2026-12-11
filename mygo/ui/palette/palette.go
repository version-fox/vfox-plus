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

// Package palette decides what the command palette shows for what is typed (docs/en/dev/ui-spec.md#keyboard): which of
// the commands, SDKs, projects and plugins match, and what words such as "use go", "install java 21" or "打开 api" ask
// for. It draws nothing and runs nothing: the application gives it the entries and the names, and acts on its answers.
package palette

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Group is the group of the palette that an entry is listed in.
type Group int

// The groups, in the order that they are listed in. GroupAsked holds what the words ask for (Parse).
const (
	GroupAsked Group = iota
	GroupCommands
	GroupSdks
	GroupProjects
	GroupPlugins
)

// Entry is something that the palette can run.
type Entry struct {
	// ID tells the entries apart.
	ID    string
	Group Group
	// Title is what the entry says it does, and Subtitle the line under it.
	Title, Subtitle string
	// Words are other words that find the entry, such as the names of a command in another language.
	Words []string
}

// Verb is what the words of a query ask to do, VerbNone where they name no action.
type Verb int

// The verbs.
const (
	VerbNone Verb = iota
	VerbUse
	VerbInstall
	VerbOpen
	VerbAdd
)

// verbs are the words that name an action, in English and in Chinese.
var verbs = map[string]Verb{
	"use": VerbUse, "switch": VerbUse, "使用": VerbUse, "切换": VerbUse, "用": VerbUse,
	"install": VerbInstall, "get": VerbInstall, "安装": VerbInstall, "装": VerbInstall,
	"open": VerbOpen, "show": VerbOpen, "打开": VerbOpen,
	"add": VerbAdd, "添加": VerbAdd,
}

// Intent is what a query asks for: an action, if it names one, what it is about, and the version that it names.
type Intent struct {
	Verb             Verb
	Subject, Version string
}

// Parse reads a query as an intent: an optional verb, a name, and a version, which a number or an @ starts, such as
// "install java 21", "node@24", "use go" or "安装 node 24". A name may have several words, as that of a project.
func Parse(query string) Intent {
	words := strings.Fields(query)
	var intent Intent
	if len(words) == 0 {
		return intent
	}
	first := strings.ToLower(words[0])
	switch {
	case verbs[first] != VerbNone && len(words) > 1:
		intent.Verb, words = verbs[first], words[1:]
	default:
		// Chinese writes a verb against the name that follows it: 安装node.
		for _, verb := range []string{"使用", "切换", "安装", "打开", "添加"} {
			if rest, ok := strings.CutPrefix(words[0], verb); ok && rest != "" {
				intent.Verb, words[0] = verbs[verb], rest
				break
			}
		}
	}
	// "add plugin zig" and "install plugin zig" name the plugin.
	if len(words) > 1 && (strings.EqualFold(words[0], "plugin") || words[0] == "插件") {
		words = words[1:]
	}
	if last := len(words) - 1; last >= 0 {
		if name, version, found := strings.Cut(words[last], "@"); found {
			if name == "" {
				words = words[:last]
			} else {
				words[last] = name
			}
			intent.Version = version
		} else if last > 0 && startsVersion(words[last]) {
			intent.Version, words = words[last], words[:last]
		}
	}
	intent.Subject = strings.Join(words, " ")
	return intent
}

// startsVersion reports whether word starts as a version does, with a digit, or with v and a digit.
func startsVersion(word string) bool {
	word = strings.TrimPrefix(strings.ToLower(word), "v")
	first, _ := utf8.DecodeRuneInString(word)
	return unicode.IsDigit(first)
}

// shortNames are the names that people give SDKs besides those of their plugins.
var shortNames = map[string][]string{
	"nodejs": {"node", "js"}, "golang": {"go"}, "python": {"py"}, "java": {"jdk"}, "dotnet": {".net"},
	"flutter": {"flt"}, "kotlin": {"kt"}, "elixir": {"ex"}, "erlang": {"erl"}, "php": {"php"},
}

// MatchNames are the names among names that subject names: one that is the name, or the short name of it, and else those
// that start with subject, the shortest first.
func MatchNames(subject string, names []string) []string {
	wanted := strings.ToLower(strings.TrimSpace(subject))
	if wanted == "" {
		return nil
	}
	var exact, prefix []string
	for _, name := range names {
		lower := strings.ToLower(name)
		switch {
		case lower == wanted || slices.Contains(shortNames[lower], wanted):
			exact = append(exact, name)
		case strings.HasPrefix(lower, wanted):
			prefix = append(prefix, name)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	slices.SortStableFunc(prefix, func(a, b string) int { return len(a) - len(b) })
	return prefix
}

// MatchVersions are the versions among versions that part names, in their order: those whose numbers start with the
// numbers of part, as 21 names 21.0.8 and 2.1 does not name 2.10, or else those that hold it, which held reports. An
// empty part names all.
func MatchVersions(part string, versions []string) (found []string, held bool) {
	part = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(part), "v"))
	if part == "" {
		return slices.Clone(versions), false
	}
	var numbered, holding []string
	for _, version := range versions {
		lower := strings.ToLower(strings.TrimPrefix(version, "v"))
		if rest, ok := strings.CutPrefix(lower, part); ok && (rest == "" || strings.ContainsRune(".-+_", rune(rest[0]))) {
			numbered = append(numbered, version)
		} else if strings.Contains(lower, part) {
			holding = append(holding, version)
		}
	}
	if len(numbered) > 0 {
		return numbered, false
	}
	return holding, len(holding) > 0
}

// Score says how well entry answers query, higher the better, and whether it does at all: every word of the query has to
// be found in the title or the words of the entry, best at the start of a word. A title that starts with the whole query
// answers it best, as well as any other that does.
func Score(query string, entry Entry) (int, bool) {
	wanted := strings.Fields(strings.ToLower(query))
	if len(wanted) == 0 {
		return 0, true
	}
	title := strings.ToLower(entry.Title)
	if strings.HasPrefix(title, strings.Join(wanted, " ")) {
		return phraseScore, true
	}
	texts := append([]string{title}, lowered(entry.Words)...)
	score := 0
	for _, word := range wanted {
		best := 0
		for i, text := range texts {
			found := 0
			switch {
			case text == word:
				found = 100
			case strings.HasPrefix(text, word):
				found = 60
			case startsWord(text, word):
				found = 40
			case strings.Contains(text, word):
				found = 20
			}
			// What the title says counts for more than the other words of the entry.
			if found > 0 && i == 0 {
				found += 5
			}
			best = max(best, found)
		}
		if best == 0 {
			return 0, false
		}
		score += best
	}
	return score, true
}

// phraseScore is the score of a title that starts with the whole query, above any that the words of a query add up to.
const phraseScore = 1 << 20

// lowered are the words in lower case.
func lowered(words []string) []string {
	lower := make([]string, len(words))
	for i, word := range words {
		lower[i] = strings.ToLower(word)
	}
	return lower
}

// startsWord reports whether word starts one of the words of text.
func startsWord(text, word string) bool {
	return slices.ContainsFunc(strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("-_/.:@", r) }),
		func(each string) bool { return strings.HasPrefix(each, word) })
}

// Filter are the entries that answer query, by group in the order of the groups, the best of a group first and those
// that answer as well in the order that they came in, at most limits[group] of a group; a group without a limit lists all.
func Filter(query string, entries []Entry, limits map[Group]int) []Entry {
	type scored struct {
		entry Entry
		score int
	}
	var found []scored
	for _, entry := range entries {
		// What the words ask for is listed as it is: it answers them.
		if entry.Group == GroupAsked {
			found = append(found, scored{entry, 0})
		} else if score, ok := Score(query, entry); ok {
			found = append(found, scored{entry, score})
		}
	}
	slices.SortStableFunc(found, func(a, b scored) int {
		if a.entry.Group != b.entry.Group {
			return int(a.entry.Group) - int(b.entry.Group)
		}
		return b.score - a.score
	})
	counts := map[Group]int{}
	var listed []Entry
	for _, one := range found {
		group := one.entry.Group
		if limit, ok := limits[group]; ok && counts[group] >= limit {
			continue
		}
		counts[group]++
		listed = append(listed, one.entry)
	}
	return listed
}
