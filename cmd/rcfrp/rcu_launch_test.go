package main

import (
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
)

func allowTestRCULaunch(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	ticket := strings.Repeat("1", 64)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/rcu-launch" || r.Header.Get("Authorization") != "Bearer "+ticket {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	cmd.Env = append(cmd.Environ(), "RCU_LAUNCH_ADDRESS="+strings.TrimPrefix(server.URL, "http://"), "RCU_LAUNCH_TICKET="+ticket)
}
