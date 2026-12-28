package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const maxMediaBytes = 8 * 1024 * 1024

var mediaIDPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)
var mediaKeyPattern = regexp.MustCompile(`^[a-zA-Z0-9-]{16,64}$`)

func (a *API) media(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != "/api/media" && !strings.HasPrefix(r.URL.Path, "/api/media/") {
		return false
	}
	user, _, ok := a.authenticate(w, r)
	if !ok {
		return true
	}
	a.mediaMu.Lock()
	defer a.mediaMu.Unlock()
	if a.mediaDir == "" {
		writeError(w, apiError(503, "MEDIA_UNAVAILABLE", "照片存储尚未配置"))
		return true
	}
	if err := a.collectMedia(); err != nil {
		writeError(w, err)
		return true
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/media/")
	if r.Method == "GET" && mediaIDPattern.MatchString(id) {
		var owner, space, state string
		var entry sql.NullInt64
		err := a.db.QueryRow("SELECT owner_id,space_id,state,entry_id FROM media WHERE id=?", id).Scan(&owner, &space, &state, &entry)
		if err != nil && err != sql.ErrNoRows {
			writeError(w, err)
			return true
		}
		allowed := false
		if err == nil && state == "pending" {
			allowed = owner == user
		}
		if err == nil && state == "attached" && entry.Valid {
			var count int
			err = a.db.QueryRow("SELECT COUNT(*) FROM space_members WHERE space_id=? AND user_id=?", space, user).Scan(&count)
			if err != nil {
				writeError(w, err)
				return true
			}
			allowed = count == 1
		}
		if !allowed {
			writeError(w, apiError(404, "NOT_FOUND", "照片不存在或无权访问"))
			return true
		}
		f, err := os.Open(filepath.Join(a.mediaDir, id+".jpg"))
		if err != nil {
			writeError(w, apiError(404, "NOT_FOUND", "照片不可用"))
			return true
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			writeError(w, err)
			return true
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Content-Disposition", "inline")
		http.ServeContent(w, r, "photo.jpg", st.ModTime(), f)
		return true
	}
	if r.Method != "POST" || r.URL.Path != "/api/media" {
		writeError(w, apiError(405, "METHOD_NOT_ALLOWED", "请求方法不正确"))
		return true
	}
	kind := r.URL.Query().Get("kind")
	scope := moduleScope(kind)
	if kind == "periods" || scope == "" {
		writeError(w, apiError(400, "BAD_MEDIA", "照片用途无效"))
		return true
	}
	key := r.Header.Get("Idempotency-Key")
	if !mediaKeyPattern.MatchString(key) {
		writeError(w, apiError(400, "BAD_KEY", "缺少有效上传重试标识"))
		return true
	}
	var space string
	err := a.db.QueryRow("SELECT space_id FROM space_members WHERE user_id=? AND type=?", user, scope).Scan(&space)
	if err == sql.ErrNoRows {
		writeError(w, apiError(403, "NO_SPACE", "请先连接情侣空间"))
		return true
	}
	if err != nil {
		writeError(w, err)
		return true
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxMediaBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, apiError(413, "TOO_LARGE", "照片不能超过8MB"))
		return true
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil || (format != "jpeg" && format != "png") || config.Width < 1 || config.Height < 1 || config.Width > 8192 || config.Height > 8192 || int64(config.Width)*int64(config.Height) > 16000000 {
		writeError(w, apiError(400, "BAD_IMAGE", "请选择有效JPEG/PNG，最大1600万像素、单边8192"))
		return true
	}
	digest := sha256.Sum256(body)
	hash := hex.EncodeToString(digest[:])
	var previous, oldHash, state, oldKind, oldSpace string
	err = a.db.QueryRow("SELECT id,digest,state,kind,space_id FROM media WHERE owner_id=? AND key=?", user, key).Scan(&previous, &oldHash, &state, &oldKind, &oldSpace)
	if err == nil {
		if oldHash != hash || state == "garbage" || oldKind != kind || oldSpace != space {
			writeError(w, apiError(409, "KEY_REUSED", "上传标识已使用，请重新选择照片"))
			return true
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "mediaId": previous})
		return true
	}
	if err != sql.ErrNoRows {
		writeError(w, err)
		return true
	}
	var pending int
	err = a.db.QueryRow("SELECT COUNT(*) FROM media WHERE owner_id=? AND state='pending'", user).Scan(&pending)
	if err != nil {
		writeError(w, err)
		return true
	}
	if pending >= 20 {
		writeError(w, apiError(429, "MEDIA_LIMIT", "未保存照片过多，请稍后重试"))
		return true
	}
	decoded, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		writeError(w, apiError(400, "BAD_IMAGE", "照片无法解码"))
		return true
	}
	var encoded bytes.Buffer
	if err = jpeg.Encode(&encoded, decoded, &jpeg.Options{Quality: 88}); err != nil {
		writeError(w, err)
		return true
	}
	id, err = randomHex(16)
	if err != nil {
		writeError(w, err)
		return true
	}
	if err = os.MkdirAll(a.mediaDir, 0700); err != nil {
		writeError(w, err)
		return true
	}
	// A random private file is durable before its DB row can be committed. Startup
	// recovery removes crash orphans after the pending upload grace period.
	file := filepath.Join(a.mediaDir, id+".jpg")
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		writeError(w, err)
		return true
	}
	_, err = f.Write(encoded.Bytes())
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = syncDirectory(a.mediaDir)
	}
	if err != nil {
		_ = os.Remove(file)
		writeError(w, err)
		return true
	}
	_, err = a.db.Exec("INSERT INTO media(id,owner_id,space_id,kind,key,digest,state,created_at) VALUES(?,?,?,?,?,?,'pending',?)", id, user, space, kind, key, hash, a.service.nowMS())
	if err != nil {
		_ = os.Remove(file)
		writeError(w, err)
		return true
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "mediaId": id})
	return true
}
func syncDirectory(path string) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}

// Call at startup or under mediaMu. Garbage tombstones retain retry keys.
func (a *API) collectMedia() error {
	if a.mediaDir == "" {
		return nil
	}
	cutoff := a.service.nowMS() - int64(24*time.Hour/time.Millisecond)
	if _, err := a.db.Exec("UPDATE media SET state='garbage',entry_id=NULL WHERE state='pending' AND created_at<?", cutoff); err != nil {
		return err
	}
	rows, err := a.db.Query("SELECT id FROM media WHERE state='garbage'")
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			break
		}
		ids = append(ids, id)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if !mediaIDPattern.MatchString(id) {
			return fmt.Errorf("invalid stored media id")
		}
		err = os.Remove(filepath.Join(a.mediaDir, id+".jpg"))
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	files, err := os.ReadDir(a.mediaDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".jpg") {
			continue
		}
		id := strings.TrimSuffix(f.Name(), ".jpg")
		if !mediaIDPattern.MatchString(id) {
			continue
		}
		info, e := f.Info()
		if e != nil {
			return e
		}
		if info.ModTime().UnixMilli() >= cutoff {
			continue
		}
		var count int
		if e = a.db.QueryRow("SELECT COUNT(*) FROM media WHERE id=?", id).Scan(&count); e != nil {
			return e
		}
		if count == 0 {
			if e = os.Remove(filepath.Join(a.mediaDir, f.Name())); e != nil && !os.IsNotExist(e) {
				return e
			}
		}
	}
	return nil
}
