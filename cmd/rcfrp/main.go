// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	rcfrp "github.com/RulerCor/RCFRP"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fatedier/frp/client"
	"github.com/fatedier/frp/pkg/config"
	"github.com/fatedier/frp/pkg/config/source"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/fatedier/frp/pkg/msg"
	"github.com/fatedier/frp/pkg/policy/security"
)

type edge struct {
	org     string
	host    string
	port    int
	up      func() bool
	bytes   atomic.Int64
	active  atomic.Int64
	rate    float64
	pending []time.Time
}
type router struct {
	ctx         context.Context
	generating  atomic.Bool
	book        *library
	path, nonce string
	mu          sync.Mutex
	nodes       []*edge
	target      string
	transfer    bool
	slots       chan struct{}
}

func (r *router) choose(current *edge) *edge {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.chooseLocked(current, nil)
}

func (r *router) chooseLocked(current *edge, keys []string) *edge {
	now := time.Now()
	best, score := current, 1e12
	for _, n := range r.nodes {
		if (keys != nil && !slices.Contains(keys, n.key())) || !n.up() {
			continue
		}
		for len(n.pending) > 0 && now.After(n.pending[0]) {
			n.pending = n.pending[1:]
		}
		// Equivalent Mbps. Reserve a slot while a transferred client reconnects.
		cost := n.rate + 3*float64(n.active.Load()+int64(len(n.pending)))
		if n == current {
			cost -= 1
		}
		if cost < score {
			best, score = n, cost
		}
	}
	if best != current {
		if len(best.pending) < 1024 {
			best.pending = append(best.pending, now.Add(5*time.Second))
		}
	} else {
		current.active.Add(1)
	}
	return best
}
func (r *router) sample(elapsed float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, n := range r.nodes {
		n.rate = .65*n.rate + .35*float64(n.bytes.Swap(0))*8/1e6/elapsed
	}
}

//go:embed status.html
var dashboard string

func (r *router) status(w http.ResponseWriter, q *http.Request) {
	if q.Host != "127.0.0.1:17890" && q.Host != "localhost:17890" {
		http.Error(w, "local only", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	if q.Method == "POST" && (q.URL.Path == "/join" || q.URL.Path == "/generate") {
		r.networkAPI(w, q)
		return
	}
	if q.Method == "POST" && q.URL.Path == "/change" {
		r.mutate(w, q)
		return
	}
	if q.Method != "GET" {
		http.Error(w, "GET only", 405)
		return
	}
	if q.URL.Path == "/" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, dashboard)
		return
	}
	if q.URL.Path != "/status" {
		http.NotFound(w, q)
		return
	}
	r.mu.Lock()
	data := make([]map[string]any, 0, len(r.nodes))
	for _, n := range r.nodes {
		data = append(data, map[string]any{"org": n.org, "edge": n.host, "port": n.port, "ready": n.up(), "sessions": n.active.Load(), "Mbps": n.rate})
	}
	b := r.book
	r.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	result := map[string]any{"version": rcfrp.Version, "nodes": data, "transfer": r.transfer, "target": r.target}
	if b != nil {
		result["nonce"] = r.nonce
		result["current"] = b.Current
		history := make([]revision, 0, len(b.History))
		for _, v := range b.History {
			if q.URL.Query().Get("full") != "1" {
				v.Items = nil
			}
			history = append(history, v)
		}
		result["history"] = history
		all := listening()
		var ports map[int]bool
		if all != nil {
			ports = map[int]bool{}
			for _, p := range b.Current.Items {
				ports[p.Port] = all[p.Port]
			}
		}
		result["ports"] = ports
		result["target"] = ""
		result["transfer"] = false
		for _, p := range b.Current.Items {
			if p.Enabled {
				result["target"] = p.target()
				result["transfer"] = p.Mode == "auto"
				break
			}
		}
	}
	json.NewEncoder(w).Encode(result)
}

type counter struct {
	io.Writer
	n *edge
}

func (c counter) Write(p []byte) (int, error) {
	k, e := c.Writer.Write(p)
	c.n.bytes.Add(int64(k))
	return k, e
}

func (r *router) serve(n *edge, c net.Conn) {
	defer c.Close()
	select {
	case r.slots <- struct{}{}:
		defer func() { <-r.slots }()
	default:
		return
	}
	r.mu.Lock()
	p, allowed := r.route(n)
	snapshot := r.book
	target, auto := r.target, r.transfer
	if r.book != nil {
		target = p.target()
		auto = p.Mode == "auto"
	}
	r.mu.Unlock()
	if !allowed {
		return
	}
	if p.Mode == "tcp" {
		n.active.Add(1)
		defer n.active.Add(-1)
		backend, e := net.DialTimeout("tcp", target, 3*time.Second)
		if e != nil {
			return
		}
		defer backend.Close()
		done := make(chan struct{})
		go func() { io.Copy(backend, c); backend.(*net.TCPConn).CloseWrite(); close(done) }()
		io.Copy(counter{c, n}, backend)
		c.Close()
		<-done
		return
	}
	c.SetDeadline(time.Now().Add(10 * time.Second))
	raw, version, state, err := handshake(c)
	if err != nil {
		return
	}
	if state == 2 && auto && version >= 766 && version <= 774 {
		r.mu.Lock()
		if snapshot != r.book {
			r.mu.Unlock()
			return
		}
		dst := r.chooseLocked(n, p.Edges)
		r.mu.Unlock()
		if dst != n {
			if err := redirect(c, version, dst); err != nil {
				log.Print("transfer: ", err)
			}
			return
		}
	} else if state != 1 {
		r.mu.Lock()
		if state == 3 && len(n.pending) > 0 {
			n.pending = n.pending[1:]
		}
		n.active.Add(1)
		r.mu.Unlock()
	}
	if state != 1 {
		defer n.active.Add(-1)
	}
	backend, err := net.DialTimeout("tcp", target, 3*time.Second)
	if err != nil {
		return
	}
	defer backend.Close()
	if state != 1 {
		c.SetDeadline(time.Time{})
	} else {
		backend.SetDeadline(time.Now().Add(10 * time.Second))
	}
	if _, err = backend.Write(raw); err != nil {
		return
	}
	done := make(chan struct{})
	go func() { io.Copy(backend, idleReader{c}); backend.Close(); close(done) }()
	io.Copy(counter{c, n}, backend)
	c.Close()
	<-done
}

type idleReader struct{ net.Conn }

func (c idleReader) Read(p []byte) (int, error) {
	c.SetReadDeadline(time.Now().Add(2 * time.Minute))
	return c.Conn.Read(p)
}
func (r *router) connect(path string) (*client.Service, error) {
	cfg, err := config.LoadClientConfigResult(path, true)
	if err != nil {
		return nil, err
	}
	cfg.Common.Transport.ProxyURL = ""
	if len(cfg.Proxies) != 1 || len(cfg.Visitors) != 0 {
		return nil, fmt.Errorf("one TCP proxy required")
	}
	p, ok := cfg.Proxies[0].(*v1.TCPProxyConfig)
	if !ok || p.RemotePort < 1 || p.RemotePort > 65535 || net.ParseIP(cfg.Common.ServerAddr) == nil {
		return nil, fmt.Errorf("invalid node %s", path)
	}
	src := source.NewConfigSource()
	if err = src.ReplaceAll(cfg.Proxies, nil); err != nil {
		return nil, err
	}
	n := &edge{host: cfg.Common.ServerAddr, port: p.RemotePort}
	if org, e := os.ReadFile(filepath.Join(filepath.Dir(path), "name.txt")); e == nil {
		n.org = string(org)
	}
	svc, err := client.NewService(client.ServiceOptions{Common: cfg.Common, ConfigSourceAggregator: source.NewAggregator(src), UnsafeFeatures: security.NewUnsafeFeatures(nil), HandleWorkConnCb: func(_ *v1.ProxyBaseConfig, c net.Conn, _ *msg.StartWorkConn) bool { r.serve(n, c); return false }})
	if err != nil {
		return nil, err
	}
	n.up = func() bool {
		v, ok := svc.StatusExporter().GetProxyStatus(p.Name)
		return ok && v != nil && v.Phase == "running"
	}
	r.nodes = append(r.nodes, n)
	return svc, nil
}
func main() {
	open := flag.Bool("open", false, "open the management console on Windows")
	initHosts := flag.String("init", "", "create private configs for comma-separated IPv4 addresses")
	version := flag.Bool("version", false, "version")
	org := flag.String("org", "RCFRP", "organization")
	control := flag.Int("control", 17443, "relay control port")
	public := flag.Int("public", 25565, "relay TCP port")
	flag.Parse()
	if *version {
		fmt.Println(rcfrp.Version)
		return
	}
	if *initHosts != "" {
		if err := createNetwork(".", *org, *initHosts, *control, *public); err != nil {
			log.Fatal(err)
		}
		return
	}
	files, _ := filepath.Glob("edge-*.toml")
	paired, _ := filepath.Glob("networks/org-*/edge-*.toml")
	files = append(files, paired...)
	r := router{slots: make(chan struct{}, 256)}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	r.ctx = ctx
	var services []*client.Service
	for _, f := range files {
		s, e := r.connect(f)
		if e != nil {
			log.Fatal(e)
		}
		services = append(services, s)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:17890")
	if err != nil {
		if *open {
			openPanel()
		}
		log.Fatal(err)
	}
	if err = r.openLibrary("rcfrp-library.json", nil); err != nil {
		log.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(r.status), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 15 * time.Second, MaxHeaderBytes: 16384}
	go srv.Serve(ln)
	if *open {
		go openPanel()
	}
	defer srv.Close()
	for _, s := range services {
		go func() {
			if e := s.Run(ctx); e != nil {
				log.Print(e)
			}
		}()
	}
	log.Print("Live status http://127.0.0.1:17890/")
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			r.sample(now.Sub(last).Seconds())
			last = now
		}
	}
}
