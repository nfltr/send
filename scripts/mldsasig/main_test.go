// Copyright 2026 nfltr
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A release file verifies only with its .mldsa.sig by a pinned key: a
// missing, foreign or stale signature is refused.
func TestSignVerify(t *testing.T) {
	dir := t.TempDir()
	key, other := filepath.Join(dir, "k"), filepath.Join(dir, "o")
	var pub, otherPub bytes.Buffer
	if err := run([]string{"keygen", key}, &pub); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"keygen", other}, &otherPub); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(key); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode: %v %v", st, err)
	}
	if err := run([]string{"keygen", key}, &pub); err == nil {
		t.Fatal("keygen overwrote a key")
	}
	pinned, both := filepath.Join(dir, "pinned.pem"), filepath.Join(dir, "both.pem")
	write := func(p string, b []byte) {
		t.Helper()
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(pinned, pub.Bytes())
	write(both, append(append([]byte{}, otherPub.Bytes()...), pub.Bytes()...))
	sums := filepath.Join(dir, "SHA256SUMS")
	write(sums, []byte("00  nfltr-x\n"))

	if err := run([]string{"verify", pinned, sums}, nil); err == nil || !strings.Contains(err.Error(), "no ML-DSA-65 signature") {
		t.Fatalf("missing signature: %v", err)
	}
	if err := run([]string{"sign", key, sums}, nil); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{pinned, both} {
		if err := run([]string{"verify", p, sums}, nil); err != nil {
			t.Fatalf("verify with %s: %v", filepath.Base(p), err)
		}
	}
	if err := run([]string{"sign", other, sums}, nil); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"verify", pinned, sums}, nil); err == nil {
		t.Fatal("signature by an unpinned key verified")
	}
	if err := run([]string{"sign", key, sums}, nil); err != nil {
		t.Fatal(err)
	}
	write(sums, []byte("11  nfltr-x\n"))
	if err := run([]string{"verify", pinned, sums}, nil); err == nil {
		t.Fatal("tampered SHA256SUMS verified")
	}
	if err := run([]string{"verify", key, sums}, nil); err == nil {
		t.Fatal("a private key file accepted as the pinned keys")
	}
}
