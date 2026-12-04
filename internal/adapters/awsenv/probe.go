/*
Copyright 2026 The thopus Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package awsenv

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
)

// probeTimeout bounds one probe of thopus-env on a machine.
const probeTimeout = 10 * time.Second

// PinnedProbe asks thopus-env at endpoint for /healthz over TLS, and takes
// the answer only from a server whose certificate has the key keyPin names:
// the lease's own thopus-env, whatever the machine's address. The probe
// carries no token; /healthz needs none.
//
// The operator holds the key alone, not the certificate, so TLS verifies the
// certificate in full against a trust anchor made of that key (pinnedRoots),
// for model.TestEnvServerName, the name the certificate carries since the
// machine's address comes after it is made. Nothing skips verification.
func PinnedProbe(ctx context.Context, endpoint, keyPin string) error {
	want, err := base64.RawURLEncoding.DecodeString(keyPin)
	if err != nil || len(want) != ed25519.PublicKeySize {
		return errors.New("the machine carries no thopus-env key to check it by")
	}
	roots, err := pinnedRoots(ed25519.PublicKey(want))
	if err != nil {
		return err
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12,
		RootCAs: roots, ServerName: model.TestEnvServerName,
		// The chain proves the certificate was signed with the pinned key;
		// this proves it is that key's own certificate, on a resumed
		// session too.
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("the server sent no certificate")
			}
			if key, ok := cs.PeerCertificates[0].PublicKey.(ed25519.PublicKey); !ok || !bytes.Equal(key, want) {
				return errors.New("the server's certificate isn't the lease's")
			}
			return nil
		}}
	defer transport.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/healthz", nil)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{Transport: transport}).Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("thopus-env answered %s", resp.Status)
	}
	return nil
}

// pinnedRoots is a pool of one CA certificate that carries key under the
// subject model.TestEnvCertificate is issued by: the lease's self-signed
// certificate verifies against it exactly when key signed it. A root's own
// signature is never checked, so a throwaway key signs this one.
func pinnedRoots(key ed25519.PublicKey) (*x509.CertPool, error) {
	_, signer, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	validity := []time.Time{time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)}
	anchor := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: model.TestEnvServerName},
		NotBefore:             validity[0],
		NotAfter:              validity[1],
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	issuer := &x509.Certificate{Subject: pkix.Name{CommonName: "thopus-env pin"}, PublicKey: signer.Public()}
	der, err := x509.CreateCertificate(rand.Reader, anchor, issuer, key, signer)
	if err != nil {
		return nil, fmt.Errorf("make the pinned key's trust anchor: %w", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return pool, nil
}
