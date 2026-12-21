// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"errors"
	"os"
	"strconv"
	"strings"
)

// Outside the ordinary ID alphabet and public allocation pool. A reservation
// belongs to the installation, not to the first computer that logs in.
const ownerJavaPrefix = "java."

func IsOwnerJava(id string) bool { return strings.HasPrefix(id, ownerJavaPrefix) }

// OwnerJava returns the same public identity on each device. It conveys no
// authority. The Hub still checks the authenticated numeric ID at every lease.
func (v Network) OwnerJava(owner int64, port int) Assignment {
	id := ownerJavaPrefix + hash(v.Scope(owner) + "/" + strconv.Itoa(port))[:32]
	return Assignment{ID: id, UserID: owner, Port: port, Protocol: "tcp", Device: "Hub"}
}

// VerifyOptions validates the Hub-only process settings without logging in,
// starting a listener, opening the database or changing the working directory.
func (c Config) VerifyOptions() (int, error) {
	if err := c.Validate(); err != nil || c.Index != 0 {
		return 0, err
	}
	ports, err := Ports(c.Pool, c.Network.Nodes[0].Port)
	if err != nil {
		return 0, err
	}
	tmp := Store{ports: ports, db: database{OwnerID: c.OwnerID}}
	if err := tmp.reserveJava(c.Network, os.Getenv("RCFRP_OWNER_JAVA_PORT"), c.OwnerJavaNodes); err != nil {
		return 0, err
	}
	s := Server{cfg: c}
	if err := s.configureProvider(); err != nil {
		return 0, err
	}
	if s.issuer != nil {
		s.issuer.Close()
	}
	if tmp.ownerJava != nil {
		return tmp.ownerJava.Port, nil
	}
	return 0, nil
}

func (s *Store) reserveJava(n Network, value string, mask uint64) error {
	if value == "" {
		return nil
	}
	port, err := strconv.Atoi(value)
	if err != nil || port < 1024 || port > 65535 || port == 17890 || len(n.Nodes) < 2 {
		return errors.New("owner Java reservation requires multiple nodes and one unprivileged TCP port")
	}
	for _, node := range n.Nodes {
		if port == node.Port {
			return errors.New("owner Java port conflicts with a control port")
		}
	}
	for _, p := range s.ports {
		if port == p {
			return errors.New("owner Java port must be outside the regular pool")
		}
	}
	grant := n.OwnerJava(s.db.OwnerID, port)
	grant.NodeMask = mask
	s.ownerJava = &grant
	return nil
}

// This is configuration, not a device record. Removing the setting or
// returning to a previous build leaves a readable, unchanged account database.
func (s *Store) reservedFor(u User) *Assignment {
	if s.ownerJava == nil || u.ID != s.db.OwnerID || u.Role != Owner || !u.Entitled() {
		return nil
	}
	v := *s.ownerJava
	return &v
}
