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

package chrome

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// commandLine is what chromedp would start Chrome with, given the options. The binary of the options does not exist, so
// no Chrome starts.
func commandLine(t *testing.T, options []chromedp.ExecAllocatorOption) []string {
	t.Helper()
	var mu sync.Mutex
	var args []string
	options = append(slices.Clip(options), chromedp.ModifyCmdFunc(func(cmd *exec.Cmd) {
		mu.Lock()
		defer mu.Unlock()
		args = slices.Clone(cmd.Args[1:])
	}))
	allocator, cancel := chromedp.NewExecAllocator(context.Background(), options...)
	defer cancel()
	tab, closeTab := chromedp.NewContext(allocator)
	defer closeTab()
	if err := chromedp.Do(tab); err == nil {
		t.Fatal("a Chrome that does not exist was started")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(args) == 0 {
		t.Fatal("chromedp made no command")
	}
	return args
}

// person is a person's computer: Linux, not root, no container.
var person = computer{system: "linux", euid: 1000, exists: func(string) bool { return false }, getenv: func(string) string { return "" }}

func TestTheOptionsAskForTheWeakeningsThatTheCaseNeedsAndNoOther(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "chrome")
	plain := commandLine(t, optionsOn(person, missing, 412, 915))
	for _, want := range []string{"--headless=new", "--window-size=412,915", "--no-first-run", "--no-proxy-server", "--hide-scrollbars", "--mute-audio",
		"--host-resolver-rules=" + loopbackOnly} {
		if !slices.Contains(plain, want) {
			t.Errorf("Chrome is started with %q, want %s", plain, want)
		}
	}
	// Chrome keeps its sandbox, and checks certificates, unless something asks otherwise.
	for _, unwanted := range []string{"--no-sandbox", "--ignore-certificate-errors"} {
		if slices.Contains(plain, unwanted) {
			t.Errorf("Chrome is started with %q, which has %s that nothing asked for", plain, unwanted)
		}
	}

	for name, c := range map[string]struct {
		options []Option
		want    []string
		not     []string
	}{
		"without the sandbox":       {[]Option{WithoutSandbox()}, []string{"--no-sandbox"}, []string{"--ignore-certificate-errors"}},
		"for a server of the test":  {[]Option{IgnoringCertificateErrors()}, []string{"--ignore-certificate-errors"}, []string{"--no-sandbox"}},
		"both, as a test asks them": {[]Option{IgnoringCertificateErrors(), WithoutSandbox()}, []string{"--no-sandbox", "--ignore-certificate-errors"}, nil},
	} {
		got := commandLine(t, optionsOn(person, missing, 412, 915, c.options...))
		for _, want := range c.want {
			if !slices.Contains(got, want) {
				t.Errorf("%s: Chrome is started with %q, want %s", name, got, want)
			}
		}
		for _, unwanted := range c.not {
			if slices.Contains(got, unwanted) {
				t.Errorf("%s: Chrome is started with %q, which has %s", name, got, unwanted)
			}
		}
	}
}

func TestChromeGoesWithoutItsSandboxWhereItCannotHaveIt(t *testing.T) {
	has := func(paths ...string) func(string) bool {
		return func(path string) bool { return slices.Contains(paths, path) }
	}
	set := func(name, value string) func(string) string {
		return func(asked string) string {
			if asked == name {
				return value
			}
			return ""
		}
	}
	for name, c := range map[string]struct {
		computer computer
		unusable bool
	}{
		"a person on Linux":   {person, false},
		"root":                {computer{"linux", 0, person.exists, person.getenv}, true},
		"Docker":              {computer{"linux", 1000, has("/.dockerenv"), person.getenv}, true},
		"Podman":              {computer{"linux", 1000, has("/run/.containerenv"), person.getenv}, true},
		"systemd-nspawn, LXC": {computer{"linux", 1000, person.exists, set("container", "lxc")}, true},
		"Kubernetes":          {computer{"linux", 1000, person.exists, set("KUBERNETES_SERVICE_HOST", "10.96.0.1")}, true},
		"macOS, as root":      {computer{"darwin", 0, person.exists, person.getenv}, false},
		"Windows":             {computer{"windows", -1, person.exists, person.getenv}, false},
	} {
		if got := c.computer.sandboxUnusable(); got != c.unusable {
			t.Errorf("%s: sandboxUnusable = %v, want %v", name, got, c.unusable)
		}
	}
	// Where it cannot have it, it goes without, with nothing asked.
	got := commandLine(t, optionsOn(computer{"linux", 1000, has("/.dockerenv"), person.getenv}, filepath.Join(t.TempDir(), "chrome"), 800, 600))
	if !slices.Contains(got, "--no-sandbox") {
		t.Errorf("Chrome in a container is started with %q, want --no-sandbox", got)
	}
}

// The browser reaches every form of the loopback interface of this computer, and no other name: what it asks of its own
// finds no server. A computer without a network fails the other name anyway.
func TestChromeReachesNothingBeyondThisComputer(t *testing.T) {
	binary, err := Find("")
	if err != nil {
		t.Skip("no Chrome to drive: set CHROME_BIN")
	}
	page := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "<!doctype html><title>here</title>")
	})
	four := httptest.NewServer(page)
	t.Cleanup(four.Close)
	port := four.URL[strings.LastIndex(four.URL, ":")+1:]
	here := []string{four.URL, "http://localhost:" + port, "http://localhost.:" + port, "http://gateway.localhost:" + port,
		"http://gateway.localhost.:" + port, "http://[::ffff:127.0.0.1]:" + port}
	if listener, err := net.Listen("tcp6", "[::1]:0"); err == nil {
		six := &httptest.Server{Listener: listener, Config: &http.Server{Handler: page, ReadHeaderTimeout: time.Minute}}
		six.Start()
		t.Cleanup(six.Close)
		here = append(here, six.URL)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	allocator, stopAllocator := chromedp.NewExecAllocator(ctx, Options(binary, 800, 600, WithoutSandbox())...)
	defer stopAllocator()
	tab, closeTab := chromedp.NewContext(allocator)
	defer closeTab()
	defer Close(tab)
	for _, address := range here {
		if err := chromedp.Do(tab, chromedp.Navigate(address)); err != nil {
			t.Errorf("%s: %v", address, err)
		}
	}
	if err := chromedp.Do(tab, chromedp.Navigate("http://example.com/")); err == nil || !strings.Contains(err.Error(), "ERR_NAME_NOT_RESOLVED") {
		t.Errorf("a name of another computer: err = %v, want ERR_NAME_NOT_RESOLVED", err)
	}
}

// A name that only begins as the loopback address is none of this computer's: the rules do not let it through. A rule of
// the test that gives it the server of the test shows whether they do, as a rule that lets a name through comes first.
func TestChromeDoesNotLetThroughANameThatBeginsAsTheLoopbackAddress(t *testing.T) {
	binary, err := Find("")
	if err != nil {
		t.Skip("no Chrome to drive: set CHROME_BIN")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "<!doctype html><title>here</title>")
	}))
	t.Cleanup(server.Close)
	port := server.URL[strings.LastIndex(server.URL, ":")+1:]

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	options := append(Options(binary, 800, 600, WithoutSandbox()),
		chromedp.Flag("host-resolver-rules", "MAP 127.vfox.invalid 127.0.0.1 , "+loopbackOnly))
	allocator, stopAllocator := chromedp.NewExecAllocator(ctx, options...)
	defer stopAllocator()
	tab, closeTab := chromedp.NewContext(allocator)
	defer closeTab()
	defer Close(tab)
	if err := chromedp.Do(tab, chromedp.Navigate("http://127.vfox.invalid:"+port+"/")); err != nil {
		t.Errorf("the rules let 127.vfox.invalid through, which the resolver of this computer was then asked for: %v", err)
	}
}

// The resolver of the browser of a tool lets through what RequireLoopback takes, written as Chrome writes it, and nothing
// that it refuses: an exclusion of a rule matches as path.Match does, with * for any characters.
func TestTheResolverOfChromeLetsThroughWhatRequireLoopbackTakes(t *testing.T) {
	letThrough := func(host string) bool {
		for _, rule := range strings.Split(loopbackOnly, ",") {
			if pattern, ok := strings.CutPrefix(strings.TrimSpace(rule), "EXCLUDE "); ok {
				matched, err := path.Match(pattern, host)
				if err != nil {
					t.Fatal(err)
				}
				if matched {
					return true
				}
			}
		}
		return false
	}
	// The address, and its host as Chrome writes it.
	for address, host := range map[string]string{
		"http://localhost:1": "localhost", "http://LocalHost:1": "localhost", "http://localhost.:1": "localhost.",
		"http://gateway.localhost:1": "gateway.localhost", "http://gateway.localhost.:1": "gateway.localhost.",
		"http://127.0.0.1:1": "127.0.0.1", "http://[::1]:1": "::1", "http://[0:0:0:0:0:0:0:1]:1": "::1",
		"http://[::ffff:127.0.0.1]:1": "::ffff:7f00:1",
		"http://127.0.0.2:1":          "127.0.0.2", "http://127.8.9.10:1": "127.8.9.10", "http://[::ffff:127.0.0.2]:1": "::ffff:7f00:2",
		"http://127.example.com:1": "127.example.com", "http://127.0.0.1.example.com:1": "127.0.0.1.example.com",
		"http://localhost.example.com:1": "localhost.example.com", "http://example.com:1": "example.com",
		"http://10.0.2.2:1": "10.0.2.2",
	} {
		taken := RequireLoopback(address) == nil
		if through := letThrough(host); through != taken {
			t.Errorf("%s: RequireLoopback takes it: %t, and the rules let %s through: %t", address, taken, host, through)
		}
	}
}

func TestOnlyAnAddressOfThisComputerIsGivenToChrome(t *testing.T) {
	for _, address := range []string{
		"https://localhost:8080", "http://127.0.0.1:43123/auth/connect/abc", "https://[::1]:8080/app",
		"http://LOCALHOST:1", "https://localhost.:8080", "https://gateway.localhost:8080",
		"http://[::ffff:127.0.0.1]:8080",
	} {
		if err := RequireLoopback(address); err != nil {
			t.Errorf("%s: %v", address, err)
		}
	}
	for _, address := range []string{
		"https://example.com:8080", "https://192.168.1.20:8080", "http://10.0.2.2:8080/auth/connect/abc", "https://[fe80::1]:8080",
		"http://0.0.0.0:8080", "http://[::]:8080", "https://localhost.example.com", "http://127.0.0.1@example.com/",
		"http://127.8.9.10:80", "http://127.example.com",
		"ftp://127.0.0.1/", "file:///etc/passwd", "localhost:8080", "127.0.0.1:8080", "", "https://:8080",
	} {
		if err := RequireLoopback(address); err == nil {
			t.Errorf("%s was taken for an address of this computer", address)
		} else if address != "" && !strings.Contains(err.Error(), address) {
			t.Errorf("%s: %v, want the address in the message", address, err)
		}
	}
}

// Close leaves a tab whose browser never started to its cancel function, which then returns: chromedp.Cancel would take
// the token that the function waits for, and it would wait forever.
func TestCloseLeavesATabWhoseBrowserDidNotStartToItsCancelFunction(t *testing.T) {
	allocator, stop := chromedp.NewExecAllocator(context.Background(), chromedp.ExecPath(filepath.Join(t.TempDir(), "no-chrome")))
	defer stop()
	tab, closeTab := chromedp.NewContext(allocator)
	done := make(chan struct{})
	go func() {
		Close(tab)
		closeTab()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * closeWait):
		t.Fatal("the cancel function of a tab whose browser did not start still waits after Close")
	}
}

func TestFind(t *testing.T) {
	t.Setenv("CHROME_BIN", "/from/env")
	if got, err := Find("/named"); err != nil || got != "/named" {
		t.Errorf("a named browser: %q, %v", got, err)
	}
	if got, err := Find(""); err != nil || got != "/from/env" {
		t.Errorf("$CHROME_BIN: %q, %v", got, err)
	}
	t.Setenv("CHROME_BIN", "")
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	if _, err := Find(""); err == nil && runtime.GOOS != "darwin" {
		t.Error("found a Chrome in an empty PATH")
	}
	if err := os.WriteFile(filepath.Join(bin, "chromium"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if got, err := Find(""); err != nil || got != filepath.Join(bin, "chromium") {
			t.Errorf("chromium in PATH: %q, %v", got, err)
		}
	}
}
