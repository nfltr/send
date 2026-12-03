// Copyright 2026 nfltr
// SPDX-License-Identifier: Apache-2.0

// Command mldsasig signs and verifies a release file with ML-DSA-65
// (FIPS 204, the standard library's crypto/mldsa): the raw signature of the
// file's bytes, empty context, in <file>.mldsa.sig, beside the Ed25519
// SSHSIG that scripts/release.sh makes. OpenSSL 3.5+ checks the same
// signature: openssl pkeyutl -verify -pubin -inkey release/mldsa65.pem
// -rawin -in SHA256SUMS -sigfile SHA256SUMS.mldsa.sig.
//
//	mldsasig keygen <key>          throwaway key (PKCS #8 PEM, 0600) for the dry run; public PEM to stdout
//	mldsasig sign <key> <file>     writes <file>.mldsa.sig
//	mldsasig verify <pem> <file>   <file>.mldsa.sig must verify by a PUBLIC KEY in <pem>
package main

import (
	"crypto/mldsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "mldsasig:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	switch {
	case len(args) == 2 && args[0] == "keygen":
		return keygen(args[1], stdout)
	case len(args) == 3 && args[0] == "sign":
		return sign(args[1], args[2])
	case len(args) == 3 && args[0] == "verify":
		return verify(args[1], args[2])
	}
	return errors.New("usage: mldsasig keygen <key> | sign <key> <file> | verify <pem> <file>")
}

func keygen(keyFile string, stdout io.Writer) error {
	k, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		return err
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(keyFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304 G703 -- the path the caller names
	if err != nil {
		return err
	}
	if err := pem.Encode(f, &pem.Block{Type: "PRIVATE KEY", Bytes: der}); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	spki, err := x509.MarshalPKIXPublicKey(k.PublicKey())
	if err != nil {
		return err
	}
	return pem.Encode(stdout, &pem.Block{Type: "PUBLIC KEY", Bytes: spki})
}

func sign(keyFile, file string) error {
	b, err := os.ReadFile(keyFile) // #nosec G304 G703 -- the key the release step names
	if err != nil {
		return err
	}
	blk, _ := pem.Decode(b)
	if blk == nil || blk.Type != "PRIVATE KEY" {
		return fmt.Errorf("%s: not a PEM PRIVATE KEY", keyFile)
	}
	k, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
	priv, ok := k.(*mldsa.PrivateKey)
	if err != nil || !ok || priv.PublicKey().Parameters() != mldsa.MLDSA65() {
		return fmt.Errorf("%s: not an ML-DSA-65 key", keyFile)
	}
	msg, err := os.ReadFile(file) // #nosec G304 G703 -- the release file to sign
	if err != nil {
		return err
	}
	sig, err := priv.Sign(nil, msg, nil)
	if err != nil {
		return err
	}
	return os.WriteFile(file+".mldsa.sig", sig, 0o644) // #nosec G306 G703 -- a public release file // nosemgrep: incorrect-default-permission -- same reason
}

// verify accepts <file>.mldsa.sig by any ML-DSA-65 PUBLIC KEY in pemFile
// (several during a key rotation); a missing signature is refused.
func verify(pemFile, file string) error {
	b, err := os.ReadFile(pemFile) // #nosec G304 G703 -- the repository's pinned keys
	if err != nil {
		return err
	}
	var keys []*mldsa.PublicKey
	for blk, rest := pem.Decode(b); blk != nil; blk, rest = pem.Decode(rest) {
		k, err := x509.ParsePKIXPublicKey(blk.Bytes)
		pub, ok := k.(*mldsa.PublicKey)
		if blk.Type != "PUBLIC KEY" || err != nil || !ok || pub.Parameters() != mldsa.MLDSA65() {
			return fmt.Errorf("%s: every block must be an ML-DSA-65 PUBLIC KEY", pemFile)
		}
		keys = append(keys, pub)
	}
	if len(keys) == 0 {
		return fmt.Errorf("%s: no ML-DSA-65 public key", pemFile)
	}
	msg, err := os.ReadFile(file) // #nosec G304 G703 -- the release file to check
	if err != nil {
		return err
	}
	sig, err := os.ReadFile(file + ".mldsa.sig") // #nosec G304 G703 -- its signature
	if err != nil {
		return fmt.Errorf("no ML-DSA-65 signature: %w", err)
	}
	for _, k := range keys {
		if mldsa.Verify(k, msg, sig, nil) == nil {
			fmt.Fprintln(os.Stderr, "mldsasig: good ML-DSA-65 signature of", file)
			return nil
		}
	}
	return fmt.Errorf("%s.mldsa.sig is not by a key in %s", file, pemFile)
}
