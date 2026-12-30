package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	promoradar "promo-radar"
	"promo-radar/internal/server"
	"promo-radar/internal/storage"
	"promo-radar/internal/wealth"
)

const maxWebLogBytes = 2 * 1024 * 1024

func resolveBaseDir(dirFlag string) string {
	if strings.TrimSpace(dirFlag) != "" {
		if abs, err := filepath.Abs(dirFlag); err == nil {
			return abs
		}
		return dirFlag
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		if _, err := os.Stat(filepath.Join(exeDir, "data")); err == nil {
			return exeDir
		}
		if _, err := os.Stat(filepath.Join(exeDir, "static")); err == nil {
			return exeDir
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return "."
}

func extractPort(addr string) string {
	if _, port, err := net.SplitHostPort(addr); err == nil && port != "" {
		return port
	}
	return "18765"
}

func openBrowser(urlStr string) {
	if runtime.GOOS == "windows" {
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", urlStr).Start()
		return
	}
	_ = exec.Command("xdg-open", urlStr).Start()
}

func isDashboardAlive(port string) bool {
	cli := &http.Client{Timeout: 1200 * time.Millisecond}
	resp, err := cli.Get("http://127.0.0.1:" + port + "/api/dashboard")
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func setupWebLog(dataDir string) *os.File {
	logPath := filepath.Join(dataDir, "web.log")
	if info, err := os.Stat(logPath); err == nil && info.Size() > maxWebLogBytes {
		_ = os.WriteFile(logPath, []byte{}, 0o644)
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err == nil {
		log.SetOutput(f)
		return f
	}
	return nil
}

func main() {
	addrFlag := flag.String("addr", ":18765", "HTTP listen address")
	dirFlag := flag.String("dir", "", "Working data root directory")
	openFlag := flag.Bool("open", false, "Open browser to dashboard")
	onceFlag := flag.Bool("once", false, "Run a single scan cycle and exit")
	forceFlag := flag.Bool("force", false, "Force scan in --once mode")
	stopFlag := flag.Bool("stop", false, "Stop running Promo Radar instance and exit")
	readOnly := flag.Bool("lan-readonly", false, "Disallow changes from non-loopback clients")
	flag.Parse()

	port := extractPort(*addrFlag)
	localURL := "http://127.0.0.1:" + port

	if *stopFlag {
		cli := &http.Client{Timeout: 3 * time.Second}
		resp, err := cli.Post(localURL+"/internal/shutdown", "application/json", nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "stop failed: %v\n", err)
			os.Exit(1)
		}
		_ = resp.Body.Close()
		return
	}

	baseDir := resolveBaseDir(*dirFlag)
	store := storage.New(baseDir)
	_ = store.EnsureDirs()

	srv := server.New(store, wealth.NewClient(nil), promoradar.StaticFS)

	srv.LANReadOnly = *readOnly
	if *onceFlag {
		os.Exit(srv.RunOnce(*forceFlag))
	}

	if *openFlag && isDashboardAlive(port) {
		openBrowser(localURL)
		return
	}

	logFile := setupWebLog(store.DataDir)
	if logFile != nil {
		defer logFile.Close()
	}

	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	httpServer := &http.Server{
		Addr:              *addrFlag,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 90 * time.Second,
	}
	srv.ShutdownFn = func() {
		shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shCtx)
		stopSignals()
	}

	ln, err := net.Listen("tcp", *addrFlag)
	if err != nil {
		log.Printf("listen %s failed: %v", *addrFlag, err)
		if *openFlag && isDashboardAlive(port) {
			openBrowser(localURL)
			return
		}
		os.Exit(1)
	}

	go srv.StartScheduler(ctx)
	log.Printf("Promo Radar Go server listening on %s", *addrFlag)

	if *openFlag {
		go func() {
			time.Sleep(300 * time.Millisecond)
			openBrowser(localURL)
		}()
	}

	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shCtx)
	}()

	if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("server error: %v", err)
		os.Exit(1)
	}
}
