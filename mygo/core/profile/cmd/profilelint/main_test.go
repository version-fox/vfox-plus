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

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/profile"
)

// repository is the root of the repository, from the folder of this package.
var repository = filepath.Join("..", "..", "..", "..", "..")

// schemaFile is the schema of the profiles, which `vfxtool profile lint` gives the linter.
var schemaFile = filepath.Join(repository, "shared", "profile", "schema.json")

// write writes a file of the test and returns its path.
func write(t *testing.T, directory, name, content string) string {
	t.Helper()
	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil { //nolint:gosec // A file of the test.
		t.Fatal(err)
	}
	return path
}

// The schema is read from wherever the repository is checked out: its path is no URL, so the marks that a URL
// reads otherwise, such as # and %, take nothing from it.
func TestRunReadsTheSchemaOfAFolderWhateverItsName(t *testing.T) {
	content, err := os.ReadFile(schemaFile) //nolint:gosec // The schema of the repository.
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a#b", "a%b", "a b", "a?b=c&d", "中文"} {
		directory := filepath.Join(t.TempDir(), name)
		if err := os.Mkdir(directory, 0o700); err != nil {
			t.Skipf("no folder %q: %v", name, err)
		}
		schema := write(t, directory, "schema.json", string(content))
		file := write(t, directory, "demo.json",
			`{"schema": 2, "plugin": "demo", "shorthands": [{"name": "latest", "meaning": {"en": "The newest release", "zh": "最新版本"}}]}`)
		var output strings.Builder
		if err := run([]string{"--schema", schema, file}, &output); err != nil || output.String() != "1 file checked\n" {
			t.Errorf("in %q: %q, %v", name, output.String(), err)
		}
	}
}

func TestRunSaysHowManyFilesItChecked(t *testing.T) {
	directory := t.TempDir()
	const content = `{"schema": 2, "plugin": "demo", "shorthands": [{"name": "latest", "meaning": {"en": "The newest release", "zh": "最新版本"}}]}`
	good := write(t, directory, "good.json", content)
	other := write(t, directory, "other.json", content)
	bad := write(t, directory, "bad.json", `not JSON`)
	for _, test := range []struct {
		files []string
		want  string
	}{
		{[]string{good}, "1 file checked\n"},
		{[]string{good, other}, "2 files checked\n"},
	} {
		var output strings.Builder
		if err := run(append([]string{"--schema", schemaFile}, test.files...), &output); err != nil || output.String() != test.want {
			t.Errorf("run(%d files) says %q, %v; want %q", len(test.files), output.String(), err, test.want)
		}
	}
	for _, test := range []struct {
		files []string
		want  string
	}{
		{[]string{bad}, "problems in 1 of 1 file"},
		{[]string{good, bad}, "problems in 1 of 2 files"},
	} {
		var output strings.Builder
		if err := run(append([]string{"--schema", schemaFile}, test.files...), &output); err == nil || err.Error() != test.want {
			t.Errorf("run(%d files) fails with %v, want %q", len(test.files), err, test.want)
		}
		if !strings.Contains(output.String(), "bad.json: ") {
			t.Errorf("the problem is not said: %q", output.String())
		}
	}
}

// The linter checks no file without the schema: it never passes a file that it did not validate.
func TestRunNeedsTheSchema(t *testing.T) {
	file := write(t, t.TempDir(), "demo.json", `{"schema": 2, "plugin": "demo"}`)
	var output strings.Builder
	if err := run([]string{file}, &output); err == nil || err.Error() != usage {
		t.Errorf("run without --schema fails with %v, want %q", err, usage)
	}
	if err := run([]string{"--schema", filepath.Join(t.TempDir(), "missing.json"), file}, &output); err == nil {
		t.Error("run with a schema that is not there passes")
	}
	notJSON := write(t, t.TempDir(), "schema.json", `{"type": "object"`)
	if err := run([]string{"--schema", notJSON, file}, &output); err == nil || !strings.Contains(err.Error(), notJSON) {
		t.Errorf("run with a schema that is no JSON fails with %v, which does not name it", err)
	}
	if output.Len() != 0 {
		t.Errorf("a file was checked without the schema: %q", output.String())
	}
}

// A file that the schema refuses fails the lint, which names the file, the JSON pointer of the value, the reason and
// the keyword of the schema that refuses it. The reader of the application takes each of these files with no error,
// so that the lint fails for the schema alone.
func TestRunRefusesAProfileThatTheSchemaRefuses(t *testing.T) {
	directory := t.TempDir()
	for _, test := range []struct {
		name, content string
		// line is the start of the line that says the problem, after the file; reason is in it, and location ends it.
		line, reason, location string
	}{
		{
			name:     "format.json",
			content:  `{"schema": 1, "plugin": "demo", "guide": {"en": "Read the guide", "zh": "阅读指南"}}`,
			line:     "error: /schema: the schema refuses it: ",
			reason:   "value must be 2",
			location: "(schema.json#/properties/schema/const)",
		},
		{
			name:     "named.json",
			content:  `{"$schema": 5, "schema": 2, "plugin": "demo", "guide": {"en": "Read the guide", "zh": "阅读指南"}}`,
			line:     "error: /$schema: the schema refuses it: ",
			reason:   "want string",
			location: "(schema.json#/properties/$schema/type)",
		},
		{
			name:     "unknown.json",
			content:  `{"schema": 2, "plugin": "demo", "guide": {"en": "Read the guide", "zh": "阅读指南"}, "colour": "red"}`,
			line:     "error: the schema refuses the file: ",
			reason:   "'colour' not allowed",
			location: "(schema.json#/additionalProperties)",
		},
		{
			name: "deep.json",
			content: `{"schema": 2, "plugin": "demo", "installs": [{"source": "nvm", "path": "~/.nvm/versions/node/*",
				"program": "bin/node", "when": {"os": "linux", "processor": "arm64"}}]}`,
			line:     "error: /installs/0/when: the schema refuses it: ",
			reason:   "'processor' not allowed",
			location: "(schema.json#/$defs/when/additionalProperties)",
		},
	} {
		file := write(t, directory, test.name, test.content)
		for _, problem := range profile.Lint([]byte(test.content), profile.LintOptions{}) {
			if !problem.Warning {
				t.Fatalf("%s: the reader of the application refuses it too: %s", test.name, problem)
			}
		}
		var output strings.Builder
		err := run([]string{"--schema", schemaFile, file}, &output)
		if err == nil || err.Error() != "problems in 1 of 1 file" {
			t.Errorf("%s: the lint ends with %v, want problems in 1 of 1 file; it says %q", test.name, err, output.String())
		}
		found := false
		for _, line := range strings.Split(output.String(), "\n") {
			found = found || strings.HasPrefix(line, file+": "+test.line) && strings.Contains(line, test.reason) &&
				strings.HasSuffix(line, test.location)
		}
		if !found {
			t.Errorf("%s: no line starts with %q, says %q and ends with %q: %q", test.name, file+": "+test.line, test.reason,
				test.location, output.String())
		}
	}
}

// A path of an install with a part `..`, which led an editor and the application apart (#213), is refused by the
// schema and by the reader: the lint says both, and the schema the part of it that refuses such a path.
func TestRunSaysThatTheSchemaRefusesAPathOutOfItsFolder(t *testing.T) {
	file := write(t, t.TempDir(), "java.json", `{"schema": 2, "plugin": "java", "installs": [{"source": "system",
		"path": "/usr/lib/jvm/../../etc", "program": "bin/java"}]}`)
	var output strings.Builder
	if err := run([]string{"--schema", schemaFile, file}, &output); err == nil {
		t.Fatalf("the lint passes: %q", output.String())
	}
	for _, want := range []string{
		file + ": error: /installs/0/path: the schema refuses it: 'not' failed (schema.json#/$defs/install/properties/path/not)\n",
		file + ": error: installs[0].path: ",
	} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("the lint does not say %q: %q", want, output.String())
		}
	}
}

// A value that none of the choices of a oneOf takes is one problem, which says why each choice does not take it, and
// names the value of a choice where it is deeper than the value that the oneOf refuses.
func TestRunSaysWhyEveryChoiceOfTheSchemaRefusesAValue(t *testing.T) {
	file := write(t, t.TempDir(), "java.json", `{"schema": 2, "plugin": "java", "installs": [{"source": "system",
		"path": "/usr/lib/jvm/*", "program": "bin/java", "version": {"package": "Java"}}]}`)
	var output strings.Builder
	if err := run([]string{"--schema", schemaFile, file}, &output); err == nil {
		t.Fatalf("the lint passes: %q", output.String())
	}
	want := file + ": error: /installs/0/version: the schema refuses it: 'oneOf' failed, none matched " +
		"(schema.json#/$defs/install/properties/version/oneOf): " +
		"value must be one of 'name', 'none' (schema.json#/$defs/install/properties/version/oneOf/0/enum); " +
		"/installs/0/version/package: 'Java' does not match pattern '^[a-z0-9][a-z0-9+.-]{0,127}$' " +
		"(schema.json#/$defs/install/properties/version/oneOf/1/properties/package/pattern)\n"
	if !strings.Contains(output.String(), want) {
		t.Errorf("the lint does not say\n%s\nbut\n%s", want, output.String())
	}
}

// with is the name ab with the character r between its letters.
func with(r rune) string {
	return "a" + string(r) + "b"
}

// The schema takes what the reader takes, and refuses what the reader refuses, wherever JSON Schema can say it:
//
//   - the name of a shorthand and an argument of a search have no space and no control character, of ASCII or of
//     Unicode, and the name of a version file no control character, which a pattern lists, as \s is ASCII in RE2 and
//     all of Unicode in ECMA-262;
//   - the name of a shorthand is not `.` or `..`, which the schema says with `not` rather than with a lookahead, which
//     RE2 does not have;
//   - a text by language has an English text, or else a Chinese one, which stands for it;
//   - an https address has a host, and no space or control character.
func TestTheSchemaTakesWhatTheReaderTakes(t *testing.T) {
	schema, err := readSchema(schemaFile)
	if err != nil {
		t.Fatal(err)
	}
	text := map[string]string{"en": "A version", "zh": "一个版本"}
	// in is a profile with the value as the part that a row checks.
	in := map[string]func(value any) map[string]any{
		"shorthand": func(value any) map[string]any {
			return map[string]any{"shorthands": []any{map[string]any{"name": value, "meaning": text}}}
		},
		"choice": func(value any) map[string]any {
			return map[string]any{"search": map[string]any{"label": text, "default": value,
				"choices": []any{map[string]any{"value": value}}}}
		},
		"version file": func(value any) map[string]any { return map[string]any{"legacyFiles": []any{value}} },
		"guide":        func(value any) map[string]any { return map[string]any{"guide": value} },
		"tip":          func(value any) map[string]any { return map[string]any{"tips": []any{value}} },
		"link": func(value any) map[string]any {
			return map[string]any{"docs": []any{map[string]any{"title": text, "url": value}}}
		},
		"mirror": func(value any) map[string]any {
			return map[string]any{"variables": []any{map[string]any{"key": "DEMO_MIRROR", "label": text, "help": text,
				"presets": []any{map[string]any{"value": value}}}}}
		},
	}
	for _, test := range []struct {
		part  string
		value any
		taken bool
	}{
		{"shorthand", "latest", true},
		{"shorthand", "21", true},
		{"shorthand", "lts.x", true},
		{"shorthand", ".x", true},
		{"shorthand", "x..", true},
		{"shorthand", "...", true},
		{"shorthand", "版本", true},
		{"shorthand", with(0x200b), true}, // A zero-width space is no space to the reader.
		{"shorthand", ".", false},
		{"shorthand", "..", false},
		{"shorthand", "-x", false},
		{"shorthand", "a b", false},
		{"shorthand", "a@b", false},
		{"shorthand", "a/b", false},
		{"shorthand", `a\b`, false},
		{"shorthand", "", false},
		{"shorthand", with(0x09), false},   // A tab.
		{"shorthand", with(0x01), false},   // A control character of ASCII.
		{"shorthand", with(0x7f), false},   // Delete.
		{"shorthand", with(0x85), false},   // The next line of C1, a control character and a space.
		{"shorthand", with(0xa0), false},   // A no-break space.
		{"shorthand", with(0x2009), false}, // A thin space.
		{"shorthand", with(0x2028), false}, // The separator of lines.
		{"shorthand", with(0x3000), false}, // The ideographic space.
		{"shorthand", string(rune(0xa0)) + "21", false},

		{"choice", "tem", true},
		{"choice", "版本", true},
		{"choice", "-x", false},
		{"choice", "a b", false},
		{"choice", with(0x1b), false},   // Escape.
		{"choice", with(0xa0), false},   // A no-break space.
		{"choice", with(0x1680), false}, // The ogham space mark.
		{"choice", with(0x205f), false}, // The medium mathematical space.
		{"choice", with(0x3000), false}, // The ideographic space.

		{"version file", ".nvmrc", true},
		{"version file", "my version", true}, // A space is a character of the name of a file.
		{"version file", with(0xa0), true},
		{"version file", "版本.txt", true},
		{"version file", "", false},
		{"version file", with(0x0a), false}, // A new line.
		{"version file", with(0x85), false},
		{"version file", with(0x9f), false},

		{"guide", "Read the guide", true},
		{"guide", map[string]string{"en": "Read the guide", "zh": "阅读指南"}, true},
		{"guide", map[string]string{"en": "", "zh": "阅读指南"}, true}, // The Chinese text stands for the English one.
		{"guide", "", false},
		{"guide", map[string]string{"en": ""}, false},
		{"guide", map[string]string{"en": "", "zh": ""}, false},
		{"tip", map[string]string{"en": "Install a version first", "zh": "先安装一个版本"}, true},
		{"tip", map[string]string{"en": "", "zh": "先安装一个版本"}, true},
		{"tip", map[string]string{"en": ""}, false},

		{"link", "https://example.com", true},
		{"link", "https://example.com/docs", true},
		{"link", "https://example.com/文档", true},
		{"link", "https://example.com/a?b#c", true},
		{"link", "https://user@example.com/docs", true},
		{"link", "https://example.com/a b", false},
		{"link", "https://example.com/" + with(0x01), false},
		{"link", "https://example.com/" + with(0xa0), false},
		{"link", "https://example.com/" + with(0x3000), false},
		{"link", "https://", false},
		{"link", "https:///docs", false},
		{"link", "https://?docs", false},
		{"link", "https://user@/docs", false},
		{"link", "http://example.com/docs", false},
		{"mirror", "https://mirror.example.com/dist", true},
		{"mirror", "https://mirror.example.com/a b", false},
		{"mirror", "https://#dist", false},
	} {
		document := in[test.part](test.value)
		document["schema"], document["plugin"] = 2, "demo"
		content, err := json.Marshal(document)
		if err != nil {
			t.Fatal(err)
		}
		read := true
		for _, problem := range profile.Lint(content, profile.LintOptions{}) {
			read = read && problem.Warning
		}
		if read != test.taken {
			t.Errorf("%s %q: the reader takes it: %v, want %v", test.part, test.value, read, test.taken)
		}
		if problems := schema.check(content); (len(problems) == 0) != test.taken {
			t.Errorf("%s %q: the schema takes it: %v, want %v (%v)", test.part, test.value, len(problems) == 0, test.taken, problems)
		}
	}
}

// Every profile of the repository, and the one of the plugin that CI lints with the workflow of the plugins, is
// one that the schema takes.
func TestTheSchemaTakesTheProfilesOfTheRepository(t *testing.T) {
	schema, err := readSchema(schemaFile)
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(repository, "shared", "profile", "plugins", "*.json"))
	if err != nil || len(files) < 20 {
		t.Fatalf("the profiles of the repository are %d files: %v", len(files), err)
	}
	files = append(files, filepath.Join(repository, "shared", "test-plugin", "profiled", "lib", "vfox-plus.json"))
	for _, file := range files {
		content, err := os.ReadFile(file) //nolint:gosec // A profile of the repository.
		if err != nil {
			t.Fatal(err)
		}
		for _, problem := range schema.check(content) {
			t.Errorf("%s: %s", file, problem)
		}
	}
	var output strings.Builder
	if err := run(append([]string{"--schema", schemaFile, "--directory", "--strict"}, files[:len(files)-1]...), &output); err != nil {
		t.Errorf("the lint of the profiles of the repository fails: %v: %s", err, output.String())
	}
	// What the job profile-lint of CI runs, through vfxtool, on the plugin of the repository.
	output.Reset()
	plugin := filepath.Join(repository, "shared", "test-plugin", "profiled")
	if err := run([]string{"--schema", schemaFile, "--strict", "--plugin", plugin}, &output); err != nil || output.String() != "1 file checked\n" {
		t.Errorf("the lint of the plugin of the repository says %q, %v", output.String(), err)
	}
}

// A mark of UTF-8 before the JSON, which the reader of the application skips, does not keep the schema from checking
// the file.
func TestTheSchemaChecksAFileWithTheMarkOfUTF8(t *testing.T) {
	schema, err := readSchema(schemaFile)
	if err != nil {
		t.Fatal(err)
	}
	if problems := schema.check([]byte("\xef\xbb\xbf" + `{"schema": 2, "plugin": "demo"}`)); len(problems) != 0 {
		t.Errorf("a valid file with the mark is refused: %v", problems)
	}
	if problems := schema.check([]byte("\xef\xbb\xbf" + `{"schema": 3}`)); len(problems) != 1 || problems[0].Path != "/schema" {
		t.Errorf("an invalid file with the mark is not refused for its schema: %v", problems)
	}
}

// The validator of JSON Schema is a tool of the lint, which this command alone imports: the desktop application and
// the phone app, which read profiles with core/profile, do not link it on any system that they are built for.
func TestTheApplicationDoesNotLinkTheValidator(t *testing.T) {
	for _, target := range []struct{ goos, goarch, main string }{
		{"linux", "amd64", "."},
		{"windows", "arm64", "."},
		{"android", "arm64", "./phone"},
	} {
		cgo := "0"
		if target.goos == "android" {
			cgo = "1" // go lists no package of Android without cgo.
		}
		list := exec.Command("go", "list", "-deps", target.main) //nolint:gosec // The main packages of the module.
		list.Dir = filepath.Join(repository, "mygo")
		list.Env = append(os.Environ(), "GOOS="+target.goos, "GOARCH="+target.goarch, "CGO_ENABLED="+cgo)
		output, err := list.Output()
		if err != nil {
			t.Fatalf("go list -deps %s for %s/%s: %v", target.main, target.goos, target.goarch, err)
		}
		packages := strings.Fields(string(output))
		if len(packages) < 100 {
			t.Fatalf("go list -deps %s for %s/%s lists %d packages", target.main, target.goos, target.goarch, len(packages))
		}
		for _, name := range packages {
			if strings.HasPrefix(name, "github.com/santhosh-tekuri/jsonschema") {
				t.Errorf("%s for %s/%s links %s", target.main, target.goos, target.goarch, name)
			}
		}
	}
}

// The schema is compiled from its own file only: a reference to another document, on the network or on the disk,
// fails the compilation, and nothing is fetched or read for it.
func TestTheSchemaLoadsNoOtherDocument(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(`{"type": "object"}`))
	}))
	defer server.Close()
	directory := t.TempDir()
	other := write(t, directory, "other.json", `{"type": "object"}`)
	for _, reference := range []string{
		server.URL + "/other.json",
		"file:///" + strings.TrimPrefix(filepath.ToSlash(other), "/"),
		"other.json",
	} {
		schema := write(t, directory, "schema.json",
			`{"$schema": "https://json-schema.org/draft/2020-12/schema", "$ref": "`+reference+`"}`)
		_, err := readSchema(schema)
		if err == nil || !strings.Contains(err.Error(), "refers to no other document") {
			t.Errorf("a schema that refers to %s compiles, or fails for another reason: %v", reference, err)
		}
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("the server of the other document got %d requests", n)
	}
}
