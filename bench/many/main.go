// Copyright 2026 nfltr
// SPDX-License-Identifier: Apache-2.0

// Command many measures a transfer of many files by the xfer engine, each
// end its own process over a Unix socket (no relay, no TLS): run.sh
// (docs/manifest.md "Measured").
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/nfltr/send/xfer"
)

func main() {
	mode := flag.String("mode", "", "make, send or recv")
	n := flag.Int("n", 0, "make: files")
	size := flag.Int("size", 0, "make: bytes per file")
	per := flag.Int("per", 1000, "make: files per directory")
	dir := flag.String("dir", "", "make: the tree's parent; send: the tree; recv: the receiving directory")
	sock := flag.String("sock", "", "send, recv: the socket")
	flag.Parse()
	start := time.Now()
	switch *mode {
	case "make":
		b := make([]byte, *size)
		for i := range *n {
			d := filepath.Join(*dir, "many", fmt.Sprintf("d%05d", i / *per))
			if i%*per == 0 {
				must(os.MkdirAll(d, 0o755)) // #nosec G301 -- a bench tree of test data, as a user's would be
			}
			b0 := byte(i)
			if len(b) > 0 {
				b[0] = b0
			}
			must(os.WriteFile(filepath.Join(d, fmt.Sprintf("f%07d", i)), b, 0o644)) // #nosec G306 -- a bench tree of test data, as a user's would be
		}
	case "send":
		s, err := xfer.NewSource([]string{*dir})
		must(err)
		files, bytes := s.Files()
		log.Printf("send: offered %d files, %d bytes in %v", files, bytes, time.Since(start))
		l, err := net.Listen("unix", *sock)
		must(err)
		c, err := l.Accept()
		must(err)
		a, sent, err := s.Serve(c)
		log.Printf("send: answer %+v, sent %d, err %v, %v", a, sent, err, time.Since(start))
		if err != nil || !a.OK {
			os.Exit(1)
		}
	case "recv":
		c, err := net.Dial("unix", *sock)
		must(err)
		a, err := xfer.Receive(c, *dir, nil)
		log.Printf("recv: answer %+v, err %v, %v", a, err, time.Since(start))
		if err != nil || !a.OK {
			os.Exit(1)
		}
	default:
		log.Fatal("-mode make, send or recv")
	}
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
