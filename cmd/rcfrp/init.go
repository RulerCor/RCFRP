// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func provision(hosts string) error { return createNetwork(".", "RCFRP", hosts, 17443, 25565) }
func createNetwork(root, org, hosts string, control, public int, extra ...int) error {
	if !validPorts(control, public, extra) || !validName(org) {
		return fmt.Errorf("invalid name or ports")
	}
	bundle := network{Schema: 1, Name: org}
	ips := strings.Split(hosts, ",")
	if len(ips) > 64 || len(ips)*(1+len(extra)) > 128 {
		return fmt.Errorf("too many nodes")
	}
	for _, s := range ips {
		if ip := net.ParseIP(s); ip.To4() == nil || ip.String() != s || ip.IsMulticast() || ip.IsUnspecified() {
			return fmt.Errorf("invalid IPv4 %q", s)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "client"), 0700); err != nil {
		return err
	}
	for i, s := range ips {
		dir := fmt.Sprintf("server-%d", i+1)
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			return err
		}
		key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if e != nil {
			return e
		}
		serial, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
		if e != nil {
			return e
		}
		cert := &x509.Certificate{SerialNumber: serial, IPAddresses: []net.IP{net.ParseIP(s)}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(3, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
		der, e := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
		if e != nil {
			return e
		}
		priv, e := x509.MarshalECPrivateKey(key)
		if e != nil {
			return e
		}
		crt := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
		token := rand.Text() + rand.Text()
		shared := fmt.Sprintf("auth.token = %q\nauth.additionalScopes = [\"HeartBeats\",\"NewWorkConns\"]\ntransport.tcpMux = false\n", token)
		prefix := fmt.Sprintf("edge-%d", i+1)
		spec := nodeSpec{Host: s, Control: control, Public: public, Token: token, Certificate: string(crt), Ports: extra}
		bundle.Nodes = append(bundle.Nodes, spec)
		ports := []string{}
		for _, p := range spec.allPorts() {
			ports = append(ports, fmt.Sprintf("{ single = %d }", p))
		}
		files := map[string][]byte{
			dir + "/install.sh":         []byte(installScript),
			dir + "/tls.key":            pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: priv}),
			dir + "/tls.crt":            crt,
			"client/" + prefix + ".crt": crt,
			dir + "/frps.toml": []byte(shared + fmt.Sprintf(`bindPort = %d
allowPorts = [%s]
udpPacketSize = 65507
transport.tls.force = true
transport.tls.certFile = "tls.crt"
transport.tls.keyFile = "tls.key"
transport.heartbeatTimeout = 30
log.level = "warn"
`, control, strings.Join(ports, ", "))),
			"client/" + prefix + ".toml": []byte(agentConfig(spec, prefix+".crt")),
		}
		for path, data := range files {
			if e = os.WriteFile(filepath.Join(root, path), data, 0600); e != nil {
				return e
			}
		}
	}
	raw, e := json.Marshal(bundle)
	if e != nil {
		return e
	}
	return os.WriteFile(filepath.Join(root, "client.rcfrp"), raw, 0600)
}
func agentConfig(n nodeSpec, cert string) string {
	s := fmt.Sprintf(`auth.token = %q
auth.additionalScopes = ["HeartBeats","NewWorkConns"]
transport.tcpMux = false
transport.wireProtocol = "v2"
serverAddr = %q
serverPort = %d
loginFailExit = false
transport.tls.enable = true
transport.tls.trustedCaFile = %q
transport.poolCount = 5
transport.heartbeatInterval = 5
transport.heartbeatTimeout = 20
udpPacketSize = 65507
`, n.Token, n.Host, n.Control, cert)
	for _, p := range n.allPorts() {
		s += fmt.Sprintf(`[[proxies]]
name = "service-%d"
type = "tcp"
localIP = "127.0.0.1"
localPort = 1
remotePort = %d
`, p, p)
	}
	return s
}
