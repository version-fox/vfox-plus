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

// Whether a new shell finds vfox by its name. The line that activates vfox calls it
// so, as vfox documents it, which works only where the folder of vfox is on the
// PATH of the shell: not for the folder of the user that the application installs
// vfox into (see docs/en/dev/vfox-cli-contract.md#activating-a-shell).

package shells

import (
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// vfoxReach is how the shells of a machine come to run its vfox.
type vfoxReach struct {
	// byName reports that a new shell finds vfox by its name: the folder of vfox is
	// on the PATH of the machine, or the machine does not say where vfox is, which
	// leaves the line as vfox documents it.
	byName bool
	// folder is the folder of vfox, which is not on that PATH where byName is not set.
	folder string
	// program is what the program of vfox is called where that is not vfox, which a
	// line that calls it by its path is read with: the person may have chosen a file
	// of another name. It is empty otherwise.
	program string
	// spellings are the ways that a startup file may write folder, in lower case:
	// as it is, and with the variable that names the home or the data of the user
	// instead of the start of it.
	spellings []string
}

// reach is how the shells of the machine come to run its vfox: from the PATH of the
// machine, which a graphical application has from the session that started it,
// as the terminals that the session starts have it.
func (m Machine) reach() vfoxReach {
	if m.Vfox == "" {
		return vfoxReach{byName: true}
	}
	folder, name := m.split(m.Vfox)
	reach := vfoxReach{folder: folder, spellings: m.spellings(folder)}
	// Only a program that is called vfox is run by that name.
	if folder == "" || !m.sameName(name, vfox.ExecutableName(m.OS)) {
		if m.OS == "windows" && strings.HasSuffix(strings.ToLower(name), ".exe") {
			name = name[:len(name)-len(".exe")]
		}
		reach.program = name
		return reach
	}
	separator := ":"
	if m.OS == "windows" {
		separator = ";"
	}
	for entry := range strings.SplitSeq(m.variable("PATH"), separator) {
		if entry = strings.Trim(strings.TrimSpace(entry), `"`); entry != "" && m.sameName(m.clean(entry), m.clean(folder)) {
			reach.byName = true
			break
		}
	}
	// The terminals of a person have the folders that package managers install into on their
	// PATH, which an application that a desktop started often does not: a desktop launcher
	// starts it with a short PATH such as /usr/bin:/bin:/usr/sbin:/sbin. Those of the user, such as the one that the
	// application installs vfox into, are what the PATH of the machine is asked about.
	reach.byName = reach.byName || m.managed(folder)
	return reach
}

// managed reports whether folder is one that a package manager puts programs into, and that
// the PATH of a terminal has by the way that the manager is installed.
func (m Machine) managed(folder string) bool {
	if m.OS != "windows" {
		return slices.Contains([]string{"/usr/local/bin", "/usr/bin", "/bin", "/home/linuxbrew/.linuxbrew/bin", "/snap/bin"},
			m.clean(folder))
	}
	// The installers of Windows add Program Files and the shims of Scoop to the PATH of the machine
	// or of the user, and the alias of an app of the Store is in WindowsApps.
	p := m.places()
	folder = strings.ToLower(m.clean(folder))
	for _, root := range []string{p.programFiles, p.programFilesX86, p.programFilesArm} {
		if root = strings.ToLower(m.clean(root)); root != "." && root != "" && strings.HasPrefix(folder, root+`\`) {
			return true
		}
	}
	managed := []string{m.join(p.localAppData, "Microsoft", "WindowsApps")}
	for _, scoop := range p.scoops {
		managed = append(managed, m.join(scoop, "shims"))
	}
	return slices.ContainsFunc(managed, func(known string) bool { return known != "" && strings.EqualFold(m.clean(known), m.clean(folder)) })
}

// split divides a path of the machine into its folder and its name.
func (m Machine) split(name string) (folder, base string) {
	i := strings.LastIndex(name, "/")
	if m.OS == "windows" {
		i = strings.LastIndexAny(name, `/\`)
	}
	if i < 0 {
		return "", name
	}
	if i == 0 {
		return name[:1], name[1:]
	}
	return name[:i], name[i+1:]
}

// clean is the folder at name without a separator at its end, written as the machine
// writes it.
func (m Machine) clean(name string) string {
	if m.OS == "windows" {
		name = strings.ReplaceAll(name, "/", `\`)
		if len(name) > 3 {
			name = strings.TrimRight(name, `\`)
		}
		return name
	}
	return path.Clean(name)
}

// sameName reports whether two names of the machine are the same: Windows tells no
// case apart.
func (m Machine) sameName(a, b string) bool {
	if m.OS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// spellings are the ways that a startup file may write the folder of vfox, in lower
// case.
func (m Machine) spellings(folder string) []string {
	folder = m.clean(folder)
	forms := func(rest string) []string {
		if m.OS == "windows" {
			return []string{rest, strings.ReplaceAll(rest, `\`, "/")}
		}
		return []string{rest}
	}
	var spellings []string
	for _, form := range forms(folder) {
		spellings = append(spellings, strings.ToLower(form))
	}
	for _, name := range []string{"HOME", "USERPROFILE", "LOCALAPPDATA", "APPDATA"} {
		if m.variable(name) == "" {
			continue
		}
		value := m.clean(m.variable(name))
		if len(folder) <= len(value) || !m.sameName(folder[:len(value)], value) || strings.IndexByte(`/\`, folder[len(value)]) < 0 {
			continue
		}
		rest := folder[len(value):]
		for _, form := range forms(rest) {
			for _, start := range []string{"$" + name, "${" + name + "}", "$env:" + name, "%" + name + "%"} {
				spellings = append(spellings, strings.ToLower(start+form))
			}
			if name == "HOME" || name == "USERPROFILE" {
				spellings = append(spellings, "~"+strings.ToLower(form))
			}
		}
	}
	return spellings
}

// named reports whether a file of files puts the folder of vfox on PATH: a line of it
// that names PATH and the folder, in any of the ways that the folder is written.
// Which line runs first is not told; the person who wrote such a line meant it.
func (r vfoxReach) named(files []startupFile) bool {
	for _, file := range files {
		if !file.exists || file.err != nil {
			continue
		}
		for _, line := range posix.lines(strings.ToLower(file.text)) {
			if strings.Contains(line, "path") && r.mentions(line) {
				return true
			}
		}
	}
	return false
}

// mentions reports whether line, in lower case, writes the folder of vfox, which
// neither stands in a longer path nor goes on in a longer name.
func (r vfoxReach) mentions(line string) bool {
	for _, spelling := range r.spellings {
		for from := 0; ; {
			i := strings.Index(line[from:], spelling)
			if i < 0 {
				break
			}
			start, end := from+i, from+i+len(spelling)
			before := start == 0 || !isNameRune(rune(line[start-1])) && !strings.ContainsRune(`/\`, rune(line[start-1]))
			if after := end == len(line) || !isNameRune(rune(line[end])); before && after {
				return true
			}
			from = end
		}
	}
	return false
}

// isNameRune reports whether r goes on the name of a folder.
func isNameRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '.'
}
