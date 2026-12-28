package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

const inviteTTL = 24 * time.Hour
const sessionTTL = 30 * 24 * time.Hour

type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string { return e.Message }
func apiError(status int, code, message string) error {
	return &APIError{Status: status, Code: code, Message: message}
}

type CoupleState struct {
	Members     []PublicMember `json:"members"`
	IsPaired    bool           `json:"isPaired"`
	MemberCount int            `json:"memberCount"`
	SpaceID     *string        `json:"spaceId"`
}
type UserState struct {
	ID              string      `json:"id"`
	Gender          string      `json:"gender"`
	Username        string      `json:"username,omitempty"`
	Email           string      `json:"email,omitempty"`
	PersonalSpaceID string      `json:"personalSpaceId"`
	Couple          CoupleState `json:"couple"`
}
type InviteState struct {
	Code      string `json:"code"`
	ExpiresAt int64  `json:"expiresAt"`
}
type Snapshot struct {
	User   UserState    `json:"user"`
	Invite *InviteState `json:"invite"`
}
type LoginResult struct {
	Snapshot
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expiresAt"`
}
type Service struct {
	db  *sql.DB
	now func() time.Time
}

func NewService(db *sql.DB) *Service { return &Service{db: db, now: time.Now} }
func (s *Service) nowMS() int64      { return s.now().UnixMilli() }
func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
func newID() (string, error) {
	v, err := randomHex(16)
	if err != nil {
		return "", err
	}
	return v[:8] + "-" + v[8:12] + "-4" + v[13:16] + "-a" + v[17:20] + "-" + v[20:], nil
}
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
func isNotFound(err error) bool { return errors.Is(err, sql.ErrNoRows) }

func membership(tx *sql.Tx, userID, kind string) (string, bool, error) {
	var spaceID string
	err := tx.QueryRow("SELECT space_id FROM space_members WHERE user_id=? AND type=?", userID, kind).Scan(&spaceID)
	if isNotFound(err) {
		return "", false, nil
	}
	return spaceID, err == nil, err
}
func (s *Service) snapshot(tx *sql.Tx, userID string) (Snapshot, error) {
	personalID, hasPersonal, err := membership(tx, userID, "personal")
	if err != nil {
		return Snapshot{}, err
	}
	if !hasPersonal {
		return Snapshot{}, fmt.Errorf("user is missing a personal space")
	}
	coupleID, hasCouple, err := membership(tx, userID, "couple")
	if err != nil {
		return Snapshot{}, err
	}
	count := 0
	if hasCouple {
		if err := tx.QueryRow("SELECT COUNT(*) FROM space_members WHERE space_id=?", coupleID).Scan(&count); err != nil {
			return Snapshot{}, err
		}
	}
	var invite *InviteState
	if !hasCouple {
		var state InviteState
		err = tx.QueryRow("SELECT code,expires_at FROM invites WHERE owner_id=? AND status='pending' AND expires_at>?", userID, s.nowMS()).Scan(&state.Code, &state.ExpiresAt)
		if err == nil {
			invite = &state
		} else if !isNotFound(err) {
			return Snapshot{}, err
		}
	}
	var coupleSpace *string
	if hasCouple {
		coupleSpace = &coupleID
	}
	var email string
	if err := tx.QueryRow("SELECT email FROM user_emails WHERE user_id=?", userID).Scan(&email); err != nil && !isNotFound(err) {
		return Snapshot{}, err
	}
	var username string
	if err := tx.QueryRow("SELECT username FROM password_accounts WHERE user_id=?", userID).Scan(&username); err != nil && !isNotFound(err) {
		return Snapshot{}, err
	}
	gender := "unspecified"
	if e := tx.QueryRow("SELECT gender FROM profiles WHERE user_id=?", userID).Scan(&gender); e != nil && !isNotFound(e) {
		return Snapshot{}, e
	}
	members := []PublicMember{}
	if hasCouple {
		members, err = publicMembers(tx, coupleID)
		if err != nil {
			return Snapshot{}, err
		}
	}
	return Snapshot{User: UserState{Gender: gender, ID: userID, Username: username, Email: email, PersonalSpaceID: personalID, Couple: CoupleState{Members: members, IsPaired: count == 2, MemberCount: count, SpaceID: coupleSpace}}, Invite: invite}, nil
}

func (s *Service) Login(openid string) (LoginResult, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return LoginResult{}, err
	}
	defer tx.Rollback()
	var userID string
	err = tx.QueryRow("SELECT id FROM users WHERE openid=?", openid).Scan(&userID)
	if isNotFound(err) {
		userID, err = newID()
		if err != nil {
			return LoginResult{}, err
		}
		spaceID, e := newID()
		if e != nil {
			return LoginResult{}, e
		}
		timestamp := s.nowMS()
		if _, err = tx.Exec("INSERT INTO users(id,openid,created_at) VALUES(?,?,?)", userID, openid, timestamp); err != nil {
			return LoginResult{}, err
		}
		if _, err = tx.Exec("INSERT INTO spaces(id,type,owner_id,created_at) VALUES(?,'personal',?,?)", spaceID, userID, timestamp); err != nil {
			return LoginResult{}, err
		}
		if _, err = tx.Exec("INSERT INTO space_members(space_id,user_id,type,position) VALUES(?,?,'personal',1)", spaceID, userID); err != nil {
			return LoginResult{}, err
		}
	} else if err != nil {
		return LoginResult{}, err
	}
	result, err := s.issueSession(tx, userID)
	if err != nil {
		return LoginResult{}, err
	}
	return result, tx.Commit()
}

func (s *Service) issueSession(tx *sql.Tx, userID string) (LoginResult, error) {
	timestamp := s.nowMS()
	if _, err := tx.Exec("DELETE FROM sessions WHERE expires_at<=?", timestamp); err != nil {
		return LoginResult{}, err
	}
	if _, err := tx.Exec("DELETE FROM sessions WHERE user_id=? AND token_hash NOT IN (SELECT token_hash FROM sessions WHERE user_id=? ORDER BY created_at DESC,rowid DESC LIMIT 19)", userID, userID); err != nil {
		return LoginResult{}, err
	}
	token, err := randomHex(32)
	if err != nil {
		return LoginResult{}, err
	}
	expires := timestamp + sessionTTL.Milliseconds()
	if _, err = tx.Exec("INSERT INTO sessions(token_hash,user_id,created_at,expires_at) VALUES(?,?,?,?)", hashToken(token), userID, timestamp, expires); err != nil {
		return LoginResult{}, err
	}
	state, err := s.snapshot(tx, userID)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{Snapshot: state, Token: token, ExpiresAt: expires}, nil
}
func (s *Service) Authenticate(token string) (string, error) {
	if len(token) != 64 {
		return "", apiError(401, "UNAUTHENTICATED", "请重新登录")
	}
	if _, err := hex.DecodeString(token); err != nil {
		return "", apiError(401, "UNAUTHENTICATED", "请重新登录")
	}
	var userID string
	err := s.db.QueryRow("SELECT user_id FROM sessions WHERE token_hash=? AND expires_at>?", hashToken(token), s.nowMS()).Scan(&userID)
	if isNotFound(err) {
		return "", apiError(401, "UNAUTHENTICATED", "登录已过期，请重新登录")
	}
	return userID, err
}
func (s *Service) GetMe(userID string) (Snapshot, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return Snapshot{}, err
	}
	defer tx.Rollback()
	state, err := s.snapshot(tx, userID)
	if err != nil {
		return Snapshot{}, err
	}
	return state, tx.Commit()
}
func (s *Service) Logout(token string) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE token_hash=?", hashToken(token))
	return err
}
func (s *Service) CreateInvite(userID string) (Snapshot, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return Snapshot{}, err
	}
	defer tx.Rollback()
	if _, paired, e := membership(tx, userID, "couple"); e != nil {
		return Snapshot{}, e
	} else if paired {
		return Snapshot{}, apiError(409, "ALREADY_PAIRED", "你已经加入情侣空间")
	}
	timestamp := s.nowMS()
	var last int64
	e := tx.QueryRow("SELECT created_at FROM invites WHERE owner_id=? ORDER BY created_at DESC LIMIT 1", userID).Scan(&last)
	if e == nil && timestamp-last < 30000 {
		return Snapshot{}, apiError(429, "INVITE_RATE_LIMITED", "请等待 30 秒再重新生成邀请码")
	}
	if e != nil && !isNotFound(e) {
		return Snapshot{}, e
	}
	if _, err = tx.Exec("UPDATE invites SET status='cancelled' WHERE owner_id=? AND status='pending'", userID); err != nil {
		return Snapshot{}, err
	}
	code, e := randomHex(16)
	if e != nil {
		return Snapshot{}, e
	}
	if _, err = tx.Exec("INSERT INTO invites(code,owner_id,status,created_at,expires_at) VALUES(?,?,'pending',?,?)", code, userID, timestamp, timestamp+inviteTTL.Milliseconds()); err != nil {
		return Snapshot{}, err
	}
	state, err := s.snapshot(tx, userID)
	if err != nil {
		return Snapshot{}, err
	}
	return state, tx.Commit()
}
func (s *Service) CancelInvite(userID string) (Snapshot, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return Snapshot{}, err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("UPDATE invites SET status='cancelled' WHERE owner_id=? AND status='pending'", userID); err != nil {
		return Snapshot{}, err
	}
	state, err := s.snapshot(tx, userID)
	if err != nil {
		return Snapshot{}, err
	}
	return state, tx.Commit()
}
func (s *Service) AcceptInvite(userID, code string) (Snapshot, error) {
	code = strings.ToLower(strings.TrimSpace(code))
	if len(code) != 32 {
		return Snapshot{}, apiError(400, "BAD_REQUEST", "邀请码格式不正确")
	}
	if _, err := hex.DecodeString(code); err != nil {
		return Snapshot{}, apiError(400, "BAD_REQUEST", "邀请码格式不正确")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return Snapshot{}, err
	}
	defer tx.Rollback()
	timestamp := s.nowMS()
	var ownerID, status string
	var expires int64
	err = tx.QueryRow("SELECT owner_id,status,expires_at FROM invites WHERE code=?", code).Scan(&ownerID, &status, &expires)
	if isNotFound(err) || status != "pending" || expires <= timestamp {
		return Snapshot{}, apiError(409, "INVALID_INVITE", "邀请码已失效或已被使用，请让对方重新生成")
	}
	if err != nil {
		return Snapshot{}, err
	}
	if ownerID == userID {
		return Snapshot{}, apiError(409, "SELF_INVITE", "不能接受自己发出的邀请")
	}
	if _, paired, e := membership(tx, userID, "couple"); e != nil {
		return Snapshot{}, e
	} else if paired {
		return Snapshot{}, apiError(409, "ALREADY_PAIRED", "你已经加入情侣空间")
	}
	if _, paired, e := membership(tx, ownerID, "couple"); e != nil {
		return Snapshot{}, e
	} else if paired {
		return Snapshot{}, apiError(409, "INVALID_INVITE", "邀请方已经加入情侣空间")
	}
	spaceID, e := newID()
	if e != nil {
		return Snapshot{}, e
	}
	if _, err = tx.Exec("INSERT INTO spaces(id,type,owner_id,created_at) VALUES(?,'couple',?,?)", spaceID, ownerID, timestamp); err != nil {
		return Snapshot{}, err
	}
	if _, err = tx.Exec("INSERT INTO space_members(space_id,user_id,type,position) VALUES(? ,?,'couple',1),(?,?,'couple',2)", spaceID, ownerID, spaceID, userID); err != nil {
		return Snapshot{}, err
	}
	if _, err = tx.Exec("UPDATE invites SET status='accepted',accepted_by=?,accepted_at=? WHERE code=? AND status='pending'", userID, timestamp, code); err != nil {
		return Snapshot{}, err
	}
	if _, err = tx.Exec("UPDATE invites SET status='cancelled' WHERE owner_id=? AND status='pending'", userID); err != nil {
		return Snapshot{}, err
	}
	return s.checkSnapshot(tx, userID, spaceID)
}

func (s *Service) checkSnapshot(tx *sql.Tx, userID, spaceID string) (Snapshot, error) {
	state, err := s.snapshot(tx, userID)
	if err != nil {
		return Snapshot{}, err
	}
	if state.User.Couple.SpaceID == nil || *state.User.Couple.SpaceID != spaceID {
		return Snapshot{}, fmt.Errorf("couple membership was not committed in transaction")
	}
	if err = tx.Commit(); err != nil {
		return Snapshot{}, err
	}
	return state, nil
}
