package main

import (
	"context"
	"log"
	"time"

	"github.com/king-of-cards/finance-project/internal/config"
	"github.com/king-of-cards/finance-project/internal/db"
	"github.com/king-of-cards/finance-project/internal/router"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := db.NewPool(ctx, cfg)
	if err != nil {
		log.Fatalf("could not connect to database: %v", err)
	}
	defer pool.Close()

	log.Printf("connected to MySQL %s/%s — starting server on :%s", cfg.MySQLHost, cfg.MySQLDB, cfg.Port)

	r := router.New(pool, cfg.JWTSecret, cfg.JWTExpiryHours)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
