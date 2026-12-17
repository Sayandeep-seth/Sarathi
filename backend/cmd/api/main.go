// Command api runs the SARATHI HTTP API, or applies migrations with `api migrate`.

package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sarathi/sarathi/backend/internal/cache"
)

func main() {
	ctx := context.Background()

	redisClient, err := cache.NewClient(ctx, cache.Options{
		Addr:         "localhost:6379",
		Password:     "",
		DB:           0,
		PoolSize:     10,
		MinIdleConns: 5,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
	})
	if err != nil {
		log.Fatalf("Failed to initialize Redis: %v", err)
	}

	defer redisClient.Close()

	log.Println("Sarathi Redis connected successfully")

	// Your existing PostgreSQL initialization goes here.
	// Your existing HTTP server initialization goes here.

	// Keep the application alive as your normal server does.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
}
