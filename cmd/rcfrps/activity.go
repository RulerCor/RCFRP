// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"sync"
	"sync/atomic"
	"time"

	rcfrp "github.com/RulerCor/RCFRP"
	"github.com/RulerCor/RCFRP/internal/cluster"
)

type relayStatus struct {
	Organization               *cluster.Summary `json:",omitempty"`
	Version                    string
	PID                        int
	Active, Clients, Listeners int
	IdleSeconds                int64
}
type activity struct {
	mu                         sync.Mutex
	active, clients, listeners int
	last                       atomic.Int64
}

func (a *activity) touch()       { a.last.Store(time.Now().UnixNano()) }
func (a *activity) NewClient()   { a.mu.Lock(); defer a.mu.Unlock(); a.clients++; a.touch() }
func (a *activity) CloseClient() { a.mu.Lock(); defer a.mu.Unlock(); a.clients--; a.touch() }
func (a *activity) NewProxy(_, _, _, _ string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.listeners++
	a.touch()
}
func (a *activity) CloseProxy(_, _ string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.listeners--
	a.touch()
}
func (a *activity) OpenConnection(_, _ string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.active++
	a.touch()
}
func (a *activity) CloseConnection(_, _ string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.active--
	a.touch()
}
func (a *activity) AddTrafficIn(_, _ string, _ int64)  { a.touch() }
func (a *activity) AddTrafficOut(_, _ string, _ int64) { a.touch() }
func (a *activity) snapshot(pid int) relayStatus {
	a.mu.Lock()
	defer a.mu.Unlock()
	idle := time.Since(time.Unix(0, a.last.Load())) / time.Second
	return relayStatus{Version: rcfrp.Version, PID: pid, Active: a.active, Clients: a.clients, Listeners: a.listeners, IdleSeconds: int64(idle)}
}
func (s relayStatus) idle() bool {
	return s.Active == 0 && s.IdleSeconds >= 90 && s.Listeners >= 0 && s.Clients >= 0
}
func (s relayStatus) restored(old relayStatus, version string) bool {
	return s.PID > 1 && s.PID != old.PID && s.Version == version && s.Clients >= old.Clients && s.Listeners >= old.Listeners
}
