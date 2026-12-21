// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	rcfrp "github.com/RulerCor/RCFRP"
	"github.com/RulerCor/RCFRP/internal/cluster"
	"github.com/RulerCor/RCFRP/internal/update"
	"github.com/fatedier/frp/client"
)

type edge struct {
	managed        *managedSlot
	info           observations
	relay          *relay
	udp            atomic.Pointer[udpBinding]
	group          string
	org            string
	host           string
	port           int
	up             func() bool
	bytes          atomic.Int64
	received       atomic.Int64
	udpReceived    atomic.Int64
	receiveRate    float64
	udpReceiveRate float64
	active         atomic.Int64
	udpActive      atomic.Int64
	udpBytes       atomic.Int64
	udpRate        float64
	rate           float64
	pending        []time.Time
}
type router struct {
	org               *orgSession
	accountError      string
	accountBusy       atomic.Bool
	started           time.Time
	uiVisible, uiBusy atomic.Bool
	shell             nativeShell
	stop              context.CancelFunc
	events            []activityEvent
	routeKeys         map[string]*routeIdentity
	reservations      map[routeTicket]routeReservation
	archives          []archivedNetwork
	access            map[string]*access
	certs             certificateStore
	updates           *updater
	boot              string
	ctx               context.Context
	draining          bool
	changing          bool
	lastBusy          time.Time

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
	for _, a := range r.access {
		a.sample(elapsed)
	}
	for _, n := range r.nodes {
		r.observe(n)
		n.receiveRate = .65*n.receiveRate + .35*float64(n.received.Swap(0))*8/1e6/elapsed
		n.udpReceiveRate = .65*n.udpReceiveRate + .35*float64(n.udpReceived.Swap(0))*8/1e6/elapsed
		n.udpRate = .65*n.udpRate + .35*float64(n.udpBytes.Swap(0))*8/1e6/elapsed
		n.rate = .65*n.rate + .35*float64(n.bytes.Swap(0))*8/1e6/elapsed
	}
}

func (r *router) status(w http.ResponseWriter, q *http.Request) {
	if q.Host != "127.0.0.1:17890" && q.Host != "localhost:17890" {
		http.Error(w, "local only", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	if q.Method == "POST" && q.URL.Path == "/organization" {
		r.orgAPI(w, q)
		return
	}
	if q.Method == "POST" && (q.URL.Path == "/join" || q.URL.Path == "/generate" || q.URL.Path == "/network") {
		r.networkAPI(w, q)
		return
	}
	if q.Method == "POST" && q.URL.Path == "/open-file" {
		r.openImport(w, q)
		return
	}
	if q.Method == "POST" && q.URL.Path == "/update" {
		r.updateAPI(w, q)
		return
	}
	if q.Method == "POST" && q.URL.Path == "/share" {
		r.shareAPI(w, q)
		return
	}
	if q.Method == "POST" && q.URL.Path == "/services" {
		r.services(w, q)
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
	if q.URL.Path != "/status" {
		http.NotFound(w, q)
		return
	}
	r.mu.Lock()
	data := make([]map[string]any, 0, len(r.nodes))
	for _, n := range r.nodes {
		tcp, phase := n.status("tcp")
		udp, udpPhase := n.status("udp")
		data = append(data, map[string]any{"player": playerAddress(n), "managed": n.managed != nil, "assigned": n.assignedTo(), "reserved": cluster.IsOwnerJava(n.assignedTo()), "phase": phase, "udpReady": udp, "udpPhase": udpPhase, "udpSessions": n.udpActive.Load(), "udpMbps": n.udpRate, "org": n.org, "group": n.group, "edge": n.host, "port": n.port, "ready": tcp, "sessions": n.active.Load(), "Mbps": n.rate, "receiveMbps": n.receiveRate, "udpReceiveMbps": n.udpReceiveRate})
	}
	b := r.book
	scope := r.scopeLocked()
	var visible revision
	if b != nil {
		visible = r.currentLocked()
	}
	account := r.accountView()
	events := slices.Clone(r.events)
	archives := slices.Clone(r.archives)
	visits := map[string]accessView{}
	for id, a := range r.access {
		visits[id] = a.status()
	}
	identities := map[string]string{}
	if b != nil {
		for _, p := range b.Current.Items {
			if key := r.routeKeys[p.ID]; key != nil && visibleIn(p, scope) {
				identities[p.ID] = key.public
			}
		}
	}
	r.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	result := map[string]any{"product": "RCFRP", "version": rcfrp.Version, "nodes": data, "transfer": r.transfer, "target": r.target}
	if b != nil {
		result["account"] = account
		result["nonce"] = r.nonce
		result["desktop"] = map[string]bool{"visible": r.uiVisible.Load(), "editing": r.uiBusy.Load()}
		result["routeCertificates"] = identities
		result["events"] = events
		result["archives"] = archives
		result["access"] = visits
		if r.updates != nil {
			result["update"] = r.updates.status()
		}
		if r.boot != "" {
			result["boot"] = r.boot
		}
		result["current"] = visible
		result["certificates"] = r.certs.status(visible.Items)
		history := make([]revision, 0, len(b.History))
		for _, v := range b.History {
			v = visibleRevision(v, scope)
			if q.URL.Query().Get("full") != "1" {
				v.Items = nil
			}
			history = append(history, v)
		}
		result["history"] = history
		result["ports"] = localStates(visible.Items, "tcp", "")
		result["udpPorts"] = localStates(visible.Items, "udp", "")
		result["ports6"] = localStates(visible.Items, "tcp", "::1")
		result["udpPorts6"] = localStates(visible.Items, "udp", "::1")
		result["target"] = ""
		result["transfer"] = false
		for _, p := range visible.Items {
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
	total *atomic.Int64
}

func (c counter) Write(p []byte) (int, error) {
	k, e := c.Writer.Write(p)
	c.total.Add(int64(k))
	return k, e
}

func (r *router) serve(n *edge, c net.Conn) { r.stream(n, c, "", 0) }
func (r *router) acquire() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.draining {
		return false
	}
	select {
	case r.slots <- struct{}{}:
		return true
	default:
		return false
	}
}
func (r *router) release() {
	r.mu.Lock()
	<-r.slots
	r.lastBusy = time.Now()
	r.mu.Unlock()
}
func (r *router) stream(n *edge, c net.Conn, peer string, port int) {
	defer c.Close()
	if !r.acquire() {
		n.info.limited.Add(1)
		return
	}
	defer r.release()
	r.mu.Lock()
	p, allowed := r.route(n)
	snapshot := r.book
	identity := r.routeKeys[p.ID]
	target, auto := r.target, r.transfer
	if r.book != nil {
		target = p.target()
		auto = p.Mode == "auto"
	}
	r.mu.Unlock()
	if !allowed {
		return
	}
	if p.web() {
		n.active.Add(1)
		defer n.active.Add(-1)
		if p.Mode == "http" {
			r.serveWeb(n, c, peer, "")
		} else {
			r.serveTLS(n, c, peer, port)
		}
		return
	}
	if !p.permits(peer) {
		n.info.rejected.Add(1)
		return
	}
	if p.Mode == "balanced" {
		r.serveBalanced(n, c, p, snapshot, identity, peer, port)
		return
	}
	if p.Mode == "tcp" {
		n.active.Add(1)
		defer n.active.Add(-1)
		prefix, e := proxyPrefix(n, p, peer, port)
		if e != nil {
			return
		}
		forward(n, c, target, prefix)
		return
	}
	c.SetDeadline(time.Now().Add(10 * time.Second))
	raw, version, state, err := handshake(c)
	if err != nil {
		return
	}
	if state == 2 && auto && version >= 766 && version <= 775 {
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
		n.info.unreachable.Add(1)
		return
	}
	defer backend.Close()
	if state != 1 {
		c.SetDeadline(time.Time{})
	} else {
		backend.SetDeadline(time.Now().Add(10 * time.Second))
	}
	incoming := counter{backend, &n.received}
	if _, err = incoming.Write(raw); err != nil {
		return
	}
	done := make(chan struct{})
	go func() { io.Copy(incoming, idleReader{c}); backend.Close(); close(done) }()
	io.Copy(counter{c, &n.bytes}, backend)
	c.Close()
	<-done
}

type idleReader struct{ net.Conn }

func (c idleReader) Read(p []byte) (int, error) {
	c.SetReadDeadline(time.Now().Add(2 * time.Minute))
	return c.Conn.Read(p)
}
func main() {
	ctl := flag.String("ctl", "", "local command (status, history, services, change, join, network, share, generate, organization, update)")
	quit := flag.Bool("quit", false, "request a graceful exit in this workspace")
	helper := flag.Bool("apply-update", false, "internal upgrade helper")
	openFile := flag.String("open-file", "", "open an RCFRP connection or access file for review")
	background := flag.Bool("background", false, "start in the notification area")
	open := flag.Bool("open", false, "open the native desktop window on Windows")
	inspect := flag.String("validate-network", "", "validate an organization invitation or private network file offline")
	initHosts := flag.String("init", "", "create private configs for comma-separated IPv4 addresses")
	version := flag.Bool("version", false, "version")
	org := flag.String("org", "RCFRP", "organization")
	control := flag.Int("control", 17443, "relay control port")
	public := flag.Int("public", 20000, "first public relay port")
	more := flag.String("ports", "", "additional comma-separated public ports")
	settings := flag.Bool("minecraft-settings", false, "check server.properties without starting or interrupting tunnels (Windows)")
	flag.Parse()
	if *settings {
		minecraftSettings()
		return
	}
	if *quit {
		if _, e := localCommand("quit", []byte("{}")); e != nil {
			log.Print(e)
		}
		return
	}
	if *ctl != "" {
		if e := runCommand(*ctl); e != nil {
			log.Fatal(e)
		}
		return
	}
	if *helper {
		if err := applyUpdate(); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *version {
		fmt.Println(rcfrp.Version)
		return
	}
	if *inspect != "" {
		raw, e := readImport(*inspect)
		if e != nil {
			log.Fatal(e)
		}
		if strings.EqualFold(filepath.Ext(*inspect), ".rcorg") {
			var org cluster.Network
			if cluster.Decode(raw, &org) != nil || org.Validate() != nil {
				log.Fatal("invalid organization")
			}
			fmt.Printf("Valid RCFRP organization %s, %d relay(s)\n", org.ID(), len(org.Nodes))
			return
		}
		var b network
		if json.Unmarshal(raw, &b) != nil || !b.valid() {
			log.Fatal("invalid network")
		}
		fmt.Printf("Valid RCFRP network, %d relay(s)\n", len(b.Nodes))
		return
	}
	if *initHosts != "" {
		var extra []int
		if *more != "" {
			for _, v := range strings.Split(*more, ",") {
				port, err := strconv.Atoi(strings.TrimSpace(v))
				if err != nil {
					log.Fatal(err)
				}
				extra = append(extra, port)
			}
		}
		if err := createNetwork(".", *org, *initHosts, *control, *public, extra...); err != nil {
			log.Fatal(err)
		}
		return
	}
	ticket := ""
	if *openFile != "" {
		path, e := filepath.Abs(*openFile)
		if e == nil && runtime.GOOS == "windows" {
			var exe string
			exe, e = os.Executable()
			if e == nil {
				e = os.Chdir(filepath.Dir(exe))
			}
		}
		if e == nil {
			ticket, e = stageImport(path)
		}
		if e != nil {
			showError(e.Error())
			return
		}
		*open = true
	}
	cleanInbox()
	if runtime.GOOS == "windows" && !*background && os.Getenv("RCFRP_BOOT") == "" && os.Getenv("RCFRP_NO_TRAY") != "1" {
		*open = true
	}
	ln, err := net.Listen("tcp", "127.0.0.1:17890")
	if err != nil {
		if *open {
			body, _ := json.Marshal(map[string]string{"Ticket": ticket})
			if _, e := localCommand("activate", body); e != nil {
				if ticket != "" {
					os.Remove(filepath.Join(inbox, ticket))
				}
				showError("本机 17890 端口正在使用。如已运行旧客户端，请在方便中断连接时手动退出旧版，再打开 RCFRP。")
			}
		} else {
			log.Print(err)
		}
		return
	}
	defer ln.Close()
	files, _ := filepath.Glob("edge-*.toml")
	paired, _ := filepath.Glob("networks/org-*/edge-*.toml")
	files = append(files, paired...)
	r := router{started: time.Now(), slots: make(chan struct{}, 256)}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	r.ctx = ctx
	r.stop = cancel
	r.boot = os.Getenv("RCFRP_BOOT")
	os.Unsetenv("RCFRP_BOOT")
	if err := r.openLibrary("rcfrp-library.json", nil); err != nil {
		if *open {
			showError(err.Error())
			return
		}
		log.Fatal(err)
	}
	r.loadArchives()
	r.loadAccount()
	var services []*client.Service
	for _, f := range files {
		s, e := r.connect(f)
		if e != nil {
			if *open {
				showError("无法读取中继配置，请检查 " + f)
				return
			}
			log.Fatal(e)
		}
		services = append(services, s)
	}
	r.lastBusy = time.Now()
	r.reconcileAccess()
	defer r.closeAccess()
	r.updates = newUpdater(ctx, func(rel update.Release, b []byte, channel string, immediate bool) error {
		return r.handover(cancel, rel, b, channel, immediate)
	})
	r.updates.quiet = r.quiet
	if e := r.beginSession(); e != nil {
		if *open {
			showError("无法连接本机工作区，请检查目录写入权限")
			return
		}
		log.Fatal(e)
	}
	defer r.endSession()
	srv := &http.Server{Handler: http.HandlerFunc(r.localServer), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 15 * time.Second, MaxHeaderBytes: 16384}
	go srv.Serve(ln)
	go r.watchAccount(ctx)
	stopDesktop := r.desktop(cancel)
	defer stopDesktop()
	if *open {
		go r.present(ticket)
	}
	defer srv.Close()
	for _, s := range services {
		go func() {
			if e := s.Run(ctx); e != nil {
				log.Print(e)
			}
		}()
	}
	log.Print("RCFRP started. Use -ctl status in the same workspace.")
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			r.sample(now.Sub(last).Seconds())
			r.updates.tick(now)
			last = now
		}
	}
}
