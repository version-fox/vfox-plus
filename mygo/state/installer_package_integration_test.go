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

//go:build integration && windows

package state_test

// vfox installed from the installed package of the release, as the application runs on Windows. Windows keeps what a
// packaged app creates in AppData where only the app sees it, so the manifest of the package leaves the folders of the
// programs of the user, of temporary files and of the application unvirtualized (shared/tooling/internal/buildmsix):
// Install vfox writes into the real %LOCALAPPDATA%\Programs\vfox, which terminals run. CI runs this test in the
// installed package (.github/workflows/mygo.yml, the job wsl), with a release that the test serves from the archive of
// the pinned vfox, and then looks from outside of the package for what the test wrote.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// currentPackageFamily is the family of the package that the process runs in, empty outside of one.
func currentPackageFamily() string {
	var length uint32 = 256
	name := make([]uint16, length)
	status, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentPackageFamilyName").Call(
		uintptr(unsafe.Pointer(&length)), uintptr(unsafe.Pointer(&name[0]))) //nolint:gosec // G103: the call writes into them.
	if status != 0 {
		return ""
	}
	return syscall.UTF16ToString(name)
}

// releaseOf serves, as the API of GitHub does, a release of vfox that holds the archive, whose name says its version.
func releaseOf(t *testing.T, archive string) string {
	t.Helper()
	content, err := os.ReadFile(archive) //nolint:gosec // The archive of the test.
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(archive)
	parts := strings.Split(name, "_")
	if len(parts) < 3 || parts[0] != "vfox" {
		t.Fatalf("%s is not named as an archive of vfox", name)
	}
	digest := sha256.Sum256(content)
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	mux.HandleFunc("/latest", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v" + parts[1], "html_url": server.URL, "assets": []map[string]any{{
				"name": name, "browser_download_url": server.URL + "/" + name, "size": len(content),
				"digest": "sha256:" + hex.EncodeToString(digest[:]),
			}},
		})
	})
	mux.HandleFunc("/"+name, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(content) })
	return server.URL + "/latest"
}

// probe writes a file at path.
func probe(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil { //nolint:gosec // A folder of the user of the runner.
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("written in the package\n"), 0o600); err != nil { //nolint:gosec // The probe of the test.
		t.Fatal(err)
	}
	return path
}

func TestInstallingVfoxFromTheInstalledPackage(t *testing.T) {
	family := os.Getenv("VFOX_PLUS_TEST_PACKAGE")
	archive := os.Getenv("VFOX_PLUS_TEST_VFOX_ARCHIVE")
	report := os.Getenv("VFOX_PLUS_TEST_REPORT")
	if family == "" || archive == "" || report == "" {
		t.Skip("runs in the installed package, with VFOX_PLUS_TEST_PACKAGE, VFOX_PLUS_TEST_VFOX_ARCHIVE and " +
			"VFOX_PLUS_TEST_REPORT: it installs vfox into the folder of programs of the user")
	}
	if got := currentPackageFamily(); got != family {
		t.Fatalf("the test runs in the package %q, want %q", got, family)
	}
	// The real folders of the user, as the application has them; a home of the test for what vfox writes there.
	environment := map[string]string{}
	for _, entry := range os.Environ() {
		if name, value, ok := strings.Cut(entry, "="); ok && name != "" && !strings.HasPrefix(strings.ToUpper(name), "VFOX_") {
			environment[name] = value
		}
	}
	home := filepath.Join(filepath.Dir(report), "home")
	if err := os.MkdirAll(home, 0o700); err != nil { //nolint:gosec // Beside the report of the test.
		t.Fatal(err)
	}
	maps.Copy(environment, map[string]string{"HOME": home, "USERPROFILE": home})
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		t.Fatal("LOCALAPPDATA is not set")
	}
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner: core.OsProcessRunner{}, SettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings()),
		Environment: environment, VfoxReleases: releaseOf(t, archive),
	})
	t.Cleanup(workspace.Dispose)
	workspace.Start()
	m := workspace.Local
	wait := func(done <-chan struct{}) state.InstallState {
		t.Helper()
		select {
		case <-done:
		case <-time.After(5 * time.Minute):
			t.Fatalf("%+v", m.Installer.State())
		}
		return m.Installer.State()
	}
	planned := wait(m.Installer.Plan(false))
	if planned.Phase != state.InstallPlanned {
		t.Fatalf("%+v %v", planned, planned.Err)
	}
	if want := filepath.Join(local, "Programs", "vfox", "vfox.exe"); !strings.EqualFold(planned.Plan.Path, want) {
		t.Fatalf("vfox goes to %s, want %s", planned.Plan.Path, want)
	}
	done, err := m.Installer.Install(planned.Plan.Version)
	if err != nil {
		t.Fatal(err)
	}
	if got := wait(done); got.Phase != state.InstallDone {
		t.Fatalf("%+v %v", got, got.Err)
	}
	if executable, _ := m.Vfox.Executable(); executable != planned.Plan.Path || m.Vfox.Availability() != state.VfoxReady {
		t.Errorf("the environment runs %q, %v", executable, m.Vfox.Availability())
	}
	// What the folders of the application and of temporary files hold, which it names to the person: logs of tasks and
	// downloaded updates.
	logs, err := core.UserCacheSubdir("vfox-plus", "package-test")
	if err != nil {
		t.Fatal(err)
	}
	temporary, err := os.CreateTemp("", "vfox-plus-package-test-*.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := temporary.Close(); err != nil {
		t.Fatal(err)
	}
	written := map[string][]string{
		"visible": {planned.Plan.Path, probe(t, filepath.Join(logs, "probe.txt")), temporary.Name()},
		// A folder of AppData that the package keeps virtualized: the step that runs the test must not see it outside,
		// which shows that Windows redirects what the test writes.
		"hidden": {probe(t, filepath.Join(local, "virtualization-control-of-vfoxplus", "probe.txt"))},
	}
	content, err := json.Marshal(written)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(report, content, 0o600); err != nil { //nolint:gosec // The report that the step names.
		t.Fatal(err)
	}
	for deadline := time.Now().Add(time.Minute); m.Installed.IsLoading() || m.Doctor.IsLoading(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the environment still reads")
		}
	}
}
