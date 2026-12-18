package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/xuufaa/serv00/internal/db"
	"github.com/xuufaa/serv00/internal/guestbook"
)

func main() {
	listen := env("LISTEN_ADDR", ":8080")
	dbPath := env("DB_PATH", "./data/guestbook.db")
	adminKey := os.Getenv("ADMIN_KEY")
	if adminKey == "" {
		log.Fatal("ADMIN_KEY is required")
	}
	basePath, err := guestbook.NormalizeBasePath(os.Getenv("BASE_PATH"))
	if err != nil {
		log.Fatal(err)
	}

	store, err := db.Open(dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()

	srv := &guestbook.Server{
		DB:         store,
		AdminKey:   adminKey,
		HostName:   env("HOST_NAME", "本站"),
		MediaDir:   env("MEDIA_DIR", "./media"),
		BasePath:   basePath,
		TrustProxy: env("TRUST_PROXY", "") == "1",
	}
	if err := srv.Migrate(); err != nil {
		log.Fatal(err)
	}

	httpServer := &http.Server{
		Addr:              listen,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-stop
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(ctx)
	}()

	log.Printf("serving on %s", listen)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
