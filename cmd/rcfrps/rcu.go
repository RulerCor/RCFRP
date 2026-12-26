package main

import (
	"errors"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const required = "start this service using RCU CORE (https://github.com/RulerCor/RCU)"

func requireRCU() error {
	address := os.Getenv("RCU_LAUNCH_ADDRESS")
	token := os.Getenv("RCU_LAUNCH_TICKET")
	host, port, err := net.SplitHostPort(address)
	if err != nil || host != "127.0.0.1" || len(token) != 64 ||
		strings.Trim(token, "0123456789abcdef") != "" {
		return errors.New(required)
	}
	if number, err := strconv.ParseUint(port, 10, 16); err != nil || number == 0 {
		return errors.New(required)
	}
	req, err := http.NewRequest(http.MethodPost, "http://"+address+"/rcu-launch", nil)
	if err != nil {
		return errors.New(required)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{
		Timeout:       3 * time.Second,
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	response, err := client.Do(req)
	if err != nil {
		return errors.New(required)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		return errors.New(required)
	}
	return nil
}
