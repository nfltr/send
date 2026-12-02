// Copyright 2026 nfltr
// SPDX-License-Identifier: Apache-2.0

package xfer

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// The manifest on the wire (docs/manifest.md). One that fits one control
// frame is one manifest frame, version 5's. A larger one is a head (a
// manifest frame whose only entry is oldReceiver, More set), the
// receiver's go, then entries frames, each up to frameBudget, the last
// without More. The offer's digest is the SHA-256 of the frames' payloads
// in order: a one-frame offer's is version 5's.

// head is a manifest frame as read: More, the entries follow.
type head struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
	More    bool    `json:"more,omitempty"`
}

// entries is an entries frame.
type entries struct {
	Entries []Entry `json:"entries"`
	More    bool    `json:"more,omitempty"`
}

// oldReceiver is a head's one entry: a version 5 receiver refuses it (its
// size), naming it, before it opens a stage, and answers the sender so.
var oldReceiver = Entry{Path: "nfltr-send protocol 6 offer, larger than one frame of protocol 5 - update this receiver", Size: -1}

// writeManifest writes s's manifest; more: in further frames, sent on the
// receiver's go (writeEntries).
func (s *Source) writeManifest(c *conn) (more bool, err error) {
	if _, n := s.batch(0); n == len(s.Manifest.Entries) {
		b, err := json.Marshal(s.Manifest)
		if err != nil {
			return false, err
		}
		if len(b) <= frameBudget {
			return false, c.write(frameManifest, b)
		}
	}
	return true, c.writeJSON(frameManifest, head{Version: s.Manifest.Version, Entries: []Entry{oldReceiver}, More: true})
}

// writeEntries writes the manifest's entries frames.
func (s *Source) writeEntries(c *conn) error {
	for at := 0; ; {
		f, next := s.batch(at)
		if err := c.write(frameEntries, f); err != nil {
			return err
		}
		if at = next; at == len(s.Manifest.Entries) {
			return nil
		}
	}
}

// batch is the entries frame of the entries from at on that fits
// frameBudget (at least one), and the index after its last.
func (s *Source) batch(at int) ([]byte, int) {
	var b bytes.Buffer
	b.WriteString(`{"entries":[`)
	es := s.Manifest.Entries
	i := at
	for ; i < len(es); i++ {
		e, _ := json.Marshal(es[i]) // an Entry always marshals
		if i > at && b.Len()+len(e)+len(`,],"more":true}`) > frameBudget {
			break
		}
		if i > at {
			b.WriteByte(',')
		}
		b.Write(e)
	}
	if i < len(es) {
		b.WriteString(`],"more":true}`)
	} else {
		b.WriteString(`]}`)
	}
	return b.Bytes(), i
}

// manifest reads a session's offer: its frames, as sent, and their
// digest, or the sender's refusal (ErrRefused). A sender of an older
// protocol is refused, told. A head is answered with the go. An offer
// whose frames are more than limit bytes is refused, told, once the
// sender has sent them: they are read and dropped, not held.
func manifest(c *conn, limit int64) (frames [][]byte, sum string, err error) {
	t, raw, err := c.read(nil)
	if err != nil {
		return nil, "", noEOF(err)
	}
	if t == frameAnswer { // the sender refused the session (Refuse)
		var a Answer
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, "", fmt.Errorf("%w: answer: %v", ErrProtocol, err)
		}
		return nil, "", refused{a}
	}
	if t != frameManifest {
		return nil, "", fmt.Errorf("%w: frame %q, want the manifest", ErrProtocol, t)
	}
	var h struct {
		Version int  `json:"version"`
		More    bool `json:"more"`
	}
	if err := json.Unmarshal(raw, &h); err != nil {
		return nil, "", fmt.Errorf("%w: manifest: %v", ErrProtocol, err)
	}
	if h.Version < MinVersion {
		msg := fmt.Sprintf("the sender speaks protocol version %d, this receiver %d to %d: update the older end", h.Version, MinVersion, Version)
		_ = c.writeJSON(frameAnswer, Answer{Message: msg})
		_ = c.flush()
		return nil, "", refused{Answer{Message: msg}}
	}
	d := sha256.New()
	d.Write(raw)
	frames = [][]byte{raw}
	n := int64(len(raw))
	if h.More && n <= limit {
		if err := c.write(frameGo, nil); err != nil {
			return nil, "", err
		}
		if err := c.flush(); err != nil {
			return nil, "", err
		}
	}
	for more := h.More && n <= limit; more; {
		t, p, err := c.read(nil)
		if err != nil {
			return nil, "", noEOF(err)
		}
		var es struct {
			More bool `json:"more"`
		}
		if t != frameEntries || json.Unmarshal(p, &es) != nil {
			return nil, "", fmt.Errorf("%w: frame %q, want the manifest's entries", ErrProtocol, t)
		}
		more = es.More
		if n += int64(len(p)); n > limit {
			frames = nil
			continue
		}
		d.Write(p)
		frames = append(frames, p)
	}
	if n > limit {
		msg := fmt.Sprintf("the offer's manifest is more than this receiver takes (%d bytes)", limit)
		_ = c.writeJSON(frameAnswer, Answer{Message: msg})
		_ = c.flush()
		return nil, "", refused{Answer{Message: msg}}
	}
	return frames, hex.EncodeToString(d.Sum(nil)), nil
}

// parseOffer is the manifest of an offer's frames.
func parseOffer(frames [][]byte) (m Manifest, err error) {
	var h head
	if err := json.Unmarshal(frames[0], &h); err != nil {
		return m, fmt.Errorf("%w: manifest: %v", ErrProtocol, err)
	}
	m.Version, m.Entries = h.Version, h.Entries
	if !h.More {
		return m, nil
	}
	m.Entries = nil
	for i, f := range frames[1:] {
		var es entries
		if err := json.Unmarshal(f, &es); err != nil || es.More != (i < len(frames)-2) {
			return m, fmt.Errorf("%w: the manifest's entries frame %d", ErrProtocol, i+1)
		}
		m.Entries = append(m.Entries, es.Entries...)
	}
	return m, nil
}
