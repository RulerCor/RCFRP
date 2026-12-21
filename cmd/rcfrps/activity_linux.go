// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/RulerCor/RCFRP/internal/cluster"
	"github.com/fatedier/frp/server/metrics"
)

func observe(port int) (func(), error) {
	return watch(fmt.Sprintf("/run/rcfrp-%d", port), nil)
}
func observeOrg(port int, activity *cluster.Server) (func(), error) {
	return watch(fmt.Sprintf("/run/rcfrp-org-%d", port), activity)
}
func watch(dir string, read *cluster.Server) (func(), error) {
	if os.Getenv("RCFRP_MANAGED") != "1" {
		return func() {}, nil
	}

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
	if read == nil {
		sink, ok := metrics.Server.(interface{ Add(metrics.ServerMetrics) })
		if !ok {
			ln.Close()
			return nil, errors.New("relay activity metrics unavailable")
		}
		sink.Add(a)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.SetWriteDeadline(time.Now().Add(2 * time.Second))
			state := a.snapshot(os.Getpid())
			if read != nil {
				state.Active, state.Listeners, state.IdleSeconds = read.Activity()
				v := read.Summary()
				state.Organization = &v
				state.Clients = state.Listeners
			}
			_ = json.NewEncoder(c).Encode(state)
			c.Close()
		}
	}()
	return func() { ln.Close() }, nil
}
