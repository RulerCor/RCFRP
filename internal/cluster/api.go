// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"bytes"
	"context"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
)

// Distinguish a revoked/expired login from transient network failures, so
// cached resources cannot look like a session authorized by the controller.
var ErrSession = errors.New("登录会话已失效，请重新使用 GitHub 登录")

var ErrOffline = errors.New("无法连接组织，请检查网络、证书或主节点状态")

const prefix = "/rcfrp/1/"

type Client struct {
	network Network
	http    *http.Client
	address string
}

func NewClient(n Network) (*Client, error) {
	if e := n.Validate(); e != nil {
		return nil, e
	}
	v := n.Nodes[0]
	conf, e := v.TLS()
	if e != nil {
		return nil, e
	}
	dialer := &net.Dialer{Timeout: 4 * time.Second, KeepAlive: 15 * time.Second}
	c := &http.Client{Transport: &http.Transport{DialContext: dialer.DialContext, TLSClientConfig: conf,
		TLSHandshakeTimeout: 4 * time.Second, IdleConnTimeout: 45 * time.Second, MaxIdleConnsPerHost: 16, MaxResponseHeaderBytes: 16384},
		Timeout: 13 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Client{n, c, "https://" + v.Address() + prefix}, nil
}
func (c *Client) Close() { c.http.CloseIdleConnections() }
func (c *Client) call(ctx context.Context, secret, path string, in, out any) error {
	b, e := json.Marshal(in)
	if e != nil {
		return e
	}
	q, e := http.NewRequestWithContext(ctx, "POST", c.address+path, bytes.NewReader(b))
	if e != nil {
		return e
	}
	q.Header.Set("Content-Type", "application/json")
	if secret != "" {
		q.Header.Set("Authorization", "Bearer "+secret)
	}
	res, e := c.http.Do(q)
	if e != nil {
		return ErrOffline
	}
	defer res.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if e != nil {
		return errors.New("组织响应未完整接收")
	}
	if res.StatusCode == http.StatusUnauthorized {
		return ErrSession
	}
	if res.StatusCode != 200 {
		var v struct{ Error string }
		if json.Unmarshal(raw, &v) == nil && len(v.Error) > 0 && len(v.Error) < 512 {
			return errors.New(v.Error)
		}
		return fmt.Errorf("组织请求失败 (%d)", res.StatusCode)
	}
	if out == nil {
		return nil
	}
	if json.Unmarshal(raw, out) != nil {
		return errors.New("请检查客户端和组织版本是否兼容")
	}
	return nil
}
func (c *Client) Begin(ctx context.Context) (Code, error) {
	return c.begin(ctx, "login")
}
func (c *Client) begin(ctx context.Context, path string) (v Code, e error) {
	e = c.call(ctx, "", path, struct{}{}, &v)
	if e == nil && (!codeFormat.MatchString(v.Code) || !validID.MatchString(v.Handle) || v.Seconds < 1 || v.Seconds > 3600 || v.Interval < 1 || v.Interval > 60) {
		e = errors.New("GitHub 授权信息无效")
	}
	return
}
func (c *Client) Poll(ctx context.Context, k string) (v SignIn, e error) {
	e = c.call(ctx, k, "poll", struct{}{}, &v)
	return
}
func (c *Client) Logout(ctx context.Context, k string) error {
	return c.call(ctx, k, "logout", struct{}{}, nil)
}
func (c *Client) Account(ctx context.Context, k string) (v Status, e error) {
	return c.AccountDevice(ctx, k, "")
}
func (c *Client) AccountDevice(ctx context.Context, k, device string) (v Status, e error) {
	e = c.call(ctx, k, "account", struct {
		Device string `json:",omitempty"`
	}{device}, &v)
	return
}
func (c *Client) Sync(ctx context.Context, k string, in Sync) (v Status, e error) {
	e = c.call(ctx, k, "sync", in, &v)
	return
}
func (c *Client) Release(ctx context.Context, k string, in Release) error {
	return c.call(ctx, k, "release", in, nil)
}
func (c *Client) Members(ctx context.Context, k string) (v AdminView, e error) {
	e = c.call(ctx, k, "members", struct{}{}, &v)
	return
}
func (c *Client) Change(ctx context.Context, k string, in Change) error {
	return c.call(ctx, k, "manage", in, nil)
}

type Server struct {
	reportMu sync.Mutex
	reports  [64]measurement
	ack      atomic.Int64
	load     load
	cfg      Config
	hub      *Store
	upstream *Client
	devices  *devices
	identity *identities
	issuer   *Client
	gate     sync.Mutex
	limit    map[string]*rate.Limiter
	ctx      context.Context
	bind     string
	wg       sync.WaitGroup
	closing  bool
}

func NewServer(c Config, dir string) (*Server, error) {
	if e := c.Validate(); e != nil {
		return nil, e
	}
	s := &Server{cfg: c, limit: map[string]*rate.Limiter{}, ctx: context.Background(), bind: c.Network.Nodes[c.Index].ListenHost()}
	var e error
	s.load.touch()
	if c.Index == 0 {
		ports, _ := Ports(c.Pool, c.Network.Nodes[0].Port)
		s.hub, e = Open(filepath.Join(dir, "organization.json"), c.OwnerID, ports, len(c.Network.Nodes))
		if e == nil {
			e = s.hub.reserveJava(c.Network, os.Getenv("RCFRP_OWNER_JAVA_PORT"), c.OwnerJavaNodes)
		}
		if e == nil {
			e = s.configureIdentity(dir)
		}
		s.devices = newDevices(c.ClientID)
	} else {
		s.upstream, e = NewClient(c.Network)
	}
	if e != nil {
		return nil, e
	}
	return s, nil
}
func (s *Server) Run(ctx context.Context, ln net.Listener) error {
	pair, e := s.cfg.key()
	if e != nil {
		return e
	}
	ctx, cancel := context.WithCancel(ctx)
	s.ctx = ctx
	if s.upstream != nil {
		s.wg.Go(func() { s.heartbeat(ctx) })
	}
	srv := http.Server{Handler: s, ReadTimeout: 12 * time.Second, WriteTimeout: 18 * time.Second, ReadHeaderTimeout: 6 * time.Second,
		IdleTimeout: 50 * time.Second, MaxHeaderBytes: 16384, BaseContext: func(net.Listener) context.Context { return ctx }}
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				stop, finish := context.WithTimeout(context.Background(), 6*time.Second)
				defer finish()
				if srv.Shutdown(stop) != nil {
					srv.Close()
				}
				return
			case <-ticker.C:
				if s.hub != nil {
					if err := s.hub.flush(); err != nil {
						fmt.Fprintln(os.Stderr, "RCFRP usage checkpoint failed")
					}
				}
			}
		}
	}()
	e = srv.Serve(tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"}}))
	cancel()
	<-done
	s.gate.Lock()
	s.closing = true
	s.gate.Unlock()
	s.wg.Wait()
	if s.issuer != nil {
		s.issuer.Close()
	}
	if s.hub != nil {
		if err := s.hub.flush(); err != nil {
			return err
		}
	} else {
		s.upstream.Close()
	}
	if errors.Is(e, http.ErrServerClosed) {
		return nil
	}
	return e
}
func (s *Server) allow(addr string) bool {
	ip, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	s.gate.Lock()
	defer s.gate.Unlock()
	lim := s.limit[ip]
	if lim == nil {
		if len(s.limit) >= 16384 {
			for k, v := range s.limit {
				if v.Tokens() >= float64(v.Burst()) {
					delete(s.limit, k)
				}
			}
			if len(s.limit) >= 16384 {
				return false
			}
		}
		lim = rate.NewLimiter(rate.Every(10*time.Second), 6)
		s.limit[ip] = lim
	}
	return lim.Allow()
}
func authHeader(q *http.Request) string {
	k, ok := strings.CutPrefix(q.Header.Get("Authorization"), "Bearer ")
	if !ok || !validID.MatchString(k) {
		return ""
	}
	return k
}
func (s *Server) ServeHTTP(w http.ResponseWriter, q *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if q.TLS == nil || q.Method != "POST" || q.URL.RawQuery != "" || q.Header.Get("Origin") != "" || q.Header.Get("Sec-Fetch-Site") != "" || !strings.HasPrefix(q.URL.Path, prefix) {
		http.NotFound(w, q)
		return
	}
	action := strings.TrimPrefix(q.URL.Path, prefix)
	secret := authHeader(q)
	if action == "tunnel" && secret != "" {
		s.openLink(w, q, secret)
		return
	}
	if s.hub == nil || q.Header.Get("Content-Type") != "application/json" {
		http.NotFound(w, q)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	raw, err := io.ReadAll(http.MaxBytesReader(w, q.Body, 128<<10))
	if err != nil {
		http.Error(w, "request too large", 413)
		return
	}
	var out any
	if action == "login" || action == "github/login" {
		if s.issuer != nil {
			http.Error(w, "请通过统一 GitHub 登录服务验证身份", http.StatusForbidden)
			return
		}
		if !s.allow(q.RemoteAddr) {
			http.Error(w, "slow down", 429)
			return
		}
		out, err = s.devices.begin(q.Context(), action == "github/login")
	} else if secret == "" {
		err = denied
	} else {
		key := hash(secret)
		switch action {
		case "poll":
			if s.issuer == nil {
				out, err = s.devices.poll(q.Context(), secret, s.hub)
			} else {
				err = denied
			}
		case "github/poll":
			if s.issuer == nil {
				out, err = s.devices.exchange(q.Context(), secret, true, s.identity.issue)
			} else {
				err = denied
			}
		case "github/cancel":
			err = s.devices.cancelPersonal(secret)
		case "github/me":
			out, err = s.identity.me(key)
		case "github/logout":
			err = s.identity.logout(key)
		case "github/join":
			var in joinRequest
			if err = Decode(raw, &in); err == nil {
				if !fingerprint.MatchString(in.Fingerprint) || in.Device != "" && !validID.MatchString(in.Device) {
					err = denied
				} else if !s.allow(q.RemoteAddr) {
					http.Error(w, "slow down", 429)
					return
				} else {
					out, err = s.join(q.Context(), secret, in.Fingerprint, in.Device)
				}
			}
		case "github/grant", "github/redeem":
			var p party
			if err = Decode(raw, &p); err == nil {
				if !fingerprint.MatchString(p.Fingerprint) {
					err = denied
					break
				}
				switch action {
				case "github/grant":
					out, err = s.identity.grant(key, p.Fingerprint)
				case "github/redeem":
					out, err = s.identity.redeem(key, p.Fingerprint)
				}
			}
		case "account":
			var in struct{ Device string }
			if err = Decode(raw, &in); err == nil {
				out, err = s.hub.accountDevice(key, in.Device)
			}
		case "members":
			var v AdminView
			v, err = s.hub.admin(key)
			if err == nil {
				v.Relays = s.relayViews()
				out = v
			}
		case "logout":
			err = s.hub.logout(key)
		case "manage":
			var in Change
			if err = Decode(raw, &in); err == nil {
				err = s.hub.change(key, in)
			}
		case "sync":
			var in Sync
			if err = Decode(raw, &in); err == nil {
				out, err = s.hub.reconcile(key, in)
			}
		case "release":
			var in Release
			if err = Decode(raw, &in); err == nil {
				err = s.hub.releaseOwn(key, in)
			}
		case "ticket":
			var in Ticket
			if err = Decode(raw, &in); err == nil {
				out, err = s.hub.ticket(key, in)
			}
		default:
			kind, id, ok := strings.Cut(action, "/")
			i, e := strconv.Atoi(id)
			if !ok || (kind != "relay" && kind != "heartbeat") || e != nil || i <= 0 || i >= len(s.cfg.Network.Nodes) || subtle.ConstantTimeCompare([]byte(s.cfg.Peers[i]), []byte(secret)) != 1 {
				http.NotFound(w, q)
				return
			}
			if kind == "heartbeat" {
				err = s.receive(i, raw)
			} else {
				var in credit
				if err = Decode(raw, &in); err == nil {
					out, err = s.hub.quota(i, in)
				}
			}
		}
	}
	if err != nil {
		code := http.StatusForbidden
		if errors.Is(err, denied) {
			code = http.StatusUnauthorized
		}
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(map[string]string{"Error": err.Error()})
		return
	}
	switch action {
	case "manage", "sync", "logout", "login", "github/login", "github/poll", "github/join", "github/grant", "github/logout":
		s.load.touch()
	}
	if v, ok := out.(Status); ok {
		v.Relays = s.relayViews()
		if action == "account" && v.User.Entitled() {
			v.Network = &s.cfg.Network
		}
		out = v
	}
	json.NewEncoder(w).Encode(out)
}
func (s *Server) spend(ctx context.Context, q credit) (v allowance, e error) {
	if s.hub != nil {
		return s.hub.quota(0, q)
	}
	e = s.upstream.call(ctx, s.cfg.PeerKey, "relay/"+strconv.Itoa(s.cfg.Index), q, &v)
	return
}
