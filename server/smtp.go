package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"
)

type EmailConfig struct {
	Secret   string
	Host     string
	Port     string
	Username string
	Password string
	From     string
}

func loadEmailConfig() (EmailConfig, error) {
	config := EmailConfig{
		Secret:   os.Getenv("EMAIL_CODE_SECRET"),
		Host:     strings.TrimSpace(os.Getenv("SMTP_HOST")),
		Port:     strings.TrimSpace(os.Getenv("SMTP_PORT")),
		Username: os.Getenv("SMTP_USERNAME"),
		Password: os.Getenv("SMTP_PASSWORD"),
		From:     normalizeEmail(os.Getenv("SMTP_FROM")),
	}
	if config.Host == "" && config.Secret == "" && config.Port == "" && config.Username == "" && config.Password == "" && os.Getenv("SMTP_FROM") == "" {
		return EmailConfig{}, nil
	}
	if config.Port == "" {
		config.Port = "465"
	}
	port, err := strconv.Atoi(config.Port)
	if err != nil || port < 1 || port > 65535 || config.Host == "" || config.From == "" ||
		len(config.Secret) < 32 || (config.Username == "") != (config.Password == "") {
		return EmailConfig{}, fmt.Errorf("set SMTP_HOST, SMTP_FROM and EMAIL_CODE_SECRET (at least 32 characters); SMTP_USERNAME and SMTP_PASSWORD must be configured together")
	}
	return config, nil
}

type SMTPSender struct{ config EmailConfig }

func (s SMTPSender) SendCode(ctx context.Context, email, purpose, code string) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	dialer := tls.Dialer{Config: &tls.Config{ServerName: s.config.Host, MinVersion: tls.VersionTLS12}}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(s.config.Host, s.config.Port))
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, s.config.Host)
	if err != nil {
		return err
	}
	if s.config.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.config.Username, s.config.Password, s.config.Host)); err != nil {
			return err
		}
	}
	if err := client.Mail(s.config.From); err != nil {
		return err
	}
	if err := client.Rcpt(email); err != nil {
		return err
	}
	data, err := client.Data()
	if err != nil {
		return err
	}
	action := "sign in to Our Place"
	if purpose == "bind" {
		action = "link your email to Our Place"
	}
	if _, err := fmt.Fprintf(data, "From: %s\r\nTo: %s\r\nSubject: Our Place verification code\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nUse %s to %s. The code expires in 10 minutes.\r\n",
		s.config.From, email, time.Now().Format(time.RFC1123Z), code, action); err != nil {
		return err
	}
	return data.Close()
}
