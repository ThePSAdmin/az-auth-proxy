package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/thepsadmin/az-auth-proxy/internal/proxy"
	"github.com/thepsadmin/az-auth-proxy/internal/token"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		port := envOrDefault("AZ_AUTH_PROXY_PORT", "8080")
		if err := proxy.HealthCheck("localhost:" + port); err != nil {
			fmt.Fprintf(os.Stderr, "unhealthy: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("healthy")
		os.Exit(0)
	}

	setupLogging(envOrDefault("AZ_AUTH_PROXY_LOG_LEVEL", "info"))

	port := envOrDefault("AZ_AUTH_PROXY_PORT", "8080")
	secret := envOrDefault("AZ_AUTH_PROXY_HEADER", "")
	if secret == "" {
		secret = generateSecret()
		slog.Info("generated identity header secret (set AZ_AUTH_PROXY_HEADER to use a fixed value)")
	}

	provider, err := buildProvider()
	if err != nil {
		slog.Error("failed to create credential providers", "error", err)
		os.Exit(1)
	}
	cache := token.NewCache(provider)

	// Test token acquisition — warn but don't exit on failure.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	_, testErr := cache.GetToken(ctx, "https://management.azure.com")
	cancel()
	if testErr != nil {
		slog.Warn("test token acquisition failed — run 'az login' or 'azd auth login'", "error", testErr)
	} else {
		slog.Info("test token acquisition succeeded")
	}

	handler := &proxy.Handler{
		Secret:   secret,
		Provider: cache,
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	slog.Info("starting az-auth-proxy",
		"port", port,
	)
	slog.Info("set these env vars on your containers",
		"IDENTITY_ENDPOINT", fmt.Sprintf("http://az-auth-proxy:%s", port),
		"IDENTITY_HEADER", secret,
	)

	// Start server in a goroutine.
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe()
	}()

	// Wait for signal or server error.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		slog.Info("received signal, shutting down", "signal", sig)
	case err := <-errCh:
		slog.Error("server error", "error", err)
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown error", "error", err)
	}
}

func buildProvider() (token.Provider, error) {
	var providers []token.Provider

	cli, err := token.NewAzureCLIProvider()
	if err != nil {
		slog.Warn("Azure CLI credential not available", "error", err)
	} else {
		providers = append(providers, cli)
	}

	azd, err := token.NewAzureDeveloperCLIProvider()
	if err != nil {
		slog.Warn("Azure Developer CLI credential not available", "error", err)
	} else {
		providers = append(providers, azd)
	}

	if len(providers) == 0 {
		return nil, fmt.Errorf("no credential providers available — install Azure CLI or azd")
	}

	return token.NewChainedProvider(providers...), nil
}

func setupLogging(level string) {
	var l slog.Level
	switch level {
	case "debug":
		l = slog.LevelDebug
	case "warn":
		l = slog.LevelWarn
	case "error":
		l = slog.LevelError
	default:
		l = slog.LevelInfo
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: l})))
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func generateSecret() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("failed to generate random secret: " + err.Error())
	}
	return hex.EncodeToString(b)
}
