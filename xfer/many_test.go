// Copyright 2026 nfltr
// SPDX-License-Identifier: Apache-2.0

package xfer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// manyFiles makes base/many: n one-byte files in one directory named
// dirLen bytes long, and returns base.
func manyFiles(t *testing.T, n, dirLen int) string {
	t.Helper()
	base := t.TempDir()
	d := filepath.Join(base, "many", strings.Repeat("d", dirLen))
	must(t, os.MkdirAll(d, 0o755))
	for i := range n {
		must(t, os.WriteFile(filepath.Join(d, fmt.Sprintf("f%06d", i)), []byte{byte(i)}, 0o644))
	}
	return base
}

// An offer whose manifest is larger than a control frame (16 MiB: about
// 95,000 files at 30-character paths) lands whole: the manifest goes in
// as many frames as it takes (docs/manifest.md; lane CATBIG).
func TestOfferLargerThanAFrameLands(t *testing.T) {
	if testing.Short() {
		t.Skip("50,000 files")
	}
	base := manyFiles(t, 50_000, 220)
	s, err := NewSource([]string{filepath.Join(base, "many")})
	must(t, err)
	if b, _ := json.Marshal(s.Manifest); len(b) <= 16<<20 {
		t.Fatalf("the manifest is %d bytes, want more than one frame", len(b))
	}
	dst := t.TempDir()
	sr, rr := session(t, s, dst, 0)
	if sr.err != nil || rr.err != nil || !rr.a.OK || rr.a.Files != 50_000 {
		t.Fatalf("sender %+v %v, receiver %+v %v", sr.a, sr.err, rr.a, rr.err)
	}
	if digest(t, base) != digest(t, dst) {
		t.Fatal("what landed differs from the source")
	}
}
