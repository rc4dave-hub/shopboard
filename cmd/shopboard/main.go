package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"shopboard/internal/server"
	"shopboard/internal/store"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "healthcheck":
			os.Exit(runHealthcheck())
		default:
			fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
			os.Exit(2)
		}
	}

	dataDir := os.Getenv("SHOPBOARD_DATA")
	if dataDir == "" {
		dataDir = "/data"
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "attachments"), 0o755); err != nil {
		slog.Error("cannot create data directory", "path", dataDir, "err", err)
		os.Exit(1)
	}
	opt := store.Options{}
	if sec := os.Getenv("SHOPBOARD_SECRET"); sec != "" {
		if len(sec) < 16 {
			slog.Warn("SHOPBOARD_SECRET is short; use a long random string")
		}
		opt.Secret = []byte(sec)
	}
	st, err := store.Open(dataDir, opt)
	if err != nil {
		slog.Error("cannot open database", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	if live, err := st.AllAttachmentIDs(); err == nil {
		server.SweepAttachments(filepath.Join(dataDir, "attachments"), live)
	}

	addr := os.Getenv("SHOPBOARD_ADDR")
	if addr == "" {
		addr = ":3001"
	}
	maxUpload := int64(25) << 20
	if v := os.Getenv("SHOPBOARD_MAX_UPLOAD_MB"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			maxUpload = int64(n) << 20
		}
	}
	secure := os.Getenv("SHOPBOARD_SECURE_COOKIE") == "1" || os.Getenv("SHOPBOARD_SECURE_COOKIE") == "true"
	srv := server.New(st, server.Config{MaxUpload: maxUpload, SecureCookie: secure})
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		slog.Info("shopboard listening", "addr", addr, "data", dataDir)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server stopped", "err", err)
			os.Exit(1)
		}
	}()
	<-ctx.Done()
	shut, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shut)
}
