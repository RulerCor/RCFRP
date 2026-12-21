// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func yes(t *testing.T, ok bool, what string) {
	t.Helper()
	if !ok {
		t.Fatal(what)
	}
}
func example(pool string) Setup {
	return Setup{Name: "Example", Hosts: "127.0.0.1,127.0.0.2", Pool: pool, ClientID: "OAuthFixtureApplication", OwnerID: 11, Control: 18443}
}
func TestOrganizationBundle(t *testing.T) {
	q := example("20000-24999,26000-30999")
	ports, e := Ports(q.Pool, q.Control)
	must(t, e)
	yes(t, len(ports) == 10000, "pool size")
	for _, bad := range []string{"", "100-500", "65536", "10010-10011,10011-11111", "18440-18445", "17890", "65000-5000"} {
		_, e := Ports(bad, q.Control)
		yes(t, e != nil, bad)
	}
	data, e := Bundle(q)
	must(t, e)
	z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	must(t, e)
	yes(t, len(z.File) == 5, "bundle contents")
	var configs []Config
	for _, f := range z.File {
		reader, e := f.Open()
		must(t, e)
		b, e := io.ReadAll(reader)
		reader.Close()
		must(t, e)
		switch filepath.Base(f.Name) {
		case "organization.rcorg":
			var n Network
			must(t, Decode(b, &n))
			must(t, n.Validate())
			yes(t, len(n.Nodes) == 2 && !bytes.Contains(b, []byte("PRIVATE")) && !bytes.Contains(b, []byte("PeerKey")), "public invitation")
		case "node.json":
			var cfg Config
			must(t, Decode(b, &cfg))
			must(t, cfg.Validate())
			configs = append(configs, cfg)
		case "install.sh":
			yes(t, bytes.Contains(b, []byte("port=18443")), "install script")
		default:
			t.Fatal("unexpected file")
		}
	}
	yes(t, configs[0].Peers[1] == configs[1].PeerKey && configs[0].PrivateKey != configs[1].PrivateKey && configs[1].OwnerID == 0, "isolated node keys")
}
func start(t *testing.T) (*Server, *Client, int) {
	t.Helper()
	return startWithApp(t, "OAuthFixtureApplication")
}
func startWithApp(t *testing.T, id string) (*Server, *Client, int) {
	t.Helper()
	return startWithIssuer(t, id, nil)
}
func startWithIssuer(t *testing.T, id string, issuer *Network) (*Server, *Client, int) {
	t.Helper()
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	must(t, e)
	p, e := net.Listen("tcp4", "127.0.0.1:0")
	must(t, e)
	port := p.Addr().(*net.TCPAddr).Port
	q := example(fmt.Sprint(port))
	q.ClientID = id
	q.Issuer = issuer
	q.Control = l.Addr().(*net.TCPAddr).Port
	p.Close()
	list, e := Provision(q)
	must(t, e)
	var primary *Server
	for i, v := range list {
		ln := l
		if i != 0 {
			ln, e = net.Listen("tcp4", v.Network.Nodes[i].Address())
			must(t, e)
		}
		server, e := NewServer(v, t.TempDir())
		must(t, e)
		if i == 0 {
			primary = server
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- server.Run(ctx, ln) }()
		t.Cleanup(func() {
			cancel()
			select {
			case err := <-done:
				must(t, err)
			case <-time.After(10 * time.Second):
				t.Error("shutdown timed out")
			}
		})
	}
	c, e := NewClient(list[0].Network)
	must(t, e)
	t.Cleanup(c.Close)
	return primary, c, port
}
func TestOAuthIdentityAndRoles(t *testing.T) {
	s, c, port := start(t)
	fake := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("scope") != "" || r.FormValue("client_secret") != "" || r.URL.Path != "/user" && r.FormValue("client_id") != "OAuthFixtureApplication" {
			http.Error(w, "scope or id", 400)
			return
		}
		switch r.URL.Path {
		case "/login/device/code":
			fmt.Fprint(w, `{"device_code":"private-device-code","user_code":"ABCD-EFGH","expires_in":300,"interval":1,"verification_uri":"https://github.com/login/device"}`)
		case "/login/oauth/access_token":
			if r.FormValue("device_code") != "private-device-code" || r.FormValue("grant_type") != "urn:ietf:params:oauth:grant-type:device_code" {
				http.Error(w, "wrong grant", 400)
				return
			}
			fmt.Fprint(w, `{"access_token":"github-private","scope":""}`)
		case "/user":
			if r.Header.Get("Authorization") != "Bearer github-private" {
				http.Error(w, "unauthorized", 401)
				return
			}
			fmt.Fprint(w, `{"id":11,"login":"Host"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()
	s.devices.github = provider{"OAuthFixtureApplication", fake.URL, fake.URL, fake.Client()}
	ctx := t.Context()
	out, e := c.Begin(ctx)
	must(t, e)
	active, links, idle := s.Activity()
	yes(t, active == 1 && links == 0 && idle >= 0, "pending login must block automatic installation")
	first, e := c.Poll(ctx, out.Handle)
	must(t, e)
	yes(t, first.Pending && out.Code == "ABCD-EFGH", "poll pacing")
	time.Sleep(1050 * time.Millisecond)
	signed, e := c.Poll(ctx, out.Handle)
	must(t, e)
	yes(t, signed.User.ID == 11 && signed.User.Role == Owner && signed.Session != "" && signed.Session != "github-private", "authenticated identity")
	active, links, _ = s.Activity()
	yes(t, active == 0 && links == 0, "completed login must leave the update queue")
	_, e = c.Poll(ctx, out.Handle)
	yes(t, e != nil, "single-use login")
	_, e = c.Members(ctx, "")
	yes(t, e != nil, "no anonymous membership")
	a, e := s.hub.login(22, "Host")
	must(t, e)
	b, e := s.hub.login(33, "Second")
	must(t, e)
	yes(t, a.User.Role != Owner && !a.User.Approved, "display names carry no rights")
	_, e = c.Members(ctx, a.Session)
	yes(t, e != nil, "member admin denial")
	me, e := c.Account(ctx, a.Session)
	must(t, e)
	sync := Sync{Device: token(), Revision: me.Revision, Tunnels: []Bind{{ID: token(), Protocol: "tcp", Port: port}}}
	_, e = c.Sync(ctx, a.Session, sync)
	yes(t, e != nil, "pending publication denied")
	change := func(session string, cmd Change, ok bool) {
		v, e := c.Account(ctx, session)
		must(t, e)
		cmd.Revision = v.Revision
		e = c.Change(ctx, session, cmd)
		if (e == nil) != ok {
			t.Fatalf("%+v unexpected outcome %v", cmd, e)
		}
	}
	change(signed.Session, Change{Action: "approve", Target: 22}, true)
	change(signed.Session, Change{Action: "role", Target: 22, Role: Admin}, true)
	change(a.Session, Change{Action: "role", Target: 33, Role: Admin}, false)
	change(a.Session, Change{Action: "approve", Target: 33}, true)
	change(a.Session, Change{Action: "plan", Target: 33, Plan: VIP}, true)
	change(a.Session, Change{Action: "plan", Target: 22, Plan: VIP}, false)
	change(a.Session, Change{Action: "disable", Target: 11, Enabled: true}, false)
	change(a.Session, Change{Action: "limits", Plan: Owner}, false)
	change(signed.Session, Change{Action: "limits", Plan: Owner, Limits: Limits{75, 3, 800}}, true)
	change(signed.Session, Change{Action: "onboarding", Enabled: true}, true)
	m, e := c.Account(ctx, b.Session)
	must(t, e)
	yes(t, m.Limits == (Limits{25, 2, 500}) && m.User.Approved, "VIP grant")
	v, e := c.Members(ctx, a.Session)
	must(t, e)
	yes(t, v.Plans.Owner.Mbps == 75 && len(v.Users) == 3 && len(v.Audit) > 0, "owner limit and audit")
	change(a.Session, Change{Action: "disable", Target: 33, Enabled: true}, true)
	_, e = c.Account(ctx, b.Session)
	yes(t, e != nil, "suspended token")
	again, e := s.hub.login(11, "Changed")
	must(t, e)
	yes(t, again.User.Role == Owner, "rename retains role")
	stored, e := os.ReadFile(s.hub.path)
	must(t, e)
	for _, value := range []string{"github-private", "private-device-code", signed.Session, out.Handle} {
		yes(t, !bytes.Contains(stored, []byte(value)), "secrets not in database")
	}
	must(t, c.Logout(ctx, signed.Session))
	_, e = c.Account(ctx, signed.Session)
	yes(t, e != nil, "logout")
}
func TestQuotasAcrossNodesAndDevices(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "organization.json")
	ports := []int{23400, 23401, 23402}
	s, e := Open(path, 11, ports, 2)
	must(t, e)
	now := time.Now()
	s.clock = func() time.Time { return now }
	a, e := s.login(11, "Host")
	must(t, e)
	owner := hash(a.Session)
	must(t, s.change(owner, Change{Action: "onboarding", Enabled: true, Revision: s.db.Revision}))
	u, e := s.login(44, "User")
	must(t, e)
	user := hash(u.Session)
	device := token()
	b := Bind{ID: token(), Protocol: "tcp", Port: 23400, NodeMask: 1}
	v, e := s.reconcile(user, Sync{device, s.db.Revision, []Bind{b}})
	must(t, e)
	yes(t, v.Limits == (Limits{10, 1, 100}) && v.Next == 0, "ordinary default")
	_, e = s.reconcile(user, Sync{token(), s.db.Revision, []Bind{{ID: token(), Protocol: "udp", Port: 23401}}})
	yes(t, e != nil, "device count bypass")
	_, e = s.reconcile(owner, Sync{token(), s.db.Revision, []Bind{{ID: token(), Protocol: "tcp", Port: 23400}}})
	yes(t, e != nil, "cross-user collision")
	_, e = s.ticket(user, Ticket{b.ID, 1})
	yes(t, e != nil, "one-tunnel plan cannot publish to a second node")
	must(t, s.change(owner, Change{Action: "limits", Plan: VIP, Limits: Limits{10, 2, 100}, Revision: s.db.Revision}))
	must(t, s.change(owner, Change{Action: "plan", Plan: VIP, Target: 44, Revision: s.db.Revision}))
	b.NodeMask = 3
	_, e = s.reconcile(user, Sync{device, s.db.Revision, []Bind{b}})
	must(t, e)
	get := func(i int) allowance {
		ticket, e := s.ticket(user, Ticket{b.ID, i})
		must(t, e)
		_, e = s.claim(1-i, ticket.Key)
		yes(t, e != nil, "node scoped")
		lease, e := s.claim(i, ticket.Key)
		must(t, e)
		_, e = s.claim(i, ticket.Key)
		yes(t, e != nil, "replayed")
		return lease
	}
	l, r := get(0), get(1)
	a1, e := s.quota(0, credit{Lease: l.Lease, Need: block})
	must(t, e)
	a2, e := s.quota(1, credit{Lease: r.Lease, Need: block})
	must(t, e)
	yes(t, a1.DelayMS == 0 && a2.DelayMS >= 100, "single bucket across relays")
	_, e = s.quota(0, credit{Lease: l.Lease, Used: 1000, Close: true})
	must(t, e)
	_, e = s.quota(1, credit{Lease: r.Lease, Used: 2000, Close: true})
	must(t, e)
	acc, e := s.account(user)
	must(t, e)
	yes(t, acc.User.Used == 3000, "charge both nodes and refund unused credits")
	old, e := Open(path, 11, ports, 2)
	must(t, e)
	old.clock = s.clock
	acc, e = old.account(user)
	must(t, e)
	yes(t, acc.User.Used == 3000, "durable usage")
	_, e = Open(path, 44, ports, 2)
	yes(t, e != nil, "owner bound at install")
	l, r = get(0), get(1)
	m, e := s.loadMeter(44)
	must(t, e)
	m.debit = 100*GB - 73
	x, e := s.quota(0, credit{Lease: l.Lease, Need: block})
	must(t, e)
	yes(t, x.Bytes == 73, "no over-grant")
	_, e = s.quota(1, credit{Lease: r.Lease, Need: 1})
	yes(t, e == full, "enforced across nodes")
	must(t, s.change(owner, Change{Action: "disable", Target: 44, Enabled: true, Revision: s.db.Revision}))
	_, e = s.quota(0, credit{Lease: l.Lease, Used: 73})
	yes(t, e != nil, "revoke in flight")
	now = now.AddDate(0, 0, 32)
	m, e = s.loadMeter(44)
	must(t, e)
	yes(t, m.debit == 0, "UTC reset")
}
func TestManagedTransport(t *testing.T) {
	for _, proto := range []string{"tcp", "udp"} {
		t.Run(proto, func(t *testing.T) {
			s, c, port := start(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			a, e := s.hub.login(11, "Host")
			must(t, e)
			me, e := c.Account(ctx, a.Session)
			must(t, e)
			b := Bind{ID: token(), Protocol: proto, Port: port}
			_, e = c.Sync(ctx, a.Session, Sync{token(), me.Revision, []Bind{b}})
			must(t, e)
			up := make(chan int, 2)
			down := make(chan error, 2)
			var wg sync.WaitGroup
			for i := range 2 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					down <- c.Publish(ctx, a.Session, b, i, func(v bool) {
						if v {
							up <- i
						}
					}, func(conn net.Conn, peer netip.AddrPort) {
						if !peer.Addr().IsLoopback() {
							return
						}
						if proto == "tcp" {
							io.Copy(conn, conn)
							return
						}
						buf := make([]byte, maxPacket)
						for {
							n, e := ReadPacket(conn, buf)
							if e != nil || WritePacket(conn, buf[:n]) != nil {
								return
							}
						}
					})
				}()
			}
			for range 2 {
				select {
				case <-up:
				case e := <-down:
					t.Fatal(e)
				case <-time.After(6 * time.Second):
					t.Fatal("relay unavailable")
				}
			}
			for i := range 2 {
				conn, e := net.DialTimeout(proto, fmt.Sprintf("127.0.0.%d:%d", i+1, port), 3*time.Second)
				must(t, e)
				conn.SetDeadline(time.Now().Add(5 * time.Second))
				b := bytes.Repeat([]byte("01234"), 1000)
				_, e = conn.Write(b)
				must(t, e)
				received := make([]byte, len(b))
				_, e = io.ReadFull(conn, received)
				must(t, e)
				yes(t, bytes.Equal(received, b), "payload")
				conn.Close()
			}
			must(t, c.Logout(ctx, a.Session))
			for range 2 {
				select {
				case <-down:
				case <-time.After(9 * time.Second):
					t.Fatal("stale tunnel after revocation")
				}
			}
			wg.Wait()
			for i := 0; i < 100; i++ {
				s.hub.mu.Lock()
				view, e := s.hub.totals(a.User)
				s.hub.mu.Unlock()
				must(t, e)
				if view.Used == 20000 {
					return
				}
				time.Sleep(30 * time.Millisecond)
			}
			t.Fatal("incorrect byte charge")
		})
	}
}

// Exercise actual TCP through the allowed relays. All four connections and
// both directions share one initial token burst.
func TestAggregateSpeed(t *testing.T) {
	for _, tc := range []struct {
		plan string
		rate int
		size int
	}{{Standard, 10, 320 << 10}, {VIP, 25, 800 << 10}} {
		t.Run(tc.plan, func(t *testing.T) {
			s, c, port := start(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			a, e := s.hub.login(11, "Host")
			must(t, e)
			owner := hash(a.Session)
			must(t, s.hub.change(owner, Change{Action: "onboarding", Enabled: true, Revision: s.hub.db.Revision}))
			member, e := s.hub.login(42, "Member")
			must(t, e)
			if tc.plan == VIP {
				must(t, s.hub.change(owner, Change{Action: "plan", Plan: VIP, Target: 42, Revision: s.hub.db.Revision}))
			}
			status, e := c.Account(ctx, member.Session)
			must(t, e)
			paths := 1
			if tc.plan == VIP {
				paths = 2
			}
			b := Bind{ID: token(), Protocol: "tcp", Port: port, NodeMask: (1 << paths) - 1}
			_, e = c.Sync(ctx, member.Session, Sync{Device: token(), Revision: status.Revision, Tunnels: []Bind{b}})
			must(t, e)
			up := make(chan int, 2)
			down := make(chan error, 2)
			for i := range paths {
				go func() {
					down <- c.Publish(ctx, member.Session, b, i, func(ready bool) {
						if ready {
							up <- i
						}
					}, func(conn net.Conn, peer netip.AddrPort) { io.Copy(conn, conn) })
				}()
			}
			for range paths {
				select {
				case <-up:
				case e := <-down:
					t.Fatal(e)
				case <-time.After(8 * time.Second):
					t.Fatal("publish timeout")
				}
			}
			var conns []net.Conn
			for i := range 4 {
				conn, e := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.%d:%d", 1+i%paths, port), 3*time.Second)
				must(t, e)
				defer conn.Close()
				conns = append(conns, conn)
			}
			var jobs sync.WaitGroup
			start := time.Now()
			for i, conn := range conns {
				jobs.Go(func() {
					conn.SetDeadline(start.Add(15 * time.Second))
					body := bytes.Repeat([]byte{byte(i + 1)}, tc.size)
					actual := make([]byte, len(body))
					wrote := make(chan error, 1)
					go func() { _, e := conn.Write(body); wrote <- e }()
					_, e := io.ReadFull(conn, actual)
					if w := <-wrote; w != nil || e != nil || !bytes.Equal(actual, body) {
						t.Errorf("payload mismatch: read %v write %v", e, w)
					}
				})
			}
			jobs.Wait()
			elapsed := time.Since(start).Seconds()
			// A quiet TCP connection is still an active session. The primary
			// receives remote counts on the next heartbeat even between packets.
			deadline := time.Now().Add(6 * time.Second)
			for {
				active, links, idle := s.Activity()
				if active == 4 && links == paths && idle >= 0 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("coordinator activity: active=%d links=%d idle=%d", active, links, idle)
				}
				time.Sleep(25 * time.Millisecond)
			}
			total := int64(tc.size) * 2 * 4
			rate := float64(total) * 8 / 1e6 / elapsed
			t.Logf("%d relays, four connections together: %d bytes in %.3fs = %.2f Mbps (plan %d)", paths, total, elapsed, rate, tc.rate)
			if elapsed+0.021 < float64(total-block)*8/1e6/float64(tc.rate) {
				t.Fatal("aggregate bypassed bandwidth limit")
			}
			for _, conn := range conns {
				conn.Close()
			}
			cancel()
			for range paths {
				select {
				case <-down:
				case <-time.After(8 * time.Second):
					t.Fatal("shutdown timeout")
				}
			}
			for range 100 {
				v, e := c.Account(t.Context(), member.Session)
				must(t, e)
				if v.User.Used == total {
					return
				}
				time.Sleep(35 * time.Millisecond)
			}
			t.Fatal("wrong traffic total")
		})
	}
}

// Optional live check with a deployment's public OAuth application ID.
// The short-lived code and polling handle stay private to this test. No user
// interaction, GitHub access token, consent or repository access is needed.
func TestDeviceGrantEndpoint(t *testing.T) {
	id := os.Getenv("RCFRP_TEST_OAUTH_CLIENT_ID")
	if id == "" {
		t.Skip("set RCFRP_TEST_OAUTH_CLIENT_ID to check GitHub device flow")
	}
	_, c, _ := startWithApp(t, id)
	code, e := c.Begin(t.Context())
	must(t, e)
	if code.Seconds <= code.Interval || !codeFormat.MatchString(code.Code) {
		t.Fatal("invalid device challenge")
	}
	time.Sleep(time.Second*time.Duration(code.Interval) + time.Millisecond*150)
	poll, e := c.Poll(t.Context(), code.Handle)
	must(t, e)
	yes(t, poll.Pending && poll.Session == "", "unexpected authorization, no consent supplied")
	t.Log("GitHub device grant accepted, official verification URI checked, no scopes, no user token or session issued")
}

func TestReleaseOwnAndDowngrade(t *testing.T) {
	s, c, port := start(t)
	ctx := t.Context()
	a, e := s.hub.login(11, "Host")
	must(t, e)
	owner := hash(a.Session)
	must(t, s.hub.change(owner, Change{Action: "onboarding", Enabled: true, Revision: s.hub.db.Revision}))
	user, e := s.hub.login(12, "User")
	must(t, e)
	other, e := s.hub.login(13, "Other")
	must(t, e)
	b := Bind{ID: token(), Protocol: "tcp", Port: port}
	device := token()
	v, e := c.Sync(ctx, user.Session, Sync{Device: device, Revision: s.hub.db.Revision, Tunnels: []Bind{b}})
	must(t, e)
	q := Release{Revision: v.Revision, ID: b.ID}
	yes(t, c.Release(ctx, other.Session, q) != nil, "another user released an assignment")
	yes(t, c.Release(ctx, a.Session, q) != nil, "no cross-account self-service release")
	yes(t, c.Release(ctx, user.Session, Release{Revision: v.Revision - 1, ID: b.ID}) != nil, "stale release")
	must(t, c.Release(ctx, user.Session, q))
	v, e = c.Account(ctx, user.Session)
	must(t, e)
	yes(t, v.Next == port && len(v.Assigned) == 0, "slot remains occupied")
	s.hub.mu.Lock()
	s.hub.ports = []int{24001, 24002, 24003}
	s.hub.mu.Unlock()
	must(t, c.Change(ctx, a.Session, Change{Action: "limits", Plan: Standard, Revision: v.Revision, Limits: Limits{10, 3, 100}}))
	v, e = c.Account(ctx, user.Session)
	must(t, e)
	bindings := []Bind{{ID: token(), Protocol: "tcp", Port: 24001}, {ID: token(), Protocol: "tcp", Port: 24002}, {ID: token(), Protocol: "udp", Port: 24003}}
	v, e = c.Sync(ctx, user.Session, Sync{Device: device, Revision: v.Revision, Tunnels: bindings})
	must(t, e)
	must(t, c.Change(ctx, a.Session, Change{Action: "limits", Plan: Standard, Revision: v.Revision, Limits: Limits{10, 1, 100}}))
	v, e = c.Account(ctx, user.Session)
	must(t, e)
	_, e = c.Sync(ctx, user.Session, Sync{Device: device, Revision: v.Revision, Tunnels: []Bind{bindings[0], {ID: token(), Protocol: "tcp", Port: 24002}}})
	yes(t, e != nil, "new tunnel while over quota")
	v, e = c.Sync(ctx, user.Session, Sync{Device: device, Revision: v.Revision, Tunnels: bindings[:2]})
	must(t, e)
	v, e = c.Sync(ctx, user.Session, Sync{Device: device, Revision: v.Revision, Tunnels: bindings[:1]})
	must(t, e)
	yes(t, len(v.Assigned) == 1 && v.Next == 0, "gradual reduction failed")
}
