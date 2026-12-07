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

package gateway

import (
	"bytes"
	"crypto/tls"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// The certificate that the gateway serves with is the one that the person puts in its directory, a pair of
// PEM files with these names (for a certificate of an authority, which browsers trust), or else one that the
// gateway makes for itself, which browsers ask to be trusted and whose fingerprint it prints.
const (
	ownCertFile = "cert.pem"
	ownKeyFile  = "key.pem"
)

// servedCertificate is the certificate that the gateway serves with. The person may renew their pair in the directory
// while the gateway runs (a certificate of Let's Encrypt lasts 90 days), or put one there while the gateway serves its
// own: the gateway reads the files again at the first connection after they changed, and serves the new pair from then on,
// without a restart. A pair that cannot be used, such as one whose key is not written yet, is not served: the certificate
// before it goes on until the files change again. Taking the files away changes nothing until the gateway starts again.
type servedCertificate struct {
	// certFile and keyFile are the pair of the person, which may not be there.
	certFile, keyFile string

	mu          sync.Mutex
	certificate *tls.Certificate
	fingerprint string
	// readCert and readKey are what the files of the person held when they were read last, whether their pair was served
	// or not: files that hold the same are not made into a certificate again.
	readCert, readKey []byte
}

// certificate is the certificate to serve with from dir: the pair of the person, or else one that the gateway makes for
// itself there and keeps for its next start.
func certificate(dir string) (*servedCertificate, error) {
	s := &servedCertificate{certFile: filepath.Join(dir, ownCertFile), keyFile: filepath.Join(dir, ownKeyFile)}
	certPEM, certErr := os.ReadFile(s.certFile)
	keyPEM, keyErr := os.ReadFile(s.keyFile)
	switch certMissing, keyMissing := errors.Is(certErr, fs.ErrNotExist), errors.Is(keyErr, fs.ErrNotExist); {
	case certMissing && keyMissing:
		certFile, keyFile, _, err := pair.EnsureServerCert(dir, pair.LocalAddresses())
		if err != nil {
			return nil, err
		}
		made, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, err
		}
		s.use(&made)
		return s, nil
	case certMissing || keyMissing:
		return nil, fmt.Errorf("%s and %s go together: %s has only one of them", ownCertFile, ownKeyFile, dir)
	}
	s.readCert, s.readKey = certPEM, keyPEM
	own, err := keyPair(certPEM, certErr, keyPEM, keyErr)
	if err != nil {
		return nil, fmt.Errorf("the certificate in %s cannot be used: %w", dir, err)
	}
	s.use(own)
	return s, nil
}

// keyPair is the certificate and its key that two files held, which were read with the errors given.
func keyPair(certPEM []byte, certErr error, keyPEM []byte, keyErr error) (*tls.Certificate, error) {
	if err := errors.Join(certErr, keyErr); err != nil {
		return nil, err
	}
	loaded, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	return &loaded, nil
}

// use serves certificate from now on. The caller holds s.mu, or is the only one that has s.
func (s *servedCertificate) use(certificate *tls.Certificate) {
	s.certificate, s.fingerprint = certificate, pair.Fingerprint(certificate.Certificate[0])
}

// get is the certificate to serve a connection with, tls.Config.GetCertificate: that of the files of the person where they
// changed and can be used, and else the one that was served before.
func (s *servedCertificate) get(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshLocked()
	return s.certificate, nil
}

// refreshLocked serves the pair of the person from now on, where its files hold something else than when they were read
// last and the pair can be used. Two small files are read at each connection, which is little beside its handshake. The
// caller holds s.mu.
func (s *servedCertificate) refreshLocked() {
	certPEM, certErr := os.ReadFile(s.certFile)
	keyPEM, keyErr := os.ReadFile(s.keyFile)
	if errors.Is(certErr, fs.ErrNotExist) && errors.Is(keyErr, fs.ErrNotExist) {
		// No pair of the person: what is served goes on, and a pair that is put there later is read.
		s.readCert, s.readKey = nil, nil
		return
	}
	if bytes.Equal(certPEM, s.readCert) && bytes.Equal(keyPEM, s.readKey) {
		return
	}
	s.readCert, s.readKey = certPEM, keyPEM
	dir := filepath.Dir(s.certFile)
	renewed, err := keyPair(certPEM, certErr, keyPEM, keyErr)
	if err != nil {
		log.Printf("gateway: the certificate in %s changed and cannot be used, so the one before it is still served: %v", dir, err)
		return
	}
	s.use(renewed)
	log.Printf("gateway: serving the certificate in %s, which changed: its fingerprint is %s", dir, s.fingerprint)
}

// Fingerprint is the fingerprint of the certificate that is served.
func (s *servedCertificate) Fingerprint() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fingerprint
}
