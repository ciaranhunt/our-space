package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

func main() {
	if err := loadEnvFile(".env"); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("cannot read .env: %v", err)
	}
	config, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}
	if config.Environment == "development" && config.AppID == "" {
		log.Print("Development mode: WeChat credentials are not configured; login is unavailable")
	}
	db, err := openDatabase(config.DatabasePath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if len(os.Args) == 2 && os.Args[1] == "-migrate-only" {
		log.Print("Database migration complete")
		return
	}
	api := NewAPI(db, newWechat(config))
	api.mediaDir = os.Getenv("MEDIA_DIRECTORY")
	if api.mediaDir == "" {
		api.mediaDir = filepath.Join(filepath.Dir(config.DatabasePath), "private-media")
	}
	if err := os.MkdirAll(api.mediaDir, 0700); err != nil {
		log.Fatal(err)
	}
	if err := api.collectMedia(); err != nil {
		log.Fatal("media recovery failed")
	}
	if config.Email.Secret != "" {
		api.email = newEmailAuth(api.service, config.Email.Secret, SMTPSender{config.Email})
	}
	server := &http.Server{Addr: config.Host + ":" + strconv.Itoa(config.Port), Handler: api, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 * 1024}
	go func() {
		log.Printf("API listening on %s", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	<-signals
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
}
