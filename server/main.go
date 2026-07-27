package main

import (
	"fmt"
	"log"
	"net/http"
	"strings"

	"cybersource-demo/internal/cybersource"
	"cybersource-demo/internal/domain"
	"cybersource-demo/internal/handler"
	"cybersource-demo/internal/service"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/spf13/viper"
)

func main() {
	// ─── Load Configuration ─────────────────────────────────────────────────
	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	// ─── Initialize CyberSource Client ──────────────────────────────────────
	csClient, err := cybersource.NewClient(
		cfg.CyberSource.AccessKey,
		cfg.CyberSource.ProfileID,
		cfg.CyberSource.SecretKey,
		cfg.CyberSource.CheckoutURL,
	)
	if err != nil {
		log.Fatalf("Failed to create CyberSource client: %v", err)
	}

	// ─── Initialize Service & Handler ───────────────────────────────────────
	boaService := service.NewBoAService(cfg)
	paymentSvc := service.NewPaymentService(csClient, boaService)
	paymentHandler := handler.NewPaymentHandler(paymentSvc)

	// ─── Setup Echo Server ──────────────────────────────────────────────────
	e := echo.New()
	e.HideBanner = true

	// Middleware
	e.Use(middleware.Logger())
	e.Use(middleware.Recover())
	e.Use(middleware.RequestID())
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: cfg.CORS.AllowedOrigins,
		AllowMethods: []string{http.MethodGet, http.MethodPost, http.MethodOptions},
		AllowHeaders: []string{
			echo.HeaderOrigin,
			echo.HeaderContentType,
			echo.HeaderAccept,
			echo.HeaderXRequestID,
		},
	}))

	// ─── API Routes ─────────────────────────────────────────────────────────

	api := e.Group("/api")

	// POST /api/checkout - Frontend calls this to get signed form data
	api.POST("/checkout", paymentHandler.GenerateSignedFields)

	// POST /api/response - CyberSource redirects customer browser here after payment
	api.POST("/response", paymentHandler.HandleResponse)

	// POST /api/webhook - CyberSource silent POST notification (server-to-server)
	api.POST("/webhook", paymentHandler.HandleWebhook)

	// ─── Checkout Result Pages ──────────────────────────────────────────────
	e.GET("/checkout/success", func(c echo.Context) error {
		return c.File("frontend/checkout/success.html")
	})
	e.GET("/checkout/declined", func(c echo.Context) error {
		return c.File("frontend/checkout/declined.html")
	})
	e.GET("/checkout/error", func(c echo.Context) error {
		return c.File("frontend/checkout/error.html")
	})
	e.GET("/checkout/cancelled", func(c echo.Context) error {
		return c.File("frontend/checkout/cancelled.html")
	})
	e.GET("/checkout/review", func(c echo.Context) error {
		return c.File("frontend/checkout/review.html")
	})

	// ─── Serve Frontend Static Files ────────────────────────────────────────
	e.Static("/", "frontend")

	// ─── Health Check ───────────────────────────────────────────────────────
	e.GET("/health", func(c echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	// ─── Start Server ───────────────────────────────────────────────────────
	addr := fmt.Sprintf(":%s", cfg.Server.Port)
	log.Printf("Starting CyberSource Hosted Checkout server on %s", addr)
	log.Printf("Checkout URL: %s", cfg.CyberSource.CheckoutURL)
	log.Printf("CORS allowed origins: %s", strings.Join(cfg.CORS.AllowedOrigins, ", "))

	if err := e.Start(addr); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server failed: %v", err)
	}
}

func loadConfig() (*domain.Config, error) {
	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.AddConfigPath("./config")
	viper.AddConfigPath(".")

	if err := viper.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var cfg domain.Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	return &cfg, nil
}
