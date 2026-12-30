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

package winres_test

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/winres"
)

var info = winres.Info{Name: "vfox+", Version: "1.2.3", Company: "Company", Copyright: "Copyright", Executable: "vfox-plus.exe"}

// resources reads the resources of the .rsrc section of a PE file, by "type/id".
func resources(t *testing.T, section *pe.Section) map[[2]uint32][]byte {
	t.Helper()
	data, err := section.Data()
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	out := map[[2]uint32][]byte{}
	entries := func(at uint32) (list [][2]uint32) {
		n := uint32(le.Uint16(data[at+12:])) + uint32(le.Uint16(data[at+14:]))
		for i := range n {
			list = append(list, [2]uint32{le.Uint32(data[at+16+8*i:]), le.Uint32(data[at+16+8*i+4:]) &^ 0x80000000})
		}
		return list
	}
	for _, kind := range entries(0) {
		for _, id := range entries(kind[1]) {
			entry := entries(id[1])[0][1]
			start := le.Uint32(data[entry:]) - section.VirtualAddress
			out[[2]uint32{kind[0], id[0]}] = data[start : start+le.Uint32(data[entry+4:])]
		}
	}
	return out
}

func utf16Bytes(s string) []byte {
	var out []byte
	for _, unit := range utf16.Encode([]rune(s)) {
		out = binary.LittleEndian.AppendUint16(out, unit)
	}
	return out
}

// TestTheExecutablesCarryTheIconAndTheVersion links a program with the object for each
// architecture, and reads the resources of the executable.
func TestTheExecutablesCarryTheIconAndTheVersion(t *testing.T) {
	for _, arch := range []string{"amd64", "arm64"} {
		t.Run(arch, func(t *testing.T) {
			syso, err := winres.Syso(arch, info)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			for name, data := range map[string][]byte{
				"go.mod":         []byte("module winrestest\n\ngo 1.25\n"),
				"main.go":        []byte("package main\n\nfunc main() {}\n"),
				"resources.syso": syso,
			} {
				if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.CommandContext(t.Context(), "go", "build", "-o", "app.exe", ".")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH="+arch, "CGO_ENABLED=0", "GOWORK=off", "GOFLAGS=")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("go build: %v\n%s", err, out)
			}
			file, err := pe.Open(filepath.Join(dir, "app.exe"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = file.Close() }()
			section := file.Section(".rsrc")
			if section == nil {
				t.Fatal("the executable has no resources")
			}
			got := resources(t, section)
			group := got[[2]uint32{14, 1}]
			if len(group) < 6 {
				t.Fatalf("no icon group 1, which mygo loads: %v", group)
			}
			images := int(binary.LittleEndian.Uint16(group[4:]))
			if images == 0 || len(group) != 6+14*images {
				t.Fatalf("the icon group of %d images is %d bytes", images, len(group))
			}
			for i := range images {
				entry := group[6+14*i:]
				image := got[[2]uint32{3, uint32(binary.LittleEndian.Uint16(entry[12:]))}]
				config, err := png.DecodeConfig(bytes.NewReader(image))
				if err != nil {
					t.Fatalf("image %d: %v", i, err)
				}
				if want := int(entry[0]); config.Width != want && (want != 0 || config.Width != 256) {
					t.Errorf("image %d is %d pixels, and the group says %d", i, config.Width, want)
				}
			}
			version := got[[2]uint32{16, 1}]
			for _, text := range []string{"ProductName", "vfox+", "ProductVersion", "1.2.3", "vfox-plus.exe"} {
				if !bytes.Contains(version, utf16Bytes(text)) {
					t.Errorf("the version information has no %q", text)
				}
			}
			if bytes.Contains(version, utf16Bytes("MyGoIdentifier")) {
				t.Error("the version information has a MyGoIdentifier, which would make mygo take the program for a packaged one")
			}
		})
	}
}

func TestSysoRefusesWhatItCannotWrite(t *testing.T) {
	if _, err := winres.Syso("386", info); err == nil {
		t.Error("an architecture that is not built was taken")
	}
	bad := info
	bad.Version = strings.Repeat("1", 3)
	if _, err := winres.Syso("amd64", bad); err == nil {
		t.Error("a version of one number was taken")
	}
}
