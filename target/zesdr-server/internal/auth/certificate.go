//
// certificate.go: the server's TLS certificate and its key
//
// Copyright (c) 2026 Milosch Meriac <meriac@bitqan.ae>
//    developed at Bitqan Systems Design (bitqan.ae)
//         From Idea to Manufacturable Product
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0
//

// The certificate is self-signed, ECDSA P-256, for the board's .local name
// (ARCH-110): browsers take no Ed25519 server certificate. The server makes
// it and its key at its first start, once the kernel's generator has its
// seed, which Go's crypto/rand waits for, and keeps them in its folder of
// the board's store: they are the board's own, and a card moved to another
// board meets that board's certificate (ARCH-135). Clients pin its
// SHA-256, as SSH pins a
// host key, so it is valid from 1970, as a board without a set clock reads
// its time, to the end of 9999, RFC 5280's "no well-defined expiration".

package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"time"
)

// pemCertificate is the PEM type of a certificate.
const pemCertificate = "CERTIFICATE"

// The certificate's validity: from the Unix epoch to RFC 5280's
// 99991231235959Z.
var (
	certificateNotBefore = time.Unix(0, 0).UTC()
	certificateNotAfter  = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
)

// Certificate returns the server's TLS certificate and the SHA-256 of its DER,
// which clients pin, the console shows and a key's challenge covers (ARCH-105,
// ARCH-110). Where the certificate or its key is missing, a new pair is made
// for host's .local name and written to the board's store; files that exist
// but fail their checks or do not match are an error, and nothing is made over
// them.
func (s *Store) Certificate(host string) (tls.Certificate, [sha256.Size]byte, error) {
	// The pair in the store, read with the checks of every credential's file.
	certificate, errCertificate := readChecked(s.paths.Certificate, s.uid, stateFileSize)
	key, errKey := readChecked(s.paths.CertificateKey, s.uid, stateFileSize)
	switch {
	case errCertificate == nil && errKey == nil:
		return loadCertificate(certificate, key)
	case errCertificate != nil && !errors.Is(errCertificate, fs.ErrNotExist):
		return tls.Certificate{}, [sha256.Size]byte{}, errCertificate
	case errKey != nil && !errors.Is(errKey, fs.ErrNotExist):
		return tls.Certificate{}, [sha256.Size]byte{}, errKey
	}

	// Either missing: a new pair, the key written first.
	certificate, key, err := makeCertificate(host + ".local")
	if err != nil {
		return tls.Certificate{}, [sha256.Size]byte{}, err
	}
	if err := s.paths.WriteFile(s.paths.CertificateKey, key, secretMode); err != nil {
		return tls.Certificate{}, [sha256.Size]byte{}, err
	}
	if err := s.paths.WriteFile(s.paths.Certificate, certificate, publicMode); err != nil {
		return tls.Certificate{}, [sha256.Size]byte{}, err
	}
	slog.Info("auth: TLS certificate made", "name", host+".local")
	return loadCertificate(certificate, key)
}

// loadCertificate returns the pair of PEM files as TLS takes them, and the
// SHA-256 of the certificate's DER; a key that is not ECDSA P-256 is
// refused (ARCH-110).
func loadCertificate(certificate, key []byte) (tls.Certificate, [sha256.Size]byte, error) {
	pair, err := tls.X509KeyPair(certificate, key)
	if err != nil {
		return tls.Certificate{}, [sha256.Size]byte{}, err
	}
	if k, ok := pair.PrivateKey.(*ecdsa.PrivateKey); !ok || k.Curve != elliptic.P256() {
		return tls.Certificate{}, [sha256.Size]byte{}, fmt.Errorf("the certificate's key is no ECDSA P-256 key")
	}
	return pair, sha256.Sum256(pair.Certificate[0]), nil
}

// makeCertificate returns a new self-signed certificate for name and its
// ECDSA P-256 key, both PEM, the key as PKCS #8.
func makeCertificate(name string) (certificate, key []byte, err error) {
	// The key.
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return nil, nil, err
	}

	// The certificate, a server's, signed by its own key; its serial
	// number Go's, random, as no serial number is given.
	template := &x509.Certificate{
		Subject:               pkix.Name{CommonName: name},
		DNSNames:              []string{name},
		NotBefore:             certificateNotBefore,
		NotAfter:              certificateNotAfter,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	signed, err := x509.CreateCertificate(rand.Reader, template, template, &private.PublicKey, private)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: pemCertificate, Bytes: signed}),
		pem.EncodeToMemory(&pem.Block{Type: pemPrivateKey, Bytes: der}), nil
}
