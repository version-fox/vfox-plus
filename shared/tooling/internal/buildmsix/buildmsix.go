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

// Package buildmsix packages Windows release builds as unsigned .msix files
// (one per architecture) and a .msixbundle for Windows 11.
//
// An MSIX package is an OPC ZIP archive: AppxManifest.xml, [Content_Types].xml
// and AppxBlockMap.xml describe the payload (the executable and its Assets).
// An MSIX bundle is another OPC ZIP that contains the .msix files together
// with AppxMetadata/AppxBundleManifest.xml listing them with their byte
// offsets and sizes.
//
// The tool never signs. Unsigned packages carry the special OID in their
// Publisher (see the Microsoft documentation on unsigned packages), and Windows 11
// installs them with Add-AppxPackage -AllowUnsigned (which needs administrator
// rights for packages with executable content). A signed package must carry the
// subject of its certificate as its publisher: build with --publisher for that,
// sign the .msix files with a trusted certificate, then RunRebundle puts them
// into the bundle again, and the bundle is signed too. The release does so
// (release.yml, Sign the Windows packages).
//
// Everything is pure Go with no Windows SDK: the .msix files are built by
// cross-compiling (GOOS=windows GOARCH=amd64/arm64 CGO_ENABLED=0 go build)
// and the ZIPs use no compression (Store), fixed timestamps from
// SOURCE_DATE_EPOCH and sorted entries, so the output is reproducible.
//
// Two details of the ZIP files matter once a package is signed (the install of
// an unsigned package is more forgiving, which hid both):
//
//   - [Content_Types].xml is a DEFLATE entry, made of stored blocks, so it is
//     still not compressed. Signing adds the signature to that part, and
//     osslsigncode, which signs the packages without the Windows SDK, always
//     writes the part deflated and keeps the method that it finds, so a stored
//     part came out as a corrupt entry that Windows refuses (0x8007000D).
//   - The ZIP files are ZIP64 files, in the shape of MakeAppx (see CheckZip64):
//     Windows refuses a signed ZIP32 package (0x8007000B).
package buildmsix

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appicon"
)

const appID = "dev.vfox.VfoxPlus"

// DefaultIdentity is the identity of the packages unless build-msix is told
// another one.
const DefaultIdentity = appID

// UnsignedPublisherOID is the special OID that unsigned packages must carry
// in their Publisher so that Windows accepts them for -AllowUnsigned installs
// without conflicting with a signed package of the same identity.
const unsignedPublisherOID = "OID.2.25.311729368913984317654407730594956997722=1"

// DefaultPublisher is the Publisher of unsigned packages.
const defaultPublisher = "CN=vfox-plus, " + unsignedPublisherOID

// BlockSize is the block size of AppxBlockMap.xml: every file is split into
// 64 KiB blocks, each hashed with SHA-256.
const blockSize = 65536

// options mirrors the command line.
type options struct {
	pkg                  string
	version              string
	identity             string
	publisher            string
	displayName          string
	publisherDisplayName string
	description          string
	stageX64             string
	stageArm64           string
	executable           string
	output               string
}

const usage = "Usage: build-msix [options] <output directory>"

func defaultOptions() options {
	return options{
		identity:             appID,
		publisher:            defaultPublisher,
		displayName:          "vfox+",
		publisherDisplayName: "Han Li and contributors",
		description:          "Install and switch SDK versions with vfox",
		executable:           "vfox-plus.exe",
	}
}

// Run packages staged Windows executables as .msix and .msixbundle. args are
// the command line without the program name:
//
//	--package NAME            package file name prefix, e.g. vfox-plus (required)
//	--version VERSION         application version, e.g. 0.1.0 (required; becomes 0.1.0.0)
//	--identity ID             package identity name (default dev.vfox.VfoxPlus)
//	--publisher PUBLISHER     package publisher (default unsigned CN with the OID)
//	--display-name NAME       display name (default vfox+)
//	--publisher-display-name NAME publisher display name
//	--description TEXT        package description
//	--stage-x64 DIRECTORY     directory holding the x64 executable
//	--stage-arm64 DIRECTORY   directory holding the arm64 executable
//	--executable FILE         executable file name in the stages (default vfox-plus.exe)
//	<output directory>        where the .msix and .msixbundle are written
//
// At least one of --stage-x64 and --stage-arm64 is required. Each stage must
// hold the executable; the Assets logos are drawn from the application icon.
func Run(args []string) error {
	opts := defaultOptions()
	rest := args
	for len(rest) > 1 {
		arg := rest[0]
		var dest *string
		switch arg {
		case "--package":
			dest = &opts.pkg
		case "--version":
			dest = &opts.version
		case "--identity":
			dest = &opts.identity
		case "--publisher":
			dest = &opts.publisher
		case "--display-name":
			dest = &opts.displayName
		case "--publisher-display-name":
			dest = &opts.publisherDisplayName
		case "--description":
			dest = &opts.description
		case "--stage-x64":
			dest = &opts.stageX64
		case "--stage-arm64":
			dest = &opts.stageArm64
		case "--executable":
			dest = &opts.executable
		default:
			return fmt.Errorf("unknown option: %s", arg)
		}
		*dest = rest[1]
		rest = rest[2:]
	}
	if len(rest) == 0 {
		return fmt.Errorf("%s", usage)
	}
	if strings.HasPrefix(rest[0], "-") {
		return fmt.Errorf("the output directory is missing: %s is an option", rest[0])
	}
	opts.output = rest[0]
	if len(rest) > 1 {
		return fmt.Errorf("too many arguments: %q", rest[1:])
	}
	return runWithOptions(opts)
}

func runWithOptions(opts options) error {
	if opts.pkg == "" {
		return fmt.Errorf("--package is required")
	}
	if opts.version == "" {
		return fmt.Errorf("--version is required")
	}
	if opts.stageX64 == "" && opts.stageArm64 == "" {
		return fmt.Errorf("at least one of --stage-x64 and --stage-arm64 is required")
	}
	quad, err := ToQuadVersion(opts.version)
	if err != nil {
		return err
	}
	epoch := sourceEpoch()
	mtime := time.Unix(epoch, 0).UTC()
	if err := os.MkdirAll(opts.output, 0o755); err != nil {
		return err
	}
	output, err := filepath.Abs(opts.output)
	if err != nil {
		return err
	}
	var packages []builtPackage
	for _, arch := range []string{"x64", "arm64"} {
		stage := opts.stageX64
		if arch == "arm64" {
			stage = opts.stageArm64
		}
		if stage == "" {
			continue
		}
		exePath := filepath.Join(stage, opts.executable)
		exe, err := os.ReadFile(exePath) //nolint:gosec // The caller stages the build output.
		if err != nil {
			return fmt.Errorf("%s: %w", exePath, err)
		}
		if len(exe) < 2 || exe[0] != 'M' || exe[1] != 'Z' {
			return fmt.Errorf("%s is not a Windows executable (missing MZ header)", exePath)
		}
		msix, err := WriteMsix(MsixConfig{
			Identity:             opts.identity,
			Publisher:            opts.publisher,
			Version:              quad,
			Architecture:         arch,
			DisplayName:          opts.displayName,
			PublisherDisplayName: opts.publisherDisplayName,
			Description:          opts.description,
			Executable:           opts.executable,
			ExecutableData:       exe,
			MTime:                mtime,
		})
		if err != nil {
			return err
		}
		filename := fmt.Sprintf("%s_%s_%s.msix", opts.pkg, opts.version, arch)
		if err := os.WriteFile(filepath.Join(output, filename), msix, 0o644); err != nil {
			return err
		}
		packages = append(packages, builtPackage{arch: arch, filename: filename, data: msix})
		fmt.Println(filepath.Join(output, filename))
	}
	bundle, bundleName, err := WriteBundle(BundleConfig{
		Package:   opts.pkg,
		Version:   opts.version,
		Identity:  opts.identity,
		Publisher: opts.publisher,
		Packages:  bundleInputs(packages),
		MTime:     mtime,
	})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(output, bundleName), bundle, 0o644); err != nil {
		return err
	}
	fmt.Println(filepath.Join(output, bundleName))
	return nil
}

// builtPackage is one .msix built for runWithOptions before bundling.
type builtPackage struct {
	arch     string
	filename string
	data     []byte
}

func bundleInputs(packages []builtPackage) []BundlePackage {
	var out []BundlePackage
	for _, p := range packages {
		out = append(out, BundlePackage{Architecture: p.arch, Filename: p.filename, Data: p.data})
	}
	return out
}

// MapMsixArch maps a Go architecture (GOARCH) to the MSIX architecture name
// of the .msix package.
func MapMsixArch(goarch string) (string, error) {
	switch goarch {
	case "amd64", "x64":
		return "x64", nil
	case "arm64":
		return "arm64", nil
	case "386", "x86":
		return "x86", nil
	default:
		return "", fmt.Errorf("unsupported architecture for MSIX: %s", goarch)
	}
}

// ToQuadVersion converts a dotted version to the quad notation MSIX requires
// (Major.Minor.Build.Revision). "0.1.0" becomes "0.1.0.0".
func ToQuadVersion(version string) (string, error) {
	version = strings.TrimSpace(version)
	parts := strings.Split(version, ".")
	if len(parts) < 1 || len(parts) > 4 {
		return "", fmt.Errorf("not a valid MSIX version: %s", version)
	}
	for _, part := range parts {
		if part == "" {
			return "", fmt.Errorf("not a valid MSIX version: %s", version)
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || n > 65535 {
			return "", fmt.Errorf("not a valid MSIX version: %s", version)
		}
	}
	for len(parts) < 4 {
		parts = append(parts, "0")
	}
	return strings.Join(parts, "."), nil
}

// MsixConfig holds the inputs of WriteMsix.
type MsixConfig struct {
	Identity             string
	Publisher            string
	Version              string // quad notation
	Architecture         string // x64 or arm64
	DisplayName          string
	PublisherDisplayName string
	Description          string
	Executable           string // e.g. vfox-plus.exe
	ExecutableData       []byte
	MTime                time.Time
}

// BundlePackage is one .msix embedded in a bundle.
type BundlePackage struct {
	Architecture string
	Filename     string
	Data         []byte
}

// BundleConfig holds the inputs of WriteBundle.
type BundleConfig struct {
	Package   string // file name prefix
	Version   string // original version, e.g. 0.1.0
	Identity  string
	Publisher string
	Packages  []BundlePackage
	MTime     time.Time
}

// The namespaces of the manifest that say what the package writes unvirtualized.
const (
	virtualizationNamespace = "http://schemas.microsoft.com/appx/manifest/virtualization/windows10"
	restrictedNamespace     = "http://schemas.microsoft.com/appx/manifest/foundation/windows10/restrictedcapabilities"
)

// unvirtualizedDirectories are the folders under AppData that the package writes to where every program sees them.
// Windows otherwise keeps what a packaged app creates in AppData in a folder of the package, which no other program
// sees and which goes when the package is removed
// (https://learn.microsoft.com/windows/msix/desktop/flexible-virtualization). Programs holds the vfox that Install
// vfox writes into %LOCALAPPDATA%\Programs\vfox, which terminals run: Programs and not only vfox in it, which may not
// be there before. Temp holds the updates that the application downloads and names, and vfox-plus its logs of tasks,
// which it names too, and its caches. The settings, in %APPDATA%, stay the package's, and go with it. Excluding
// folders takes the restricted capability unvirtualizedResources; Windows 11, which MinVersion asks for, knows it.
var unvirtualizedDirectories = []string{
	`$(KnownFolder:LocalAppData)\Programs`,
	`$(KnownFolder:LocalAppData)\Temp`,
	`$(KnownFolder:LocalAppData)\vfox-plus`,
}

// RenderAppxManifest renders AppxManifest.xml of one .msix package.
func RenderAppxManifest(cfg MsixConfig) string {
	var excluded strings.Builder
	for _, directory := range unvirtualizedDirectories {
		excluded.WriteString("\n        <virtualization:ExcludedDirectory>" + xmlEscape(directory) + "</virtualization:ExcludedDirectory>")
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10" xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10" xmlns:rescap="`+restrictedNamespace+`" xmlns:virtualization="`+virtualizationNamespace+`" IgnorableNamespaces="uap rescap virtualization">
  <Identity Name="%s" Publisher="%s" Version="%s" ProcessorArchitecture="%s"/>
  <Properties>
    <DisplayName>%s</DisplayName>
    <PublisherDisplayName>%s</PublisherDisplayName>
    <Description>%s</Description>
    <Logo>Assets\StoreLogo.png</Logo>
    <virtualization:FileSystemWriteVirtualization>
      <virtualization:ExcludedDirectories>%s
      </virtualization:ExcludedDirectories>
    </virtualization:FileSystemWriteVirtualization>
  </Properties>
  <Resources>
    <Resource Language="en-us"/>
    <Resource Language="zh-cn"/>
  </Resources>
  <Dependencies>
    <TargetDeviceFamily Name="Windows.Desktop" MinVersion="10.0.22000.0" MaxVersionTested="10.0.26100.0"/>
  </Dependencies>
  <Capabilities>
    <rescap:Capability Name="runFullTrust"/>
    <rescap:Capability Name="unvirtualizedResources"/>
  </Capabilities>
  <Applications>
    <Application Id="App" Executable="%s" EntryPoint="Windows.FullTrustApplication">
      <uap:VisualElements DisplayName="%s" Description="%s" BackgroundColor="transparent" Square150x150Logo="Assets\Square150x150Logo.png" Square44x44Logo="Assets\Square44x44Logo.png">
        <uap:DefaultTile Wide310x150Logo="Assets\Wide310x150Logo.png"/>
      </uap:VisualElements>
    </Application>
  </Applications>
</Package>
`, xmlEscape(cfg.Identity), xmlEscape(cfg.Publisher), xmlEscape(cfg.Version), xmlEscape(cfg.Architecture), xmlEscape(cfg.DisplayName), xmlEscape(cfg.PublisherDisplayName), xmlEscape(cfg.Description), excluded.String(), xmlEscape(cfg.Executable), xmlEscape(cfg.DisplayName), xmlEscape(cfg.Description))
}

// RenderContentTypes renders [Content_Types].xml of a .msix package.
func RenderContentTypes() string {
	return `<?xml version="1.0" encoding="utf-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="exe" ContentType="application/x-msdownload"/>
  <Default Extension="png" ContentType="image/png"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/AppxManifest.xml" ContentType="application/vnd.ms-appx.manifest+xml"/>
  <Override PartName="/AppxBlockMap.xml" ContentType="application/vnd.ms-appx.blockmap+xml"/>
</Types>
`
}

// RenderBundleContentTypes renders [Content_Types].xml of a .msixbundle, the
// way MakeAppx writes it: payload packages are recognised by their file
// extension (a Default rule whose content type is application/vnd.ms-appx),
// not by a per-part Override. Windows' deployment stack relies on that
// mapping; when a payload is not recognised as a package it is treated as an
// ordinary part that must appear in the block map, and deployment fails with
// APPX_E_BLOCK_MAP_INVALID (0x80080205).
func RenderBundleContentTypes(packages []BundlePackage) string {
	extensions := map[string]bool{}
	for _, p := range packages {
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(p.Filename)), ".")
		if ext == "" {
			ext = "msix"
		}
		extensions[ext] = true
	}
	if len(extensions) == 0 {
		extensions["msix"] = true
	}
	sorted := make([]string, 0, len(extensions))
	for ext := range extensions {
		sorted = append(sorted, ext)
	}
	sort.Strings(sorted)
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8" standalone="yes"?>` + "\n")
	b.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` + "\n")
	for _, ext := range sorted {
		fmt.Fprintf(&b, "  <Default Extension=\"%s\" ContentType=\"application/vnd.ms-appx\"/>\n", xmlEscape(ext))
	}
	b.WriteString(`  <Default Extension="xml" ContentType="application/vnd.ms-appx.bundlemanifest+xml"/>
  <Override PartName="/AppxBlockMap.xml" ContentType="application/vnd.ms-appx.blockmap+xml"/>
</Types>
`)
	return b.String()
}

// RenderBundleManifest renders AppxMetadata/AppxBundleManifest.xml. Offsets
// and sizes are the byte offsets of each .msix payload in the bundle file.
func RenderBundleManifest(identity, publisher, version string, entries []BundleEntry) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8" standalone="no"?>` + "\n")
	b.WriteString(`<Bundle SchemaVersion="2.0" xmlns="http://schemas.microsoft.com/appx/2013/bundle">` + "\n")
	fmt.Fprintf(&b, "  <Identity Name=\"%s\" Publisher=\"%s\" Version=\"%s\"/>\n", xmlEscape(identity), xmlEscape(publisher), xmlEscape(version))
	b.WriteString("  <Packages>\n")
	for _, e := range entries {
		fmt.Fprintf(&b, "    <Package Type=\"application\" Version=\"%s\" Architecture=\"%s\" FileName=\"%s\" Offset=\"%d\" Size=\"%d\">\n", xmlEscape(version), xmlEscape(e.Architecture), xmlEscape(e.Filename), e.Offset, e.Size)
		b.WriteString("      <Resources>\n")
		b.WriteString("        <Resource Language=\"en-us\"/>\n")
		b.WriteString("        <Resource Language=\"zh-cn\"/>\n")
		b.WriteString("      </Resources>\n")
		b.WriteString("    </Package>\n")
	}
	b.WriteString("  </Packages>\n")
	b.WriteString("</Bundle>\n")
	return b.String()
}

// BundleEntry is one package listed in the bundle manifest.
type BundleEntry struct {
	Architecture string
	Filename     string
	Offset       int64
	Size         int64
}

func xmlEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&apos;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// sourceEpoch returns SOURCE_DATE_EPOCH, or the current time when unset.
func sourceEpoch() int64 {
	if s := strings.TrimSpace(os.Getenv("SOURCE_DATE_EPOCH")); s != "" {
		if epoch, err := strconv.ParseInt(s, 10, 64); err == nil {
			return epoch
		}
	}
	return time.Now().Unix()
}

// zipEntry is one file of a deterministic ZIP.
type zipEntry struct {
	name string
	data []byte
	// deflated writes the entry with the method DEFLATE, in stored blocks: the
	// bytes are not compressed (see storedDeflate).
	deflated bool
}

// writeZip writes entries sorted by name; see writeZipOrdered.
func writeZip(entries []zipEntry, mtime time.Time) ([]byte, error) {
	sorted := append([]zipEntry(nil), entries...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].name < sorted[j].name })
	return writeZipOrdered(sorted, mtime)
}

// storedDeflate wraps data in a DEFLATE stream (RFC 1951) of stored blocks, one
// for every 65535 bytes, the last one final. The stream does not compress, so it
// does not depend on a compressor and the output stays reproducible, and the
// entry that carries it has the method DEFLATE.
func storedDeflate(data []byte) []byte {
	var out bytes.Buffer
	for {
		n := min(len(data), 0xFFFF)
		final := byte(0)
		if n == len(data) {
			final = 1
		}
		out.WriteByte(final) // BFINAL in the first bit, BTYPE 00 (stored) in the next two.
		_ = binary.Write(&out, binary.LittleEndian, uint16(n))
		_ = binary.Write(&out, binary.LittleEndian, ^uint16(n))
		out.Write(data[:n])
		data = data[n:]
		if final == 1 {
			return out.Bytes()
		}
	}
}

// zipBuffer builds the records of a ZIP archive: numbers are little-endian.
type zipBuffer struct{ data []byte }

func (b *zipBuffer) u16(values ...uint16) {
	for _, v := range values {
		b.data = binary.LittleEndian.AppendUint16(b.data, v)
	}
}

func (b *zipBuffer) u32(values ...uint32) {
	for _, v := range values {
		b.data = binary.LittleEndian.AppendUint32(b.data, v)
	}
}

func (b *zipBuffer) u64(values ...uint64) {
	for _, v := range values {
		b.data = binary.LittleEndian.AppendUint64(b.data, v)
	}
}

// isASCII reports whether a name is plain ASCII, so that it needs no flag that
// says it is UTF-8 (MakeAppx sets none).
func isASCII(name string) bool {
	for i := 0; i < len(name); i++ {
		if name[i] >= 0x80 {
			return false
		}
	}
	return true
}

// writeZipOrdered writes entries in the given order, with fixed timestamps and
// no compression (Store, or the stored blocks of a deflated entry), as a ZIP64
// archive in the shape that MakeAppx writes (see CheckZip64). Headers carry the
// real sizes upfront (no data descriptor), so parseLocalHeaders can read them
// back and Windows accepts the OPC packages. The entries have no ZIP64 extra
// field, which Windows refuses, so none may reach 4 GiB. Bundles keep their
// payload .msix files before the manifest, so the manifest offsets are stable.
func writeZipOrdered(entries []zipEntry, mtime time.Time) ([]byte, error) {
	dosTime, dosDate := dosDateTime(mtime)
	type record struct {
		name       string
		flags      uint16
		method     uint16
		crc        uint32
		compressed uint32
		size       uint32
		offset     uint32
	}
	var out zipBuffer
	records := make([]record, 0, len(entries))
	for _, e := range entries {
		payload := e.data
		r := record{name: e.name, crc: crc32.ChecksumIEEE(e.data)}
		if e.deflated {
			payload = storedDeflate(e.data)
			r.method = 8
		}
		if !isASCII(e.name) {
			r.flags = 0x800 // The name is UTF-8.
		}
		if len(e.name) > 0xFFFF || uint64(len(e.data)) > 0xFFFFFFFF || uint64(len(payload)) > 0xFFFFFFFF || uint64(len(out.data)) > 0xFFFFFFFF {
			return nil, fmt.Errorf("%s does not fit into an archive without ZIP64 extra fields (4 GiB)", e.name)
		}
		r.size, r.compressed, r.offset = uint32(len(e.data)), uint32(len(payload)), uint32(len(out.data)) //nolint:gosec // The three were checked above to fit.
		out.u32(zipLocalHeaderSignature)
		out.u16(zipVersionNeeded, r.flags, r.method, dosTime, dosDate)
		out.u32(r.crc, r.compressed, r.size)
		out.u16(uint16(len(e.name)), 0) //nolint:gosec // The length was checked above to fit. The name, and no extra field.
		out.data = append(out.data, e.name...)
		out.data = append(out.data, payload...)
		records = append(records, r)
	}
	centralOffset := uint64(len(out.data))
	for _, r := range records {
		out.u32(zipCentralHeaderSignature)
		out.u16(zipVersionZip64, zipVersionNeeded, r.flags, r.method, dosTime, dosDate)
		out.u32(r.crc, r.compressed, r.size)
		out.u16(uint16(len(r.name)), 0, 0, 0, 0) //nolint:gosec // The length was checked above to fit. The name, then no extra field, comment, disk number or internal attributes.
		out.u32(0, r.offset)                     // No external attributes, and the offset of the local header.
		out.data = append(out.data, r.name...)
	}
	centralSize := uint64(len(out.data)) - centralOffset
	// The ZIP64 end record, its locator, and the end record with the sentinels.
	out.u32(zip64EndSignature)
	out.u64(zip64EndSize - 12)
	out.u16(zipVersionZip64, zipVersionZip64)
	out.u32(0, 0)
	out.u64(uint64(len(records)), uint64(len(records)), centralSize, centralOffset)
	out.u32(zip64LocatorSignature, 0)
	out.u64(centralOffset + centralSize)
	out.u32(1)
	out.u32(zipEndSignature)
	out.u16(0, 0, 0xFFFF, 0xFFFF)
	out.u32(0xFFFFFFFF, 0xFFFFFFFF)
	out.u16(0)
	return out.data, nil
}

// dosDateTime converts a time to MS-DOS date and time fields in UTC.
func dosDateTime(t time.Time) (uint16, uint16) {
	t = t.UTC()
	year := t.Year()
	if year < 1980 {
		year = 1980
	}
	if year > 2107 {
		year = 2107
	}
	dosTime := uint16(t.Hour()<<11 | t.Minute()<<5 | t.Second()/2)  //nolint:gosec // An hour, a minute and half a second fit into 16 bits.
	dosDate := uint16((year-1980)<<9 | int(t.Month())<<5 | t.Day()) //nolint:gosec // The year was bounded above, so the date fits into 16 bits.
	return dosTime, dosDate
}

// localInfo is the layout of one file in a ZIP.
type localInfo struct {
	headerSize int64
	dataOffset int64
	dataSize   int64
}

// parseLocalHeaders walks the local file headers of a ZIP and returns each
// entry's header size and data offset. It must match what Windows reads.
func parseLocalHeaders(data []byte) (map[string]localInfo, error) {
	out := map[string]localInfo{}
	pos := int64(0)
	for pos+30 <= int64(len(data)) {
		if data[pos] != 0x50 || data[pos+1] != 0x4b || data[pos+2] != 0x03 || data[pos+3] != 0x04 {
			break // central directory or end
		}
		// The general purpose flags are at 6 and the method at 8 of a local header.
		flags := int(data[pos+6]) | int(data[pos+7])<<8
		method := int(data[pos+8]) | int(data[pos+9])<<8
		compressedSize := int64(uint32(data[pos+18]) | uint32(data[pos+19])<<8 | uint32(data[pos+20])<<16 | uint32(data[pos+21])<<24)
		nameLen := int(data[pos+26]) | int(data[pos+27])<<8
		extraLen := int(data[pos+28]) | int(data[pos+29])<<8
		headerSize := int64(30 + nameLen + extraLen)
		if pos+headerSize > int64(len(data)) {
			return nil, fmt.Errorf("truncated header for entry at %d", pos)
		}
		name := string(data[pos+30 : pos+30+int64(nameLen)])
		dataOffset := pos + headerSize
		out[name] = localInfo{headerSize: headerSize, dataOffset: dataOffset, dataSize: compressedSize}
		if flags&0x8 != 0 {
			return nil, fmt.Errorf("data descriptor not supported for %q (method %d)", name, method)
		}
		pos = dataOffset + compressedSize
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no local headers found")
	}
	return out, nil
}

// blockHashes splits data into 64 KiB blocks and hashes each with SHA-256.
func blockHashes(data []byte) []string {
	var out []string
	for off := 0; off < len(data); off += blockSize {
		end := off + blockSize
		if end > len(data) {
			end = len(data)
		}
		sum := sha256.Sum256(data[off:end])
		out = append(out, base64.StdEncoding.EncodeToString(sum[:]))
	}
	if len(out) == 0 {
		sum := sha256.Sum256(nil)
		out = append(out, base64.StdEncoding.EncodeToString(sum[:]))
	}
	return out
}

// RenderBlockMap renders AppxBlockMap.xml for files (name with backslashes as
// Windows writes them) with their sizes, header sizes and block hashes.
func RenderBlockMap(files []BlockMapFile) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8" standalone="no"?>` + "\n")
	b.WriteString(`<BlockMap xmlns="http://schemas.microsoft.com/appx/2010/blockmap" HashMethod="http://www.w3.org/2001/04/xmlenc#sha256">` + "\n")
	for _, f := range files {
		fmt.Fprintf(&b, "  <File Name=\"%s\" Size=\"%d\" LfhSize=\"%d\">\n", xmlEscape(toWindowsPath(f.Name)), f.Size, f.LfhSize)
		for _, h := range f.Blocks {
			fmt.Fprintf(&b, "    <Block Hash=\"%s\"/>\n", h)
		}
		b.WriteString("  </File>\n")
	}
	b.WriteString("</BlockMap>\n")
	return b.String()
}

// BlockMapFile is one file listed in AppxBlockMap.xml. Name uses forward
// slashes (the ZIP name); rendering converts them to backslashes.
type BlockMapFile struct {
	Name    string
	Size    int64
	LfhSize int64
	Blocks  []string
}

func toWindowsPath(name string) string {
	return strings.ReplaceAll(name, "/", "\\")
}

// assetSizes are the MSIX logos that a build draws, in pixels.
var assetSizes = []struct {
	name   string
	width  int
	height int
}{
	{"Assets/StoreLogo.png", 50, 50},
	{"Assets/Square44x44Logo.png", 44, 44},
	{"Assets/Square150x150Logo.png", 150, 150},
	{"Assets/Wide310x150Logo.png", 310, 150},
}

// GenerateAssets draws the MSIX logos: the application icon (see package appicon) on a
// transparent canvas, centred in the wide logo. They are drawn at build time so that no
// binary file is committed.
func GenerateAssets() (map[string][]byte, error) {
	out := map[string][]byte{}
	for _, a := range assetSizes {
		var buf bytes.Buffer
		if err := png.Encode(&buf, appicon.Render(a.width, a.height)); err != nil {
			return nil, err
		}
		out[a.name] = buf.Bytes()
	}
	return out, nil
}

// WriteMsix builds one unsigned .msix package.
func WriteMsix(cfg MsixConfig) ([]byte, error) {
	if cfg.Identity == "" || cfg.Publisher == "" || cfg.Version == "" || cfg.Architecture == "" {
		return nil, fmt.Errorf("identity, publisher, version and architecture are required")
	}
	if cfg.Executable == "" || len(cfg.ExecutableData) == 0 {
		return nil, fmt.Errorf("executable and its data are required")
	}
	if len(cfg.ExecutableData) < 2 || cfg.ExecutableData[0] != 'M' || cfg.ExecutableData[1] != 'Z' {
		return nil, fmt.Errorf("%s is not a Windows executable (missing MZ header)", cfg.Executable)
	}
	manifest := RenderAppxManifest(cfg)
	contentTypes := RenderContentTypes()
	assets, err := GenerateAssets()
	if err != nil {
		return nil, err
	}
	var entries []zipEntry
	entries = append(entries, zipEntry{name: "AppxManifest.xml", data: []byte(manifest)})
	entries = append(entries, zipEntry{name: "[Content_Types].xml", data: []byte(contentTypes), deflated: true})
	entries = append(entries, zipEntry{name: cfg.Executable, data: cfg.ExecutableData})
	for name, data := range assets {
		entries = append(entries, zipEntry{name: name, data: data})
	}
	// BlockMap covers every payload part except itself and [Content_Types].xml,
	// which must not appear in a block map (Windows rejects that with
	// APPX_E_BLOCK_MAP_INVALID). Header sizes are stable (they depend only on
	// entry names), so write once with placeholder sizes, parse the real header
	// sizes, then rewrite with the final BlockMap.
	blockFiles := func(headers map[string]int64) []BlockMapFile {
		byName := map[string][]byte{}
		byName["AppxManifest.xml"] = []byte(manifest)
		byName[cfg.Executable] = cfg.ExecutableData
		for name, data := range assets {
			byName[name] = data
		}
		names := make([]string, 0, len(byName))
		for name := range byName {
			names = append(names, name)
		}
		sort.Strings(names)
		var out []BlockMapFile
		for _, name := range names {
			out = append(out, BlockMapFile{
				Name:    name,
				Size:    int64(len(byName[name])),
				LfhSize: headers[name],
				Blocks:  blockHashes(byName[name]),
			})
		}
		return out
	}
	// First pass with zero header sizes to learn the real ones.
	probeEntries := append([]zipEntry(nil), entries...)
	probeEntries = append(probeEntries, zipEntry{name: "AppxBlockMap.xml", data: []byte(RenderBlockMap(blockFiles(map[string]int64{})))})
	probeData, err := writeZip(probeEntries, cfg.MTime)
	if err != nil {
		return nil, err
	}
	probeHeaders, err := parseLocalHeaders(probeData)
	if err != nil {
		return nil, err
	}
	headers := map[string]int64{}
	for name, info := range probeHeaders {
		headers[name] = info.headerSize
	}
	blockMap := RenderBlockMap(blockFiles(headers))
	finalEntries := append([]zipEntry(nil), entries...)
	finalEntries = append(finalEntries, zipEntry{name: "AppxBlockMap.xml", data: []byte(blockMap)})
	data, err := writeZip(finalEntries, cfg.MTime)
	if err != nil {
		return nil, err
	}
	return data, nil
}

// assembleBundle writes a regular bundle: the .msix payloads (arch-sorted)
// first so their data offsets are stable, then the bundle manifest, the
// content types and the block map.
func assembleBundle(sorted []BundlePackage, manifest, contentTypes, blockMap string, mtime time.Time) ([]byte, error) {
	var entries []zipEntry
	for _, p := range sorted {
		entries = append(entries, zipEntry{name: p.Filename, data: p.Data})
	}
	entries = append(entries,
		zipEntry{name: "AppxMetadata/AppxBundleManifest.xml", data: []byte(manifest)},
		zipEntry{name: "[Content_Types].xml", data: []byte(contentTypes), deflated: true},
		zipEntry{name: "AppxBlockMap.xml", data: []byte(blockMap)},
	)
	return writeZipOrdered(entries, mtime)
}

// WriteBundle builds a regular .msixbundle containing the given .msix files.
// It returns the bundle bytes and its file name.
//
// The payload .msix entries are written first, so their data offsets are
// stable: the manifest (written after them) can embed the real offsets. Two
// passes therefore converge: probe with zero offsets to learn the real ones,
// then rewrite with the final manifest and BlockMap.
func WriteBundle(cfg BundleConfig) ([]byte, string, error) {
	if len(cfg.Packages) == 0 {
		return nil, "", fmt.Errorf("at least one .msix package is required")
	}
	quad, err := ToQuadVersion(cfg.Version)
	if err != nil {
		return nil, "", err
	}
	sorted := append([]BundlePackage(nil), cfg.Packages...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Architecture < sorted[j].Architecture })

	writeBundleWithManifest := func(manifest string, blockMap string, contentTypes string) ([]byte, error) {
		return assembleBundle(sorted, manifest, contentTypes, blockMap, cfg.MTime)
	}

	contentTypes := RenderBundleContentTypes(sorted)
	// Probe manifest with zero offsets to learn the real payload offsets.
	probeEntries := make([]BundleEntry, len(sorted))
	for i, p := range sorted {
		probeEntries[i] = BundleEntry{Architecture: p.Architecture, Filename: p.Filename}
	}
	probeManifest := RenderBundleManifest(cfg.Identity, cfg.Publisher, quad, probeEntries)
	probeBlockMap := RenderBlockMap(nil)
	probeData, err := writeBundleWithManifest(probeManifest, probeBlockMap, contentTypes)
	if err != nil {
		return nil, "", err
	}
	probeHeaders, err := parseLocalHeaders(probeData)
	if err != nil {
		return nil, "", err
	}
	var manifestEntries []BundleEntry
	for _, p := range sorted {
		info, ok := probeHeaders[p.Filename]
		if !ok {
			return nil, "", fmt.Errorf("%s missing in probe bundle", p.Filename)
		}
		manifestEntries = append(manifestEntries, BundleEntry{
			Architecture: p.Architecture,
			Filename:     p.Filename,
			Offset:       info.dataOffset,
			Size:         int64(len(p.Data)),
		})
	}
	manifest := RenderBundleManifest(cfg.Identity, cfg.Publisher, quad, manifestEntries)
	// The bundle block map lists only the bundle manifest itself: like
	// MakeAppx output, the .msix payloads are validated through their own
	// embedded block maps when the applicable slice is installed, and
	// Windows rejects a bundle block map with extra files (0x80080205).
	// Probe header sizes are stable (same names), reuse them.
	manifestInfo := probeHeaders["AppxMetadata/AppxBundleManifest.xml"]
	blockMap := RenderBlockMap([]BlockMapFile{{
		Name:    "AppxMetadata/AppxBundleManifest.xml",
		Size:    int64(len(manifest)),
		LfhSize: manifestInfo.headerSize,
		Blocks:  blockHashes([]byte(manifest)),
	}})
	finalData, err := writeBundleWithManifest(manifest, blockMap, contentTypes)
	if err != nil {
		return nil, "", err
	}
	// Verify the final payload offsets match the manifest.
	finalHeaders, err := parseLocalHeaders(finalData)
	if err != nil {
		return nil, "", err
	}
	for _, e := range manifestEntries {
		if finalHeaders[e.Filename].dataOffset != e.Offset {
			return nil, "", fmt.Errorf("bundle offset moved for %s: %d vs %d", e.Filename, finalHeaders[e.Filename].dataOffset, e.Offset)
		}
	}
	bundleName := fmt.Sprintf("%s_%s.msixbundle", cfg.Package, cfg.Version)
	return finalData, bundleName, nil
}

// RebundleConfig names what Rebundle puts into a bundle again.
type RebundleConfig struct {
	Dir           string   // holds <Package>_<Version>_<arch>.msix
	Package       string   // file name prefix
	Version       string   // original version, e.g. 0.1.0
	Identity      string   // default DefaultIdentity
	Publisher     string   // the same publisher as in the packages
	Architectures []string // x64 and arm64, whichever Dir has a package for
}

// Rebundle replaces <Package>_<Version>.msixbundle in Dir by a bundle of the
// .msix files that are in Dir now, and returns its path.
//
// It is the step between signing the packages and signing the bundle. The
// signature of a bundle covers its manifest only: the block map of a bundle
// lists nothing else, and the manifest names the packages by offset and size.
// The packages therefore carry their own signatures, which is why SignTool
// signs the packages of a bundle first and puts them into it, and why a bundle
// of unsigned packages is refused even when the bundle itself is signed. A
// signed package is larger than the unsigned one, so the manifest (and its
// entry in the block map) is written again with the new offsets and sizes.
func Rebundle(cfg RebundleConfig) (string, error) {
	identity := cfg.Identity
	if identity == "" {
		identity = DefaultIdentity
	}
	var packages []BundlePackage
	for _, arch := range cfg.Architectures {
		filename := fmt.Sprintf("%s_%s_%s.msix", cfg.Package, cfg.Version, arch)
		data, err := os.ReadFile(filepath.Join(cfg.Dir, filename)) //nolint:gosec // The caller names the directory of its own packages.
		if err != nil {
			return "", err
		}
		packages = append(packages, BundlePackage{Architecture: arch, Filename: filename, Data: data})
	}
	bundle, name, err := WriteBundle(BundleConfig{
		Package:   cfg.Package,
		Version:   cfg.Version,
		Identity:  identity,
		Publisher: cfg.Publisher,
		Packages:  packages,
		MTime:     time.Unix(sourceEpoch(), 0).UTC(),
	})
	if err != nil {
		return "", err
	}
	path := filepath.Join(cfg.Dir, name)
	if err := os.WriteFile(path, bundle, 0o644); err != nil {
		return "", err
	}
	return path, nil
}
