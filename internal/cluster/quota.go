// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/RulerCor/RCFRP/internal/update"
	"golang.org/x/time/rate"
)

type meter struct {
	month         string
	debit, stored int64
	path          string
}
type speed struct {
	limiter *rate.Limiter
	mbps    int
	touched time.Time
}
type lease struct {
	Active int
	grant
	Account          int64
	Binding          Assignment
	Allowance        Limits
	Month            string
	Issued, Reported int64
}
type credit struct {
	Active     int
	Ticket     string
	Lease      string
	Used, Need int64
	Close      bool
}
type allowance struct {
	Lease          string
	Binding        Assignment
	Bytes, DelayMS int64
}

const block int64 = 128 << 10
const largeBlock int64 = 2 << 20

// Credits are booked at the coordinator across every node and every direction.
// A node may spend only issued bytes. On a clean close unused bytes return to
// the account. On a crash the last durable reservation remains charged.
func (s *Store) loadMeter(id int64) (*meter, error) {
	month := s.clock().UTC().Format("2006-01")
	v := s.meters[id]
	if v != nil && v.month == month {
		return v, nil
	}
	path := filepath.Join(filepath.Dir(s.path), "traffic", fmt.Sprintf("%d-%s.json", id, month))
	v = &meter{month: month, path: path}
	b, e := update.Read(path, 256)
	if e == nil {
		if json.Unmarshal(b, &v.debit) != nil || v.debit < 0 {
			return nil, errors.New("流量记录无效")
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return nil, errors.New("流量记录无法读取")
	}
	v.stored = v.debit
	s.meters[id] = v
	return v, nil
}
func (m *meter) checkpoint(amount int64) error {
	b, _ := json.Marshal(amount)
	if e := update.Put(m.path, b, 0600); e != nil {
		return errors.New("流量记录无法写入")
	}
	m.stored = amount
	return nil
}
func (s *Store) totals(u User) (User, error) {
	v, e := s.loadMeter(u.ID)
	if e != nil {
		return u, e
	}
	u.Used, u.Month = v.debit, v.month
	for _, l := range s.leases {
		if l.Account == u.ID && l.Month == v.month {
			u.Used -= l.Issued - l.Reported
		}
	}
	return u, nil
}
func (s *Store) active(key, id string) (User, Assignment, Limits, error) {
	u, e := s.auth(key)
	a, ok := s.db.Tunnels[id]
	special := s.reservedFor(u)
	if special != nil && id == special.ID {
		a, ok = *special, true
	}
	if e != nil || !u.Entitled() || !ok || a.UserID != u.ID {
		return User{}, Assignment{}, Limits{}, unavailable
	}
	if device := s.db.Sessions[key].Device; !IsOwnerJava(a.ID) && device != "" && a.Device != "" && device != a.Device {
		return User{}, Assignment{}, Limits{}, unavailable
	}
	plan := s.db.Plans.For(u)
	if plan.Tunnels > 0 {
		// When a plan shrinks, keep the oldest grants. Never delete saved profiles.
		before := 0
		// A configured reservation consumes one slot before optional grants.
		if special != nil && a.ID != special.ID {
			before++
		}
		for _, other := range s.db.Tunnels {
			if other.UserID == a.UserID && (other.Created < a.Created || other.Created == a.Created && other.ID < a.ID) {
				before++
			}
		}
		if before >= plan.Tunnels {
			return User{}, Assignment{}, Limits{}, unavailable
		}
	}
	return u, a, plan, nil
}

func (a Assignment) allowsNode(node int, plan Limits) bool {
	mask := a.NodeMask
	if mask != 0 && plan.Tunnels == 1 && !IsOwnerJava(a.ID) {
		// A downgrade keeps the lowest selected node of an existing assignment.
		mask &= -mask
	}
	return mask == 0 || mask&(uint64(1)<<node) != 0
}
func (s *Store) purge(now time.Time) {
	for k, t := range s.tickets {
		if !t.Deadline.After(now) {
			delete(s.tickets, k)
		}
	}
	for k, t := range s.leases {
		if !t.Deadline.After(now) {
			delete(s.leases, k)
		}
	}
	for k, v := range s.rates {
		if now.Sub(v.touched) > time.Minute {
			delete(s.rates, k)
		}
	}
}
func (s *Store) ticket(key string, q Ticket) (Permit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.purge(s.clock())
	u, a, plan, e := s.active(key, q.ID)
	if e != nil || q.Node < 0 || q.Node >= s.nodes || !a.allowsNode(q.Node, plan) || s.db.Paused[q.Node] || len(s.tickets) >= 65536 {
		return Permit{}, unavailable
	}
	v, e := s.totals(u)
	if e != nil {
		return Permit{}, e
	}
	if plan.MonthlyGB > 0 && v.Used >= plan.MonthlyGB*GB {
		return Permit{}, full
	}
	for k, t := range s.tickets {
		if t.ID == q.ID && t.Node == q.Node && (!IsOwnerJava(t.ID) || t.Session == key) {
			delete(s.tickets, k)
		}
	}
	value := token()
	s.tickets[hash(value)] = grant{Session: key, ID: q.ID, Node: q.Node, Deadline: s.clock().Add(15 * time.Second)}
	return Permit{value}, nil
}
func (s *Store) claim(node int, secret string) (allowance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock()
	s.purge(now)
	k := hash(secret)
	g, ok := s.tickets[k]
	if !ok || node != g.Node || s.db.Paused[node] {
		return allowance{}, unavailable
	}
	delete(s.tickets, k)
	u, a, plan, e := s.active(g.Session, g.ID)
	if e != nil || !a.allowsNode(node, plan) {
		if e == nil {
			e = unavailable
		}
		return allowance{}, e
	}
	m, e := s.loadMeter(u.ID)
	if e != nil {
		return allowance{}, e
	}
	for _, l := range s.leases {
		// Two logged-in computers must never split a single public name
		// between different backends, even when taking different nodes.
		// Legacy grants have no node mask. A one-tunnel plan can still use
		// its saved secondary node, with just one active lease at a time.
		if l.ID == a.ID && (l.Node == node || IsOwnerJava(a.ID) && l.Session != g.Session || plan.Tunnels == 1 && !IsOwnerJava(a.ID)) {
			return allowance{}, errors.New("该入口已有在线设备")
		}
	}
	value := token()
	g.Deadline = now.Add(14 * time.Second)
	s.lastTraffic = now
	s.leases[hash(value)] = &lease{grant: g, Account: u.ID, Binding: a, Allowance: plan, Month: m.month}
	return allowance{Lease: value, Binding: a}, nil
}
func (s *Store) quota(node int, q credit) (allowance, error) {
	if q.Ticket != "" {
		return s.claim(node, q.Ticket)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock()
	key := hash(q.Lease)
	l := s.leases[key]
	if l == nil || q.Active < 0 || q.Active > 256 || node != l.Node || !l.Deadline.After(now) || q.Used < l.Reported || q.Used > l.Issued || q.Need < 0 || q.Need > largeBlock {
		return allowance{}, unavailable
	}
	m, e := s.loadMeter(l.Account)
	if e != nil {
		return allowance{}, e
	}
	if l.Reported != q.Used || l.Active != q.Active || q.Close {
		s.lastTraffic = now
	}
	l.Active = q.Active
	l.Reported = q.Used
	_, a, p, authErr := s.active(l.Session, l.ID)
	if q.Close || authErr != nil || !a.allowsNode(node, p) || a != l.Binding || l.Allowance != p || l.Month != m.month {
		delete(s.leases, key)
		if l.Month == m.month {
			m.debit -= l.Issued - l.Reported
			if e = m.checkpoint(m.debit); e != nil {
				return allowance{}, e
			}
		}
		if q.Close {
			return allowance{}, nil
		}
		return allowance{}, unavailable
	}
	l.Deadline = now.Add(14 * time.Second)
	if q.Need == 0 {
		return allowance{}, nil
	}
	want := q.Need
	if p.Mbps > 0 {
		want = min(want, block)
	}
	if l.Issued-l.Reported > largeBlock {
		return allowance{}, unavailable
	}
	limit := p.MonthlyGB * GB
	if limit > 0 {
		want = min(want, limit-m.debit)
		if want <= 0 {
			return allowance{}, full
		}
	}
	if m.debit+want > m.stored {
		prepaid := m.debit + max(largeBlock, want)
		if limit > 0 {
			prepaid = min(prepaid, limit)
		}
		if e = m.checkpoint(prepaid); e != nil {
			return allowance{}, e
		}
	}
	var wait time.Duration
	if p.Mbps > 0 {
		// One bucket per tunnel, shared by both directions, all sessions and relays.
		v := s.rates[l.ID]
		if v == nil || v.mbps != p.Mbps {
			v = &speed{limiter: rate.NewLimiter(rate.Limit(float64(p.Mbps)*1e6/8), int(block)), mbps: p.Mbps}
			s.rates[l.ID] = v
		}
		v.touched = now
		reservation := v.limiter.ReserveN(now, int(want))
		if !reservation.OK() {
			return allowance{}, unavailable
		}
		wait = reservation.DelayFrom(now)
	}
	m.debit += want
	l.Issued += want
	return allowance{Bytes: want, DelayMS: (wait + time.Millisecond - 1).Milliseconds()}, nil
}
func (s *Store) flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.purge(s.clock())
	for _, m := range s.meters {
		if m.debit != m.stored {
			if e := m.checkpoint(m.debit); e != nil {
				return e
			}
		}
	}
	return nil
}
