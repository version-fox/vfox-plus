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
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"

	"github.com/version-fox/vfox-plus/mygo/core/profile"
)

// profileSchema is the JSON Schema of the profiles, shared/profile/schema.json, which an editor checks a profile
// against: the lint refuses what it refuses, so that a file that an editor marks never passes.
type profileSchema struct {
	// name is the name of the file of the schema, which the problems name with the part of it that refused a value.
	name   string
	schema *jsonschema.Schema
}

// noLoader loads no document: the schema of the profiles is one file that refers only to its own parts. A
// reference to any other document, on the network or on the disk, fails the compilation of the schema, which then
// checks no file, instead of being fetched. The meta-schemas of JSON Schema, which the library embeds, are not
// loaded through it.
type noLoader struct{}

func (noLoader) Load(url string) (any, error) {
	return nil, errors.New("the schema of the profiles refers to no other document")
}

// readSchema compiles the JSON Schema in file. Its format keywords are asserted, as an editor asserts those that it
// knows, rather than only noted, as the draft 2020-12 leaves them by default.
func readSchema(file string) (profileSchema, error) {
	content, err := os.ReadFile(file) //nolint:gosec // The schema is an argument.
	if err != nil {
		return profileSchema{}, err
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(content))
	if err != nil {
		return profileSchema{}, fmt.Errorf("%s: %w", file, err)
	}
	// The name that the compiler knows the document by is a URL, which the path of a file is not: a # or a % in it,
	// as in the name of a folder, would be read as a fragment or an escape.
	const location = "file:///profile-schema.json"
	compiler := jsonschema.NewCompiler()
	compiler.UseLoader(noLoader{})
	compiler.AssertFormat()
	if err := compiler.AddResource(location, document); err != nil {
		return profileSchema{}, fmt.Errorf("%s: %w", file, err)
	}
	schema, err := compiler.Compile(location)
	if err != nil {
		return profileSchema{}, fmt.Errorf("%s: %w", file, err)
	}
	return profileSchema{name: filepath.Base(file), schema: schema}, nil
}

// check is what the schema refuses in a profile file: a problem for each value, named by its JSON pointer, with the
// reason and the part of the schema that refuses it. Content that is no JSON is left to the reader of the
// application, which says why; the mark of UTF-8 that some editors write is skipped, as the reader skips it.
func (s profileSchema) check(content []byte) []profile.Problem {
	content = bytes.TrimPrefix(content, []byte{0xef, 0xbb, 0xbf})
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(content))
	if err != nil {
		return nil
	}
	err = s.schema.Validate(value)
	if err == nil {
		return nil
	}
	var invalid *jsonschema.ValidationError
	if !errors.As(err, &invalid) {
		return []profile.Problem{{Message: "the schema cannot check it: " + err.Error()}}
	}
	var problems []profile.Problem
	for _, refused := range reasons(invalid.Causes) {
		pointer := jsonPointer(refused.InstanceLocation)
		what := "it"
		if pointer == "" {
			what = "the file"
		}
		problems = append(problems, profile.Problem{
			Path:    pointer,
			Message: "the schema refuses " + what + ": " + s.reason(refused, pointer),
		})
	}
	return problems
}

// reasons are the errors of a validation that say why a value is refused: a reference and a group of errors say
// only that what they hold failed, so they are replaced by what they hold.
func reasons(errs []*jsonschema.ValidationError) []*jsonschema.ValidationError {
	var out []*jsonschema.ValidationError
	for _, e := range errs {
		switch e.ErrorKind.(type) {
		case *kind.Reference, *kind.Group:
			if len(e.Causes) > 0 {
				out = append(out, reasons(e.Causes)...)
				continue
			}
		}
		out = append(out, e)
	}
	return out
}

// reason says why the schema refuses a value, and where in the schema: what the library says, the JSON pointer of
// the keyword in the schema, and the reasons of the parts that failed under it, such as each choice of a oneOf, with
// their own value where that is not the value at pointer.
func (s profileSchema) reason(e *jsonschema.ValidationError, pointer string) string {
	text := message(e.ErrorKind) + " (" + s.name + keywordLocation(e) + ")"
	var parts []string
	for _, cause := range reasons(e.Causes) {
		part := s.reason(cause, jsonPointer(cause.InstanceLocation))
		if at := jsonPointer(cause.InstanceLocation); at != pointer {
			part = at + ": " + part
		}
		parts = append(parts, part)
	}
	if len(parts) > 0 {
		text += ": " + strings.Join(parts, "; ")
	}
	return text
}

// message is what the library says of an error, in English. It is asked for an error without the errors under it,
// which the reason says one by one, and for which its output always holds the error.
func message(k jsonschema.ErrorKind) string {
	return (&jsonschema.ValidationError{ErrorKind: k}).BasicOutput().Error.String()
}

// keywordLocation is the JSON pointer of the keyword that refused a value, in the document of the schema: the
// fragment of the location of the schema that holds it, with the path of the keyword. The library gives `not` no
// path, so it is added here.
func keywordLocation(e *jsonschema.ValidationError) string {
	_, fragment, _ := strings.Cut(e.SchemaURL, "#")
	path := e.ErrorKind.KeywordPath()
	if _, ok := e.ErrorKind.(*kind.Not); ok {
		path = []string{"not"}
	}
	return "#" + fragment + jsonPointer(path)
}

// jsonPointer is the JSON pointer of the tokens (RFC 6901): "" for the whole document.
func jsonPointer(tokens []string) string {
	var pointer strings.Builder
	escape := strings.NewReplacer("~", "~0", "/", "~1")
	for _, token := range tokens {
		pointer.WriteString("/" + escape.Replace(token))
	}
	return pointer.String()
}
