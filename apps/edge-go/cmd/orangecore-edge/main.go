package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const version = "0.3.1"

var startedAt = time.Now().UTC()

type healthResponse struct {
	Status        string `json:"status"`
	Service       string `json:"service"`
	Version       string `json:"version"`
	UptimeSeconds int64  `json:"uptimeSeconds"`
	StartedAt     string `json:"startedAt"`
}

type deviceStatusResponse struct {
	Hostname    string `json:"hostname"`
	OS          string `json:"os"`
	Arch        string `json:"arch"`
	DisplayMode string `json:"displayMode"`
	KioskURL    string `json:"kioskUrl"`
	EdgeAddress string `json:"edgeAddress"`
}

func main() {
	if err := run(); err != nil {
		log.Printf("orangecore-edge stopped with error: %v", err)
		os.Exit(1)
	}
}

func run() error {
	addr := flag.String("addr", envOrDefault("ORANGECORE_EDGE_ADDR", ":8080"), "HTTP listen address")
	webDir := flag.String("web", envOrDefault("ORANGECORE_WEB_DIR", "../web/dist"), "web dist directory")
	kioskURL := flag.String("kiosk-url", envOrDefault("ORANGECORE_KIOSK_URL", "http://127.0.0.1:8080"), "kiosk URL shown in diagnostics")
	flag.Parse()
	ioConfig, err := loadIORuntimeConfig()
	if err != nil {
		return err
	}
	adapter := newSysVIOAdapter(newSystemSHMOps(), ioAdapterConfig{
		Enabled:          ioConfig.Enabled,
		AllowedAddresses: ioConfig.AllowedAddresses,
		ExpectedModule:   ioConfig.ExpectedModule,
		KeyPath:          ioConfig.KeyPath,
		ProjectID:        ioConfig.ProjectID,
	})
	controller := newIOController(adapter, ioConfig)
	var monitor *ioMonitor
	if ioConfig.Enabled {
		initializeContext, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if err := controller.Initialize(initializeContext); err != nil {
			log.Printf("IO startup all-off deferred because transport is unavailable: %v", err)
		}
		cancel()
		monitor = startIOMonitor(controller, defaultIOMonitorInterval)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", jsonHandler(func() healthResponse {
		return healthResponse{
			Status:        "ok",
			Service:       "orangecore-edge",
			Version:       version,
			UptimeSeconds: int64(time.Since(startedAt).Seconds()),
			StartedAt:     startedAt.Format(time.RFC3339),
		}
	}))
	mux.HandleFunc("/api/device/status", jsonHandler(func() deviceStatusResponse {
		hostname, _ := os.Hostname()
		return deviceStatusResponse{
			Hostname:    hostname,
			OS:          runtime.GOOS,
			Arch:        runtime.GOARCH,
			DisplayMode: "text-mode-kiosk",
			KioskURL:    *kioskURL,
			EdgeAddress: *addr,
		}
	}))
	registerIOHTTPHandlers(mux, controller)
	mux.HandleFunc("/", staticOrDiagnosticHandler(*webDir))

	server := &http.Server{
		Addr:              *addr,
		Handler:           withSecurityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("orangecore-edge version=%s addr=%s web=%s io_enabled=%v io_transport=sysv-shm", version, *addr, *webDir, ioConfig.Enabled)
	serverErrors := make(chan error, 1)
	go func() {
		err := server.ListenAndServe()
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		serverErrors <- err
	}()

	signalContext, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	var serveErr error
	select {
	case <-signalContext.Done():
	case serveErr = <-serverErrors:
	}

	shutdownContext, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	shutdownErr := server.Shutdown(shutdownContext)
	cancelShutdown()
	monitorContext, cancelMonitor := context.WithTimeout(context.Background(), 2*time.Second)
	monitorErr := monitor.Stop(monitorContext)
	cancelMonitor()
	closeContext, cancelClose := context.WithTimeout(context.Background(), 3*time.Second)
	closeErr := controller.Close(closeContext)
	cancelClose()
	return errors.Join(serveErr, shutdownErr, monitorErr, closeErr)
}

func envOrDefault(key string, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func jsonHandler[T any](fn func() T) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if err := json.NewEncoder(w).Encode(fn()); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	}
}

func staticOrDiagnosticHandler(webDir string) http.HandlerFunc {
	fileServer := http.FileServer(http.Dir(webDir))

	return func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}

		indexPath := filepath.Join(webDir, "index.html")
		if _, err := os.Stat(indexPath); err != nil {
			writeDiagnosticPage(w, webDir)
			return
		}

		cleanURLPath := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		requestedPath := filepath.Join(webDir, filepath.FromSlash(cleanURLPath))
		if info, err := os.Stat(requestedPath); err == nil && !info.IsDir() {
			fileServer.ServeHTTP(w, r)
			return
		}

		http.ServeFile(w, r, indexPath)
	}
}

func writeDiagnosticPage(w http.ResponseWriter, webDir string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>OrangeCore Edge Diagnostic</title>
  <style>
    body { margin: 0; min-height: 100vh; display: grid; place-items: center; font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", "Noto Sans SC", sans-serif; background: #fff7ed; color: #1f2937; }
    main { width: min(900px, 92vw); padding: 48px; border-radius: 28px; background: white; box-shadow: 0 24px 80px rgba(15, 23, 42, .12); }
    h1 { margin: 0 0 12px; font-size: 44px; letter-spacing: -.04em; }
    p { font-size: 20px; line-height: 1.6; color: #5b6472; }
    code { padding: 4px 8px; border-radius: 8px; background: #f2f4f7; color: #f97316; }
  </style>
</head>
<body>
  <main>
    <h1>OrangeCore Edge Service 已启动</h1>
    <p>当前未找到 Web 构建目录：<code>%s</code></p>
    <p>请先运行 <code>npm run build:web</code>，或在设备端将前端产物复制到 <code>/opt/orangecore/web</code>。</p>
    <p>API 检查：<code>/api/health</code>、<code>/api/device/status</code>、<code>/api/io/status</code></p>
  </main>
</body>
</html>`, webDir)
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}
