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

// Package winres writes the Windows resources of the application, its icon and its version
// information, as the .syso object that `go build` links into an executable.
//
// The layout follows cmd/mygo/winres.go of mygo (MIT License, Copyright (c) 2026 MyGo
// contributors), which is in a main package and cannot be imported. A library for it does not
// meet "Choosing a dependency" (docs/en/dev/architecture.md): josephspurrier/goversioninfo has
// under 1,000 stars, and tc-hib/winres far fewer.
//
// There is no MyGoIdentifier string, on purpose: mygo takes an executable that has one for a
// packaged application, and would then name its single instance lock and its login item by it.
// There is no manifest either: mygo asks for its DPI awareness and its common controls itself.
package winres

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/png"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appicon"
)

// Info is what the version information of the executable says.
type Info struct {
	// Name is the name of the product, which is the description of the file too.
	Name string
	// Version is major.minor.patch.
	Version string
	// Company and Copyright are who made it.
	Company, Copyright string
	// Executable is the name of the executable file.
	Executable string
}

// iconSizes are the sizes that Windows asks for, from the taskbar at 100 % to the large view.
var iconSizes = []int{16, 20, 24, 32, 40, 48, 64, 128, 256}

// The types of the resources.
const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
)

// language is that of the resources, US English.
const language = 0x0409

// Syso returns the object with the resources for goarch, amd64 or arm64.
func Syso(goarch string, info Info) ([]byte, error) {
	// The COFF machine and the relocation type of relative addresses.
	var machine, relocation uint16
	switch goarch {
	case "amd64":
		machine, relocation = 0x8664, 0x0003 // IMAGE_REL_AMD64_ADDR32NB
	case "arm64":
		machine, relocation = 0xAA64, 0x0002 // IMAGE_REL_ARM64_ADDR32NB
	default:
		return nil, fmt.Errorf("no Windows resources for %s", goarch)
	}
	version, err := versionInfo(info)
	if err != nil {
		return nil, err
	}
	group, icons, err := iconResources()
	if err != nil {
		return nil, err
	}
	section, relocations := resourceSection(map[uint16]map[uint16][]byte{
		rtIcon:      icons,
		rtGroupIcon: {1: group}, // mygo loads the icon resource 1
		rtVersion:   {1: version},
	})
	return object(machine, relocation, section, relocations), nil
}

// iconResources draws the icon at each size, as the images of the resources, numbered from 1, and
// the group that names them.
func iconResources() (group []byte, images map[uint16][]byte, err error) {
	le := binary.LittleEndian
	group = le.AppendUint16(le.AppendUint16(le.AppendUint16(nil, 0), 1), u16(len(iconSizes)))
	images = map[uint16][]byte{}
	for i, size := range iconSizes {
		var out bytes.Buffer
		if err := png.Encode(&out, appicon.Render(size, size)); err != nil {
			return nil, nil, fmt.Errorf("the icon of %d pixels: %w", size, err)
		}
		id := uint16(i + 1)
		images[id] = out.Bytes()
		side := byte(u16(size%256) & 0xff) // 0 stands for 256
		group = append(group, side, side, 0, 0)
		group = le.AppendUint16(le.AppendUint16(group, 1), 32)
		group = le.AppendUint16(le.AppendUint32(group, u32(out.Len())), id)
	}
	return group, images, nil
}

// resourceSection lays out the .rsrc section: three levels of directories (type, id, language),
// the data entries, then the data. A data entry holds a relative virtual address, which the
// linker completes: relocations are the offsets of those.
func resourceSection(resources map[uint16]map[uint16][]byte) (section []byte, relocations []uint32) {
	types := sortedKeys(resources)
	directory := func(entries int) int { return 16 + 8*entries }
	size, count := directory(len(types)), 0
	for _, t := range types {
		size += directory(len(resources[t])) + len(resources[t])*directory(1)
		count += len(resources[t])
	}
	dataAt := size + 16*count

	le := binary.LittleEndian
	section = make([]byte, dataAt)
	entries := func(at, n int) { le.PutUint16(section[at+14:], u16(n)) } // NumberOfIdEntries
	link := func(at int, id uint16, to int, subdirectory bool) {
		le.PutUint32(section[at:], uint32(id))
		offset := u32(to)
		if subdirectory {
			offset |= 0x80000000
		}
		le.PutUint32(section[at+4:], offset)
	}
	var data bytes.Buffer
	entries(0, len(types))
	next, entry := directory(len(types)), size
	for i, t := range types {
		link(16+8*i, t, next, true)
		ids := sortedKeys(resources[t])
		idDirectory := next
		entries(idDirectory, len(ids))
		next += directory(len(ids))
		for j, id := range ids {
			link(idDirectory+16+8*j, id, next, true)
			entries(next, 1)
			link(next+16, language, entry, false)
			next += directory(1)

			for data.Len()%8 != 0 {
				data.WriteByte(0)
			}
			le.PutUint32(section[entry:], u32(dataAt+data.Len()))
			le.PutUint32(section[entry+4:], u32(len(resources[t][id])))
			relocations = append(relocations, u32(entry))
			entry += 16
			data.Write(resources[t][id])
		}
	}
	section = append(section, data.Bytes()...)
	for len(section)%4 != 0 {
		section = append(section, 0)
	}
	return section, relocations
}

// object is a COFF object with the one section .rsrc and the symbol that its relocations are of.
func object(machine, relocation uint16, section []byte, relocations []uint32) []byte {
	const headerSize, sectionHeaderSize, relocationSize = 20, 40, 10
	le := binary.LittleEndian
	rawAt := headerSize + sectionHeaderSize
	relocationsAt := rawAt + len(section)
	symbolsAt := relocationsAt + relocationSize*len(relocations)
	name := []byte(".rsrc\x00\x00\x00")

	// The file header: one section, one symbol.
	out := le.AppendUint16(le.AppendUint16(nil, machine), 1)
	out = le.AppendUint32(le.AppendUint32(le.AppendUint32(out, 0), u32(symbolsAt)), 1)
	out = le.AppendUint32(out, 0)
	// The section header: initialized data that is read.
	out = append(out, name...)
	for _, value := range []uint32{0, 0, u32(len(section)), u32(rawAt), u32(relocationsAt), 0} {
		out = le.AppendUint32(out, value)
	}
	out = le.AppendUint16(le.AppendUint16(out, u16(len(relocations))), 0)
	out = le.AppendUint32(out, 0x40000040)
	out = append(out, section...)
	for _, at := range relocations {
		out = le.AppendUint32(le.AppendUint32(out, at), 0) // the symbol 0, of the section
		out = le.AppendUint16(out, relocation)
	}
	// The symbol of the section (static, value 0), then an empty string table.
	out = append(out, name...)
	out = le.AppendUint32(out, 0)
	out = le.AppendUint16(le.AppendUint16(out, 1), 0)
	out = append(out, 3, 0)
	return le.AppendUint32(out, 4)
}

// u16 and u32 are the numbers of the layout, which is that of a few small resources: a count, an
// offset or a size of them is far below the limits.
func u16(n int) uint16 { return uint16(n) } //nolint:gosec // G115: see above.
func u32(n int) uint32 { return uint32(n) } //nolint:gosec // G115: see above.

func sortedKeys[V any](m map[uint16]V) []uint16 {
	keys := make([]uint16, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// versionNumbers reads major.minor.patch.
func versionNumbers(version string) (numbers [4]uint16, err error) {
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return numbers, fmt.Errorf("the version %q is not major.minor.patch", version)
	}
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 16)
		if err != nil {
			return numbers, fmt.Errorf("the version %q is not major.minor.patch: %w", version, err)
		}
		numbers[i] = uint16(n)
	}
	return numbers, nil
}

// versionInfo encodes the VS_VERSIONINFO resource.
func versionInfo(info Info) ([]byte, error) {
	v, err := versionNumbers(info.Version)
	if err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	fixed := make([]byte, 52)
	le.PutUint32(fixed[0:], 0xFEEF04BD)                    // dwSignature
	le.PutUint32(fixed[4:], 0x00010000)                    // dwStrucVersion
	le.PutUint32(fixed[8:], uint32(v[0])<<16|uint32(v[1])) // dwFileVersionMS
	le.PutUint32(fixed[12:], uint32(v[2])<<16|uint32(v[3]))
	copy(fixed[16:24], fixed[8:16])      // dwProductVersion
	le.PutUint32(fixed[24:], 0x3F)       // dwFileFlagsMask
	le.PutUint32(fixed[32:], 0x00040004) // dwFileOS: VOS_NT_WINDOWS32
	le.PutUint32(fixed[36:], 1)          // dwFileType: VFT_APP

	var strings []node
	for _, s := range [][2]string{
		{"CompanyName", info.Company},
		{"FileDescription", info.Name},
		{"FileVersion", info.Version},
		{"InternalName", info.Executable},
		{"LegalCopyright", info.Copyright},
		{"OriginalFilename", info.Executable},
		{"ProductName", info.Name},
		{"ProductVersion", info.Version},
	} {
		text := utf16.Encode([]rune(s[1] + "\x00"))
		value := make([]byte, 0, 2*len(text))
		for _, unit := range text {
			value = le.AppendUint16(value, unit)
		}
		strings = append(strings, node{key: s[0], text: true, value: value, valueLength: len(text)})
	}
	translation := le.AppendUint16(le.AppendUint16(nil, language), 1200) // Unicode
	return node{key: "VS_VERSION_INFO", value: fixed, valueLength: len(fixed), children: []node{
		{key: "StringFileInfo", text: true, children: []node{{key: "040904b0", text: true, children: strings}}},
		{key: "VarFileInfo", text: true, children: []node{{key: "Translation", value: translation, valueLength: len(translation)}}},
	}}.encode(), nil
}

// node is a node of a version resource: a length, the length of its value, its type, a UTF-16
// key, the value and the child nodes, each aligned on 32 bits.
type node struct {
	key         string
	text        bool
	value       []byte
	valueLength int // in bytes for binary values, in characters for text
	children    []node
}

func (n node) encode() []byte {
	le := binary.LittleEndian
	b := make([]byte, 6)
	for _, unit := range utf16.Encode([]rune(n.key + "\x00")) {
		b = le.AppendUint16(b, unit)
	}
	pad := func() {
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
	}
	pad()
	b = append(b, n.value...)
	for _, child := range n.children {
		pad()
		b = append(b, child.encode()...)
	}
	le.PutUint16(b[0:], u16(len(b)))
	le.PutUint16(b[2:], u16(n.valueLength))
	if n.text {
		le.PutUint16(b[4:], 1)
	}
	return b
}
