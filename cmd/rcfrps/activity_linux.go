// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/fatedier/frp/server/metrics"
)

func observe(port int) (func(), error) {
	if os.Getenv("RCFRP_MANAGED") != "1" {
		return func() {}, nil
	}
	dir := fmt.Sprintf("/run/rcfrp-%d", port)
	if os.Getenv("RUNTIME_DIRECTORY") != dir {
		return nil, errors.New("invalid service runtime directory")
	}
	path := filepath.Join(dir, "activity.sock")
	if st, err := os.Lstat(path); err == nil && st.Mode()&os.ModeSocket != 0 {
		_ = os.Remove(path)
	}
	ln, e := net.Listen("unix", path)
	if e != nil {
		return nil, e
	}
	if e = os.Chmod(path, 0600); e != nil {
		ln.Close()
		return nil, e
	}
	a := &activity{}
	a.touch()
	sink, ok := metrics.Server.(interface{ Add(metrics.ServerMetrics) })
	if !ok {
		ln.Close()
		return nil, errors.New("relay activity metrics unavailable")
	}
	sink.Add(a)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.SetWriteDeadline(time.Now().Add(2 * time.Second))
			_ = json.NewEncoder(c).Encode(a.snapshot(os.Getpid()))
			c.Close()
		}
	}()
	return func() { ln.Close() }, nil
}
