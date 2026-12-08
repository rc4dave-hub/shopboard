package main

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestHealthcheckURLs(t *testing.T) {
	cases := []struct {
		addr string
		want []string
	}{
		{"", []string{"http://127.0.0.1:3001/api/health", "http://[::1]:3001/api/health"}},
		{":3001", []string{"http://127.0.0.1:3001/api/health", "http://[::1]:3001/api/health"}},
		{"0.0.0.0:3001", []string{"http://127.0.0.1:3001/api/health", "http://[::1]:3001/api/health"}},
		{"[::]:3001", []string{"http://127.0.0.1:3001/api/health", "http://[::1]:3001/api/health"}},
		{"127.0.0.1:8080", []string{"http://127.0.0.1:8080/api/health"}},
		{"10.1.2.3:3001", []string{"http://10.1.2.3:3001/api/health"}},
	}
	for _, tc := range cases {
		got := healthcheckURLs(tc.addr)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("healthcheckURLs(%q) = %v, want %v", tc.addr, got, tc.want)
		}
	}
}

func TestProbeHealth(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{\"ok\": true}\n"))
	}))
	defer ok.Close()
	if err := probeHealth(ok.Client(), ok.URL); err != nil {
		t.Fatal(err)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer bad.Close()
	if err := probeHealth(bad.Client(), bad.URL); err == nil {
		t.Fatal("expected probe to reject a 500")
	}
}
