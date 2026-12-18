package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/zLdR89/omerta/internal/ai"
	"github.com/zLdR89/omerta/internal/api"
	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/config"
	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/connector/enablebanking"
	"github.com/zLdR89/omerta/internal/connector/fints"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/demo"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/fx"
	"github.com/zLdR89/omerta/internal/intel"
	"github.com/zLdR89/omerta/internal/mcp"
	"github.com/zLdR89/omerta/internal/notify"
	"github.com/zLdR89/omerta/internal/privacy"
	"github.com/zLdR89/omerta/internal/store"
	"github.com/zLdR89/omerta/web"
)

var version = "dev"

func main() {
	if len(os.Args) < 2 {
		printUsage(os.Stderr)
		os.Exit(1)
	}

	var err error
	switch os.Args[1] {
	case "serve":
		err = runServe(os.Args[2:])
	case "demo":
		err = runDemo(os.Args[2:], os.Stdout)
	case "seed-demo":
		err = runSeedDemo(os.Args[2:], os.Stdout)
	case "demo-webhook-sink":
		err = runDemoWebhookSink(os.Args[2:], os.Stdout)
	case "migrate":
		err = runMigrate()
	case "connector":
		err = runConnector(os.Args[2:], os.Stdout)
	case "mcp":
		err = runMCP(os.Args[2:])
	case "version", "-v", "--version":
		fmt.Printf("omerta %s\n", version)
		return
	case "-h", "--help", "help":
		printUsage(os.Stdout)
		return
	default:
		printUsage(os.Stderr)
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func runServe(_ []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.DemoMode && len(cfg.MasterKey) != 32 {
		cfg.MasterKey = demo.DemoMasterKey()
	}
	if len(cfg.MasterKey) != 32 {
		return errors.New("OMERTA_MASTER_KEY (or OMERTA_MASTER_KEY_FILE) must be set to a 32-byte base64 or 64-char hex key")
	}
	if cfg.DemoSandbox {
		cfg.DisableRegistration = true
	}

	logger := newLogger(cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return startServer(ctx, cfg, logger, false)
}

func runSeedDemo(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("seed-demo", flag.ContinueOnError)
	fs.SetOutput(out)
	dbPath := fs.String("db", demo.DefaultDemoDBPath, "Isolated SQLite database path for demo data")
	driver := fs.String("driver", "sqlite", "Database driver (sqlite or postgres)")
	forceReset := fs.Bool("force-reset", false, "Allow overwriting an existing non-demo database on a non-production path")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if demo.IsProtectedPath(*dbPath) {
		return fmt.Errorf("%w (%s)", demo.ErrProtectedDatabasePath, *dbPath)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	st, err := store.Open(ctx, *driver, *dbPath)
	if err != nil {
		return fmt.Errorf("open demo database: %w", err)
	}
	defer st.Close()

	if err := st.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate demo database: %w", err)
	}

	vault, err := crypto.NewVault(demo.DemoMasterKey())
	if err != nil {
		return err
	}

	summary, err := demo.Seed(ctx, st, vault, demo.SeedOptions{
		DBDSN:      *dbPath,
		ForceReset: *forceReset,
	})
	if err != nil {
		return err
	}

	fmt.Fprintf(out, "Omerta demo database seeded successfully (%s)\n", *dbPath)
	fmt.Fprintf(out, "  Login:        %s / %s\n", demo.DemoEmail, demo.DemoPassword)
	fmt.Fprintf(out, "  Workspaces:   Personal (EUR) + Nordic Studio UG (EUR/USD)\n")
	fmt.Fprintf(out, "  Data seeded:  %d connections, %d accounts, %d transactions, %d contracts, %d budgets, %d holdings\n",
		summary.Connections, summary.Accounts, summary.Transactions, summary.Contracts, summary.Budgets, summary.Holdings)
	fmt.Fprintf(out, "  Global items: %d API/MCP tokens, %d notification channels (%d deliveries)\n",
		summary.Tokens, summary.NotificationChans, summary.Deliveries)
	return nil
}

func runDemo(args []string, out io.Writer) error {
	envCfg, _ := config.Load()

	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	fs.SetOutput(out)
	addr := fs.String("addr", demo.DefaultDemoAddr, "HTTP listen address for isolated demo server")
	dbPath := fs.String("db", demo.DefaultDemoDBPath, "Isolated SQLite database path for demo mode")
	reset := fs.Bool("reset", false, "Wipe and re-seed the demo database before starting")
	cleanUI := fs.Bool("clean-ui", envCfg.DemoHideBadge, "Hide the DEMO badge in the top bar for clean video recordings")
	sandbox := fs.Bool("sandbox", envCfg.DemoSandbox, "Intercept all outbound network calls (bank sync, webhooks, AI)")
	resetInterval := fs.Duration("reset-interval", envCfg.DemoResetInterval, "Optional periodic auto-reset interval (e.g. 60m; 0 disables)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if demo.IsProtectedPath(*dbPath) {
		return fmt.Errorf("%w (%s)", demo.ErrProtectedDatabasePath, *dbPath)
	}

	cfg := config.Config{
		ListenAddr:          strings.TrimSpace(*addr),
		DBDriver:            "sqlite",
		DBDSN:               strings.TrimSpace(*dbPath),
		MasterKey:           demo.DemoMasterKey(),
		CookieSecure:        envCfg.CookieSecure,
		SessionTTL:          24 * time.Hour,
		DisableRegistration: true,
		SyncEnabled:         false,
		AIPII:               envCfg.AIPII,
		AIBase:              envCfg.AIBase,
		AIModel:             envCfg.AIModel,
		AIKey:               envCfg.AIKey,
		DemoMode:            true,
		DemoSandbox:         *sandbox,
		DemoHideBadge:       *cleanUI,
		DemoResetInterval:   *resetInterval,
		LogLevel:            envCfg.LogLevel,
	}
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = demo.DefaultDemoAddr
	}
	if cfg.DBDSN == "" {
		cfg.DBDSN = demo.DefaultDemoDBPath
	}

	logger := newLogger(cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fmt.Fprintf(out, "Starting Omerta in isolated DEMO mode\n")
	fmt.Fprintf(out, "  URL:         http://%s\n", cfg.ListenAddr)
	fmt.Fprintf(out, "  Database:    %s\n", cfg.DBDSN)
	fmt.Fprintf(out, "  Login:       %s / %s (or 1-click Launch Live Demo)\n", demo.DemoEmail, demo.DemoPassword)
	fmt.Fprintf(out, "  Sandbox:     %v | Clean UI: %v | Auto-Reset: %s\n", cfg.DemoSandbox, cfg.DemoHideBadge, cfg.DemoResetInterval)

	return startServer(ctx, cfg, logger, *reset)
}

func runDemoWebhookSink(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("demo-webhook-sink", flag.ContinueOnError)
	fs.SetOutput(out)
	addr := fs.String("addr", demo.DefaultWebhookSinkAddr, "Local HTTP listen address for receiving demo webhook alerts")
	if err := fs.Parse(args); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return demo.RunWebhookSink(ctx, *addr, out)
}

func startServer(ctx context.Context, cfg config.Config, logger *slog.Logger, resetDemoDB bool) error {
	st, err := store.Open(ctx, cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer st.Close()

	if err := st.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}

	vault, err := crypto.NewVault(cfg.MasterKey)
	if err != nil {
		return err
	}

	if cfg.DemoMode {
		summary, err := demo.Seed(ctx, st, vault, demo.SeedOptions{
			DBDSN:               cfg.DBDSN,
			SkipIfAlreadySeeded: !resetDemoDB,
		})
		if err != nil {
			return fmt.Errorf("prepare demo database: %w", err)
		}
		logger.Info("demo database ready",
			"already_seeded", summary.AlreadySeeded,
			"sandbox", cfg.DemoSandbox,
			"hide_badge", cfg.DemoHideBadge,
			"reset_interval", cfg.DemoResetInterval.String(),
		)
	}

	authSvc := auth.NewService(st, cfg.CookieSecure, cfg.SessionTTL)
	authSvc.SetDisableRegistration(cfg.DisableRegistration)

	reg := connector.NewRegistry()
	if cfg.DemoMode || cfg.DemoSandbox {
		reg.Register(demo.NewSandboxConnector(enablebanking.ProviderName))
		reg.Register(demo.NewSandboxConnector(fints.ProviderName))
	} else {
		reg.Register(enablebanking.NewConnector(nil))
		reg.Register(fints.NewConnector())
	}

	var notifyHTTP *http.Client
	if cfg.DemoSandbox {
		notifyHTTP = &http.Client{Transport: demo.NewSandboxWebhookTransport()}
	}
	notifier := notify.NewService(st, vault, notifyHTTP, logger)

	syncSvc := connector.NewSyncService(st, vault, reg, logger)
	syncSvc.SetPostSyncHook(func(hCtx context.Context, workspaceID string) error {
		_, err := intel.ApplyRulesToWorkspace(hCtx, st, workspaceID)
		_, _ = notifier.EvaluateWorkspace(hCtx, workspaceID, time.Now().UTC())
		return err
	})

	var aiCli *ai.Client
	aiPII := cfg.AIPII
	aiModel := cfg.AIModel
	piiMode, _ := privacy.ParseMode(cfg.AIPII)
	if cfg.DemoSandbox || (cfg.DemoMode && (piiMode == privacy.ModeDisabled || cfg.AIBase == "" || cfg.AIModel == "")) {
		aiPII = string(privacy.ModeStrict)
		aiModel = "omerta-demo-classifier"
		aiCli, err = ai.NewClient(ai.Config{
			BaseURL: "https://sandbox.omerta.local/v1",
			Model:   aiModel,
			PIIMode: privacy.ModeStrict,
		}, &http.Client{Transport: demo.NewSandboxAITransport()})
		if err != nil {
			return fmt.Errorf("init demo AI client: %w", err)
		}
	} else if piiMode != privacy.ModeDisabled && cfg.AIBase != "" && cfg.AIModel != "" {
		aiCli, err = ai.NewClient(ai.Config{
			BaseURL: cfg.AIBase,
			Model:   cfg.AIModel,
			APIKey:  cfg.AIKey,
			PIIMode: piiMode,
		}, nil)
		if err != nil {
			return fmt.Errorf("init AI client: %w", err)
		}
	}

	var fxHTTP *http.Client
	if cfg.DemoMode || cfg.DemoSandbox {
		fxHTTP = &http.Client{Transport: demo.NewSandboxECBTransport()}
	}
	fxSvc := fx.NewService(st, fxHTTP)

	mcpSrv := mcp.NewServer(st, authSvc, version)
	apiSrv := api.NewServer(st, vault, authSvc, syncSvc, aiCli, mcpSrv, logger)
	if cfg.TrustedProxies != "" {
		proxies, err := api.ParseTrustedProxies(cfg.TrustedProxies)
		if err != nil {
			return fmt.Errorf("OMERTA_TRUSTED_PROXIES: %w", err)
		}
		apiSrv.SetTrustedProxies(proxies)
	}
	apiSrv.SetNotifier(notifier)
	apiSrv.SetFXService(fxSvc)
	apiSrv.SetSystemInfo(api.SystemInfo{
		Version:       version,
		AIPII:         aiPII,
		AIModel:       aiModel,
		DemoMode:      cfg.DemoMode,
		DemoSandbox:   cfg.DemoSandbox,
		DemoHideBadge: cfg.DemoHideBadge,
	})
	if webFS := web.DistFS(); webFS != nil {
		apiSrv.SetFrontendFS(webFS)
	}

	if cfg.SyncEnabled && !cfg.DemoMode {
		go syncSvc.StartScheduler(ctx, cfg.SyncInterval)
	}
	if cfg.DemoMode && cfg.DemoResetInterval > 0 {
		go demo.StartAutoReset(ctx, st, vault, cfg.DBDSN, cfg.DemoResetInterval, logger)
	}

	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           apiSrv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting omerta server",
			"version", version,
			"listen_addr", cfg.ListenAddr,
			"db_driver", cfg.DBDriver,
			"ai_pii_mode", aiPII,
			"demo_mode", cfg.DemoMode,
			"demo_sandbox", cfg.DemoSandbox,
		)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutting down omerta server")
		shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutCtx)
	case err := <-errCh:
		return err
	}
}

func runMigrate() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	st, err := store.Open(ctx, cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	fmt.Printf("migrations applied successfully (%s)\n", st.Driver())
	return nil
}

func runConnector(args []string, out io.Writer) error {
	if len(args) < 2 || args[0] != "test" {
		return errors.New("usage: omerta connector test enable-banking [flags]")
	}
	switch args[1] {
	case "enable-banking", "enable_banking":
		return runEnableBankingTest(args[2:], out)
	default:
		return fmt.Errorf("unsupported connector %q (supported: enable-banking)", args[1])
	}
}

func runEnableBankingTest(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("enable-banking", flag.ContinueOnError)
	appID := fs.String("app-id", os.Getenv("OMERTA_ENABLE_BANKING_APP_ID"), "Enable Banking Application ID (JWT kid)")
	keyPath := fs.String("key", os.Getenv("OMERTA_ENABLE_BANKING_KEY_PATH"), "Path to RSA private key PEM file")
	baseURL := fs.String("base-url", enablebanking.DefaultBaseURL, "Enable Banking API base URL")
	country := fs.String("country", "DE", "ISO-3166 country code for ASPSP listing (e.g. DE)")
	aspsp := fs.String("aspsp", "", "Optional bank (ASPSP) name to generate an AIS OAuth redirect URL")
	redirectURL := fs.String("redirect-url", os.Getenv("OMERTA_ENABLE_BANKING_REDIRECT_URL"), "OAuth redirect URL")
	psuType := fs.String("psu-type", "personal", "PSU type: personal or business")
	authCode := fs.String("code", "", "Optional OAuth callback code to exchange for an AIS session")
	sessionID := fs.String("session-id", "", "Optional existing AIS session ID to fetch balances & transactions")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if strings.TrimSpace(*appID) == "" || strings.TrimSpace(*keyPath) == "" {
		return errors.New("both --app-id and --key (or OMERTA_ENABLE_BANKING_APP_ID / OMERTA_ENABLE_BANKING_KEY_PATH) are required")
	}

	pemBytes, err := os.ReadFile(filepath.Clean(*keyPath)) // #nosec G304,G703 -- operator-supplied CLI --key file path
	if err != nil {
		return fmt.Errorf("read RSA key file: %w", err)
	}

	client, err := enablebanking.NewClient(*appID, pemBytes, *baseURL, nil)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Step 1: Verify JWT auth by listing ASPSPs.
	aspsps, err := client.ListASPSPs(ctx, *country)
	if err != nil {
		return fmt.Errorf("list ASPSPs failed: %w", err)
	}
	fmt.Fprintf(out, "Enable Banking AIS auth OK — found %d ASPSPs in %s\n", len(aspsps), strings.ToUpper(*country))

	// Step 2 (optional): Generate read-only AIS OAuth consent URL.
	if strings.TrimSpace(*aspsp) != "" {
		if strings.TrimSpace(*redirectURL) == "" {
			return errors.New("--redirect-url is required when using --aspsp")
		}
		state := uuid.NewString()
		authResp, err := client.StartAuthorization(ctx, enablebanking.AuthRequest{
			ASPSP:       enablebanking.ASPSPRef{Name: strings.TrimSpace(*aspsp), Country: strings.ToUpper(*country)},
			State:       state,
			RedirectURL: strings.TrimSpace(*redirectURL),
			PSUType:     strings.TrimSpace(*psuType),
		})
		if err != nil {
			return fmt.Errorf("start AIS authorization: %w", err)
		}
		fmt.Fprintf(out, "AIS Consent URL (%s / %s):\n  %s\n", *aspsp, strings.ToUpper(*country), authResp.URL)
	}

	// Step 3 (optional): Exchange callback code for session ID.
	activeSessionID := strings.TrimSpace(*sessionID)
	var sessAccounts []enablebanking.SessionAccount
	if strings.TrimSpace(*authCode) != "" {
		sess, err := client.CreateSession(ctx, strings.TrimSpace(*authCode))
		if err != nil {
			return fmt.Errorf("exchange authorization code: %w", err)
		}
		activeSessionID = sess.SessionID
		sessAccounts = sess.Accounts
		fmt.Fprintf(out, "Session created: %s (valid until: %s, accounts: %d)\n", sess.SessionID, sess.Access.ValidUntil, len(sess.Accounts))
	}

	// Step 4 (optional): Fetch balances & recent transactions using Connector.Sync (masked IBANs only).
	if activeSessionID != "" {
		conn := enablebanking.NewConnector(nil)
		cfgJSON, err := jsonMarshalConfig(enablebanking.Config{
			AppID:         *appID,
			PrivateKeyPEM: string(pemBytes),
			BaseURL:       *baseURL,
			SessionID:     activeSessionID,
			Accounts:      sessAccounts,
		})
		if err != nil {
			return fmt.Errorf("encode config: %w", err)
		}
		since := time.Now().UTC().AddDate(0, 0, -30)
		res, err := conn.Sync(ctx, cfgJSON, &since)
		if err != nil {
			return fmt.Errorf("sync session %s: %w", activeSessionID, err)
		}
		fmt.Fprintf(out, "Synced %d accounts and %d transactions (last 30d):\n", len(res.Accounts), len(res.Transactions))
		for _, a := range res.Accounts {
			fmt.Fprintf(out, "  - %s [%s] (%s): %s\n",
				a.Name,
				crypto.MaskIBAN(a.IBAN),
				a.AccountType,
				domain.FormatMinor(a.BalanceMinor, a.Currency),
			)
		}
	}

	return nil
}

func runMCP(args []string) error {
	if len(args) < 1 || args[0] != "stdio" {
		return errors.New("usage: omerta mcp stdio --token <omrt_...>")
	}
	fs := flag.NewFlagSet("mcp-stdio", flag.ContinueOnError)
	token := fs.String("token", os.Getenv("OMERTA_MCP_TOKEN"), "Read-only scoped Omerta API token")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if strings.TrimSpace(*token) == "" {
		return errors.New("--token or OMERTA_MCP_TOKEN is required")
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return err
	}
	defer st.Close()

	authSvc := auth.NewService(st, cfg.CookieSecure, cfg.SessionTTL)
	authSvc.SetDisableRegistration(cfg.DisableRegistration)
	mcpSrv := mcp.NewServer(st, authSvc, version)
	return mcpSrv.ServeStdio(ctx, os.Stdin, os.Stdout, strings.TrimSpace(*token))
}

func jsonMarshalConfig(cfg enablebanking.Config) ([]byte, error) {
	return json.Marshal(cfg)
}

func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `Omerta %s — Self-hosted, privacy-first Open Banking hub & personal finance engine

Usage:
  omerta <command> [flags]

Commands:
  serve                               Start the HTTP REST API, sync worker, and read-only MCP server
  demo [flags]                        Seed (if needed) and launch an isolated deterministic demo instance
  seed-demo [flags]                   Create or reset the isolated deterministic demo database
  demo-webhook-sink [--addr ...]      Run a local HTTP webhook receiver that pretty-prints alert payloads
  migrate                             Apply pending database migrations (SQLite / PostgreSQL)
  connector test enable-banking       Test Enable Banking AIS auth, OAuth URL, and read-only sync
  mcp stdio --token <omrt_...>        Run the read-only MCP server over stdio
  version                             Print version information
`, version)
}
