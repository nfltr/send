// Copyright 2026 nfltr
// SPDX-License-Identifier: Apache-2.0

package xfer

import (
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"
)

// A receiver takes an offer only within its limits (entries, the files'
// bytes, the manifest's bytes, in one frame or many): one over a limit is
// refused before a stage is opened, the sender told which limit; one at
// every limit lands.
func TestReceiverBoundsTheOffer(t *testing.T) {
	src := tree(t, 1<<10) // 5 entries, 1029 bytes
	for _, c := range []struct {
		name   string
		budget int
		o      Receiving
		want   string // in the sender's answer; "": lands
	}{
		{"entries", maxControl, Receiving{MaxEntries: 4}, "entries"},
		{"bytes", maxControl, Receiving{MaxBytes: 1028}, "1028 bytes"},
		{"manifest", maxControl, Receiving{MaxManifest: 100}, "manifest"},
		{"manifest in frames", 300, Receiving{MaxManifest: 400}, "manifest"},
		{"at every limit", 300, Receiving{MaxEntries: 5, MaxBytes: 1029, MaxManifest: 1 << 20}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			frameBudget = c.budget
			defer func() { frameBudget = maxControl }()
			s, err := NewSource([]string{src})
			must(t, err)
			c.o.Dir = t.TempDir()
			x, y := net.Pipe()
			defer x.Close() //nolint:errcheck
			sent := make(chan Answer, 1)
			go func() { a, _, _ := s.Serve(x); sent <- a }()
			a, err := ReceiveFrom(t.Context(), one{y}, c.o)
			sa := <-sent
			if c.want == "" {
				if err != nil || !a.OK || !sa.OK {
					t.Fatalf("receive %+v, %v; sender %+v: want it landed", a, err, sa)
				}
				return
			}
			if !errors.Is(err, ErrRefused) || sa.OK || !strings.Contains(sa.Message, c.want) {
				t.Fatalf("receive %+v, %v; sender %+v: want refused naming %q", a, err, sa, c.want)
			}
			if got := names(t, c.o.Dir); len(got) != 0 {
				t.Fatalf("dir holds %q", got)
			}
		})
	}
}

// With no limits set, an offer of more than 1 TiB is refused.
func TestReceiverRefusesAnOfferOverTheDefaultBytes(t *testing.T) {
	es := []Entry{{Path: "x", Size: 1 << 40, BLAKE3: strings.Repeat("0", 64)}, {Path: "y", Size: 1, BLAKE3: strings.Repeat("0", 64)}}
	a, b := net.Pipe()
	got := make(chan byte, 1)
	go func() {
		c := newConn(a)
		_ = c.writeJSON(frameManifest, Manifest{Version: Version, Entries: es})
		_ = c.flush()
		t, p, _ := c.read(nil)
		var ans Answer
		_ = json.Unmarshal(p, &ans)
		got <- t
		_ = a.Close()
	}()
	_, err := Receive(b, t.TempDir(), nil)
	if f := <-got; f != frameAnswer || !errors.Is(err, ErrRefused) {
		t.Fatalf("receiver answered frame %q, %v: want refused", f, err)
	}
}
