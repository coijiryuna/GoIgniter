package controllers

import (
	"errors"
	"fmt"
	"goigniter/system"
	"image"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "image/jpeg"
	_ "image/png"
)

const (
	avatarMaxBytes  int64 = 5 << 20
	avatarMaxWidth        = 4096
	avatarMaxHeight       = 4096
	avatarMaxPixels int64 = 16 << 20
)

type AvatarUploadPolicy struct {
	MaxBytes         int64
	AllowedMIMETypes []string
	MaxWidth         int
	MaxHeight        int
	MaxPixels        int64
}

// ProfileController manages authenticated profile data and avatars.
type ProfileController struct {
	system.BaseController
	Storage               system.UploadStorage
	AvatarUploadDirectory string
	AvatarPolicy          AvatarUploadPolicy
}

func (p *ProfileController) Show() {
	_, _, user, ok := p.currentUser()
	if !ok {
		return
	}
	message := ""
	if p.Request.URL.Query().Get("avatar") == "updated" {
		message = "Avatar berhasil diperbarui."
	}
	p.renderProfile(http.StatusOK, user, message)
}

func (p *ProfileController) UpdateAvatar() {
	userID, db, user, ok := p.currentUser()
	if !ok {
		return
	}

	file, header, err := p.Request.FormFile("avatar")
	if err != nil {
		p.renderProfile(http.StatusBadRequest, user, "Pilih file avatar JPEG atau PNG.")
		return
	}
	defer file.Close()

	policy := p.avatarPolicy()
	if header.Size > policy.MaxBytes {
		p.renderProfile(http.StatusRequestEntityTooLarge, user, "Ukuran avatar melebihi batas yang diizinkan.")
		return
	}
	if err := validateAvatarImage(file, policy); err != nil {
		if errors.Is(err, system.ErrInvalidUpload) {
			p.renderProfile(http.StatusBadRequest, user, "File harus berupa gambar JPEG atau PNG yang valid.")
			return
		}
		slog.Error("profile: failed to inspect avatar", "request_id", system.RequestIDFromRequest(p.Request), "error", err)
		p.renderProfile(http.StatusInternalServerError, user, "Avatar gagal diproses.")
		return
	}
	storage := p.uploadStorage()
	filename, err := storage.Save(file, header, system.UploadConfig{
		Directory:        p.avatarDirectory(),
		MaxBytes:         policy.MaxBytes,
		AllowedMIMETypes: policy.AllowedMIMETypes,
	})
	if err != nil {
		if errors.Is(err, system.ErrUploadTooLarge) {
			p.renderProfile(http.StatusRequestEntityTooLarge, user, "Ukuran avatar melebihi batas yang diizinkan.")
			return
		}
		if errors.Is(err, system.ErrInvalidUpload) {
			p.renderProfile(http.StatusBadRequest, user, "File harus berupa gambar JPEG atau PNG yang valid.")
			return
		}
		slog.Error("profile: failed to save avatar", "request_id", system.RequestIDFromRequest(p.Request), "error", err)
		p.renderProfile(http.StatusInternalServerError, user, "Avatar gagal disimpan.")
		return
	}

	affected, err := db.Table("users").Update(userID, "id", map[string]any{
		"avatar_filename": filename,
		"updated_at":      time.Now(),
	})
	if err != nil {
		if cleanupErr := storage.Delete(filename); cleanupErr != nil && !errors.Is(cleanupErr, os.ErrNotExist) {
			slog.Error("profile: failed to remove unreferenced avatar", "request_id", system.RequestIDFromRequest(p.Request), "error", cleanupErr)
		}
		slog.Error("profile: failed to update user avatar", "request_id", system.RequestIDFromRequest(p.Request), "error", err)
		p.renderProfile(http.StatusInternalServerError, user, "Avatar gagal disimpan.")
		return
	}
	if affected == 0 {
		if cleanupErr := storage.Delete(filename); cleanupErr != nil && !errors.Is(cleanupErr, os.ErrNotExist) {
			slog.Error("profile: failed to remove unreferenced avatar", "request_id", system.RequestIDFromRequest(p.Request), "error", cleanupErr)
		}
		p.renderProfile(http.StatusNotFound, user, "Profil tidak ditemukan.")
		return
	}

	oldFilename := columnString(user["avatar_filename"])
	if validAvatarFilename(oldFilename) && oldFilename != filename {
		if err := storage.Delete(oldFilename); err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Error("profile: failed to remove previous avatar", "request_id", system.RequestIDFromRequest(p.Request), "error", err)
		}
	}
	http.Redirect(p.Writer, p.Request, "/profile?avatar=updated", http.StatusSeeOther)
}

func (p *ProfileController) Avatar() {
	_, _, user, ok := p.currentUser()
	if !ok {
		return
	}

	filename := columnString(user["avatar_filename"])
	if !validAvatarFilename(filename) {
		http.NotFound(p.Writer, p.Request)
		return
	}
	file, err := p.uploadStorage().Open(filename)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(p.Writer, p.Request)
			return
		}
		slog.Error("profile: failed to open avatar", "request_id", system.RequestIDFromRequest(p.Request), "error", err)
		http.Error(p.Writer, "Avatar tidak tersedia", http.StatusInternalServerError)
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		slog.Error("profile: failed to read avatar metadata", "request_id", system.RequestIDFromRequest(p.Request), "error", err)
		http.Error(p.Writer, "Avatar tidak tersedia", http.StatusInternalServerError)
		return
	}
	if !info.Mode().IsRegular() {
		http.NotFound(p.Writer, p.Request)
		return
	}

	contentType := "image/jpeg"
	if strings.HasSuffix(filename, ".png") {
		contentType = "image/png"
	}
	p.Writer.Header().Set("Content-Type", contentType)
	p.Writer.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, filename))
	p.Writer.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(p.Writer, p.Request, filename, info.ModTime(), file)
}

func (p *ProfileController) currentUser() (int, *system.DB, map[string]any, bool) {
	userIDValue, exists, err := system.DefaultServerSessions().Get(p.Request, "user_id")
	if err != nil {
		slog.Error("profile: session unavailable", "request_id", system.RequestIDFromRequest(p.Request), "error", err)
		_ = p.JSON(http.StatusServiceUnavailable, map[string]string{"error": "Layanan sementara tidak tersedia"})
		return 0, nil, nil, false
	}
	userID, err := strconv.Atoi(userIDValue)
	if !exists || err != nil || userID < 1 {
		_ = p.JSON(http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return 0, nil, nil, false
	}

	db, err := system.DefaultDBContext(p.Request.Context())
	if err != nil {
		slog.Error("profile: database unavailable", "request_id", system.RequestIDFromRequest(p.Request), "error", err)
		_ = p.JSON(http.StatusInternalServerError, map[string]string{"error": "Layanan sementara tidak tersedia"})
		return 0, nil, nil, false
	}
	rows, err := db.Table("users").Select("id", "avatar_filename").Where("id", userID).Limit(1).Get()
	if err != nil {
		slog.Error("profile: user lookup failed", "request_id", system.RequestIDFromRequest(p.Request), "error", err)
		_ = p.JSON(http.StatusInternalServerError, map[string]string{"error": "Layanan sementara tidak tersedia"})
		return 0, nil, nil, false
	}
	if len(rows) == 0 {
		_ = p.JSON(http.StatusNotFound, map[string]string{"error": "Profil tidak ditemukan"})
		return 0, nil, nil, false
	}
	return userID, db, rows[0], true
}

func (p *ProfileController) renderProfile(status int, user map[string]any, message string) {
	if status != http.StatusOK {
		p.Writer.WriteHeader(status)
	}
	err := p.RenderView("profile.html", map[string]any{
		"CSRFToken": system.CSRFTokenFromRequest(p.Request),
		"HasAvatar": validAvatarFilename(columnString(user["avatar_filename"])),
		"Message":   message,
	})
	if err != nil {
		slog.Error("profile: failed to render profile page", "request_id", system.RequestIDFromRequest(p.Request), "error", err)
	}
}

func (p *ProfileController) avatarDirectory() string {
	if p.AvatarUploadDirectory != "" {
		return p.AvatarUploadDirectory
	}
	return "writable/uploads/avatars"
}

func (p *ProfileController) uploadStorage() system.UploadStorage {
	if p.Storage != nil {
		return p.Storage
	}
	return system.LocalUploadStorage{Directory: p.avatarDirectory()}
}

func (p *ProfileController) avatarPolicy() AvatarUploadPolicy {
	policy := p.AvatarPolicy
	if policy.MaxBytes <= 0 {
		policy.MaxBytes = avatarMaxBytes
	}
	if len(policy.AllowedMIMETypes) == 0 {
		policy.AllowedMIMETypes = []string{"image/jpeg", "image/png"}
	}
	if policy.MaxWidth <= 0 {
		policy.MaxWidth = avatarMaxWidth
	}
	if policy.MaxHeight <= 0 {
		policy.MaxHeight = avatarMaxHeight
	}
	if policy.MaxPixels <= 0 {
		policy.MaxPixels = avatarMaxPixels
	}
	return policy
}

func validAvatarFilename(filename string) bool {
	if len(filename) != 36 {
		return false
	}
	if filepath.Base(filename) != filename || (filepath.Ext(filename) != ".jpg" && filepath.Ext(filename) != ".png") {
		return false
	}
	for _, char := range filename[:32] {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') {
			return false
		}
	}
	return true
}

func columnString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case []byte:
		return string(typed)
	default:
		return ""
	}
}

func validateAvatarImage(file io.ReadSeeker, policy AvatarUploadPolicy) error {
	config, format, err := image.DecodeConfig(file)
	_, seekErr := file.Seek(0, io.SeekStart)
	if seekErr != nil {
		return seekErr
	}
	if err != nil || (format != "jpeg" && format != "png") {
		return system.ErrInvalidUpload
	}
	mimeType := "image/jpeg"
	if format == "png" {
		mimeType = "image/png"
	}
	allowed := false
	for _, candidate := range policy.AllowedMIMETypes {
		if strings.EqualFold(candidate, mimeType) {
			allowed = true
			break
		}
	}
	if !allowed {
		return system.ErrInvalidUpload
	}
	if config.Width < 1 || config.Height < 1 ||
		config.Width > policy.MaxWidth || config.Height > policy.MaxHeight ||
		int64(config.Width) > policy.MaxPixels/int64(config.Height) {
		return system.ErrInvalidUpload
	}
	return nil
}
