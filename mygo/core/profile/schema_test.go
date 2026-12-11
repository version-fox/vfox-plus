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

package profile

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// The fields of an install that hold a path, and where schema.json says what each takes: every place, the one of
// a single path and the one of the items of a list.
var schemaOfInstallPaths = map[string][]string{
	"path":    {"#/$defs/install/properties/path"},
	"home":    {"#/$defs/install/properties/home/oneOf/0", "#/$defs/install/properties/home/oneOf/1/items"},
	"program": {"#/$defs/install/properties/program/oneOf/0", "#/$defs/install/properties/program/oneOf/1/items"},
	"file":    {"#/$defs/install/properties/version/oneOf/1/properties/file"},
	"names":   {"#/$defs/install/properties/version/oneOf/1/properties/names"},
}

// The schema, which an editor checks a profile against, takes the paths of an install that the parser takes, and no
// other: an editor that followed it took a file whose install the application then left out, such as one with a part
// `..`. The parser counts the bytes of a path and the schema its characters (JSON Schema has no word for bytes), which
// are the same for the paths of this table.
func TestTheSchemaTakesThePathsOfAnInstallThatTheParserTakes(t *testing.T) {
	schema := readSchema(t)
	long := func(start string, length int) string { return start + strings.Repeat("a", length-len(start)) }
	for _, c := range []struct {
		field, value string
		taken        bool
	}{
		{"path", "/usr", true},
		{"path", "/", true},
		{"path", "~/.nvm/versions/node/*", true},
		{"path", "${NVM_DIR:-~/.nvm}/versions/node/*", true},
		{"path", "${ProgramFiles(x86)}/Java/*", true},
		{"path", "C:/Program Files/Java/*", true},
		{"path", "/usr/lib/jvm/..x", true},
		{"path", "/usr/lib/jvm/x..", true},
		{"path", "/usr/.../x", true},
		{"path", "/usr//lib", true},
		{"path", "${X:-..}/a", true},
		{"path", long("/", 512), true},
		{"path", "/..", false},
		{"path", "/usr/lib/jvm/../../../etc", false},
		{"path", "/usr/..", false},
		{"path", "~/..", false},
		{"path", "~/../x", false},
		{"path", "${HOME}/../x", false},
		{"path", "${X:-/../a}", false},
		{"path", "C:/../x", false},
		{"path", "", false},
		{"path", "usr/lib", false},
		{"path", "$HOME/a", false},
		{"path", `C:\a`, false},
		{"path", "/a?", false},
		{"path", "/a[1]", false},
		{"path", "/a|b", false},
		{"path", "/a\n", false},
		{"path", "/a\tb", false},
		{"path", "/a\u007fb", false},
		{"path", "/a\u0085b", false},
		{"path", long("/", 513), false},

		{"home", "installation", true},
		{"home", ".", true},
		{"home", "..a", true},
		{"home", "a..", true},
		{"home", "a/~b", true},
		{"home", "a//b", true},
		{"home", long("a", 256), true},
		{"home", "..", false},
		{"home", "../b", false},
		{"home", "a/..", false},
		{"home", "a/../b", false},
		{"home", "", false},
		{"home", "/b", false},
		{"home", "~/b", false},
		{"home", "${X}", false},
		{"home", "a:b", false},
		{"home", "lib/*", false},
		{"home", "b|c", false},
		{"home", "a\u0000b", false},
		{"home", long("a", 257), false},

		{"program", "bin/node", true},
		{"program", "node.exe", true},
		{"program", "bin/../../bin/sh", false},
		{"program", "../a", false},
		{"program", "bin/*", false},
		{"program", "/bin/a", false},
		{"program", "C:/a", false},
		{"program", "bin\\a", false},

		{"file", "release", true},
		{"file", "lib/*.jar", true},
		{"file", "../release", false},
		{"file", "a/../../etc/passwd", false},
		{"file", "~/release", false},
		{"file", "a?", false},

		{"names", "lib/c-*.jar", true},
		{"names", "bin/java-*", true},
		{"names", "../x-*", false},
		{"names", "lib/..", false},
		{"names", long("a", 257), false},
	} {
		rule := map[string]any{"source": "a", "path": "/a", "program": "a"}
		switch c.field {
		case "file", "names":
			rule["version"] = map[string]any{c.field: c.value, "pattern": "^(?P<version>.+)"}
		default:
			rule[c.field] = c.value
		}
		content, err := json.Marshal(map[string]any{"installs": []any{rule}})
		if err != nil {
			t.Fatal(err)
		}
		profile, _, problems := parse(t, string(content))
		if parsed := len(profile.Installs) == 1 && len(problems) == 0; parsed != c.taken {
			t.Errorf("%s %q: the parser takes it: %v, want %v (problems %q)", c.field, c.value, parsed, c.taken, problems)
		}
		for _, pointer := range schemaOfInstallPaths[c.field] {
			if valid := schema.takes(t, schema.at(t, pointer), c.value); valid != c.taken {
				t.Errorf("%s %q: the schema takes it at %s: %v, want %v", c.field, c.value, pointer, valid, c.taken)
			}
		}
	}
}

// The schema takes every path of an install of the profiles of the repository, which the parser takes.
func TestTheSchemaTakesThePathsOfTheInstallsOfTheProfiles(t *testing.T) {
	schema := readSchema(t)
	checked := 0
	for name, content := range sourceFiles(t) {
		var file struct {
			Installs []map[string]json.RawMessage `json:"installs"`
		}
		if err := json.Unmarshal(content, &file); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for i, install := range file.Installs {
			values := map[string][]string{}
			for _, field := range []string{"path", "home", "program"} {
				values[field] = stringsOf(t, install[field])
			}
			var version map[string]json.RawMessage
			if json.Unmarshal(install["version"], &version) == nil {
				for _, field := range []string{"file", "names"} {
					values[field] = stringsOf(t, version[field])
				}
			}
			for field, list := range values {
				for _, value := range list {
					checked++
					for _, pointer := range schemaOfInstallPaths[field] {
						if !schema.takes(t, schema.at(t, pointer), value) {
							t.Errorf("%s: installs[%d].%s %q: the schema does not take it at %s", name, i, field, value, pointer)
						}
					}
				}
			}
		}
	}
	if checked < 100 {
		t.Errorf("only %d paths of installs were checked", checked)
	}
}

// The patterns of the schema refuse in a name and in an address the characters that the reader refuses there, and no
// other: each character of the BMP, and a sample beyond it, between two letters of the name of a shorthand, of an
// argument of a search and of the name of a version file, and at the end of an https address. They list the spaces and
// the control characters of Unicode that the reader refuses (unicode.IsSpace and unicode.IsControl) rather than use
// \s, which is ASCII in RE2, with which the lint validates, and all of Unicode in ECMA-262, with which editors do. An
// address is also a URI that url.Parse reads, as the lint asserts its format.
func TestThePatternsOfTheSchemaRefuseTheCharactersThatTheReaderRefuses(t *testing.T) {
	schema := readSchema(t)
	pattern := func(name string) *regexp.Regexp {
		t.Helper()
		expr, err := regexp.Compile(schema.at(t, "#/$defs/"+name)["pattern"].(string))
		if err != nil {
			t.Fatalf("$defs/%s: %v", name, err)
		}
		return expr
	}
	argument, shorthand, versionFile, https := pattern("versionName"), pattern("shorthandName"), pattern("versionFile"), pattern("https")
	checked := 0
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if r >= 0xd800 && r <= 0xdfff || r > 0xffff && r%0x1001 != 0 {
			continue // A surrogate is no character of a string, and beyond the BMP a sample is enough.
		}
		checked++
		name := "a" + string(r) + "b"
		// An argument of a search has no @ in the schema either, which the reader does not ask of it.
		if taken, read := argument.MatchString(name), isArgument(name) && r != '@'; taken != read {
			t.Errorf("$defs/versionName %q: the schema takes it: %v, the reader: %v", name, taken, read)
		}
		if taken, read := shorthand.MatchString(name), isVersionName(name); taken != read {
			t.Errorf("$defs/shorthandName %q: the schema takes it: %v, the reader: %v", name, taken, read)
		}
		raw, err := json.Marshal(name)
		if err != nil {
			t.Fatal(err)
		}
		_, read := (&parser{}).fileName("", raw)
		if taken := versionFile.MatchString(name); taken != read {
			t.Errorf("$defs/versionFile %q: the schema takes it: %v, the reader: %v", name, taken, read)
		}
		address := "https://example.com/a" + string(r)
		_, err = url.Parse(address)
		if taken, read := https.MatchString(address) && err == nil, isSecureAddress(address); taken != read {
			t.Errorf("$defs/https %q: the schema takes it: %v, the reader: %v", address, taken, read)
		}
	}
	if checked < 0x10000-0x800 {
		t.Errorf("only %d characters were checked", checked)
	}
}

// stringsOf is raw, one string or a list of them, as strings.
func stringsOf(t *testing.T, raw json.RawMessage) []string {
	t.Helper()
	if raw == nil {
		return nil
	}
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return []string{one}
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatalf("%s is no string and no list of them", raw)
	}
	return list
}

// jsonSchema is shared/profile/schema.json, which says of a string what the keywords of a schema of a string say:
// $ref, type, minLength, maxLength, pattern and not, which are those that the paths use. A keyword that it does not
// know fails the test, which could not say what the schema takes.
type jsonSchema struct {
	root any
}

func readSchema(t *testing.T) jsonSchema {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(sourceDirectory, "schema.json")) //nolint:gosec // The schema of the repository.
	if err != nil {
		t.Fatal(err)
	}
	var root any
	if err := json.Unmarshal(content, &root); err != nil {
		t.Fatal(err)
	}
	return jsonSchema{root: root}
}

// at is the schema that pointer, a JSON pointer in the schema such as #/$defs/relative, names.
func (s jsonSchema) at(t *testing.T, pointer string) map[string]any {
	t.Helper()
	node := s.root
	for _, part := range strings.Split(strings.TrimPrefix(pointer, "#/"), "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		switch value := node.(type) {
		case map[string]any:
			node = value[part]
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(value) {
				t.Fatalf("%s: %s is no item of a list of %d", pointer, part, len(value))
			}
			node = value[i]
		default:
			node = nil
		}
		if node == nil {
			t.Fatalf("schema.json has nothing at %s", pointer)
		}
	}
	schema, ok := node.(map[string]any)
	if !ok {
		t.Fatalf("%s is no schema: %v", pointer, node)
	}
	return schema
}

// takes reports whether schema takes the string value.
func (s jsonSchema) takes(t *testing.T, schema map[string]any, value string) bool {
	t.Helper()
	taken := true
	for keyword, argument := range schema {
		switch keyword {
		case "description":
		case "$ref":
			taken = s.takes(t, s.at(t, argument.(string)), value) && taken
		case "type":
			if argument != "string" {
				t.Fatalf("a schema of a path of the type %v", argument)
			}
		case "minLength":
			taken = utf8.RuneCountInString(value) >= int(argument.(float64)) && taken
		case "maxLength":
			taken = utf8.RuneCountInString(value) <= int(argument.(float64)) && taken
		case "pattern":
			// JSON Schema takes a regular expression of ECMA-262; those of the paths are written so that RE2
			// reads them the same, without the assertions that it has not.
			pattern, err := regexp.Compile(argument.(string))
			if err != nil {
				t.Fatalf("the pattern %q is none that RE2 reads: %v", argument, err)
			}
			taken = pattern.MatchString(value) && taken
		case "not":
			not, ok := argument.(map[string]any)
			if !ok {
				t.Fatalf("not %v is no schema", argument)
			}
			taken = !s.takes(t, not, value) && taken
		default:
			t.Fatalf("the test does not know what %s says of a string", keyword)
		}
	}
	return taken
}
