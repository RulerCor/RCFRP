// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/RulerCor/RCFRP/internal/update"
)

// A coordinated listener has a distinct identity. The public certificate
// travels in the access file. No client grant or private key ever goes there.
const routeName = "route.rcfrp.invalid"
const routeProtocol = "rcfrp-route/1"

type routeIdentity struct {
	conf   *tls.Config
	public string
}

func routeLeaf(encoded string) (*x509.Certificate, error) {
	if len(encoded) > 4096 || encoded == "" {
		return nil, errors.New("均衡访问缺少发布端证书")
	}
	der, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errors.New("均衡访问的发布端证书格式有误")
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil || cert.IsCA || cert.PublicKeyAlgorithm != x509.Ed25519 ||
		cert.VerifyHostname(routeName) != nil || !bytes.Equal(cert.RawIssuer, cert.RawSubject) ||
		cert.CheckSignature(cert.SignatureAlgorithm, cert.RawTBSCertificate, cert.Signature) != nil {
		return nil, errors.New("无效的发布端身份证书")
	}
	return cert, nil
}

func visitorConfig(encoded string) (*tls.Config, error) {
	leaf, err := routeLeaf(encoded)
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		ServerName: routeName, RootCAs: roots, NextProtos: []string{routeProtocol},
		VerifyConnection: func(s tls.ConnectionState) error {
			if s.NegotiatedProtocol != routeProtocol || len(s.PeerCertificates) != 1 || !leaf.Equal(s.PeerCertificates[0]) {
				return errors.New("入口身份已变化，请核对最新的访问文件")
			}
			return nil
		},
	}, nil
}

func makeIdentity() ([]byte, error) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	template := &x509.Certificate{DNSNames: []string{routeName}, NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(5, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	cert, err := x509.CreateCertificate(rand.Reader, template, template, public, private)
	if err != nil {
		return nil, err
	}
	key, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return nil, err
	}
	raw := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert})
	return append(raw, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})...), nil
}

func (r *router) identityPath(id string) string {
	return filepath.Join(filepath.Dir(r.path), ".rcfrp-certificates", "routes", fmt.Sprintf("%x.pem", sha256.Sum256([]byte(id))))
}

func (r *router) loadIdentity(id string) (*routeIdentity, error) {
	path := r.identityPath(id)
	raw, e := update.Read(path, 16<<10)
	if errors.Is(e, os.ErrNotExist) {
		if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			return nil, e
		}
		raw, e = makeIdentity()
		if e == nil {
			e = update.Put(path, raw, 0600)
		}
	}
	if e != nil {
		return nil, e
	}
	pair, e := tls.X509KeyPair(raw, raw)
	if e != nil || len(pair.Certificate) != 1 {
		return nil, errors.New("均衡隧道的本机证书或私钥无法读取")
	}
	encoded := base64.StdEncoding.EncodeToString(pair.Certificate[0])
	leaf, e := routeLeaf(encoded)
	if e != nil {
		return nil, e
	}
	if time.Now().After(leaf.NotAfter) || time.Now().Before(leaf.NotBefore) {
		return nil, errors.New("均衡隧道证书已过期或时钟异常")
	}
	return &routeIdentity{public: encoded, conf: &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{pair}, NextProtos: []string{routeProtocol}, SessionTicketsDisabled: true}}, nil
}

// Keep only active identities in memory. Archiving a tunnel keeps its key
// on this machine, so old access files work again when the route is resumed.
func (r *router) identities(items []profile, strict bool) (map[string]*routeIdentity, error) {
	keys := map[string]*routeIdentity{}
	for _, p := range items {
		if p.Mode != "balanced" || !p.Enabled {
			continue
		}
		k := r.routeKeys[p.ID]
		if k == nil {
			var e error
			k, e = r.loadIdentity(p.ID)
			if e != nil {
				if strict && !r.identityBroken(p.ID) {
					return nil, fmt.Errorf("隧道「%s」无法加载本机身份，请检查证书目录和系统时间", p.Name)
				}
				continue
			}
		}
		keys[p.ID] = k
	}
	return keys, nil
}

// A broken, previously active route must not prevent the user from editing
// or disabling unrelated tunnels. It remains offline until its key is fixed.
func (r *router) identityBroken(id string) bool {
	if r.book == nil || r.routeKeys[id] != nil {
		return false
	}
	for _, p := range r.book.Current.Items {
		if p.ID == id && p.Mode == "balanced" && p.Enabled {
			return true
		}
	}
	return false
}
