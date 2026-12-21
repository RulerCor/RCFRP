// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRelayActivity(t *testing.T) {
	a := &activity{}
	idle := func() bool {
		a.last.Store(time.Now().Add(-100 * time.Second).UnixNano())
		return a.snapshot(101).idle()
	}
	a.NewClient()
	a.NewProxy("service", "tcp", "", "")
	if !idle() {
		t.Fatal("inactive listener counted as an open session")
	}
	a.OpenConnection("service", "tcp")
	if idle() {
		t.Fatal("live stream ignored")
	}
	a.CloseConnection("service", "tcp")
	if a.snapshot(101).idle() {
		t.Fatal("no quiet period")
	}
	if !idle() {
		t.Fatal("quiet period not respected")
	}
	a.AddTrafficIn("service", "udp", 1)
	if a.snapshot(101).idle() {
		t.Fatal("incoming UDP ignored")
	}
	idle()
	a.AddTrafficOut("service", "udp", 1)
	if a.snapshot(101).idle() {
		t.Fatal("outgoing UDP ignored")
	}
	before := a.snapshot(101)
	if before.restored(before, before.Version) {
		t.Fatal("old PID")
	}
	after := a.snapshot(202)
	if !after.restored(before, before.Version) {
		t.Fatal("restored relay rejected")
	}
	a.CloseProxy("service", "tcp")
	if a.snapshot(202).restored(before, before.Version) {
		t.Fatal("lost listener accepted")
	}
	a.CloseClient()
}

func TestRelayReplacement(t *testing.T) {
	for _, scenario := range []string{"active", "invalid", "rollback", "success"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "rcfrps")
			if err := os.WriteFile(target, []byte("old"), 0755); err != nil {
				t.Fatal(err)
			}
			count := 0
			i := installation{dir: dir,
				status: func() (relayStatus, error) {
					s := relayStatus{PID: 100, Version: "old", IdleSeconds: 100}
					if scenario == "active" {
						s.Active = 1
					}
					return s, nil
				},
				verify: func(path, version string) error {
					data, err := os.ReadFile(path)
					if err != nil || string(data) != version {
						t.Fatal("wrong candidate")
					}
					if scenario == "invalid" {
						return errors.New("invalid configuration")
					}
					return nil
				},
				restart: func(_ relayStatus, version string) error {
					count++
					raw, e := os.ReadFile(target)
					if e != nil || string(raw) != version {
						t.Fatal("wrong executable on restart")
					}
					if scenario == "rollback" && count == 1 {
						return errors.New("lost agents")
					}
					return nil
				}}
			e := i.apply("old", "new", []byte("new"))
			if (e == nil) != (scenario == "success") {
				t.Fatal(e)
			}
			if scenario == "active" && !errors.Is(e, errInUse) {
				t.Fatal(e)
			}
			if count != map[string]int{"active": 0, "invalid": 0, "rollback": 2, "success": 1}[scenario] {
				t.Fatal(count)
			}
			expected := "old"
			if scenario == "success" {
				expected = "new"
			}
			raw, e := os.ReadFile(target)
			if e != nil || string(raw) != expected {
				t.Fatal("bad final state")
			}
		})
	}
}
