package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/go-chi/chi/v5"
	_ "github.com/lib/pq"
	"github.com/mu7ammad1951/NovelTranslator/internal/api"
	"github.com/mu7ammad1951/NovelTranslator/internal/dbmigrate"
	"github.com/mu7ammad1951/NovelTranslator/internal/exporter"
	"github.com/mu7ammad1951/NovelTranslator/internal/orchestrator"
	"github.com/mu7ammad1951/NovelTranslator/internal/scraper"
	"github.com/mu7ammad1951/NovelTranslator/internal/sweeper"
	"github.com/mu7ammad1951/NovelTranslator/internal/translator"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	// 1. Validate JWT Secret (required for all/server modes)
	jwtSecret := os.Getenv("JWT_SECRET")
	appMode := os.Getenv("APP_MODE")
	if appMode == "" {
		appMode = "all"
	}

	if (appMode == "all" || appMode == "server") && jwtSecret == "" {
		logger.Error("JWT_SECRET environment variable is required")
		os.Exit(1)
	}

	// 2. Connect to Database
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		logger.Error("DATABASE_URL environment variable is required")
		os.Exit(1)
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		logger.Error("Failed to open database connection", "error", err)
		os.Exit(1)
	}

	for i := 0; i < 30; i++ {
		err = db.Ping()
		if err == nil {
			break
		}
		logger.Info("Waiting for database...", "attempt", i+1, "error", err)
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		logger.Error("Failed to connect to database after retries", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	logger.Info("Connected to database")

	// 3. Run Migrations (Fail Fast)
	if err := dbmigrate.RunMigrations(db, "db/migrations"); err != nil {
		logger.Error("Migration failed, stopping startup", "error", err)
		os.Exit(1)
	}
	logger.Info("Migrations applied successfully")

	if err := seedInitialAdmin(db); err != nil {
		logger.Error("Failed to seed initial admin", "error", err)
		os.Exit(1)
	}

	// 4. Build Components
	registry := orchestrator.NewCancellationRegistry()
	s := scraper.NewScraper(scraper.NewDynamicRateLimiter(2.0, 5), logger)

	// Load configuration
	type Config struct {
		LLMProvider        string  `json:"llm_provider"`
		GeminiModel        string  `json:"gemini_model"`
		OpenAIModel        string  `json:"openai_model"`
		TranslationWorkers int     `json:"translation_workers"`
		Temperature        float64 `json:"temperature"`
	}
	cfg := Config{
		LLMProvider:        "gemini",
		GeminiModel:        "gemini-3-flash-preview",
		OpenAIModel:        "gpt-5-mini",
		TranslationWorkers: 3,
		Temperature:        0.3,
	}
	if data, err := os.ReadFile("config.json"); err == nil {
		if err := json.Unmarshal(data, &cfg); err != nil {
			logger.Warn("Failed to parse config.json, using defaults", "error", err)
		} else {
			logger.Info("Loaded configuration from config.json")
		}
	}

	var llmClient translator.LLMClient
	var swService sweeper.SweeperService

	switch cfg.LLMProvider {
	case "openai":
		openaiKey := os.Getenv("OPENAI_API_KEY")
		if openaiKey != "" {
			oClient := translator.NewOpenAIClient(openaiKey,
				translator.WithOpenAIModel(cfg.OpenAIModel),
				translator.WithOpenAITemperature(cfg.Temperature),
				translator.WithOpenAILogger(logger))
			llmClient = oClient
			logger.Info("OpenAI LLM client initialized", "model", cfg.OpenAIModel, "temp", cfg.Temperature)

			auditor := translator.NewOpenAIAuditor(oClient)
			sw := sweeper.NewSweeper(db, auditor, logger)
			swService = sweeper.NewSweeperService(sw)
			logger.Info("Sweeper service initialized with OpenAI auditor")
		} else if appMode == "worker" || appMode == "all" {
			logger.Warn("OPENAI_API_KEY not set — translation and audit functionality will be disabled")
		}

	default: // "gemini"
		geminiKey := os.Getenv("GEMINI_API_KEY")
		if geminiKey != "" {
			gClient := translator.NewGeminiClient(geminiKey,
				translator.WithModel(cfg.GeminiModel),
				translator.WithTemperature(cfg.Temperature),
				translator.WithLogger(logger))
			llmClient = gClient
			logger.Info("Gemini LLM client initialized", "model", cfg.GeminiModel, "temp", cfg.Temperature)

			auditor := translator.NewGeminiAuditor(gClient)
			sw := sweeper.NewSweeper(db, auditor, logger)
			swService = sweeper.NewSweeperService(sw)
			logger.Info("Sweeper service initialized with Gemini auditor")
		} else if appMode == "worker" || appMode == "all" {
			logger.Warn("GEMINI_API_KEY not set — translation and audit functionality will be disabled")
		}
	}

	orch := orchestrator.NewOrchestrator(db, s, llmClient, registry, logger)

	// 5. Setup Routes (Only if mode is 'all' or 'server')
	var srv *http.Server
	if appMode == "all" || appMode == "server" {
		r := chi.NewRouter()

		// CORS middleware with configurable origin
		corsOrigin := os.Getenv("READER_CORS_ALLOW_ORIGIN")
		if corsOrigin == "" {
			corsOrigin = "*" // Default to permissive for now, but logged
			logger.Warn("READER_CORS_ALLOW_ORIGIN not set, defaulting to wildcard '*'", "status", "permissive")
		}

		r.Use(api.NewCORSMiddleware(corsOrigin))

		readerServer := api.NewReaderServer(db)
		readerServer.RegisterRoutes(r)
		exportService := exporter.NewService(db)
		adminServer := api.NewAdminServer(db, registry, jwtSecret, orch, exportService, swService, s)
		adminServer.RegisterRoutes(r)

		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}

		srv = &http.Server{
			Addr:         ":" + port,
			Handler:      r,
			ReadTimeout:  15 * time.Second,
			WriteTimeout: 30 * time.Second,
			IdleTimeout:  60 * time.Second,
		}

		go func() {
			logger.Info("HTTP server starting", "port", port, "mode", appMode)
			if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				logger.Error("HTTP server error", "error", err)
				syscall.Kill(syscall.Getpid(), syscall.SIGINT)
			}
		}()
	}

	// 6. Start Workers (Only if mode is 'all' or 'worker')
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if (appMode == "all" || appMode == "worker") && llmClient != nil {
		logger.Info("Starting translation workers", "count", cfg.TranslationWorkers, "mode", appMode)
		go func() {
			if err := orch.Start(ctx, cfg.TranslationWorkers); err != nil {
				logger.Error("Orchestrator worker group stopped with error", "error", err)
			}
		}()
	} else if (appMode == "all" || appMode == "worker") && llmClient == nil {
		logger.Error("Cannot start workers: LLM API key is missing", "provider", cfg.LLMProvider)
		if appMode == "worker" {
			os.Exit(1) // Fatal if we are only a worker
		}
	}

	// 7. Graceful Shutdown
	<-ctx.Done()
	logger.Info("Shutting down gracefully...")

	if srv != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("Server shutdown error", "error", err)
		}
	}
	logger.Info("Process exit complete")
}

// runMigrations logic removed in favor of internal/dbmigrate package

func seedInitialAdmin(db *sql.DB) error {
	var count int
	err := db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	if err != nil {
		return fmt.Errorf("query users count: %w", err)
	}

	if count > 0 {
		return nil
	}

	username := os.Getenv("INITIAL_ADMIN_USER")
	password := os.Getenv("INITIAL_ADMIN_PASS")

	if username == "" || password == "" {
		return fmt.Errorf("users table is empty and INITIAL_ADMIN_USER or INITIAL_ADMIN_PASS is missing")
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash initial admin password: %w", err)
	}

	_, err = db.Exec("INSERT INTO users (username, password_hash, role) VALUES ($1, $2, 'admin')", username, string(hashedPassword))
	if err != nil {
		return fmt.Errorf("insert initial admin account: %w", err)
	}

	slog.Info(fmt.Sprintf("Initial admin account created. Username: %s", username))
	return nil
}
