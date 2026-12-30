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

package builddeb

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestMapDebArch(t *testing.T) {
	debArch, tarArch, err := MapDebArch("x86_64")
	if err != nil {
		t.Fatal(err)
	}
	if debArch != "amd64" || tarArch != "x64" {
		t.Fatalf("x86_64 -> %q/%q, want amd64/x64", debArch, tarArch)
	}
	debArch, tarArch, err = MapDebArch("aarch64")
	if err != nil {
		t.Fatal(err)
	}
	if debArch != "arm64" || tarArch != "arm64" {
		t.Fatalf("aarch64 -> %q/%q, want arm64/arm64", debArch, tarArch)
	}
	if _, _, err := MapDebArch("riscv64"); err == nil {
		t.Fatal("expected an error for an unsupported architecture")
	} else if !strings.Contains(err.Error(), "riscv64") {
		t.Fatalf("error %q does not name the architecture", err)
	}
}

func TestMapGoArch(t *testing.T) {
	debArch, tarArch, err := MapGoArch("arm64")
	if err != nil {
		t.Fatal(err)
	}
	if debArch != "arm64" || tarArch != "arm64" {
		t.Fatalf("arm64 -> %q/%q, want arm64/arm64", debArch, tarArch)
	}
	debArch, tarArch, err = MapGoArch("amd64")
	if err != nil {
		t.Fatal(err)
	}
	if debArch != "amd64" || tarArch != "x64" {
		t.Fatalf("amd64 -> %q/%q, want amd64/x64", debArch, tarArch)
	}
	if _, _, err := MapGoArch("386"); err == nil {
		t.Fatal("386 is not a package architecture")
	}
}

func TestCheckMachine(t *testing.T) {
	if runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64") {
		t.Skip("the test binary is an ELF file of amd64 or arm64 only on Linux")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := checkMachine(exe, runtime.GOARCH); err != nil {
		t.Fatalf("the test binary is %s: %v", runtime.GOARCH, err)
	}
	other := "arm64"
	if runtime.GOARCH == "arm64" {
		other = "amd64"
	}
	if err := checkMachine(exe, other); err == nil {
		t.Fatalf("a %s program was accepted as %s", runtime.GOARCH, other)
	}
	script := filepath.Join(t.TempDir(), "script")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := checkMachine(script, runtime.GOARCH); err == nil {
		t.Fatal("a script was accepted as an ELF file")
	}
}

func TestRunRefusesAnExecutableOfAnotherArchitecture(t *testing.T) {
	stage, out := fixtureRoot(t)
	err := Run([]string{
		"--package", "vfox-plus-test",
		"--version", "1.2.3",
		"--goarch", "arm64",
		"--stage", stage,
		"--executable", "vfox-plus",
		"--depends", "libc6",
		"--technology", "testtech",
		out,
	})
	if err == nil || !strings.Contains(err.Error(), "not an ELF file") {
		t.Fatalf("a script was packaged as arm64: %v", err)
	}
	if matches, _ := filepath.Glob(filepath.Join(out, "*.deb")); len(matches) != 0 {
		t.Fatalf("a package was written after the refusal: %v", matches)
	}
}

func TestRenderChangelog(t *testing.T) {
	got := RenderChangelog("vfox-plus", "1.2.3", "Jane Doe <jane@example.com>", 0)
	if !strings.Contains(got, "vfox-plus (1.2.3) unstable; urgency=medium") {
		t.Fatalf("changelog header missing:\n%s", got)
	}
	if !strings.Contains(got, "  * Release 1.2.3. See https://github.com/version-fox/vfox-plus/releases.") {
		t.Fatalf("changelog entry missing:\n%s", got)
	}
	if !strings.Contains(got, " -- Jane Doe <jane@example.com>  ") {
		t.Fatalf("changelog trailer missing:\n%s", got)
	}
	// The whole line: the date of the epoch, in UTC.
	if want := " -- Jane Doe <jane@example.com>  Thu, 01 Jan 1970 00:00:00 +0000\n"; !strings.HasSuffix(got, want) {
		t.Fatalf("changelog trailer = %q, want it to end with %q", got[strings.LastIndex(got, " -- "):], want)
	}
}

// inTimeZone sets the time zone of the machine, which time.Local is, to a zone of the given name and offset east of
// UTC until the test ends.
func inTimeZone(t *testing.T, name string, offset time.Duration) {
	t.Helper()
	previous := time.Local
	time.Local = time.FixedZone(name, int(offset/time.Second))
	t.Cleanup(func() { time.Local = previous })
}

// timeZones are zones far from UTC on both sides, and UTC itself.
var timeZones = []struct {
	name   string
	offset time.Duration
}{
	{"UTC", 0},
	{"Asia/Shanghai", 8 * time.Hour},
	{"America/Los_Angeles", -8 * time.Hour},
}

// The date of the changelog is that of SOURCE_DATE_EPOCH in UTC, whatever the time zone of the machine is. 1700000000 is
// Tue, 14 Nov 2023 22:13:20 UTC: 06:13:20 on the 15th in Shanghai, and 14:13:20 on the 14th in Los Angeles.
func TestRenderChangelogDateIsInUTC(t *testing.T) {
	const want = " -- Jane Doe <jane@example.com>  Tue, 14 Nov 2023 22:13:20 +0000\n"
	for _, zone := range timeZones {
		t.Run(zone.name, func(t *testing.T) {
			inTimeZone(t, zone.name, zone.offset)
			got := RenderChangelog("vfox-plus", "1.2.3", "Jane Doe <jane@example.com>", 1700000000)
			if !strings.HasSuffix(got, want) {
				t.Fatalf("changelog trailer = %q, want it to end with %q", got[strings.LastIndex(got, " -- "):], want)
			}
		})
	}
}

func TestParseArgs(t *testing.T) {
	opts, err := parseArgs([]string{
		"--package", "vfox-plus",
		"--version", "1.2.3",
		"--stage", "/tmp/stage",
		"--executable", "vfox-plus",
		"--depends", "libc6",
		"--recommends", "fonts-noto-cjk",
		"--technology", "mygo",
		"--goarch", "arm64",
		"--notice", "/tmp/NOTICE",
		"/tmp/out",
	})
	if err != nil {
		t.Fatal(err)
	}
	if opts.pkg != "vfox-plus" || opts.output != "/tmp/out" || opts.goarch != "arm64" {
		t.Fatalf("unexpected options: %+v", opts)
	}
	if _, err := parseArgs([]string{"--bogus", "x", "/tmp/out"}); err == nil {
		t.Fatal("expected an error for an unknown option")
	}
	if _, err := parseArgs([]string{"--package", "p", "/tmp/out"}); err == nil {
		t.Fatal("expected an error for missing required options")
	}
	if _, err := parseArgs(nil); err == nil {
		t.Fatal("expected an error for a missing output directory")
	}
}

// fixtureRoot creates a repository layout with a stage, a packaging
// directory and a LICENSE, and moves the test into it so findPackagingDir
// resolves the fixture.
func fixtureRoot(t *testing.T) (stage, out string) {
	t.Helper()
	root := t.TempDir()
	packaging := filepath.Join(root, "shared", "packaging", "linux")
	if err := os.MkdirAll(packaging, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{appID + ".desktop", appID + ".metainfo.xml", appID + ".svg"} {
		if err := os.WriteFile(filepath.Join(packaging, name), []byte("test "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "LICENSE"), []byte("license\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stage = filepath.Join(root, "stage")
	if err := os.MkdirAll(filepath.Join(stage, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []struct {
		path string
		mode os.FileMode
		body string
	}{
		{"vfox-plus", 0o755, "#!/bin/sh\necho hi\n"},
		{filepath.Join("bin", "helper"), 0o755, "#!/bin/sh\necho helper\n"},
		{"data.txt", 0o644, "data\n"},
	} {
		if err := os.WriteFile(filepath.Join(stage, f.path), []byte(f.body), f.mode); err != nil {
			t.Fatal(err)
		}
	}
	out = filepath.Join(root, "out")
	t.Chdir(root)
	t.Setenv("SOURCE_DATE_EPOCH", "1234567890")
	t.Setenv("DEB_MAINTAINER", "Test User <test@example.com>")
	return stage, out
}

func runBuild(t *testing.T, args ...string) {
	t.Helper()
	if err := Run(args); err != nil {
		t.Fatal(err)
	}
}

func globOne(t *testing.T, dir, pattern string) string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one %s in %s, got %v", pattern, dir, matches)
	}
	return matches[0]
}

// readAr parses a .deb (an ar archive) into its members.
func readAr(t *testing.T, path string) map[string][]byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 8 || string(data[:8]) != "!<arch>\n" {
		t.Fatalf("%s is not an ar archive", path)
	}
	members := map[string][]byte{}
	off := 8
	for off < len(data) {
		if off+60 > len(data) {
			t.Fatalf("truncated ar header in %s", path)
		}
		header := data[off : off+60]
		if header[58] != '`' || header[59] != '\n' {
			t.Fatalf("bad ar header in %s", path)
		}
		name := strings.TrimSpace(string(header[:16]))
		size, err := strconv.ParseInt(strings.TrimSpace(string(header[48:58])), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		off += 60
		if off+int(size) > len(data) {
			t.Fatalf("truncated ar member %s in %s", name, path)
		}
		members[name] = data[off : off+int(size)]
		off += int(size)
		if size%2 == 1 {
			off++
		}
	}
	return members
}

// readTarGz reads a gzip-compressed tar archive into name -> header.
func readTarGz(t *testing.T, data []byte) map[string]*tar.Header {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gz.Close() }()
	members := map[string]*tar.Header{}
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		members[header.Name] = header
		if _, err := io.Copy(io.Discard, tr); err != nil { //nolint:gosec // The archive that the test has just built.
			t.Fatal(err)
		}
	}
	return members
}

// readTarGzFile returns the content of one file in a gzip-compressed tar.
func readTarGzFile(t *testing.T, data []byte, name string) []byte {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			t.Fatalf("no %s in archive", name)
		}
		if err != nil {
			t.Fatal(err)
		}
		if header.Name == name {
			content, err := io.ReadAll(tr)
			if err != nil {
				t.Fatal(err)
			}
			return content
		}
		if _, err := io.Copy(io.Discard, tr); err != nil { //nolint:gosec // The archive that the test has just built.
			t.Fatal(err)
		}
	}
}

func controlField(t *testing.T, control, field string) string {
	t.Helper()
	for _, line := range strings.Split(control, "\n") {
		if strings.HasPrefix(line, field+":") {
			return strings.TrimSpace(strings.TrimPrefix(line, field+":"))
		}
	}
	t.Fatalf("control field %s missing:\n%s", field, control)
	return ""
}

func TestRunBuildsDebAndTarball(t *testing.T) {
	stage, out := fixtureRoot(t)
	notice := filepath.Join(stage, "NOTICE.txt")
	if err := os.WriteFile(notice, []byte("third-party\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A checkout of a user whose files the group can write.
	for _, file := range []string{notice, "LICENSE"} {
		if err := os.Chmod(file, 0o664); err != nil {
			t.Fatal(err)
		}
	}
	debArch, tarArch, err := MapDebArch(unameMachine())
	if err != nil {
		t.Fatal(err)
	}
	runBuild(t,
		"--package", "vfox-plus-test",
		"--version", "1.2.3",
		"--stage", stage,
		"--executable", "vfox-plus",
		"--depends", "libc6",
		"--recommends", "fonts-noto-cjk",
		"--technology", "testtech",
		"--notice", notice,
		out,
	)

	deb := globOne(t, out, "*.deb")
	if want := filepath.Join(out, "vfox-plus-test_1.2.3_"+debArch+".deb"); deb != want {
		t.Fatalf("deb = %s, want %s", deb, want)
	}
	tarball := globOne(t, out, "*.tar.gz")
	if want := filepath.Join(out, "vfox-plus-test-1.2.3-linux-"+tarArch+".tar.gz"); tarball != want {
		t.Fatalf("tarball = %s, want %s", tarball, want)
	}

	members := readAr(t, deb)
	controlData, ok := members["control.tar.gz"]
	if !ok {
		t.Fatalf("control.tar.gz missing in %s: %v", deb, members)
	}
	var dataData []byte
	for name, content := range members {
		if strings.HasPrefix(name, "data.tar.") {
			dataData = content
		}
	}
	if dataData == nil {
		t.Fatalf("data tarball missing in %s", deb)
	}
	control := string(readTarGzFile(t, controlData, "./control"))
	for _, want := range []string{
		"Package: vfox-plus-test",
		"Version: 1.2.3",
		"Architecture: " + debArch,
		"Maintainer: Test User <test@example.com>",
		"Depends: libc6",
		"Recommends: vfox, fonts-noto-cjk",
		"Provides: vfox-plus",
		"Conflicts: vfox-plus",
		"Replaces: vfox-plus",
		"Description: Material 3 Expressive desktop GUI for vfox (testtech)",
	} {
		if !strings.Contains(control, want) {
			t.Fatalf("control missing %q:\n%s", want, control)
		}
	}
	if field := controlField(t, control, "Installed-Size"); field == "" {
		t.Fatalf("Installed-Size empty:\n%s", control)
	}

	data := readTarGz(t, dataData)
	for _, name := range []string{
		"./usr/lib/vfox-plus/vfox-plus",
		"./usr/lib/vfox-plus/bin/helper",
		"./usr/lib/vfox-plus/data.txt",
		"./usr/share/applications/" + appID + ".desktop",
		"./usr/share/metainfo/" + appID + ".metainfo.xml",
		"./usr/share/icons/hicolor/scalable/apps/" + appID + ".svg",
		"./usr/share/doc/vfox-plus-test/copyright",
		"./usr/share/doc/vfox-plus-test/changelog.gz",
		"./usr/share/doc/vfox-plus-test/THIRD-PARTY-LICENSES",
		"./usr/share/lintian/overrides/vfox-plus-test",
	} {
		if _, ok := data[name]; !ok {
			t.Fatalf("%s missing in data tarball", name)
		}
	}
	symlink, ok := data["./usr/bin/vfox-plus"]
	if !ok {
		t.Fatal("./usr/bin/vfox-plus missing in data tarball")
	}
	if symlink.Typeflag != tar.TypeSymlink || symlink.Linkname != "../lib/vfox-plus/vfox-plus" {
		t.Fatalf("bad ./usr/bin/vfox-plus entry: %+v", symlink)
	}
	changelogGz := readTarGzFile(t, dataData, "./usr/share/doc/vfox-plus-test/changelog.gz")
	gz, err := gzip.NewReader(bytes.NewReader(changelogGz))
	if err != nil {
		t.Fatal(err)
	}
	changelog, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(changelog), "vfox-plus-test (1.2.3) unstable; urgency=medium") {
		t.Fatalf("changelog content wrong:\n%s", changelog)
	}

	tarballData, err := os.ReadFile(tarball)
	if err != nil {
		t.Fatal(err)
	}
	tarballMembers := readTarGz(t, tarballData)
	folder := "vfox-plus-test-1.2.3-linux-" + tarArch + "/"
	want := []string{
		folder,
		folder + "vfox-plus",
		folder + "bin/",
		folder + "bin/helper",
		folder + "data.txt",
		folder + "LICENSE",
		folder + "NOTICE.txt",
	}
	for _, name := range want {
		header, ok := tarballMembers[name]
		if !ok {
			t.Fatalf("%s missing in tarball", name)
		}
		if header.Uid != 0 || header.Gid != 0 {
			t.Fatalf("%s has owner %d:%d, want 0:0", name, header.Uid, header.Gid)
		}
		if header.Mode&0o022 != 0 {
			t.Errorf("%s has the mode %o, which others of the group can write", name, header.Mode)
		}
	}
	// Nothing outside the folder, and no entry for the directory that the archive is extracted into.
	for name := range tarballMembers {
		if !slices.Contains(want, name) {
			t.Errorf("the tarball holds %q", name)
		}
	}
	if got := string(readTarGzFile(t, tarballData, folder+"LICENSE")); got != "license\n" {
		t.Fatalf("LICENSE content = %q", got)
	}
}

// TestAStageUnderAPathWithGlobCharactersIsPackaged: nfpm reads the path of every file as a glob,
// so the stage is packaged from a copy of it, whose path has no such characters. Packaged where it
// lies, a stage under a folder named like this one is not found: nfpm looks for other paths.
func TestAStageUnderAPathWithGlobCharactersIsPackaged(t *testing.T) {
	stage, out := fixtureRoot(t)
	folder := filepath.Join(filepath.Dir(stage), "build [old] {a,b}")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(folder, "stage")
	if err := os.Rename(stage, moved); err != nil {
		t.Fatal(err)
	}
	runBuild(t,
		"--package", "vfox-plus-test",
		"--version", "1.2.3",
		"--stage", moved,
		"--executable", "vfox-plus",
		"--depends", "libc6",
		"--technology", "testtech",
		out,
	)
	var dataData []byte
	for name, content := range readAr(t, globOne(t, out, "*.deb")) {
		if strings.HasPrefix(name, "data.tar.") {
			dataData = content
		}
	}
	if dataData == nil {
		t.Fatal("data tarball missing")
	}
	data := readTarGz(t, dataData)
	for _, name := range []string{
		"./usr/lib/vfox-plus/vfox-plus",
		"./usr/lib/vfox-plus/bin/helper",
		"./usr/lib/vfox-plus/data.txt",
	} {
		if header, ok := data[name]; !ok || header.Typeflag != tar.TypeReg {
			t.Errorf("%s is not a file of the data tarball: %+v", name, header)
		}
	}
}

// TestTheTarballExtractsIntoItsOwnFolder extracts the tarball with tar, as the install guide says, into a folder of a
// home that only its owner reads: it must add one folder to it and change neither it nor anything else.
func TestTheTarballExtractsIntoItsOwnFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the permissions of Unix")
	}
	if _, err := exec.LookPath("tar"); err != nil {
		t.Skip("tar is not installed")
	}
	stage, out := fixtureRoot(t)
	runBuild(t,
		"--package", "vfox-plus",
		"--version", "1.2.3",
		"--stage", stage,
		"--executable", "vfox-plus",
		"--depends", "libc6",
		"--technology", "testtech",
		out,
	)
	tarball := globOne(t, out, "*.tar.gz")
	home := filepath.Join(t.TempDir(), "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(home, 0o700); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("tar", "-xzf", tarball, "-C", home).CombinedOutput(); err != nil {
		t.Fatalf("tar: %v: %s", err, output)
	}
	info, err := os.Stat(home)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Errorf("extracting the tarball made the permissions of the folder %o, want 700 as they were", info.Mode().Perm())
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	folder := strings.TrimSuffix(filepath.Base(tarball), ".tar.gz")
	if len(entries) != 1 || entries[0].Name() != folder || !entries[0].IsDir() {
		t.Fatalf("extracting the tarball added %v, want the folder %s alone", entries, folder)
	}
	program, err := os.Stat(filepath.Join(home, folder, "vfox-plus"))
	if err != nil || program.Mode()&0o111 == 0 {
		t.Fatalf("the program in the folder: %v, %v", program, err)
	}
}

// TestASetuidBitOfTheStageIsKept: nothing sets a setuid bit, but one that a file of the
// stage has stays, in both packages, as chmod -R u+rwX,go+rX,go-w leaves it.
func TestASetuidBitOfTheStageIsKept(t *testing.T) {
	stage, out := fixtureRoot(t)
	if err := os.Chmod(filepath.Join(stage, "bin", "helper"), 0o755|os.ModeSetuid); err != nil {
		t.Fatal(err)
	}
	runBuild(t,
		"--package", "vfox-plus-test",
		"--version", "1.2.3",
		"--stage", stage,
		"--executable", "vfox-plus",
		"--depends", "libc6",
		"--technology", "testtech",
		out,
	)
	deb := globOne(t, out, "*.deb")
	members := readAr(t, deb)
	var dataData []byte
	for name, content := range members {
		if strings.HasPrefix(name, "data.tar.") {
			dataData = content
		}
	}
	if dataData == nil {
		t.Fatal("data tarball missing")
	}
	data := readTarGz(t, dataData)
	header, ok := data["./usr/lib/vfox-plus/bin/helper"]
	if !ok {
		t.Fatal("helper missing in data tarball")
	}
	if header.Mode&0o7777 != 0o4755 {
		t.Fatalf("helper mode = %o, want 4755", header.Mode)
	}
	plain, ok := data["./usr/lib/vfox-plus/vfox-plus"]
	if !ok {
		t.Fatal("vfox-plus missing in data tarball")
	}
	if plain.Mode&0o7777 != 0o755 {
		t.Fatalf("vfox-plus mode = %o, want 755", plain.Mode)
	}

	tarballData, err := os.ReadFile(globOne(t, out, "*.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	_, tarArch, err := MapDebArch(unameMachine())
	if err != nil {
		t.Fatal(err)
	}
	tarHeader, ok := readTarGz(t, tarballData)["vfox-plus-test-1.2.3-linux-"+tarArch+"/bin/helper"]
	if !ok {
		t.Fatal("helper missing in tarball")
	}
	if tarHeader.Mode&0o7777 != 0o4755 {
		t.Fatalf("tarball helper mode = %o, want 4755", tarHeader.Mode)
	}
}

func TestReproducibleBuild(t *testing.T) {
	buildOnce := func(t *testing.T, stamp time.Time) (debBytes, tarballBytes []byte) {
		t.Helper()
		stage, out := fixtureRoot(t)
		// Source timestamps must not leak into the packages.
		stampFile := func(path string) {
			if err := os.Chtimes(path, stamp, stamp); err != nil {
				t.Fatal(err)
			}
		}
		stampFile(stage)
		if err := filepath.Walk(stage, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				t.Fatal(err)
			}
			return os.Chtimes(path, stamp, stamp) //nolint:gosec // The stage of the test, which nobody else writes.
		}); err != nil {
			t.Fatal(err)
		}
		runBuild(t,
			"--package", "vfox-plus-test",
			"--version", "1.2.3",
			"--stage", stage,
			"--executable", "vfox-plus",
			"--depends", "libc6",
			"--technology", "testtech",
			out,
		)
		debBytes, err := os.ReadFile(globOne(t, out, "*.deb"))
		if err != nil {
			t.Fatal(err)
		}
		tarballBytes, err = os.ReadFile(globOne(t, out, "*.tar.gz"))
		if err != nil {
			t.Fatal(err)
		}
		return debBytes, tarballBytes
	}
	firstDeb, firstTarball := buildOnce(t, time.Unix(1000000000, 0).UTC())
	secondDeb, secondTarball := buildOnce(t, time.Unix(1100000000, 0).UTC())
	if !bytes.Equal(firstDeb, secondDeb) {
		t.Fatal("two builds with the same SOURCE_DATE_EPOCH produced different .deb files")
	}
	if !bytes.Equal(firstTarball, secondTarball) {
		t.Fatal("two builds with the same SOURCE_DATE_EPOCH produced different .tar.gz files")
	}
}

// The same inputs make the same packages on a machine in any time zone, so that whoever builds a release again to compare it
// gets the same files as the runner of CI, which is on UTC.
func TestReproducibleBuildInEveryTimeZone(t *testing.T) {
	var first struct{ deb, tarball []byte }
	for i, zone := range timeZones {
		t.Run(zone.name, func(t *testing.T) {
			inTimeZone(t, zone.name, zone.offset)
			stage, out := fixtureRoot(t)
			runBuild(t,
				"--package", "vfox-plus-test",
				"--version", "1.2.3",
				"--stage", stage,
				"--executable", "vfox-plus",
				"--depends", "libc6",
				"--technology", "testtech",
				out,
			)
			deb, err := os.ReadFile(globOne(t, out, "*.deb"))
			if err != nil {
				t.Fatal(err)
			}
			tarball, err := os.ReadFile(globOne(t, out, "*.tar.gz"))
			if err != nil {
				t.Fatal(err)
			}
			if i == 0 {
				first.deb, first.tarball = deb, tarball
				return
			}
			if !bytes.Equal(deb, first.deb) {
				t.Errorf("the .deb built in %s is not the one built in %s", zone.name, timeZones[0].name)
			}
			if !bytes.Equal(tarball, first.tarball) {
				t.Errorf("the .tar.gz built in %s is not the one built in %s", zone.name, timeZones[0].name)
			}
		})
	}
}

// TestRunBuildsVfoxPlusDeb builds the renamed "vfox-plus" package: the file
// name drops the "-mygo" suffix, the control file conflicts with and replaces
// the old "vfox-plus-mygo" name instead of itself, and the documentation
// paths use the new name.
func TestRunBuildsVfoxPlusDeb(t *testing.T) {
	stage, out := fixtureRoot(t)
	debArch, _, err := MapDebArch(unameMachine())
	if err != nil {
		t.Fatal(err)
	}
	runBuild(t,
		"--package", "vfox-plus",
		"--version", "1.2.3",
		"--stage", stage,
		"--executable", "vfox-plus",
		"--depends", "libc6",
		"--technology", "testtech",
		out,
	)
	deb := globOne(t, out, "*.deb")
	if want := filepath.Join(out, "vfox-plus_1.2.3_"+debArch+".deb"); deb != want {
		t.Fatalf("deb = %s, want %s", deb, want)
	}
	members := readAr(t, deb)
	controlData, ok := members["control.tar.gz"]
	if !ok {
		t.Fatalf("control.tar.gz missing in %s", deb)
	}
	control := string(readTarGzFile(t, controlData, "./control"))
	for _, want := range []string{
		"Package: vfox-plus",
		"Conflicts: vfox-plus-mygo",
		"Replaces: vfox-plus-mygo",
	} {
		if !strings.Contains(control, want) {
			t.Errorf("control missing %q:\n%s", want, control)
		}
	}
	for _, line := range strings.Split(control, "\n") {
		if strings.HasPrefix(line, "Provides:") {
			t.Errorf("vfox-plus must not provide itself:\n%s", control)
		}
	}
	var dataData []byte
	for name, content := range members {
		if strings.HasPrefix(name, "data.tar.") {
			dataData = content
		}
	}
	if dataData == nil {
		t.Fatal("data tarball missing")
	}
	data := readTarGz(t, dataData)
	for _, name := range []string{
		"./usr/share/doc/vfox-plus/copyright",
		"./usr/share/lintian/overrides/vfox-plus",
	} {
		if _, ok := data[name]; !ok {
			t.Errorf("%s missing in data tarball", name)
		}
	}
}
