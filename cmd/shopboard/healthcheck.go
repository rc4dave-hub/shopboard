package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

func runHealthcheck() int {
	urls := healthcheckURLs(os.Getenv("SHOPBOARD_ADDR"))
	client := &http.Client{Timeout: 4 * time.Second}
	var last error
	for _, target := range urls {
		if err := probeHealth(client, target); err != nil {
			last = err
			continue
		}
		return 0
	}
	if last == nil {
		last = fmt.Errorf("no address to check")
	}
	fmt.Fprintf(os.Stderr, "healthcheck: %v\n", last)
	return 1
}

// healthcheckURLs turns SHOPBOARD_ADDR into HTTP probes. A wildcard listen
// address is checked on both IPv4 and IPv6 loopback, because a health check
// that only tries one of them fails when that stack is not bound.
func healthcheckURLs(addr string) []string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		addr = ":3001"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return []string{"http://127.0.0.1:3001/api/health"}
	}
	hosts := []string{host}
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		hosts = []string{"127.0.0.1", "::1"}
	}
	urls := make([]string, 0, len(hosts))
	for _, h := range hosts {
		urls = append(urls, "http://"+net.JoinHostPort(h, port)+"/api/health")
	}
	return urls
}

func probeHealth(client *http.Client, target string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned %d", target, resp.StatusCode)
	}
	compact := strings.ReplaceAll(string(body), " ", "")
	if !strings.Contains(compact, `"ok":true`) {
		return fmt.Errorf("%s returned %q", target, body)
	}
	return nil
}
