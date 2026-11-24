package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (s *SQLiteStore) GetOwner(ctx context.Context) (string, error) {
	var owner string
	err := s.db.QueryRowContext(ctx, `SELECT owner_login FROM daemon_meta WHERE id = 1`).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get owner: %w", err)
	}
	return owner, nil
}

func (s *SQLiteStore) SetOwnerIfEmpty(ctx context.Context, ownerLogin string) (bool, error) {
	if strings.TrimSpace(ownerLogin) == "" {
		return false, errors.New("store: owner login must not be empty")
	}

	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO daemon_meta (id, owner_login, schema_version, updated_at)
		VALUES (1, ?, 0, ?)
		ON CONFLICT(id) DO UPDATE SET
			owner_login = excluded.owner_login,
			updated_at = excluded.updated_at
		WHERE daemon_meta.owner_login = ''
	`, ownerLogin, now)
	if err != nil {
		return false, fmt.Errorf("set owner: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("set owner rows affected: %w", err)
	}
	return rows > 0, nil
}

func (s *SQLiteStore) CreateProject(ctx context.Context, p Project) error {
	if p.UpdatedAt == 0 {
		p.UpdatedAt = time.Now().Unix()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO projects (id, name, path, vcs_type, forge_type, forge_remote, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, p.ID, p.Name, p.Path, p.VCSType, p.ForgeType, p.ForgeRemote, p.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create project %q: %w", p.ID, err)
	}
	return nil
}

func (s *SQLiteStore) GetProject(ctx context.Context, id string) (Project, error) {
	var p Project
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, path, vcs_type, forge_type, forge_remote, updated_at
		FROM projects
		WHERE id = ?
	`, id).Scan(
		&p.ID,
		&p.Name,
		&p.Path,
		&p.VCSType,
		&p.ForgeType,
		&p.ForgeRemote,
		&p.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	if err != nil {
		return Project{}, fmt.Errorf("get project %q: %w", id, err)
	}
	return p, nil
}

func (s *SQLiteStore) ListProjects(ctx context.Context, cursor string, limit int) ([]Project, string, error) {
	pageLimit := normalizePageLimit(limit)

	query := `
		SELECT id, name, path, vcs_type, forge_type, forge_remote, updated_at
		FROM projects
	`
	args := make([]any, 0, 3)

	if cursor != "" {
		cursorTS, cursorID, err := decodeKeysetCursor(cursor)
		if err != nil {
			return nil, "", err
		}
		query += ` WHERE (updated_at, id) < (?, ?)`
		args = append(args, cursorTS, cursorID)
	}

	query += ` ORDER BY updated_at DESC, id DESC LIMIT ?`
	args = append(args, pageLimit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list projects: %w", err)
	}
	defer rows.Close()

	projects := make([]Project, 0, pageLimit)
	for rows.Next() {
		var p Project
		if err := rows.Scan(
			&p.ID,
			&p.Name,
			&p.Path,
			&p.VCSType,
			&p.ForgeType,
			&p.ForgeRemote,
			&p.UpdatedAt,
		); err != nil {
			return nil, "", fmt.Errorf("scan project: %w", err)
		}
		projects = append(projects, p)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("iterate projects: %w", err)
	}

	var nextCursor string
	if len(projects) > pageLimit {
		projects = projects[:pageLimit]
		last := projects[pageLimit-1]
		nextCursor = encodeKeysetCursor(last.UpdatedAt, last.ID)
	}
	return projects, nextCursor, nil
}

func (s *SQLiteStore) UpdateProjectPath(ctx context.Context, id, newPath string) error {
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `
		UPDATE projects
		SET path = ?, updated_at = ?
		WHERE id = ?
	`, newPath, now, id)
	if err != nil {
		return fmt.Errorf("update project %q path: %w", id, err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update project %q path rows affected: %w", id, err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}
