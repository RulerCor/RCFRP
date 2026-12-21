// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"encoding/json"
	"errors"
	"maps"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/RulerCor/RCFRP/internal/update"
)

type login struct {
	ID, Expires int64
	Device      string `json:",omitempty"`
}
type database struct {
	Paused      map[int]bool `json:",omitempty"`
	Schema      int
	OwnerID     int64
	Revision    int64
	AutoApprove bool
	Plans       Plans
	Users       map[int64]User
	Sessions    map[string]login
	Tunnels     map[string]Assignment
	Log         []Audit
}
type grant struct {
	Key, Session, ID string
	Node             int
	Deadline         time.Time
}
type Store struct {
	mu          sync.Mutex
	path        string
	clock       func() time.Time
	db          database
	ownerJava   *Assignment
	ports       []int
	nodes       int
	tickets     map[string]grant
	leases      map[string]*lease
	lastTraffic time.Time
	meters      map[int64]*meter
	rates       map[string]*speed
}

var (
	denied      = errors.New("请先使用 GitHub 登录，或重新授权已过期的会话")
	forbidden   = errors.New("没有该组织的管理权限")
	changed     = errors.New("组织数据已更新，请刷新后重试")
	unavailable = errors.New("该隧道未获授权或已被停用")
	full        = errors.New("已达到本月流量上限")
)

func Open(path string, owner int64, ports []int, nodes int) (*Store, error) {
	if owner <= 0 || len(ports) == 0 || nodes < 1 || nodes > 64 {
		return nil, errors.New("invalid network parameters")
	}
	st := &Store{path: path, ports: slices.Clone(ports), nodes: nodes, clock: time.Now, tickets: map[string]grant{}, leases: map[string]*lease{}, meters: map[int64]*meter{}, rates: map[string]*speed{}}
	if e := os.MkdirAll(filepath.Join(filepath.Dir(path), "traffic"), 0700); e != nil {
		return nil, e
	}
	raw, e := update.Read(path, 64<<20)
	if errors.Is(e, os.ErrNotExist) {
		v := database{Schema: 1, OwnerID: owner, Revision: 1, Plans: DefaultPlans(), Users: map[int64]User{}, Sessions: map[string]login{}, Tunnels: map[string]Assignment{}}
		if e = st.save(v); e != nil {
			return nil, e
		}
	} else {
		if e != nil {
			return nil, e
		}
		d := &st.db
		if Decode(raw, d) != nil || d.Schema != 1 || d.OwnerID != owner || d.Users == nil || d.Sessions == nil || d.Tunnels == nil || d.Revision < 1 || !d.Plans.Standard.Valid() || !d.Plans.VIP.Valid() || !d.Plans.Owner.Valid() {
			return nil, errors.New("invalid account database or different owner")
		}
		for id, u := range d.Users {
			if id != u.ID || id < 1 || !validLogin.MatchString(u.Login) || (id == owner) != (u.Role == Owner) || (u.Role != Owner && u.Role != Admin && u.Role != Member) || (u.Plan != Standard && u.Plan != VIP) {
				return nil, errors.New("invalid account")
			}
		}
		for number, paused := range d.Paused {
			if number < 0 || number >= nodes || !paused {
				return nil, errors.New("invalid relay setting")
			}
		}
		seen := map[int]bool{}
		for k, t := range d.Tunnels {
			if t.ID != k || !validID.MatchString(k) || seen[t.Port] || !slices.Contains(ports, t.Port) || d.Users[t.UserID].ID == 0 || !validID.MatchString(t.Device) || t.NodeMask>>nodes != 0 || (t.Protocol != "tcp" && t.Protocol != "udp") {
				return nil, errors.New("invalid tunnel assignment or pool")
			}
			seen[t.Port] = true
		}
	}
	return st, nil
}
func (s *Store) save(d database) error {
	b, e := json.Marshal(d)
	if e != nil || len(b) > 64<<20 {
		return errors.New("account database capacity reached")
	}
	if e = update.Put(s.path, b, 0600); e != nil {
		return errors.New("无法保存组织数据，操作未提交")
	}
	s.db = d
	return nil
}
func (s *Store) copy() database {
	d := s.db
	d.Users = maps.Clone(d.Users)
	d.Sessions = maps.Clone(d.Sessions)
	d.Tunnels = maps.Clone(d.Tunnels)
	d.Log = slices.Clone(d.Log)
	d.Paused = maps.Clone(d.Paused)
	return d
}
func (s *Store) log(d *database, actor, target int64, action string) {
	d.Revision++
	d.Log = append(d.Log, Audit{s.clock().Unix(), actor, target, action})
	if len(d.Log) > 200 {
		d.Log = d.Log[len(d.Log)-200:]
	}
}
func (s *Store) login(id int64, name string) (SignIn, error) {
	return s.loginDevice(id, name, "")
}

func (s *Store) loginDevice(id int64, name, device string) (SignIn, error) {
	if id < 1 || !validLogin.MatchString(name) || device != "" && !validID.MatchString(device) {
		return SignIn{}, denied
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.copy()
	u, exists := d.Users[id]
	if !exists {
		u = User{ID: id, Role: Member, Plan: Standard, Approved: d.AutoApprove}
		if id == d.OwnerID {
			u.Approved = true
			u.Role = Owner
		}
	}
	if u.Disabled {
		return SignIn{}, errors.New("此账号已由组织停用")
	}
	// GitHub login names can change. Only the numeric ID owns rights.
	if !exists || u.Login != name {
		u.Login = name
		d.Users[id] = u
		s.log(&d, id, id, "login")
	}
	now := s.clock().Unix()
	count := 0
	for k, l := range d.Sessions {
		if l.Expires <= now || device != "" && l.ID == id && l.Device == device {
			delete(d.Sessions, k)
		} else if l.ID == id {
			count++
		}
	}
	for count >= 12 {
		oldest := int64(1 << 62)
		key := ""
		for k, l := range d.Sessions {
			if l.ID == id && l.Expires < oldest {
				oldest = l.Expires
				key = k
			}
		}
		delete(d.Sessions, key)
		count--
	}
	value := token()
	d.Sessions[hash(value)] = login{ID: id, Expires: now + 30*24*3600, Device: device}
	if err := s.save(d); err != nil {
		return SignIn{}, err
	}
	return SignIn{Session: value, User: u}, nil
}
func (s *Store) auth(key string) (User, error) {
	session, ok := s.db.Sessions[key]
	if !ok || session.Expires <= s.clock().Unix() {
		return User{}, denied
	}
	u := s.db.Users[session.ID]
	if u.ID < 1 || u.Disabled {
		return User{}, denied
	}
	return u, nil
}
func (s *Store) logout(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, e := s.auth(key); e != nil {
		return e
	}
	d := s.copy()
	delete(d.Sessions, key)
	return s.save(d)
}

func extendPortRange(ranges []PortRange, port int) []PortRange {
	last := len(ranges) - 1
	if last >= 0 && ranges[last].Last+1 == port {
		ranges[last].Last = port
		return ranges
	}
	return append(ranges, PortRange{port, port})
}

func (s *Store) status(u User) (Status, error) {
	u, e := s.totals(u)
	if e != nil {
		return Status{}, e
	}
	v := Status{User: u, OwnerJava: s.reservedFor(u), Limits: s.db.Plans.For(u), Revision: s.db.Revision, Nodes: s.nodes}
	busy := map[int]bool{}
	for _, t := range s.db.Tunnels {
		busy[t.Port] = true
		if t.UserID == u.ID {
			v.Assigned = append(v.Assigned, t)
		}
	}
	slices.SortFunc(v.Assigned, func(a, b Assignment) int { return a.Port - b.Port })
	used := len(v.Assigned)
	if v.OwnerJava != nil {
		used++
		v.OwnerJavaNodes = v.OwnerJava.NodeMask
		v.OwnerJava.NodeMask = 0
	}
	if u.Entitled() {
		v.PortPool = &PortPool{}
		for _, port := range s.ports {
			v.PortPool.Ranges = extendPortRange(v.PortPool.Ranges, port)
			if !busy[port] {
				v.PortPool.Free = extendPortRange(v.PortPool.Free, port)
			}
		}
		if len(v.PortPool.Free) > 0 && (v.Limits.Tunnels == 0 || used < v.Limits.Tunnels) {
			v.Next = v.PortPool.Free[0].First
		}
	}
	return v, nil
}
func (s *Store) account(key string) (Status, error) {
	return s.accountDevice(key, "")
}
func (s *Store) accountDevice(key, device string) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, e := s.auth(key)
	if e != nil {
		return Status{}, e
	}
	if device != "" {
		record := s.db.Sessions[key]
		if !validID.MatchString(device) || record.Device != "" && record.Device != device {
			return Status{}, denied
		}
		if record.Device == "" {
			// Existing signed-in installations acquire a device binding without
			// exchanging OAuth credentials again or resetting their tunnels.
			d := s.copy()
			record.Device = device
			d.Sessions[key] = record
			if e = s.save(d); e != nil {
				return Status{}, e
			}
		}
	}
	return s.status(u)
}
func (s *Store) reconcile(key string, q Sync) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, e := s.auth(key)
	if e != nil {
		return Status{}, e
	}
	if device := s.db.Sessions[key].Device; device != "" && device != q.Device {
		return Status{}, forbidden
	}
	if !validID.MatchString(q.Device) || len(q.Tunnels) > 256 || !u.Entitled() {
		return Status{}, unavailable
	}
	if q.Revision != s.db.Revision {
		return Status{}, changed
	}
	d := s.copy()
	count := 0
	if s.reservedFor(u) != nil {
		count++
	}
	existing := map[int]bool{}
	for k, v := range d.Tunnels {
		if v.UserID == u.ID && v.Device == q.Device {
			delete(d.Tunnels, k)
			continue
		}
		existing[v.Port] = true
		if v.UserID == u.ID {
			count++
		}
	}
	limits := d.Plans.For(u)
	if limits.Tunnels > 0 && count+len(q.Tunnels) > limits.Tunnels {
		// A downgraded member must still be able to archive one grant at a time.
		for _, b := range q.Tunnels {
			old, ok := s.db.Tunnels[b.ID]
			if !ok || old.UserID != u.ID || old.Device != q.Device || old.Port != b.Port || old.Protocol != b.Protocol {
				return Status{}, errors.New("超过账号的隧道数量上限，请先归档不再使用的隧道")
			}
		}
	}
	for _, b := range q.Tunnels {
		old, exists := s.db.Tunnels[b.ID]
		if b.NodeMask>>s.nodes != 0 {
			return Status{}, unavailable
		}
		if limits.Tunnels == 1 && bits.OnesCount64(b.NodeMask) > 1 &&
			(!exists || old.UserID != u.ID || old.Device != q.Device || old.NodeMask != b.NodeMask) {
			return Status{}, errors.New("当前套餐仅支持单节点，请选择一个节点")
		}
		if existing[b.Port] || !slices.Contains(s.ports, b.Port) {
			return Status{}, errors.New("入口已被占用或不在组织的端口池，请刷新后重选")
		}
		if !validID.MatchString(b.ID) || (b.Protocol != "tcp" && b.Protocol != "udp") {
			return Status{}, unavailable
		}
		if _, ok := d.Tunnels[b.ID]; ok {
			return Status{}, unavailable
		}
		created := s.clock().UnixNano()
		if a, ok := s.db.Tunnels[b.ID]; ok && a.Protocol == b.Protocol && a.Port == b.Port {
			created = a.Created
		}
		d.Tunnels[b.ID] = Assignment{ID: b.ID, Protocol: b.Protocol, Device: q.Device, UserID: u.ID, Port: b.Port, Created: created, NodeMask: b.NodeMask}
		existing[b.Port] = true
	}
	if !maps.Equal(d.Tunnels, s.db.Tunnels) {
		s.log(&d, u.ID, u.ID, "tunnels")
		if e = s.save(d); e != nil {
			return Status{}, e
		}
	}
	return s.status(u)
}

// A member may retire their own lost-device assignment without admin access.
func (s *Store) releaseOwn(key string, q Release) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, e := s.auth(key)
	if e != nil {
		return e
	}
	t, ok := s.db.Tunnels[q.ID]
	if !u.Entitled() || !ok || t.UserID != u.ID {
		return unavailable
	}
	if s.db.Revision != q.Revision {
		return changed
	}
	d := s.copy()
	delete(d.Tunnels, q.ID)
	s.log(&d, u.ID, u.ID, "release")
	return s.save(d)
}
func (s *Store) admin(key string) (AdminView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	me, e := s.auth(key)
	if e != nil {
		return AdminView{}, e
	}
	if !me.Entitled() || !me.Manager() {
		return AdminView{}, forbidden
	}
	d := s.db
	out := AdminView{Revision: d.Revision, Plans: d.Plans, AutoApprove: d.AutoApprove, Audit: slices.Clone(d.Log)}
	for _, u := range d.Users {
		u, e := s.totals(u)
		if e != nil {
			return AdminView{}, e
		}
		out.Users = append(out.Users, u)
	}
	if special := s.reservedFor(me); special != nil {
		out.Tunnels = append(out.Tunnels, *special)
	}
	for _, v := range d.Tunnels {
		out.Tunnels = append(out.Tunnels, v)
	}
	slices.SortFunc(out.Users, func(a, b User) int { return strings.Compare(a.Login, b.Login) })
	slices.SortFunc(out.Tunnels, func(a, b Assignment) int { return a.Port - b.Port })
	return out, nil
}
func (s *Store) change(key string, q Change) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	me, e := s.auth(key)
	if e != nil {
		return e
	}
	if !me.Entitled() || !me.Manager() {
		return forbidden
	}
	if s.db.Revision != q.Revision {
		return changed
	}
	d := s.copy()
	owner := me.Role == Owner
	switch q.Action {
	case "limits":
		if !owner || !q.Limits.Valid() {
			return forbidden
		}
		switch q.Plan {
		case Standard:
			d.Plans.Standard = q.Limits
		case VIP:
			d.Plans.VIP = q.Limits
		case Owner:
			d.Plans.Owner = q.Limits
		default:
			return forbidden
		}
	case "relay":
		if !owner || q.Node < 1 || q.Node > s.nodes {
			return forbidden
		}
		if q.Enabled {
			delete(d.Paused, q.Node-1)
		} else {
			if d.Paused == nil {
				d.Paused = make(map[int]bool)
			}
			d.Paused[q.Node-1] = true
		}
		q.Target = 0
	case "onboarding":
		if !owner {
			return forbidden
		}
		d.AutoApprove = q.Enabled
	default:
		u, ok := d.Users[q.Target]
		if !ok || u.ID == d.OwnerID || me.ID == u.ID || (!owner && u.Role != Member) {
			return forbidden
		}
		switch q.Action {
		case "approve":
			u.Approved = true
		case "plan":
			if q.Plan != VIP && q.Plan != Standard {
				return forbidden
			}
			u.Plan = q.Plan
		case "role":
			if !owner || q.Role != Admin && q.Role != Member || !u.Entitled() {
				return forbidden
			}
			u.Role = q.Role
		case "disable":
			u.Disabled = q.Enabled
			if u.Disabled {
				for k, l := range d.Sessions {
					if l.ID == u.ID {
						delete(d.Sessions, k)
					}
				}
			}
		case "revoke":
			for k, l := range d.Sessions {
				if l.ID == u.ID {
					delete(d.Sessions, k)
				}
			}
		case "release":
			if t, ok := d.Tunnels[q.ID]; !ok || t.UserID != u.ID {
				return forbidden
			}
			delete(d.Tunnels, q.ID)
		default:
			return forbidden
		}
		d.Users[u.ID] = u
	}
	audit := q.Action
	if q.Action == "relay" {
		action := "pause"
		if q.Enabled {
			action = "resume"
		}
		audit = action + " " + strconv.Itoa(q.Node)
	}
	if q.Action == "limits" || q.Action == "plan" {
		audit += " " + q.Plan
	}
	if q.Action == "role" {
		audit += " " + q.Role
	}
	if q.Action == "onboarding" || q.Action == "limits" {
		q.Target = 0
	}
	s.log(&d, me.ID, q.Target, audit)
	return s.save(d)
}
