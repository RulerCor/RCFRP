// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Network is safe to distribute. It contains only public routing information
// and the exact certificates of the TLS endpoints, never login credentials.
type Network struct {
	Schema int
	Name   string
	Nodes  []Node
}
type Node struct {
	Host        string
	Port        int
	Certificate string
}

func (n Node) Address() string { return net.JoinHostPort(n.Host, strconv.Itoa(n.Port)) }

// ListenHost keeps isolated installations on the declared loopback address.
// A public cloud address can be mapped to a private interface by the host.
func (n Node) ListenHost() string {
	if net.ParseIP(n.Host).IsLoopback() {
		return n.Host
	}
	return "0.0.0.0"
}
func (n Node) TLS() (*tls.Config, error) {
	b, e := base64.StdEncoding.DecodeString(n.Certificate)
	if e != nil {
		return nil, errors.New("组织证书无效")
	}
	leaf, e := x509.ParseCertificate(b)
	if e != nil || leaf.IsCA || leaf.VerifyHostname(n.Host) != nil || leaf.CheckSignature(leaf.SignatureAlgorithm, leaf.RawTBSCertificate, leaf.Signature) != nil || leaf.NotAfter.Before(time.Now()) || leaf.NotBefore.After(time.Now()) {
		return nil, errors.New("请核对组织证书、地址和系统时间")
	}
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	return &tls.Config{MinVersion: tls.VersionTLS13, ServerName: n.Host, RootCAs: roots, NextProtos: []string{"http/1.1"},
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) != 1 || !leaf.Equal(cs.PeerCertificates[0]) {
				return errors.New("组织节点的身份已变化")
			}
			return nil
		}}, nil
}
func (v Network) Validate() error {
	if v.Schema != 1 || strings.TrimSpace(v.Name) == "" || strings.ContainsAny(v.Name, "\x00\r\n") || utf8.RuneCountInString(v.Name) > 48 || len(v.Nodes) == 0 || len(v.Nodes) > 64 {
		return errors.New("组织接入信息无效")
	}
	seen := map[string]bool{}
	for _, n := range v.Nodes {
		ip, e := netip.ParseAddr(n.Host)
		if e != nil || !ip.Is4() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || seen[n.Host] || n.Port < 1024 || n.Port > 65535 || n.Port == 17890 || len(n.Certificate) > 8192 {
			return errors.New("组织节点地址无效或重复")
		}
		if _, e = n.TLS(); e != nil {
			return e
		}
		seen[n.Host] = true
	}
	return nil
}
func Decode(b []byte, out any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if dec.Decode(out) != nil || dec.Decode(new(any)) != io.EOF {
		return errors.New("数据格式不正确")
	}
	return nil
}
func hash(s string) string { v := sha256.Sum256([]byte(s)); return hex.EncodeToString(v[:]) }
func token() string        { return rand.Text() + rand.Text() }
func (v Network) ID() string {
	if len(v.Nodes) == 0 {
		return ""
	}
	return hash(v.Nodes[0].Certificate)[:24]
}
func (v Network) Scope(id int64) string { return fmt.Sprintf("github-%s-%d", v.ID(), id) }
func (v Network) SameIssuer(other Network) bool {
	return len(v.Nodes) != 0 && len(other.Nodes) != 0 && v.issuer() == other.issuer()
}
func (v Network) Extends(old Network) bool {
	return len(old.Nodes) > 0 && len(v.Nodes) >= len(old.Nodes) && slices.Equal(v.Nodes[:len(old.Nodes)], old.Nodes)
}

const (
	Standard       = "standard"
	VIP            = "vip"
	Owner          = "owner"
	Admin          = "admin"
	Member         = "member"
	GB       int64 = 1_000_000_000
)

type Limits struct {
	Mbps, Tunnels int
	MonthlyGB     int64
}

func (l Limits) Valid() bool {
	return l.Mbps >= 0 && l.Mbps <= 1000000 && l.Tunnels >= 0 && l.Tunnels <= 65535 && l.MonthlyGB >= 0 && l.MonthlyGB <= 100000000
}

type Plans struct{ Standard, VIP, Owner Limits }

func DefaultPlans() Plans { return Plans{Limits{10, 1, 100}, Limits{25, 2, 500}, Limits{}} }

type User struct {
	ID                 int64
	Login, Role, Plan  string
	Approved, Disabled bool
	Used               int64
	Month              string
}

func (u User) Manager() bool  { return u.Role == Owner || u.Role == Admin }
func (u User) Entitled() bool { return u.Approved && !u.Disabled }
func (p Plans) For(u User) Limits {
	if u.Role == Owner {
		return p.Owner
	}
	if u.Plan == VIP {
		return p.VIP
	}
	return p.Standard
}

type Assignment struct {
	ID, Protocol, Device string
	Port                 int
	UserID               int64
	Created              int64
	// Zero denotes an assignment made before explicit node selection.
	NodeMask uint64 `json:",omitempty"`
}
type Status struct {
	OwnerJava      *Assignment `json:",omitempty"`
	OwnerJavaNodes uint64      `json:",omitempty"`
	User           User
	Limits         Limits
	Assigned       []Assignment
	Next           int
	Revision       int64
	Nodes          int
	Relays         []RelayView `json:",omitempty"`
	Network        *Network    `json:",omitempty"`
	PortPool       *PortPool   `json:",omitempty"`
}

type PortRange struct{ First, Last int }

// PortPool describes the organization's shared port space at this revision.
// Only Sync reserves an entry in that space.
type PortPool struct {
	Ranges, Free []PortRange
}

func (p *PortPool) Available(port int) bool {
	return p != nil && slices.ContainsFunc(p.Free, func(r PortRange) bool {
		return port >= r.First && port <= r.Last
	})
}

type Audit struct {
	At, Actor, Target int64
	Action            string
}
type AdminView struct {
	Relays      []RelayView
	Revision    int64
	Plans       Plans
	AutoApprove bool
	Users       []User
	Tunnels     []Assignment
	Audit       []Audit
}
type Change struct {
	Node           int
	Revision       int64
	Action         string
	Target         int64
	Role, Plan, ID string
	Enabled        bool
	Limits         Limits
}
type Bind struct {
	ID, Protocol string
	Port         int
	NodeMask     uint64 `json:",omitempty"`
}
type Sync struct {
	Device   string
	Revision int64
	Tunnels  []Bind
}
type Release struct {
	Revision int64
	ID       string
}
type Ticket struct {
	ID   string
	Node int
}
type Permit struct{ Key string }
type Code struct {
	Code              string
	Handle            string
	Interval, Seconds int
}
type SignIn struct {
	Expires int64 `json:",omitempty"`
	Pending bool
	Session string
	User    User
}
type Access struct {
	Session string
	Network Network
	ID      int64
}

var validID = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)
var validLogin = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)

func Ports(value string, control int) ([]int, error) {
	var list []int
	for _, s := range strings.Split(value, ",") {
		a, b, has := strings.Cut(strings.TrimSpace(s), "-")
		first, e := strconv.Atoi(a)
		last := first
		if e != nil {
			return nil, errors.New("invalid port range")
		}
		if has {
			last, e = strconv.Atoi(b)
		}
		if e != nil || first < 1024 || last < first || last > 65535 || len(list)+last-first >= 64512 {
			return nil, errors.New("use public ports between 1024 and 65535")
		}
		for i := first; i <= last; i++ {
			if i == control || i == 17890 {
				return nil, errors.New("exclude control ports from the pool")
			}
			list = append(list, i)
		}
	}
	slices.Sort(list)
	if len(slices.Compact(slices.Clone(list))) != len(list) {
		return nil, errors.New("overlapping port ranges")
	}
	return list, nil
}
