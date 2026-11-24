package store

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
)

const (
	defaultPageLimit = 50
	maxPageLimit     = 500
)

var (
	ErrNotFound      = errors.New("store: not found")
	ErrTokenInvalid  = errors.New("store: pairing token invalid")
	ErrInvalidCursor = errors.New("store: invalid cursor")
)

type Project struct {
	ID          string
	Name        string
	Path        string
	VCSType     string
	ForgeType   string
	ForgeRemote string
	UpdatedAt   int64
}

type Session struct {
	ID              string
	ProjectID       string
	AgentID         string
	ModelID         string
	WorktreePath    string
	Branch          string
	Status          string
	NativeSessionID string
	LastEventID     int64
	UpdatedAt       int64
}

type SessionFilter struct {
	ProjectID string
	Status    string
	Cursor    string
	Limit     int
}

type PairingToken struct {
	TokenHash string
	ExpiresAt int64
	UsedAt    *int64
}

type Device struct {
	ID            string
	Name          string
	TailscaleUser string
	CookieHash    string
	ExpiresAt     int64
	RevokedAt     *int64
}

type Store interface {
	DB() *sql.DB
	Close() error

	GetOwner(ctx context.Context) (string, error)
	SetOwnerIfEmpty(ctx context.Context, ownerLogin string) (bool, error)

	CreateProject(ctx context.Context, p Project) error
	GetProject(ctx context.Context, id string) (Project, error)
	ListProjects(ctx context.Context, cursor string, limit int) ([]Project, string, error)
	UpdateProjectPath(ctx context.Context, id, newPath string) error

	CreateSession(ctx context.Context, sess Session) error
	GetSession(ctx context.Context, id string) (Session, error)
	UpdateSessionStatus(ctx context.Context, id, status string) error
	ListSessions(ctx context.Context, filter SessionFilter) ([]Session, string, error)

	CreatePairingToken(ctx context.Context, token PairingToken) error
	ConsumePairingToken(ctx context.Context, tokenHash string) error

	CreateDevice(ctx context.Context, d Device) error
	GetDeviceByCookieHash(ctx context.Context, cookieHash string) (Device, error)
	ListDevices(ctx context.Context) ([]Device, error)
	RevokeDevice(ctx context.Context, id string) error
}

func normalizePageLimit(limit int) int {
	if limit <= 0 {
		return defaultPageLimit
	}
	if limit > maxPageLimit {
		return maxPageLimit
	}
	return limit
}

func encodeKeysetCursor(updatedAt int64, id string) string {
	raw := strconv.FormatInt(updatedAt, 10) + ":" + id
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeKeysetCursor(cursor string) (int64, string, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0, "", ErrInvalidCursor
	}
	tsPart, id, ok := strings.Cut(string(decoded), ":")
	if !ok || id == "" {
		return 0, "", ErrInvalidCursor
	}
	updatedAt, err := strconv.ParseInt(tsPart, 10, 64)
	if err != nil {
		return 0, "", ErrInvalidCursor
	}
	return updatedAt, id, nil
}
