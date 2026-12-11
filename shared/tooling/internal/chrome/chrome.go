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

// Package chrome finds the Chrome that the tools drive with the DevTools Protocol, and says how to start
// it: the screenshots of the web interface and of the gateway, and the measurement of the heap of the web
// interface, all take pictures of a page in a headless browser that is theirs alone.
package chrome

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

// macChrome is where Chrome lives on macOS, which has no google-chrome in PATH.
const macChrome = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"

// Find returns the browser to start: the one that was named, then
// $CHROME_BIN, then the first of the usual names in PATH. (chromedp looks for
// a browser itself when it is not told, but it does not know the name that
// Chrome for Testing gives its headless build, chrome-headless-shell.)
func Find(named string) (string, error) {
	if named == "" {
		named = os.Getenv("CHROME_BIN")
	}
	if named != "" {
		return named, nil
	}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome-headless-shell"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	if info, err := os.Stat(macChrome); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
		return macChrome, nil
	}
	return "", errors.New("no Chrome found (set -chrome or CHROME_BIN)")
}

// closeWait is how long Close waits for a browser to end.
const closeWait = 5 * time.Second

// Close closes the browser that tab started (the first context of chromedp.NewContext over an allocator), as a person
// closes it, and waits until it has ended, for closeWait at most; a browser that is still there then is killed. The
// cancel function of tab, which the caller still calls, then has nothing left to do. A browser that closes removes the
// directory of its singleton socket from the temporary directory (com.google.Chrome.*); one that is killed, as
// cancelling its context does, leaves it, and the tools left one for each browser that they started. A browser whose
// context reached its deadline, in a run that failed, was killed already and leaves it still. A tab whose browser did
// not start is left to its cancel function: chromedp.Cancel would take the token that that function waits for, and it
// would wait forever.
func Close(tab context.Context) {
	if c := chromedp.FromContext(tab); c == nil || c.Browser == nil {
		return
	}
	ctx, cancel := context.WithTimeout(tab, closeWait)
	defer cancel()
	_ = chromedp.Cancel(ctx)
}

// An Option is a flag that makes Chrome weaker, which a caller asks for where its case needs it.
type Option func(*weakenings)

type weakenings struct {
	noSandbox          bool
	ignoreCertificates bool
}

// WithoutSandbox starts Chrome without its sandbox. Options does so by itself where Chrome cannot have it (see
// sandboxUnusable); a caller asks for it where it knows that Chrome cannot have it either, as on a computer whose
// kernel does not let Chrome make the namespaces of its sandbox, or in a test, which only opens pages of its own.
func WithoutSandbox() Option { return func(w *weakenings) { w.noSandbox = true } }

// IgnoringCertificateErrors makes Chrome take a certificate that nobody signed: for a server of the tool's own run that
// serves a certificate of its own, as the gateway does, which a person trusts by its fingerprint. The caller sends that
// Chrome to its own server only, at an address of the loopback interface (RequireLoopback).
func IgnoringCertificateErrors() Option { return func(w *weakenings) { w.ignoreCertificates = true } }

// loopbackOnly are the rules of the resolver of the browser of a tool: every name and address fails to resolve but those
// of this computer that RequireLoopback takes. The pages of the tools are served by their own runs there, and Chrome would
// else ask Google, while it runs, for models, for updates of its components, for the accounts of a profile and for the
// time. The rules match addresses written out as well as names, in the form in which Chrome writes them, so each form is
// excluded. A * of a rule matches any characters, so no rule excludes the other addresses of 127.0.0.0/8 without excluding
// names such as 127.example.com: the tools serve on 127.0.0.1 and ::1, and a Chrome of theirs reaches no other.
const loopbackOnly = "MAP * ~NOTFOUND , EXCLUDE localhost , EXCLUDE localhost. , EXCLUDE *.localhost , EXCLUDE *.localhost. , " +
	"EXCLUDE 127.0.0.1 , EXCLUDE ::1 , EXCLUDE ::ffff:7f00:1"

// Options are the options of a throw-away headless browser: its own empty
// profile (chromedp makes one and removes it), no network beyond the loopback
// interface of this computer, no proxy, and the window size that was asked for. They are the whole list: the
// defaults of chromedp, which are made for scraping, are not used, so that the
// pages look the way that the screenshots of the documentation always showed them.
//
// Chrome keeps its sandbox, unless it cannot have it on this computer or the caller asks for it to go without, and checks
// the certificates of the pages, unless the caller asks it not to: options ask for those.
func Options(binary string, width, height int, options ...Option) []chromedp.ExecAllocatorOption {
	return optionsOn(thisComputer(), binary, width, height, options...)
}

// optionsOn are the options on a computer.
func optionsOn(here computer, binary string, width, height int, options ...Option) []chromedp.ExecAllocatorOption {
	var weaker weakenings
	for _, option := range options {
		option(&weaker)
	}
	return []chromedp.ExecAllocatorOption{
		chromedp.ExecPath(binary),
		chromedp.Flag("headless", "new"),
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
		chromedp.Flag("disable-background-networking", true),
		chromedp.Flag("disable-sync", true),
		chromedp.Flag("disable-default-apps", true),
		chromedp.Flag("mute-audio", true),
		chromedp.Flag("hide-scrollbars", true),
		chromedp.Flag("no-proxy-server", true),
		chromedp.Flag("host-resolver-rules", loopbackOnly),
		chromedp.WindowSize(width, height),
		// Said either way: chromedp would add --no-sandbox by itself for root, and nothing else decides it.
		chromedp.Flag("no-sandbox", weaker.noSandbox || here.sandboxUnusable()),
		chromedp.Flag("ignore-certificate-errors", weaker.ignoreCertificates),
	}
}

// computer is what decides whether Chrome can have its sandbox: who runs it, and where.
type computer struct {
	system string // runtime.GOOS
	euid   int
	exists func(path string) bool
	getenv func(name string) string
}

func thisComputer() computer {
	return computer{
		system: runtime.GOOS,
		euid:   os.Geteuid(),
		exists: func(path string) bool {
			_, err := os.Stat(path)
			return err == nil
		},
		getenv: os.Getenv,
	}
}

// sandboxUnusable says whether Chrome cannot have its sandbox on the computer. On Linux it cannot as root, which it
// refuses to start as with its sandbox, and in a container, whose seccomp filter keeps it from making the namespaces of
// the sandbox: Docker leaves /.dockerenv, Podman /run/.containerenv, systemd-nspawn and LXC set $container, and
// Kubernetes $KUBERNETES_SERVICE_HOST.
func (c computer) sandboxUnusable() bool {
	if c.system != "linux" {
		return false
	}
	return c.euid == 0 || c.exists("/.dockerenv") || c.exists("/run/.containerenv") ||
		c.getenv("container") != "" || c.getenv("KUBERNETES_SERVICE_HOST") != ""
}

// RequireLoopback says why an address is not one that a Chrome of the tools may be sent to, or nothing when it is: an
// http or https URL whose host is one that the resolver of that Chrome lets through (loopbackOnly), localhost or a name
// under .localhost, which Chrome resolves to this computer's loopback interface, 127.0.0.1 or ::1. A Chrome that takes any
// certificate, and may run without its sandbox, goes to the servers of the tool's own run, and to no other.
func RequireLoopback(address string) error {
	u, err := url.Parse(address)
	if err != nil {
		return err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%q is not an http or https address", address)
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && (ip.Equal(net.IPv4(127, 0, 0, 1)) || ip.Equal(net.IPv6loopback)) {
		return nil
	}
	return fmt.Errorf("%q is not on this computer: the host must be localhost, 127.0.0.1 or [::1]", address)
}
