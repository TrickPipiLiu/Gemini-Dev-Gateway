package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/local/gemini-dev-gateway/configs"
	"github.com/local/gemini-dev-gateway/internal/audit"
	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/control"
	"github.com/local/gemini-dev-gateway/internal/mcpserver"
	"github.com/local/gemini-dev-gateway/internal/policy"
	"github.com/local/gemini-dev-gateway/internal/runner"
	"github.com/local/gemini-dev-gateway/internal/security"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Version is injected at build time via -ldflags "-X main.Version=...".
var Version = "dev"

func main() {
	if handled, err := mcpserver.MaybeRunStdioCLI(); handled {
		if err != nil {
			log.Fatalf("stdio bridge failed: %v", err)
		}
		return
	}

	configPath := flag.String("config", config.DefaultConfigPath(), "path to policy.yaml")
	listenOverride := flag.String("listen", "", "override loopback listen address (e.g. 127.0.0.1:8770)")
	stateDir := flag.String("state-dir", config.DefaultStateDir(), "directory for audit logs and spillover logs")
	controlSock := flag.String("control-sock", config.DefaultControlSockPath(), "unix domain socket path for local control plane")
	initConfig := flag.Bool("init-config", false, "copy configs/policy.example.yaml to --config if missing and exit")
	flag.Parse()

	if *initConfig {
		if err := runInitConfig(*configPath); err != nil {
			log.Fatalf("init-config failed: %v", err)
		}
		fmt.Printf("Initialized config at %s\nPlease edit 'workspaces' in that file to add your project directories.\n", config.ExpandHome(*configPath))
		return
	}

	store, err := config.NewStore(*configPath)
	if err != nil {
		log.Fatalf("failed to load policy (%s): %v\nHint: run `gdg --init-config` or copy configs/policy.example.yaml to %s", *configPath, err, *configPath)
	}

	done := make(chan struct{})
	defer close(done)
	if err := store.Watch(done); err != nil {
		log.Printf("[warn] policy hot-reload disabled: %v", err)
	}

	p := store.Get()
	listenAddr := p.Server.Listen
	if *listenOverride != "" {
		listenAddr = *listenOverride
	}
	if !strings.HasPrefix(listenAddr, "127.0.0.1:") && !strings.HasPrefix(listenAddr, "localhost:") {
		log.Fatalf("refusing non-loopback listen address: %s", listenAddr)
	}

	resolvedStateDir := config.ExpandHome(*stateDir)
	aud, err := audit.NewLogger(resolvedStateDir, p.Limits.AuditMaxSizeMB, p.Limits.AuditMaxBackups)
	if err != nil {
		log.Fatalf("init audit logger: %v", err)
	}

	run, err := runner.NewRunner(store, resolvedStateDir)
	if err != nil {
		log.Fatalf("init runner: %v", err)
	}
	defer run.Close()

	bgMgr := runner.NewBGManager(store)
	bgMgr.SetLogsDir(run.LogsDir())
	defer bgMgr.ShutdownAll()

	eval := policy.NewEvaluator(store)
	mcpserver.Version = Version
	srv := mcpserver.New(store, eval, run, bgMgr, aud)

	mcpStats := security.NewMCPStats()

	ctrlSrv := control.NewServer(*controlSock, store, eval, bgMgr, aud)
	ctrlSrv.SetVersion(Version)
	ctrlSrv.SetMCPStats(mcpStats)
	if err := ctrlSrv.Start(); err != nil {
		log.Printf("[warn] control unix socket disabled (%s): %v", *controlSock, err)
	}

	mcpHandler := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{
			Stateless:    true,
			JSONResponse: true,
		},
	)

	mux := http.NewServeMux()
	mux.Handle("/mcp", security.HTTPGuardDynamicWithStats(
		listenAddr,
		func() string { return store.Get().Server.AuthTokenEnv },
		security.DefaultMaxHTTPBodyBytes,
		mcpStats,
		mcpHandler,
	))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintln(w, "ok")
	})

	httpServer := &http.Server{
		Addr:              listenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("GDG %s listening on http://%s/mcp (mode=%s, workspaces=%d, control=%s)",
			Version, listenAddr, p.Mode, len(p.Workspaces), ctrlSrv.SockPath())
		if len(p.Workspaces) == 0 {
			log.Printf("[warn] no workspaces configured in %s; all workspace commands will be denied until configured", store.Path())
		}
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Printf("shutting down GDG and terminating managed background jobs...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = ctrlSrv.Shutdown(shutdownCtx)
	_ = httpServer.Shutdown(shutdownCtx)
	bgMgr.ShutdownAll()
}

func runInitConfig(target string) error {
	dst := config.ExpandHome(target)
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("config already exists at %s", dst)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	return os.WriteFile(dst, configs.ExamplePolicyYAML, 0o600)
}
