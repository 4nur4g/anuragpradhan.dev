// Command browserd runs the browser service (internal/browserd) on the Mac
// Mini. Settings come from the environment, or from a file passed as
// -env (infra/MAC-MINI.md writes one):
//
//	BROWSERD_TOKEN    required; the API sends it (BROWSER_TOKEN there)
//	BROWSERD_ALLOWED  origins it loads, comma-separated (https://anuragpradhan.dev)
//	BROWSERD_ADDR     where it listens (127.0.0.1:9223); the tunnel connects here
//	BROWSERD_MAX      pages at once (2)
//	BROWSERD_IDLE     how long Chrome stays open unused (30m)
//	CHROME_PATH       the browser (found in the usual places if unset)
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"anuragpradhan.dev/backend/internal/browserd"
	"anuragpradhan.dev/backend/internal/config"
	"anuragpradhan.dev/backend/internal/pdf"
)

func main() {
	envFile := flag.String("env", "", "a file of KEY=value settings to read first")
	flag.Parse()
	if err := run(*envFile); err != nil {
		slog.Error("browserd stopped", "err", err)
		os.Exit(1)
	}
}

func run(envFile string) error {
	if envFile != "" {
		if _, err := os.Stat(envFile); err != nil {
			return err
		}
		if err := config.LoadEnvFiles(true, envFile); err != nil {
			return err
		}
	}
	chrome := os.Getenv("CHROME_PATH")
	if chrome == "" {
		c, ok := pdf.FindChrome()
		if !ok {
			return errors.New("no Chrome found; set CHROME_PATH")
		}
		chrome = c.Path
	}
	cfg := browserd.Config{
		Token:      os.Getenv("BROWSERD_TOKEN"),
		Allowed:    strings.Split(envOr("BROWSERD_ALLOWED", "https://anuragpradhan.dev"), ","),
		ChromePath: chrome,
	}
	var err error
	if cfg.Max, err = strconv.Atoi(envOr("BROWSERD_MAX", "2")); err != nil {
		return fmt.Errorf("BROWSERD_MAX: %w", err)
	}
	if cfg.Idle, err = time.ParseDuration(envOr("BROWSERD_IDLE", "30m")); err != nil {
		return fmt.Errorf("BROWSERD_IDLE: %w", err)
	}
	s, err := browserd.New(cfg)
	if err != nil {
		return err
	}
	defer s.Close()

	addr := envOr("BROWSERD_ADDR", "127.0.0.1:9223")
	if host, _, err := net.SplitHostPort(addr); err != nil || !net.ParseIP(host).IsLoopback() {
		return fmt.Errorf("BROWSERD_ADDR %q must be a loopback address: only the tunnel should reach it", addr)
	}
	srv := &http.Server{Addr: addr, Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 90 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 50*time.Second)
		defer cancel()
		_ = srv.Shutdown(shut)
	}()
	slog.Info("browserd listening", "addr", addr, "allowed", cfg.Allowed, "max", cfg.Max, "idle", cfg.Idle, "chrome", chrome)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
