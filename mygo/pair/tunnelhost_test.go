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

package pair_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// standIn makes a script that stands in for cloudflared.
func standIn(t *testing.T, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for cloudflared is a shell script")
	}
	path := filepath.Join(t.TempDir(), "cloudflared")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil { //nolint:gosec // A stand-in program is executable.
		t.Fatal(err)
	}
	t.Setenv("VFOX_PLUS_CLOUDFLARED", path)
}

// A cloudflared that fails publishes nothing: the links name the computer still.
func TestPublishingWithACloudflaredThatFailsPublishesNothing(t *testing.T) {
	standIn(t, "echo 'failed to request quick Tunnel: Post \"https://api.trycloudflare.com/tunnel\": network is unreachable' >&2\nexit 1\n")
	f, _, _ := remoteHost(t)
	address, err := f.host.Publish()
	if err == nil || !strings.Contains(err.Error(), "network is unreachable") || address != "" {
		t.Fatalf("got %q, %v", address, err)
	}
	if status := f.host.Status(); status.TunnelURL != "" {
		t.Errorf("got %+v", status)
	}
	if link, err := f.host.RemoteLink(""); err != nil || !strings.HasPrefix(link, "https://192.0.2.17:") {
		t.Errorf("got %q, %v", link, err)
	}
}

// A tunnel that ends on its own is published no longer, which the listeners are told, and publishing starts another.
func TestATunnelThatEndsIsPublishedNoLonger(t *testing.T) {
	flag := filepath.Join(t.TempDir(), "started")
	standIn(t, "if [ -e "+flag+" ]; then echo '|  https://second.trycloudflare.com  |' >&2; exec sleep 30; fi\n"+
		"touch "+flag+"\necho '|  https://first.trycloudflare.com  |' >&2\nsleep 0.3\necho 'ERR the edge hung up' >&2\nexit 1\n")
	f, _, _ := remoteHost(t)
	told := make(chan struct{}, 16)
	stop := f.host.AddListener(func() {
		select {
		case told <- struct{}{}:
		default:
		}
	})
	defer stop()
	address, err := f.host.Publish()
	if err != nil || address != "https://first.trycloudflare.com" {
		t.Fatalf("got %q, %v", address, err)
	}
	waitForStatus(t, f, "the tunnel to be gone", func(status pair.Status) bool { return status.TunnelURL == "" })
	if status := f.host.Status(); !strings.Contains(status.TunnelError, "the edge hung up") {
		t.Errorf("why it ended: %+v", status)
	}
	<-told
	if link, err := f.host.RemoteLink(""); err != nil || strings.Contains(link, "trycloudflare") {
		t.Errorf("links name the computer again: %q, %v", link, err)
	}
	again, err := f.host.Publish()
	if err != nil || again != "https://second.trycloudflare.com" {
		t.Fatalf("publishing again starts another tunnel: %q, %v", again, err)
	}
	if status := f.host.Status(); status.TunnelError != "" {
		t.Errorf("a new tunnel has no error: %+v", status)
	}
	if same, err := f.host.Publish(); err != nil || same != again {
		t.Errorf("a tunnel that runs is kept: %q, %v", same, err)
	}
	f.host.Unpublish()
	if status := f.host.Status(); status.TunnelURL != "" || status.TunnelError != "" {
		t.Errorf("got %+v", status)
	}
}
