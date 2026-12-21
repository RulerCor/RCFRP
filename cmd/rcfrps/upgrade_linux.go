// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"

	rcfrp "github.com/RulerCor/RCFRP"
	"github.com/RulerCor/RCFRP/internal/update"
)

func init() {
	var scheduled, apply, status bool
	var required string
	cmd := &cobra.Command{
		Use: "update", Short: "Check a signed release or update an installed systemd relay",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return updateLinux(cmd.Context(), scheduled, apply, status, required)
		},
	}
	cmd.Flags().BoolVar(&scheduled, "scheduled", false, "follow the administrator's installed update policy")
	cmd.Flags().BoolVar(&apply, "apply", false, "update after 90 idle seconds, then check health")
	cmd.Flags().BoolVar(&status, "status", false, "read this relay's local activity summary")
	cmd.Flags().StringVar(&required, "require", "", "require this exact signed release tag")
	cmd.MarkFlagsMutuallyExclusive("apply", "scheduled", "status")
	rootCmd.AddCommand(cmd)
}

type systemRelay struct {
	organization bool
	unit, dir    string
	port         int
}

func installed() (systemRelay, error) {
	var r systemRelay
	exe, e := os.Executable()
	if e != nil {
		return r, e
	}
	r.dir = filepath.Dir(exe)
	r.unit = filepath.Base(r.dir)
	prefix := "rcfrp-"
	config := "frps.toml"
	if strings.HasPrefix(r.unit, "rcfrp-org-") {
		prefix = "rcfrp-org-"
		config = "node.json"
		r.organization = true
	}
	r.port, e = strconv.Atoi(strings.TrimPrefix(r.unit, prefix))
	if e != nil || r.port < 1024 || r.port > 65535 || exe != fmt.Sprintf("/opt/%s%d/rcfrps", prefix, r.port) {
		return r, errors.New("run the installed /opt/rcfrp-PORT/rcfrps executable")
	}
	for _, path := range []string{"/opt", r.dir, exe, filepath.Join(r.dir, config), filepath.Join(r.dir, "update.json"), "/etc/systemd/system/" + r.unit + ".service"} {
		st, e := os.Lstat(path)
		if e != nil {
			return r, e
		}
		dir := path == "/opt" || path == r.dir
		if st.Sys().(*syscall.Stat_t).Uid != 0 || st.Mode().Perm()&0022 != 0 || dir && !st.IsDir() || !dir && !st.Mode().IsRegular() {
			return r, fmt.Errorf("unsafe installation ownership or permissions: %s", path)
		}
	}
	return r, nil
}
func runCommand(timeout time.Duration, dir, program string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = dir
	out, e := cmd.Output()
	if e != nil {
		return "", fmt.Errorf("%s failed: %w", filepath.Base(program), e)
	}
	return strings.TrimSpace(string(out)), nil
}
func (r systemRelay) snapshot() (relayStatus, error) {
	var s relayStatus
	conn, e := net.DialTimeout("unix", "/run/"+r.unit+"/activity.sock", 2*time.Second)
	if e != nil {
		return s, e
	}
	defer conn.Close()
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if e = json.NewDecoder(io.LimitReader(conn, 4096)).Decode(&s); e != nil {
		return s, e
	}
	pid, e := runCommand(5*time.Second, r.dir, "/usr/bin/systemctl", "show", "--property=MainPID", "--value", r.unit+".service")
	if e != nil || s.PID < 2 || pid != strconv.Itoa(s.PID) {
		return s, errors.New("relay status does not match the running systemd service")
	}
	return s, nil
}
func (r systemRelay) verify(candidate, version string) error {
	v, e := runCommand(10*time.Second, r.dir, candidate, "--version")
	if e != nil || v != version {
		return errors.New("candidate version mismatch")
	}
	if r.organization {
		_, e = runCommand(15*time.Second, r.dir, candidate, "organization", "verify", "-c", "node.json")
	} else {
		_, e = runCommand(15*time.Second, r.dir, candidate, "verify", "-c", "frps.toml")
	}
	return e
}
func (r systemRelay) restart(before relayStatus, version string) error {
	if _, e := runCommand(30*time.Second, r.dir, "/usr/bin/systemctl", "restart", r.unit+".service"); e != nil {
		return e
	}
	deadline := time.Now().Add(75 * time.Second)
	passes, prev := 0, 0
	for time.Now().Before(deadline) {
		time.Sleep(time.Second)
		s, e := r.snapshot()
		if e != nil || !s.restored(before, version) {
			passes = 0
			continue
		}
		if prev != s.PID {
			prev = s.PID
			passes = 0
		}
		passes++
		if passes >= 3 {
			return nil
		}
	}
	return errors.New("relay, clients or listeners did not recover")
}
func updateLinux(ctx context.Context, scheduled, apply, status bool, required string) error {
	r, installedErr := installed()
	if installedErr != nil && (scheduled || apply || status || required != "") {
		return installedErr
	}
	p := update.Default()
	if installedErr == nil {
		var e error
		p, e = update.LoadPolicy(filepath.Join(r.dir, "update.json"))
		if e != nil {
			return e
		}
	}
	if status {
		s, e := r.snapshot()
		if e != nil {
			return e
		}
		return json.NewEncoder(os.Stdout).Encode(s)
	}
	if scheduled && p.Mode == "fixed" {
		fmt.Println("Pinned version. Automatic checks disabled.")
		return nil
	}
	feed := update.Official()
	rel, e := feed.Check(ctx, p)
	if e != nil {
		return e
	}
	if required != "" && rel.Tag != required {
		return fmt.Errorf("signed tag %s differs from the rollout target", rel.Tag)
	}
	fmt.Printf("Installed v%s, signed release %s\n%s\n", rcfrp.Version, rel.Tag, rel.Notes)
	if !rel.Newer(rcfrp.Version) {
		if required != "" && rel.Version != rcfrp.Version {
			return errors.New("refusing downgrade")
		}
		if required != "" {
			s, err := r.snapshot()
			if err != nil {
				return err
			}
			if s.Version != rcfrp.Version {
				return errors.New("service version mismatch")
			}
		}
		return nil
	}
	if scheduled {
		apply = p.Mode == "auto" && p.Skip != rel.Version && p.DeferUntil <= time.Now().UnixMilli()
		if data, err := update.Read(filepath.Join(r.dir, "blocked-version"), 128); err == nil && string(data) == rel.Version {
			apply = false
		}
	}
	if !apply {
		return nil
	}
	if os.Geteuid() != 0 {
		return errors.New("installation requires the system administrator")
	}
	lock, e := os.Open(r.dir)
	if e != nil {
		return e
	}
	defer lock.Close()
	if e = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); e != nil {
		return errors.New("another relay update is running")
	}
	if same, err := os.Stat(filepath.Join(r.dir, "rcfrps")); err != nil {
		return err
	} else if self, err := os.Stat("/proc/self/exe"); err != nil || !os.SameFile(same, self) {
		return errors.New("the installed relay changed during this check")
	}
	s, e := r.snapshot()
	if e != nil {
		return e
	}
	if !s.idle() {
		if scheduled {
			fmt.Println("Active relay, deferred until the next check.")
			return nil
		}
		return errInUse
	}
	archive, e := feed.DownloadCached(ctx, rel, filepath.Join(r.dir, update.PartialFile), nil)
	if e != nil {
		return e
	}
	binary, e := rel.Extract(archive, "rcfrps")
	if e != nil {
		return e
	}
	target := installation{dir: r.dir, status: r.snapshot, verify: r.verify, restart: r.restart}
	if e = target.apply(rcfrp.Version, rel.Version, binary); e != nil {
		if !errors.Is(e, errInUse) {
			_ = update.Put(filepath.Join(r.dir, "blocked-version"), []byte(rel.Version), 0600)
		}
		return e
	}
	fmt.Printf("%s running %s, local health check passed\n", r.unit, rel.Tag)
	return nil
}
