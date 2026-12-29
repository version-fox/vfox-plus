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

// Package phonelink implements `vfxtool phone-link`: it gives the phone of the emulator a pairing
// link for the end-to-end build of the desktop application. The build writes a link to its loopback
// server into the file that VFOX_PLUS_E2E_LINK names, when it starts. The tool pairs with that server
// (which sets the session cookie), allows other devices (PUT /api/web, which starts the server on
// the port of the settings), waits until the server listens, and asks for a pairing link for the
// address at which the emulator reaches the computer (POST /api/web/pairing). The link goes into the
// file that --output names, with the permissions of a secret. The application is started with
// VFOX_PLUS_E2E_ADDRESSES set to that address.
//
// `vfxtool measure-apk`, which the emulator job of .github/workflows/phone.yml runs, does the same
// (Connect), and asks for a new link each time it opens one (Computer.PairingLink).
//
// The loopback server is plain HTTP and its cookie is Secure, which a cookie jar does not send back
// over plain HTTP, so the cookie is passed on by hand (see package loopback).
package phonelink

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/loopback"
)

// usage is the command line of phone-link, as its errors print it.
const usage = "Usage: phone-link --loopback-link-file FILE --host ADDRESS --output FILE [--wait SECONDS]"

// pollInterval is how often the tool looks for the link file and for the listening server.
const pollInterval = 200 * time.Millisecond

// requestTimeout bounds one request to the pairing server.
const requestTimeout = 10 * time.Second

// Run implements `phone-link --loopback-link-file FILE --host ADDRESS --output FILE [--wait SECONDS]`.
func Run(args []string) error {
	flags := flag.NewFlagSet("phone-link", flag.ContinueOnError)
	loopbackFile := flags.String("loopback-link-file", "", "the file that the end-to-end build writes its loopback link to (VFOX_PLUS_E2E_LINK)")
	host := flags.String("host", "", "the address at which the phone reaches the computer, such as 10.0.2.2 for the emulator, which the end-to-end build lists (VFOX_PLUS_E2E_ADDRESSES)")
	output := flags.String("output", "", "the file receiving the pairing link for the phone")
	wait := flags.Int("wait", 120, "seconds to wait for the end-to-end build to write its link, and for the server to listen")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *loopbackFile == "" || *host == "" || *output == "" || *wait <= 0 {
		return errors.New(usage)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*wait)*time.Second)
	defer cancel()
	computer, err := Connect(ctx, *loopbackFile, *host)
	if err != nil {
		return err
	}
	link, err := computer.PairingLink(ctx)
	if err != nil {
		return err
	}
	return WriteLink(*output, link)
}

// waitForLink waits until the file holds a link, and returns the link.
func waitForLink(ctx context.Context, path string) (string, error) {
	for {
		if data, err := os.ReadFile(path); err == nil {
			if link := strings.TrimSpace(string(data)); link != "" {
				return link, nil
			}
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("the end-to-end build wrote no link to %s", path)
		case <-time.After(pollInterval):
		}
	}
}

// Computer is the end-to-end build of the desktop application as Connect leaves it: paired with over its
// loopback server, with other devices allowed. It makes the pairing links of the phone.
type Computer struct {
	client *http.Client
	// base is the address of the loopback server, and cookie the header that carries the session there.
	base, cookie, host string
}

// Connect waits until loopbackFile holds the link that the end-to-end build writes when it starts, pairs with
// the loopback server of the build, allows other devices and waits until their server listens. host is the
// address at which the phone reaches the computer. The loopback link must be the one of this computer: plain
// HTTP on the loopback interface, as the build writes it. It works once, and for five minutes from the start of
// the build; the session that the pairing gives lasts as long as the build runs.
func Connect(ctx context.Context, loopbackFile, host string) (*Computer, error) {
	link, err := waitForLink(ctx, loopbackFile)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: requestTimeout, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	session, err := loopback.Pair(ctx, client, link)
	if err != nil {
		return nil, fmt.Errorf("pairing with the loopback server of the end-to-end build: %w", err)
	}
	base, cookie := session.Base, session.Cookie()
	if err := allowOtherDevices(ctx, client, base, cookie); err != nil {
		return nil, err
	}
	if err := waitForListening(ctx, client, base, cookie); err != nil {
		return nil, err
	}
	return &Computer{client: client, base: base, cookie: cookie, host: host}, nil
}

// PairingLink asks the computer for a new pairing link for the phone, which works once, and for five minutes
// from now.
func (c *Computer) PairingLink(ctx context.Context) (string, error) {
	link, _, err := c.PairingCode(ctx)
	return link, err
}

// PairingCode asks the computer for a new pairing link, as PairingLink does, and for the code of it that the
// computer shows to be scanned: the SVG that the web interface draws (mygo/pair.QRSVG), whose one path holds a bar
// for each run of dark modules. `vfxtool measure-apk --check-live-scan` draws it as the picture that the camera of
// the emulator sees.
func (c *Computer) PairingCode(ctx context.Context) (link, svg string, err error) {
	return pairingCode(ctx, c.client, c.base, c.cookie, c.host)
}

// allowOtherDevices turns on the access of other devices, which starts their server.
func allowOtherDevices(ctx context.Context, client *http.Client, base, cookie string) error {
	response, err := do(ctx, client, http.MethodPut, base+"/api/web", cookie, `{"remote":true}`)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("allowing other devices: %s", response.Status)
	}
	return nil
}

// waitForListening waits until the server for other devices listens.
func waitForListening(ctx context.Context, client *http.Client, base, cookie string) error {
	for {
		listening, err := webListening(ctx, client, base, cookie)
		if err == nil && listening {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the server for other devices does not listen: %w", ctxOrErr(ctx, err))
		case <-time.After(pollInterval):
		}
	}
}

// webListening reports the "listening" of the settings of other devices.
func webListening(ctx context.Context, client *http.Client, base, cookie string) (bool, error) {
	response, err := do(ctx, client, http.MethodGet, base+"/api/web", cookie, "")
	if err != nil {
		return false, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return false, fmt.Errorf("reading the settings of other devices: %s", response.Status)
	}
	var state struct {
		Listening bool `json:"listening"`
	}
	if err := json.NewDecoder(response.Body).Decode(&state); err != nil {
		return false, err
	}
	return state.Listening, nil
}

// pairingCode asks the server for a pairing link for host and the code of it, and checks that the link is the
// address of the server that the phone reaches.
func pairingCode(ctx context.Context, client *http.Client, base, cookie, host string) (link, svg string, err error) {
	body, err := json.Marshal(map[string]string{"host": host})
	if err != nil {
		return "", "", err
	}
	response, err := do(ctx, client, http.MethodPost, base+"/api/web/pairing", cookie, string(body))
	if err != nil {
		return "", "", err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("asking for a pairing link: %s", response.Status)
	}
	var answer struct {
		URL string `json:"url"`
		SVG string `json:"svg"`
	}
	// The code is a path of a bar for each run of dark modules: some tens of KB for a link of the size of this one.
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&answer); err != nil {
		return "", "", err
	}
	if !strings.HasPrefix(answer.URL, "https://"+host+":") || !strings.Contains(answer.URL, "/auth/connect/") {
		return "", "", fmt.Errorf("the pairing link is not for %s", host)
	}
	return answer.URL, answer.SVG, nil
}

// do sends one request, with the Cookie header of the session passed on by hand when there is one, and
// a JSON body when there is one.
func do(ctx context.Context, client *http.Client, method, target, cookie, body string) (*http.Response, error) {
	var reader io.Reader
	if body != "" {
		reader = bytes.NewBufferString(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return nil, err
	}
	if cookie != "" {
		request.Header.Set("Cookie", cookie)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		// The URL is named in no error: a pairing link is a secret until it is used.
		return nil, fmt.Errorf("%s %s: %w", method, pathOf(target), unwrapURLError(err))
	}
	return response, nil
}

// pathOf is the path of a URL, without the token of a pairing link.
func pathOf(target string) string {
	if i := strings.Index(target, "/auth/connect/"); i >= 0 {
		return "/auth/connect/<token>"
	}
	u, err := url.Parse(target)
	if err != nil {
		return "<unparsed>"
	}
	return u.Path
}

// unwrapURLError returns the error of the transport without the URL that it names.
func unwrapURLError(err error) error {
	var urlError *url.Error
	if errors.As(err, &urlError) {
		return urlError.Err
	}
	return err
}

// ctxOrErr is the error of a poll, or the reason the context ended, whichever says more.
func ctxOrErr(ctx context.Context, err error) error {
	if err != nil {
		return err
	}
	return ctx.Err()
}

// WriteLink writes a pairing link to path, on a line of its own, in a file that only its owner reads: the
// link is a secret until it is used.
func WriteLink(path, link string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(link+"\n"), 0o600); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return nil // The modes of Windows are not the ones of the file system of Unix.
	}
	return os.Chmod(path, 0o600)
}
