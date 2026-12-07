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
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

// busyPort is a port that another program has, until release is called.
func busyPort(t *testing.T) (port int, release func()) {
	t.Helper()
	taken, err := net.Listen("tcp", "0.0.0.0:0") //nolint:gosec // The test takes the port that the server for other devices wants.
	if err != nil {
		t.Skipf("no interface to take a port on: %v", err)
	}
	port = taken.Addr().(*net.TCPAddr).Port
	if !settings.ValidWebPort(port) {
		_ = taken.Close()
		t.Skipf("the system gave the port %d, which the settings do not accept", port)
	}
	t.Cleanup(func() { _ = taken.Close() })
	return port, func() { _ = taken.Close() }
}

// A start that failed is not recorded as applied: once the other program lets the port go, applying the settings serves
// again, with nothing changed in them.
func TestAServerThatCouldNotStartIsStartedByTheNextApply(t *testing.T) {
	f := newHost(t)
	port, release := busyPort(t)
	f.set(func(s *settings.AppSettings) { s.WebRemote, s.WebPort = true, port })
	if status := f.host.Status(); status.Remote || status.RemoteError == "" {
		t.Fatalf("a port that another program has cannot be listened on: %v", status)
	}
	release()
	f.host.Apply()
	if status := f.host.Status(); !status.Remote || status.Port != port || status.RemoteError != "" {
		t.Errorf("the next apply listens on the port that is free now: %v", status)
	}
}

// Saving the port that failed again is another try as well, and so is any other change of the settings of the connections.
func TestSavingThePortThatFailedAgainListensAgain(t *testing.T) {
	f := newHost(t)
	port, release := busyPort(t)
	f.set(func(s *settings.AppSettings) { s.WebRemote, s.WebPort = true, port })
	release()
	status, apply, err := f.host.Change(func(s *settings.AppSettings) { s.WebPort = port })
	if err != nil || apply != nil || !status.Remote || status.RemoteError != "" {
		t.Errorf("no server ended, so there is nothing to wait for: %v, %v, %v", status, apply != nil, err)
	}
	if status := f.host.Status(); !status.Remote || status.Port != port {
		t.Errorf("the server listens now: %v", status)
	}
}

// A port that is still not free is tried again and says so again, and the answer does not stay behind once it is free.
func TestAPortThatStaysBusyIsReportedAgainAndThenServed(t *testing.T) {
	f := newHost(t)
	port, release := busyPort(t)
	f.set(func(s *settings.AppSettings) { s.WebRemote, s.WebPort = true, port })
	f.set(func(s *settings.AppSettings) { s.RailExpanded = true })
	if status := f.host.Status(); status.Remote || status.RemoteError == "" {
		t.Fatalf("it is still said: %v", status)
	}
	release()
	f.set(func(s *settings.AppSettings) { s.RailExpanded = false })
	if status := f.host.Status(); !status.Remote || status.RemoteError != "" {
		t.Errorf("any change of the settings listens again: %v", status)
	}
}

// ownCertificate makes a certificate and its key for the host names, in a directory of their own.
func ownCertificate(t *testing.T, names ...string) (certFile, keyFile, fingerprint string) {
	t.Helper()
	certFile, keyFile, fingerprint, err := pair.EnsureServerCert(t.TempDir(), names)
	if err != nil {
		t.Fatal(err)
	}
	return certFile, keyFile, fingerprint
}

// A certificate that the server cannot load is refused before it is saved, as a port that it cannot listen on is: the
// server that runs stays, with the connections of the devices.
func TestACertificateThatCannotBeUsedIsRefusedAndTheServerStays(t *testing.T) {
	f, port, session := remoteHost(t)
	certFile, _, _ := ownCertificate(t, "vfox.example")
	_, otherKey, _ := ownCertificate(t, "other.example")
	for name, change := range map[string]func(*settings.AppSettings){
		"files that are not there": func(s *settings.AppSettings) {
			s.WebCertificate, s.WebKey = filepath.Join(f.dir, "none.pem"), filepath.Join(f.dir, "none-key.pem")
		},
		"a key that is not the key of the certificate": func(s *settings.AppSettings) { s.WebCertificate, s.WebKey = certFile, otherKey },
		"a certificate without its key":                func(s *settings.AppSettings) { s.WebCertificate, s.WebKey = certFile, "" },
		"a file that is no certificate":                func(s *settings.AppSettings) { s.WebCertificate, s.WebKey = otherKey, otherKey },
	} {
		_, apply, err := f.host.Change(change)
		var refused *pair.CertificateError
		if !errors.As(err, &refused) || refused.Err == nil || apply != nil {
			t.Fatalf("%s: got %v, %v", name, err, apply != nil)
		}
		if current := f.model.Settings.Settings(); current.WebCertificate != "" || current.WebKey != "" {
			t.Errorf("%s: something was saved: %+v", name, current)
		}
		f.host.Apply()
		if status := f.host.Status(); !status.Remote || status.Port != port || status.RemoteError != "" || !status.SelfSigned {
			t.Errorf("%s: the server stays: %v", name, status)
		}
		if status, body := tlsRequest(t, http.MethodGet, loopback(port)+"/api/web", session, ""); status != http.StatusOK {
			t.Errorf("%s: the session stays: %d %s", name, status, body)
		}
	}
}

// A certificate that loads is taken: it ends the connections of the devices, which the caller applies once it has said so,
// and the one that the application makes comes back the same way.
func TestACertificateThatLoadsIsTakenAndAnotherServerServesIt(t *testing.T) {
	f, port, session := remoteHost(t)
	certFile, keyFile, fingerprint := ownCertificate(t, "vfox.example")
	status, apply, err := f.host.Change(func(s *settings.AppSettings) { s.WebCertificate, s.WebKey = certFile, keyFile })
	if err != nil || apply == nil {
		t.Fatalf("the server restarts for the certificate, and it is applied when the caller says: %v, %v", apply != nil, err)
	}
	if !status.Remote || status.SelfSigned || status.Fingerprint != fingerprint || status.Port != port {
		t.Errorf("the status that is told before it is applied is the one of the new certificate: %+v", status)
	}
	apply()
	if got := f.host.Status(); !got.Remote || got.SelfSigned || got.Fingerprint != fingerprint || got.Port != port {
		t.Errorf("the certificate of the user is served: %v", got)
	}
	if got, _ := tlsRequest(t, http.MethodGet, loopback(port)+"/api/web", session, ""); got != http.StatusUnauthorized {
		t.Errorf("the sessions ended with the server: %d", got)
	}
	_, apply, err = f.host.Change(func(s *settings.AppSettings) { s.WebCertificate, s.WebKey = "", "" })
	if err != nil || apply == nil {
		t.Fatalf("going back to the one that the application makes: %v, %v", apply != nil, err)
	}
	apply()
	if got := f.host.Status(); !got.Remote || !got.SelfSigned {
		t.Errorf("got %v", got)
	}
	if _, err := os.Stat(certFile); err != nil {
		t.Errorf("the certificate of the user is left alone: %v", err)
	}
}

// A certificate that does not load stays no obstacle to the other settings: it is what the status says, and a port is chosen
// again as it was.
func TestASavedCertificateThatDoesNotLoadDoesNotRefuseAPort(t *testing.T) {
	f := newHost(t)
	missing := filepath.Join(f.dir, "none.pem")
	f.set(func(s *settings.AppSettings) {
		s.WebRemote, s.WebPort, s.WebCertificate, s.WebKey = true, testsupport.FreePort(t), missing, missing
	})
	if status := f.host.Status(); status.Remote || status.RemoteError == "" {
		t.Fatalf("nothing serves with a certificate that is not there: %v", status)
	}
	next := testsupport.FreePort(t)
	if _, apply, err := f.host.Change(func(s *settings.AppSettings) { s.WebPort = next }); err != nil || apply != nil {
		t.Errorf("another port is not the certificate's business: %v, %v", apply != nil, err)
	}
	if got := f.model.Settings.Settings().WebPort; got != next {
		t.Errorf("got %d, want %d", got, next)
	}
}
