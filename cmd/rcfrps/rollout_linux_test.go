// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRolloutStopsOnFirstFailure(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "attempts")
	fake := `#!/bin/sh
set -e
echo "$*" >> "$ATTEMPTS"
case "$*" in
 *" edge-b "*"--apply"*) if [ "$FAIL_B" = 1 ]; then exit 1; fi ;;
esac
exit 0
`
	if e := os.WriteFile(filepath.Join(dir, "ssh"), []byte(fake), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("ATTEMPTS", log)
	for _, mode := range []string{"", "org-"} {
		for _, fail := range []string{"0", "1"} {
			t.Setenv("FAIL_B", fail)
			if e := os.WriteFile(log, nil, 0600); e != nil {
				t.Fatal(e)
			}
			args := []string{"../../scripts/rollout.sh"}
			if mode != "" {
				args = append(args, "--organization")
			}
			args = append(args, "v1.2.3", "17443", "edge-a", "edge-b", "edge-c")
			e := exec.Command("sh", args...).Run()
			if (e != nil) != (fail == "1") {
				t.Fatal(e)
			}
			b, e := os.ReadFile(log)
			if e != nil {
				t.Fatal(e)
			}
			lines := strings.Split(strings.TrimSpace(string(b)), "\n")
			expected := 6
			if fail == "1" {
				expected = 5
			}
			if len(lines) != expected {
				t.Fatal(lines)
			}
			for j, line := range lines {
				if !strings.Contains(line, "edge-"+string(rune('a'+j%3))+" sudo -n /opt/rcfrp-"+mode+"17443/rcfrps update --require v1.2.3") || strings.Contains(line, "--apply") != (j >= 3) {
					t.Fatal(line)
				}
			}
		}
	}
}
