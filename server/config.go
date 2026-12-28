package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Environment  string
	Host         string
	Port         int
	DatabasePath string
	AppID        string
	AppSecret    string
	Email        EmailConfig
}

func loadConfig() (Config, error) {
	environment := os.Getenv("APP_ENV")
	if environment == "" {
		environment = "production"
	}
	if environment != "development" && environment != "production" {
		return Config{}, fmt.Errorf("APP_ENV must be development or production")
	}
	port := 3000
	if value := os.Getenv("PORT"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 65535 {
			return Config{}, fmt.Errorf("PORT must be 1-65535")
		}
		port = parsed
	}
	appID, appSecret := os.Getenv("WECHAT_APP_ID"), os.Getenv("WECHAT_APP_SECRET")
	if (appID == "") != (appSecret == "") || (environment != "development" && appID == "") {
		return Config{}, fmt.Errorf("set WECHAT_APP_ID and WECHAT_APP_SECRET")
	}
	host := os.Getenv("HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	dbPath := os.Getenv("DATABASE_PATH")
	if dbPath == "" {
		dbPath = "./data/our-space.sqlite"
	}
	email, err := loadEmailConfig()
	if err != nil {
		return Config{}, err
	}
	return Config{Email: email, Environment: environment, Host: host, Port: port, DatabasePath: dbPath, AppID: appID, AppSecret: appSecret}, nil
}

func loadEnvFile(filename string) error {
	contents, err := os.ReadFile(filename)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(contents), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key, value := strings.TrimSpace(parts[0]), strings.Trim(strings.TrimSpace(parts[1]), "\"'")
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, value)
		}
	}
	return nil
}
