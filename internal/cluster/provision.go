// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/bits"
	"net"
	"regexp"
	"strings"
	"time"
)

type Setup struct {
	Name, Hosts, Pool, ClientID string
	OwnerID                     int64
	Control                     int
	Issuer                      *Network `json:",omitempty"`
}
type Config struct {
	Network    Network
	Index      int
	Pool       string
	PrivateKey string
	// Every follower knows only its own node key. It cannot issue a session.
	PeerKey        string           `json:",omitempty"`
	Peers          map[int]string   `json:",omitempty"`
	ClientID       string           `json:",omitempty"`
	OwnerID        int64            `json:",omitempty"`
	Issuer         *Network         `json:",omitempty"`
	Locations      map[int]Location `json:",omitempty"`
	OwnerJavaNodes uint64           `json:",omitempty"`
}

var clientIDPattern = regexp.MustCompile(`^[A-Za-z0-9]{16,40}$`)

func (c Config) Validate() error {
	if e := c.Network.Validate(); e != nil {
		return e
	}
	if c.Index < 0 || c.Index >= len(c.Network.Nodes) {
		return errors.New("invalid node index")
	}
	for _, n := range c.Network.Nodes {
		if _, e := Ports(c.Pool, n.Port); e != nil {
			return e
		}
	}
	if c.Index == 0 {
		if c.OwnerID <= 0 || len(c.Peers) != len(c.Network.Nodes)-1 {
			return errors.New("invalid owner, GitHub OAuth client or control peers")
		}
		if c.Issuer == nil {
			if !clientIDPattern.MatchString(c.ClientID) {
				return errors.New("invalid GitHub OAuth client")
			}
		} else if c.ClientID != "" || c.Issuer.Validate() != nil || c.Network.SameIssuer(*c.Issuer) {
			return errors.New("invalid external GitHub identity provider")
		}
		for i := 1; i < len(c.Network.Nodes); i++ {
			if !validID.MatchString(c.Peers[i]) {
				return errors.New("missing relay grant")
			}
		}
		if c.OwnerJavaNodes != 0 && (c.OwnerJavaNodes>>len(c.Network.Nodes) != 0 || bits.OnesCount64(c.OwnerJavaNodes) < 2) {
			return errors.New("invalid Owner Java node selection")
		}
		for i, location := range c.Locations {
			if i < 0 || i >= len(c.Network.Nodes) || !validLocation(location.Category) || !validLocation(location.Region) {
				return errors.New("invalid relay location")
			}
		}
	} else if c.OwnerID != 0 || len(c.Peers) != 0 || c.ClientID != "" || c.Issuer != nil || len(c.Locations) != 0 || c.OwnerJavaNodes != 0 || !validID.MatchString(c.PeerKey) {
		return errors.New("invalid follower")
	}
	_, err := c.key()
	return err
}

func validLocation(s string) bool {
	return s != "" && strings.TrimSpace(s) == s && len([]rune(s)) <= 48 && !strings.ContainsAny(s, "\x00\r\n")
}
func (c Config) key() (tls.Certificate, error) {
	n := c.Network.Nodes[c.Index]
	b, e := base64.StdEncoding.DecodeString(n.Certificate)
	if e != nil {
		return tls.Certificate{}, e
	}
	leaf := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: b})
	return tls.X509KeyPair(leaf, []byte(c.PrivateKey))
}
func Provision(q Setup) ([]Config, error) {
	if q.OwnerID < 1 || q.Issuer == nil && !clientIDPattern.MatchString(q.ClientID) {
		return nil, errors.New("请填写 OAuth 应用的公开 Client ID 和 Owner 的 GitHub 数字 ID")
	}
	if _, e := Ports(q.Pool, q.Control); e != nil {
		return nil, e
	}
	hosts := strings.Split(q.Hosts, ",")
	if len(hosts) == 0 || len(hosts) > 64 {
		return nil, errors.New("invalid node count")
	}
	v := Network{Schema: 1, Name: strings.TrimSpace(q.Name)}
	c := make([]Config, len(hosts))
	c[0] = Config{ClientID: q.ClientID, OwnerID: q.OwnerID, Peers: map[int]string{}, Issuer: q.Issuer}
	for i, h := range hosts {
		h = strings.TrimSpace(h)
		ip := net.ParseIP(h)
		if ip.To4() == nil {
			return nil, errors.New("请填写中继的公网 IPv4 地址")
		}
		pub, key, e := ed25519.GenerateKey(rand.Reader)
		if e != nil {
			return nil, e
		}
		now := time.Now()
		template := &x509.Certificate{IPAddresses: []net.IP{ip}, NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(3, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
		der, e := x509.CreateCertificate(rand.Reader, template, template, pub, key)
		if e != nil {
			return nil, e
		}
		priv, e := x509.MarshalPKCS8PrivateKey(key)
		if e != nil {
			return nil, e
		}
		v.Nodes = append(v.Nodes, Node{h, q.Control, base64.StdEncoding.EncodeToString(der)})
		c[i].PrivateKey = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: priv}))
		if i > 0 {
			c[i].PeerKey = token()
			c[0].Peers[i] = c[i].PeerKey
		}
	}
	for i := range c {
		c[i].Index = i
		c[i].Pool = q.Pool
		c[i].Network = v
		if err := c[i].Validate(); err != nil {
			return nil, err
		}
	}
	return c, nil
}

//go:embed install.sh
var installer string

func Bundle(q Setup) ([]byte, error) {
	list, e := Provision(q)
	if e != nil {
		return nil, e
	}
	var buffer bytes.Buffer
	z := zip.NewWriter(&buffer)
	add := func(name string, v any) error {
		b, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			return e
		}
		w, e := z.Create(name)
		if e != nil {
			return e
		}
		_, e = w.Write(b)
		return e
	}
	if e = add("organization.rcorg", list[0].Network); e != nil {
		return nil, e
	}
	for i, n := range list {
		path := fmt.Sprintf("server-%d/", i+1)
		if e = add(path+"node.json", n); e != nil {
			return nil, e
		}
		w, e := z.Create(path + "install.sh")
		if e != nil {
			return nil, e
		}
		if _, e = w.Write([]byte(strings.ReplaceAll(installer, "CONTROL_PORT", fmt.Sprint(q.Control)))); e != nil {
			return nil, e
		}
	}
	if e = z.Close(); e != nil {
		return nil, e
	}
	return buffer.Bytes(), nil
}
