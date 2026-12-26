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

package fakevfox

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// StateVariable names the file in which the fake vfox remembers what it was asked to add, remove, install and uninstall, and to
// use or unuse globally. Each change is a line of JSON (Change), appended whole in one write, so that invocations that run
// together leave whole lines, and `vfox list` and `vfox current` answer with the captures of its machine with the changes made
// to them, in the order that they were asked. Without the variable the fake remembers nothing and both answer with the captures
// as they are, which is what the scenarios that change nothing, and the pictures, see.
//
// The undo of a plan (mygo/state) reads `vfox list` before and after each installation and each addition of a plugin, and
// takes back only what it sees the plan add, and it puts a global version back only where `vfox current` still says what the
// plan set: a fake that forgot would show it nothing that was added or set, and it would take nothing back. `vfox current`
// follows nothing but the global versions, and the removal of the plugin of one of them.
const StateVariable = "VFOX_PLUS_FAKE_STATE"

// What a Change does to the machine.
const (
	opAdd       = "add"
	opRemove    = "remove"
	opInstall   = "install"
	opUninstall = "uninstall"
	opUse       = "use"
	opUnuse     = "unuse"
)

// Change is a line of the file of StateVariable: what an invocation of add, remove, install, uninstall, use or unuse did to the
// machine.
type Change struct {
	// Op is what was done: add or remove a plugin, install or uninstall one of its versions, use one of them globally or none.
	Op string `json:"op"`
	// Sdk is the plugin that it was done to.
	Sdk string `json:"sdk"`
	// Version is the version that was installed or uninstalled; a copy (`install --as`) is installed under the name that it is
	// given. A plugin that is added or removed has none.
	Version string `json:"version,omitempty"`
	// Of is the version that a copy was made of, which vfox lists after the name of the copy.
	Of string `json:"of,omitempty"`
}

// ReadChanges reads the changes that the file at path records, in the order that they were made; a file that is not there, and
// the empty path, hold none. A line that is still being written, and so does not end in a newline yet, is not a change yet.
func ReadChanges(path string) ([]Change, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path) //nolint:gosec // The file of the scenario that asked for the state.
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var changes []Change
	for _, line := range strings.SplitAfter(string(data), "\n") {
		if !strings.HasSuffix(line, "\n") {
			break
		}
		var change Change
		if err := json.Unmarshal([]byte(line), &change); err != nil {
			return changes, fmt.Errorf("the state of the fake vfox has a line that is no change: %w", err)
		}
		changes = append(changes, change)
	}
	return changes, nil
}

// remember appends what the command asks of the machine to the file of StateVariable, if there is one, a line for each change
// and each line in a write of its own, and returns the exit code of the command if that cannot be done: a fake that cannot
// remember has to be told from one that does not, and not by a scenario that wonders why what it installed is not listed.
func remember(args []string, errOut io.Writer) int {
	path := os.Getenv(StateVariable)
	if path == "" {
		return 0
	}
	changes := requested(args)
	if len(changes) == 0 {
		return 0
	}
	fail := func(err error) int {
		fmt.Fprintf(errOut, "the fake vfox cannot remember what it was asked: %v\n", err)
		return 1
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644) //nolint:gosec // The file of the scenario that asked for the state.
	if err != nil {
		return fail(err)
	}
	defer func() { _ = file.Close() }()
	for _, change := range changes {
		line, err := json.Marshal(change)
		if err == nil {
			_, err = file.Write(append(line, '\n'))
		}
		if err != nil {
			return fail(err)
		}
	}
	return 0
}

// requested is what a command asks of the machine, in the forms that the application sends: none for a command that changes
// nothing that is listed or in effect globally, and for an addition from a source alone, which says no name.
func requested(args []string) []Change {
	if len(args) == 0 {
		return nil
	}
	switch args[0] {
	case opAdd:
		// add [--source SOURCE] [--alias ALIAS] [NAME]: the plugin is listed under its alias, where it has one.
		name, alias := "", ""
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--source":
				i++ // A place to take the plugin from, and not its name.
			case args[i] == "--alias" && i+1 < len(args):
				i++
				alias = args[i]
			case !strings.HasPrefix(args[i], "-"):
				name = args[i]
			}
		}
		if alias != "" {
			name = alias
		}
		if name != "" {
			return []Change{{Op: opAdd, Sdk: name}}
		}
	case opRemove:
		// remove --yes SDK.
		for _, arg := range args[1:] {
			if !strings.HasPrefix(arg, "-") {
				return []Change{{Op: opRemove, Sdk: arg}}
			}
		}
	case opUse, opUnuse:
		// use --global SDK@VERSION, unuse --global SDK. A use in a project is in its file (ProjectFileNext).
		if len(args) < 3 || args[1] != "--global" {
			return nil
		}
		sdk, version, _ := strings.Cut(args[2], "@")
		if sdk != "" && (args[0] == opUnuse || version != "") {
			return []Change{{Op: args[0], Sdk: sdk, Version: version}}
		}
	case opInstall, opUninstall:
		// install --yes [--reinstall] [--use] [--as NAME] SDK@VERSION…, uninstall SDK@VERSION…
		as := ""
		var targets []string
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--as" && i+1 < len(args):
				i++
				as = args[i]
			case !strings.HasPrefix(args[i], "-"):
				targets = append(targets, args[i])
			}
		}
		var changes []Change
		for _, target := range targets {
			sdk, version, found := strings.Cut(target, "@")
			if !found || sdk == "" || version == "" {
				continue
			}
			change := Change{Op: args[0], Sdk: sdk, Version: version}
			if as != "" && args[0] == opInstall {
				change.Version, change.Of = as, version
			}
			changes = append(changes, change)
		}
		return changes
	}
	return nil
}

// Listed is what `vfox list` prints on the machine that inventory plays (VFOX_PLUS_FAKE_INVENTORY), in the fixtures at
// fixtures, with the changes made to it that the file at state records: the capture as it is where there are none. A machine
// that has no plugin left prints nothing, and vfox says so on its standard error. The scenarios compare it with itself, to see
// that what a plan did was taken back.
func Listed(fixtures, inventory, state string) (string, error) {
	text, _, err := listed(fixtures, listCapture(inventory), state)
	return text, err
}

// listCapture is the name of the capture of `vfox list` that the machine of the inventory answers with.
func listCapture(inventory string) string {
	names, ok := currentFixtures[inventory]
	if !ok {
		names = currentFixtures[""]
	}
	return names[1]
}

// listed is the standard output of `vfox list` for the capture called name with the changes made to it that the file at state
// records. unchanged says that there are none, or none that does anything, so that the capture is what the fake prints as it
// is, whatever it looks like.
func listed(fixtures, name, state string) (text string, unchanged bool, err error) {
	capture := readCapture(filepath.Join(fixtures, name+".stdout"))
	changes, err := ReadChanges(state)
	if err != nil || len(changes) == 0 {
		return capture, true, err
	}
	machine, err := parseTree(capture)
	if err != nil {
		return "", false, fmt.Errorf("the capture %s cannot take the changes that are remembered: %w", name, err)
	}
	changed := false
	for _, change := range changes {
		if machine.apply(change) {
			changed = true
		}
	}
	switch {
	case !changed:
		return capture, true, nil
	case len(machine.plugins) == 0:
		return "", false, nil
	}
	return machine.String(), false, nil
}

// readCapture is a file of the fixtures as the fake prints it, with the escapes of `printf %b` decoded; one that is not there is
// empty.
func readCapture(path string) string {
	data, err := os.ReadFile(path) //nolint:gosec // A file of the fixtures.
	if err != nil {
		return ""
	}
	return string(DecodePercentB(string(data)))
}

// list answers `vfox list` for the machine that the inventory plays: its capture, with the changes made to it that are
// remembered.
func list(inventory, fixtures string, reply func(string) int, out, errOut io.Writer) int {
	name := listCapture(inventory)
	text, unchanged, err := listed(fixtures, name, os.Getenv(StateVariable))
	switch {
	case err != nil:
		fmt.Fprintf(errOut, "the fake vfox cannot say what is installed: %v\n", err)
		return 1
	case unchanged:
		return reply(name)
	case text == "":
		// Vfox has no tree to draw for a machine that has nothing, and exits with 1 (list-empty).
		reply("list-empty")
		return 1
	}
	fmt.Fprint(out, text)
	showFile(filepath.Join(fixtures, name+".stderr"), errOut)
	return 0
}

// currentText is what `vfox current` says of the machine whose capture of it is called name: the capture, with the global
// versions that the changes of the file at state set and took away. unchanged says that they change nothing of it.
func currentText(fixtures, name, state string) (text string, unchanged bool, err error) {
	capture := readCapture(filepath.Join(fixtures, name+".stdout"))
	changes, err := ReadChanges(state)
	if err != nil {
		return capture, true, err
	}
	// The version of each plugin that was set, empty where it was taken away, in the order that they were first set.
	set := map[string]string{}
	var order []string
	for _, change := range changes {
		switch change.Op {
		case opUse, opUnuse:
			if _, known := set[change.Sdk]; !known {
				order = append(order, change.Sdk)
			}
			set[change.Sdk] = change.Version
		case opRemove:
			delete(set, change.Sdk)
			order = slices.DeleteFunc(order, func(sdk string) bool { return sdk == change.Sdk })
		}
	}
	if len(order) == 0 {
		return capture, true, nil
	}
	said := map[string]bool{}
	var out strings.Builder
	for _, line := range strings.SplitAfter(capture, "\n") {
		sdk, _, found := strings.Cut(line, " -> ")
		if version, ok := set[sdk]; found && ok {
			said[sdk] = true
			if version == "" {
				version = "N/A "
			}
			line = sdk + " -> " + version + "\n"
		}
		out.WriteString(line)
	}
	// A plugin that the capture does not have was added since: vfox says it too.
	for _, sdk := range order {
		if version := set[sdk]; !said[sdk] && version != "" {
			out.WriteString(sdk + " -> " + version + "\n")
		}
	}
	return out.String(), out.String() == capture, nil
}

// current answers `vfox current` for the machine whose capture of it is called name: the capture, with the global versions that
// are remembered.
func current(fixtures, name string, reply func(string) int, out, errOut io.Writer) int {
	text, unchanged, err := currentText(fixtures, name, os.Getenv(StateVariable))
	switch {
	case err != nil:
		fmt.Fprintf(errOut, "the fake vfox cannot say what is in use: %v\n", err)
		return 1
	case unchanged:
		return reply(name)
	}
	fmt.Fprint(out, text)
	showFile(filepath.Join(fixtures, name+".stderr"), errOut)
	return 0
}

// The tree that `vfox list` draws:
//
//	All installed sdk versions
//	├─┬maven
//	│ ├──3.9.16
//	│ └──3.9-copy (3.9.16)
//	├──mvn2
//	└─┬nodejs
//	  └──24.11.1
//
// A plugin that has no version is a leaf, and what vfox adds after the name of a version is kept as the capture has it.
const treeHeader = "All installed sdk versions"

// tree is the machine of `vfox list`: its plugins in the order that they are listed.
type tree struct {
	plugins []*plugin
	// trailer is what vfox prints after the last plugin: a blank line.
	trailer string
}

type plugin struct {
	name     string
	versions []version
}

// version is a version of a plugin as the tree names it.
type version struct {
	name string
	// note is what vfox adds after the name, with the space that comes first: ` (linked → /opt/jdk-17)`, ` (3.9.16)` of a copy, ` [alias: lts]`.
	note string
}

// parseTree reads the tree of `vfox list`. A capture of a machine that has nothing is empty. It is an error that the text is
// something else, so that a change is not silently left out of a capture that it cannot be made to.
func parseTree(text string) (*tree, error) {
	machine := &tree{trailer: "\n"}
	if strings.TrimSpace(text) == "" {
		return machine, nil
	}
	rest, ok := strings.CutPrefix(text, treeHeader+"\n")
	if !ok {
		return nil, fmt.Errorf("it does not start with %q", treeHeader)
	}
	for rest != "" {
		line, after, found := strings.Cut(rest, "\n")
		if !found {
			return nil, fmt.Errorf("the line %q does not end in a newline", line)
		}
		if strings.TrimSpace(line) == "" {
			// The blank line that ends the tree, and what follows it is not part of it.
			break
		}
		depth := 0
		item := line
		for {
			if indented, ok := strings.CutPrefix(item, "│ "); ok {
				item, depth = indented, depth+1
			} else if indented, ok := strings.CutPrefix(item, "  "); ok {
				item, depth = indented, depth+1
			} else {
				break
			}
		}
		var label string
		var hasVersions bool
		switch {
		case strings.HasPrefix(item, "├─┬"), strings.HasPrefix(item, "└─┬"):
			label, hasVersions = item[len("├─┬"):], true
		case strings.HasPrefix(item, "├──"), strings.HasPrefix(item, "└──"):
			label = item[len("├──"):]
		default:
			return nil, fmt.Errorf("the line %q is no item of the tree", line)
		}
		switch {
		case depth == 0 && label != "":
			machine.plugins = append(machine.plugins, &plugin{name: label})
		case depth == 1 && label != "" && !hasVersions && len(machine.plugins) > 0:
			last := machine.plugins[len(machine.plugins)-1]
			name, note := label, ""
			if i := strings.Index(label, " "); i >= 0 {
				name, note = label[:i], label[i:]
			}
			last.versions = append(last.versions, version{name: name, note: note})
		default:
			return nil, fmt.Errorf("the line %q is not where the tree has an item", line)
		}
		rest = after
	}
	machine.trailer = rest
	if len(machine.plugins) == 0 {
		// A machine that gets its first plugin is drawn as the others are.
		machine.trailer = "\n"
	}
	return machine, nil
}

// String draws the tree as vfox does; a machine that has no plugin has none to draw.
func (t *tree) String() string {
	var drawn strings.Builder
	drawn.WriteString(treeHeader + "\n")
	for i, p := range t.plugins {
		branch, indent := "├", "│ "
		if i == len(t.plugins)-1 {
			branch, indent = "└", "  "
		}
		if len(p.versions) == 0 {
			drawn.WriteString(branch + "──" + p.name + "\n")
			continue
		}
		drawn.WriteString(branch + "─┬" + p.name + "\n")
		for j, v := range p.versions {
			twig := "├"
			if j == len(p.versions)-1 {
				twig = "└"
			}
			drawn.WriteString(indent + twig + "──" + v.name + v.note + "\n")
		}
	}
	drawn.WriteString(t.trailer)
	return drawn.String()
}

func (t *tree) find(name string) *plugin {
	for _, p := range t.plugins {
		if p.name == name {
			return p
		}
	}
	return nil
}

// apply makes the change to the machine, and says whether that changed it: what does nothing is left out, as an uninstall of a
// version that is not there is, and an addition of a plugin that is.
func (t *tree) apply(change Change) bool {
	p := t.find(change.Sdk)
	switch change.Op {
	case opAdd:
		if p != nil {
			return false
		}
		t.plugins = append(t.plugins, &plugin{name: change.Sdk})
		return true
	case opRemove:
		if p == nil {
			return false
		}
		t.plugins = slices.DeleteFunc(t.plugins, func(other *plugin) bool { return other == p })
		return true
	case opInstall:
		created := p == nil
		if created {
			// A plugin that is installed from has been added: it is listed after the others.
			p = &plugin{name: change.Sdk}
			t.plugins = append(t.plugins, p)
		}
		if slices.ContainsFunc(p.versions, func(v version) bool { return v.name == change.Version }) {
			return created
		}
		added := version{name: change.Version}
		if change.Of != "" {
			added.note = " (" + change.Of + ")"
		}
		// Vfox lists the newest version first.
		at := slices.IndexFunc(p.versions, func(v version) bool { return newer(change.Version, v.name) })
		if at < 0 {
			at = len(p.versions)
		}
		p.versions = slices.Insert(p.versions, at, added)
		return true
	case opUninstall:
		if p == nil {
			return false
		}
		at := slices.IndexFunc(p.versions, func(v version) bool { return v.name == change.Version })
		if at < 0 {
			return false
		}
		// A plugin that has no version left stays, and is listed as a leaf.
		p.versions = slices.Delete(p.versions, at, at+1)
		return true
	}
	return false
}

// newer reports whether version a is newer than b, by the dotted numbers that they start with, and for the same numbers by
// the one that has nothing after them (3.11.0 before 3.11.0-296.5.beta, 3.15.2 before 3.15.2t). Two that this does not tell apart
// keep their order.
func newer(a, b string) bool {
	na, nb := leadingNumbers(a), leadingNumbers(b)
	for i := 0; i < max(len(na), len(nb)); i++ {
		var x, y int
		if i < len(na) {
			x = na[i]
		}
		if i < len(nb) {
			y = nb[i]
		}
		if x != y {
			return x > y
		}
	}
	return plain(a) && !plain(b)
}

// leadingNumbers are the numbers that a version starts with: 26.15.0 of 26.15.0-rc.1, and 3.9 of 3.9-copy; none of system.
func leadingNumbers(version string) []int {
	var numbers []int
	for _, part := range strings.Split(version, ".") {
		digits := 0
		for digits < len(part) && part[digits] >= '0' && part[digits] <= '9' {
			digits++
		}
		if digits == 0 {
			break
		}
		number, err := strconv.Atoi(part[:digits])
		if err != nil {
			break
		}
		numbers = append(numbers, number)
		if digits < len(part) {
			break
		}
	}
	return numbers
}

// plain reports whether a version is only its dotted numbers.
func plain(version string) bool {
	return version != "" && strings.Trim(version, "0123456789.") == ""
}
