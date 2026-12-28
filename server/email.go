package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log"
	"math/big"
	"net/mail"
	"regexp"
	"strings"
	"time"
)

const (
	emailCodeTTL      = 10 * time.Minute
	emailCodeAttempts = 5
)

type EmailSender interface {
	SendCode(ctx context.Context, email, purpose, code string) error
}

type EmailAuth struct {
	service    *Service
	secret     []byte
	sender     EmailSender
	deliveries chan struct{}
}

func newEmailAuth(service *Service, secret string, sender EmailSender) *EmailAuth {
	return &EmailAuth{service: service, secret: []byte(secret), sender: sender, deliveries: make(chan struct{}, 8)}
}

func (a *EmailAuth) requestLoginCode(c emailChallenge) error {
	// Keep account lookup and delivery outside the HTTP response path.
	select {
	case a.deliveries <- struct{}{}:
	default:
		return apiError(503, "EMAIL_BUSY", "暂时无法发送验证码，请稍后重试")
	}
	go func() {
		defer func() { <-a.deliveries }()
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		if err := a.requestCode(ctx, c); err != nil {
			log.Printf("email login code request failed: %T", err)
		}
	}()
	return nil
}

type emailChallenge struct {
	email     string
	purpose   string
	requester string
}

var emailCodePattern = regexp.MustCompile("^[0-9]{6}$")
var emailAddressPattern = regexp.MustCompile("^[!-~]+$")

func normalizeEmail(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	address, err := mail.ParseAddress(value)
	if err != nil || len(value) > 254 || address.Address != value || !emailAddressPattern.MatchString(value) {
		return ""
	}
	return value
}

func (a *EmailAuth) digest(message string) []byte {
	mac := hmac.New(sha256.New, a.secret)
	_, _ = mac.Write([]byte(message))
	return mac.Sum(nil)
}

func (a *EmailAuth) codeDigest(c emailChallenge, nonce, code string) []byte {
	return a.digest(strings.Join([]string{"otp", c.email, c.purpose, c.requester, nonce, code}, "\x00"))
}

func (a *EmailAuth) mailboxLimitKey(c emailChallenge) string {
	return "email:mailbox:" + c.purpose + ":" + hex.EncodeToString(a.digest("mailbox\x00"+c.email))
}

func (a *EmailAuth) requestCode(ctx context.Context, c emailChallenge) error {
	db := a.service.db
	if c.purpose == "login" {
		var userID string
		err := db.QueryRowContext(ctx, "SELECT user_id FROM user_emails WHERE email=?", c.email).Scan(&userID)
		if isNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
	}
	number, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", number.Int64())
	nonce, err := randomHex(16)
	if err != nil {
		return err
	}
	now := a.service.nowMS()
	if _, err := db.ExecContext(ctx, "DELETE FROM email_codes WHERE expires_at<=?", now); err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO email_codes(email,purpose,requester,nonce,digest,expires_at,attempts)
VALUES(?,?,?,?,?,?,0) ON CONFLICT(email,purpose,requester) DO UPDATE SET
nonce=excluded.nonce,digest=excluded.digest,expires_at=excluded.expires_at,attempts=0`,
		c.email, c.purpose, c.requester, nonce, a.codeDigest(c, nonce, code), now+emailCodeTTL.Milliseconds())
	if err != nil {
		return err
	}
	if err := a.sender.SendCode(ctx, c.email, c.purpose, code); err != nil {
		// A disconnected HTTP client must not prevent cleanup. The nonce protects any replacement code.
		cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, deleteErr := db.ExecContext(cleanup, "DELETE FROM email_codes WHERE email=? AND purpose=? AND requester=? AND nonce=?", c.email, c.purpose, c.requester, nonce); deleteErr != nil {
			log.Printf("email code cleanup failed: %T", deleteErr)
		}
		log.Printf("email delivery failed: %T", err)
		if c.purpose == "bind" {
			return apiError(503, "EMAIL_DELIVERY_FAILED", "暂时无法发送验证码，请稍后重试")
		}
	}
	return nil
}

func (a *EmailAuth) verifyCode(tx *sql.Tx, c emailChallenge, code string) error {
	invalid := apiError(401, "EMAIL_CODE_INVALID", "验证码错误或已失效，请重新获取")
	var nonce string
	var digest []byte
	var expires int64
	var attempts int
	err := tx.QueryRow("SELECT nonce,digest,expires_at,attempts FROM email_codes WHERE email=? AND purpose=? AND requester=?",
		c.email, c.purpose, c.requester).Scan(&nonce, &digest, &expires, &attempts)
	if isNotFound(err) {
		return invalid
	}
	if err != nil {
		return err
	}
	if expires <= a.service.nowMS() || attempts >= emailCodeAttempts {
		return invalid
	}
	if !hmac.Equal(digest, a.codeDigest(c, nonce, code)) {
		if _, err := tx.Exec("UPDATE email_codes SET attempts=attempts+1 WHERE email=? AND purpose=? AND requester=?", c.email, c.purpose, c.requester); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		return invalid
	}
	_, err = tx.Exec("DELETE FROM email_codes WHERE email=? AND purpose=? AND requester=?", c.email, c.purpose, c.requester)
	return err
}

func (a *EmailAuth) bind(ctx context.Context, c emailChallenge, code string) (Snapshot, error) {
	tx, err := a.service.db.BeginTx(ctx, nil)
	if err != nil {
		return Snapshot{}, err
	}
	defer tx.Rollback()
	if err := a.verifyCode(tx, c, code); err != nil {
		return Snapshot{}, err
	}
	// Either the mailbox or the account can already have a binding.
	_, err = tx.Exec("INSERT INTO user_emails(email,user_id) VALUES(?,?) ON CONFLICT DO NOTHING", c.email, c.requester)
	if err != nil {
		return Snapshot{}, err
	}
	state, err := a.service.snapshot(tx, c.requester)
	if err != nil {
		return Snapshot{}, err
	}
	if err := tx.Commit(); err != nil {
		return Snapshot{}, err
	}
	if state.User.Email != c.email {
		return Snapshot{}, apiError(409, "EMAIL_BIND_CONFLICT", "该账号或邮箱已有其他绑定")
	}
	return state, nil
}

func (a *EmailAuth) login(ctx context.Context, c emailChallenge, code string) (LoginResult, error) {
	tx, err := a.service.db.BeginTx(ctx, nil)
	if err != nil {
		return LoginResult{}, err
	}
	defer tx.Rollback()
	if err := a.verifyCode(tx, c, code); err != nil {
		return LoginResult{}, err
	}
	var userID string
	err = tx.QueryRow("SELECT user_id FROM user_emails WHERE email=?", c.email).Scan(&userID)
	if isNotFound(err) && c.purpose == "register" {
		userID, err = newID()
		if err != nil {
			return LoginResult{}, err
		}
		spaceID, e := newID()
		if e != nil {
			return LoginResult{}, e
		}
		now := a.service.nowMS()
		if _, err = tx.Exec("INSERT INTO users(id,openid,created_at) VALUES(?,NULL,?)", userID, now); err != nil {
			return LoginResult{}, err
		}
		if _, err = tx.Exec("INSERT INTO spaces(id,type,owner_id,created_at) VALUES(?,'personal',?,?)", spaceID, userID, now); err != nil {
			return LoginResult{}, err
		}
		if _, err = tx.Exec("INSERT INTO space_members(space_id,user_id,type,position) VALUES(?,?,'personal',1)", spaceID, userID); err != nil {
			return LoginResult{}, err
		}
		if _, err = tx.Exec("INSERT INTO user_emails(email,user_id) VALUES(?,?)", c.email, userID); err != nil {
			return LoginResult{}, err
		}
	} else if err != nil {
		return LoginResult{}, apiError(401, "EMAIL_CODE_INVALID", "邮箱尚未注册或验证码失效")
	}

	result, err := a.service.issueSession(tx, userID)
	if err != nil {
		return LoginResult{}, err
	}
	return result, tx.Commit()
}
