// Package main provides a database seed script that creates a demo user
// with a well-known API key for local development and Docker demos.
//
// The seed is idempotent — it skips creation if the user already exists.
package main

import (
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/apikey"
	"github.com/UjjwalVandur/TestBud/internal/config"
	"github.com/UjjwalVandur/TestBud/internal/database"
	"github.com/UjjwalVandur/TestBud/internal/models"
)

const (
	demoEmail  = "demo@testbud.local"
	demoAPIKey = "testbud-demo-key-2026"
)

// demoProjectID matches the project UUID used throughout README.md and DEMO.md.
var demoProjectID = uuid.MustParse("00000000-0000-0000-0000-000000000001")

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load(".")
	if err != nil {
		logger.Error("load config", "error", err)
		os.Exit(1)
	}

	// The demo user has a publicly documented API key; never create it in production.
	if cfg.IsProduction() {
		logger.Error("refusing to seed demo user: APP_ENV=production")
		os.Exit(1)
	}

	db, err := database.Connect(cfg)
	if err != nil {
		logger.Error("connect database", "error", err)
		os.Exit(1)
	}

	demoUserID := uuid.MustParse("00000000-0000-0000-0000-000000000001")

	// Each step is idempotent: re-running the seed only fills in what is missing.
	user := models.User{ID: demoUserID, Email: demoEmail, ClerkID: "demo_clerk_id", CreatedAt: time.Now().UTC()}
	if err := db.Where(models.User{ID: demoUserID}).FirstOrCreate(&user).Error; err != nil {
		logger.Error("seed demo user", "error", err)
		os.Exit(1)
	}

	project := models.Project{ID: demoProjectID, OwnerID: demoUserID, Name: "Demo Petstore"}
	if err := db.Where(models.Project{ID: demoProjectID}).FirstOrCreate(&project).Error; err != nil {
		logger.Error("seed demo project", "error", err)
		os.Exit(1)
	}

	key := models.APIKey{
		UserID:  demoUserID,
		Name:    "Demo key",
		Prefix:  demoAPIKey[:apikey.DisplayPrefixLen],
		KeyHash: apikey.Hash(demoAPIKey),
	}
	if err := db.Where(models.APIKey{KeyHash: key.KeyHash}).FirstOrCreate(&key).Error; err != nil {
		logger.Error("seed demo api key", "error", err)
		os.Exit(1)
	}

	fmt.Printf("✓ Demo data ready: email=%s api_key=%s project_id=%s\n", demoEmail, demoAPIKey, demoProjectID)
}
