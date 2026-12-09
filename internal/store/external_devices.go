package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ShareDevice stores a persistent anonymous host registered without an account,
// giving it a stable 9-digit permanent device_code across restarts.
type ShareDevice struct {
	ID         string
	Name       string
	Platform   string
	PublicKey  string
	DeviceCode string
	TokenHash  string
	CreatedAt  time.Time
	LastSeenAt time.Time
}

// ToDevice converts a persistent anonymous ShareDevice into a Device view.
func (d ShareDevice) ToDevice() Device {
	seen := d.LastSeenAt
	return Device{
		ID:         d.ID,
		Name:       d.Name,
		Platform:   d.Platform,
		PublicKey:  d.PublicKey,
		Role:       DeviceRoleTarget,
		DeviceCode: d.DeviceCode,
		AuthPolicy: "attended",
		CreatedAt:  d.CreatedAt,
		LastSeenAt: &seen,
	}
}

// ExternalDeviceGrant records a cross-account (or signed-in -> anonymous host)
// long-term device link so a controller user can see live online status and
// reconnect from their Workbench / My Devices list.
type ExternalDeviceGrant struct {
	ID                string
	ControllerUserID  string
	ControllerEmail   string
	TargetDeviceID    string
	TargetOwnerUserID string
	TargetDeviceCode  string
	Alias             string
	GroupName         string
	Favorite          bool
	GrantMode         string // "approval" or "trusted"
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

func normalizeGrantMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), "trusted") {
		return "trusted"
	}
	return "approval"
}

func (s *Store) ensureExternalDeviceTables(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS share_devices (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			platform TEXT NOT NULL,
			public_key TEXT NOT NULL,
			device_code TEXT NOT NULL UNIQUE,
			token_hash TEXT NOT NULL UNIQUE,
			created_at INTEGER NOT NULL,
			last_seen_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_share_devices_code ON share_devices(device_code)`,
		`CREATE INDEX IF NOT EXISTS idx_share_devices_token ON share_devices(token_hash)`,
		`CREATE TABLE IF NOT EXISTS external_device_grants (
			id TEXT PRIMARY KEY,
			controller_user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			controller_email TEXT NOT NULL DEFAULT '',
			target_device_id TEXT NOT NULL,
			target_owner_user_id TEXT NOT NULL DEFAULT '',
			target_device_code TEXT NOT NULL DEFAULT '',
			alias TEXT NOT NULL DEFAULT '',
			group_name TEXT NOT NULL DEFAULT '',
			favorite INTEGER NOT NULL DEFAULT 0,
			grant_mode TEXT NOT NULL DEFAULT 'approval',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			UNIQUE(controller_user_id, target_device_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_ext_grants_controller ON external_device_grants(controller_user_id, updated_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_ext_grants_target ON external_device_grants(target_device_id, updated_at DESC)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("ensure external device tables: %w", err)
		}
	}
	return nil
}

// CreateShareDevice inserts a new persistent anonymous share target with a globally unique 9-digit device_code.
func (s *Store) CreateShareDevice(ctx context.Context, id, name, platform, publicKey, tokenHash string) (ShareDevice, error) {
	now := time.Now().UTC()
	for attempt := 0; attempt < 32; attempt++ {
		code, err := generateDeviceCode()
		if err != nil {
			return ShareDevice{}, err
		}
		exists, err := s.DeviceCodeExists(ctx, code)
		if err != nil {
			return ShareDevice{}, err
		}
		if exists {
			continue
		}
		_, err = s.db.ExecContext(ctx,
			`INSERT INTO share_devices(id,name,platform,public_key,device_code,token_hash,created_at,last_seen_at) VALUES(?,?,?,?,?,?,?,?)`,
			id, name, platform, publicKey, code, tokenHash, now.Unix(), now.Unix(),
		)
		if err != nil {
			if isUniqueConstraintError(err) {
				continue
			}
			return ShareDevice{}, fmt.Errorf("insert share device: %w", err)
		}
		return ShareDevice{
			ID:         id,
			Name:       name,
			Platform:   platform,
			PublicKey:  publicKey,
			DeviceCode: code,
			TokenHash:  tokenHash,
			CreatedAt:  now,
			LastSeenAt: now,
		}, nil
	}
	return ShareDevice{}, errors.New("could not allocate unique share device code")
}

func scanShareDevice(scanner interface{ Scan(dest ...any) error }) (ShareDevice, error) {
	var d ShareDevice
	var createdUnix, seenUnix int64
	if err := scanner.Scan(&d.ID, &d.Name, &d.Platform, &d.PublicKey, &d.DeviceCode, &d.TokenHash, &createdUnix, &seenUnix); err != nil {
		return ShareDevice{}, err
	}
	d.CreatedAt = time.Unix(createdUnix, 0).UTC()
	d.LastSeenAt = time.Unix(seenUnix, 0).UTC()
	return d, nil
}

const shareDeviceSelectCols = `id,name,platform,public_key,device_code,token_hash,created_at,last_seen_at`

func (s *Store) GetShareDeviceByTokenHash(ctx context.Context, tokenHash string) (ShareDevice, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+shareDeviceSelectCols+` FROM share_devices WHERE token_hash = ?`, tokenHash)
	d, err := scanShareDevice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ShareDevice{}, ErrNotFound
	}
	return d, err
}

func (s *Store) GetShareDeviceByID(ctx context.Context, id string) (ShareDevice, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+shareDeviceSelectCols+` FROM share_devices WHERE id = ?`, id)
	d, err := scanShareDevice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ShareDevice{}, ErrNotFound
	}
	return d, err
}

func (s *Store) GetShareDeviceByCode(ctx context.Context, code string) (ShareDevice, error) {
	code = strings.TrimSpace(code)
	if len(code) != 9 {
		return ShareDevice{}, ErrNotFound
	}
	row := s.db.QueryRowContext(ctx, `SELECT `+shareDeviceSelectCols+` FROM share_devices WHERE device_code = ?`, code)
	d, err := scanShareDevice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ShareDevice{}, ErrNotFound
	}
	return d, err
}

func (s *Store) UpdateShareDeviceMeta(ctx context.Context, id, name, platform string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE share_devices SET name = ?, platform = ?, last_seen_at = ? WHERE id = ?`,
		name, platform, time.Now().UTC().Unix(), id,
	)
	return err
}

func (s *Store) TouchShareDevice(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE share_devices SET last_seen_at = ? WHERE id = ?`, time.Now().UTC().Unix(), id)
	return err
}

func (s *Store) shareDeviceCodeExists(ctx context.Context, code string) (bool, error) {
	var marker int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM share_devices WHERE device_code = ? LIMIT 1`, code).Scan(&marker)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

const extGrantSelectCols = `id,controller_user_id,controller_email,target_device_id,target_owner_user_id,target_device_code,alias,group_name,favorite,grant_mode,created_at,updated_at`

func scanExternalGrant(scanner interface{ Scan(dest ...any) error }) (ExternalDeviceGrant, error) {
	var g ExternalDeviceGrant
	var fav int
	var createdUnix, updatedUnix int64
	if err := scanner.Scan(
		&g.ID, &g.ControllerUserID, &g.ControllerEmail,
		&g.TargetDeviceID, &g.TargetOwnerUserID, &g.TargetDeviceCode,
		&g.Alias, &g.GroupName, &fav, &g.GrantMode,
		&createdUnix, &updatedUnix,
	); err != nil {
		return ExternalDeviceGrant{}, err
	}
	g.Favorite = fav != 0
	g.GrantMode = normalizeGrantMode(g.GrantMode)
	g.CreatedAt = time.Unix(createdUnix, 0).UTC()
	g.UpdatedAt = time.Unix(updatedUnix, 0).UTC()
	return g, nil
}

// UpsertExternalGrant inserts or updates a controller -> target external grant.
// When preserveTrusted is true, an existing "trusted" grant is not downgraded to "approval"
// by a bookmark re-add.
func (s *Store) UpsertExternalGrant(ctx context.Context, g ExternalDeviceGrant, preserveTrusted bool) (ExternalDeviceGrant, error) {
	now := time.Now().UTC()
	g.GrantMode = normalizeGrantMode(g.GrantMode)
	if strings.TrimSpace(g.ID) == "" {
		g.ID = "grant-" + newID()
	}
	existing, err := s.GetExternalGrant(ctx, g.ControllerUserID, g.TargetDeviceID)
	if err == nil {
		nextMode := g.GrantMode
		if preserveTrusted && existing.GrantMode == "trusted" && nextMode == "approval" {
			nextMode = "trusted"
		}
		alias := existing.Alias
		if strings.TrimSpace(g.Alias) != "" {
			alias = strings.TrimSpace(g.Alias)
		}
		code := existing.TargetDeviceCode
		if strings.TrimSpace(g.TargetDeviceCode) != "" {
			code = strings.TrimSpace(g.TargetDeviceCode)
		}
		email := existing.ControllerEmail
		if strings.TrimSpace(g.ControllerEmail) != "" {
			email = strings.TrimSpace(g.ControllerEmail)
		}
		_, err = s.db.ExecContext(ctx,
			`UPDATE external_device_grants SET controller_email = ?, target_device_code = ?, alias = ?, grant_mode = ?, updated_at = ? WHERE id = ?`,
			email, code, alias, nextMode, now.Unix(), existing.ID,
		)
		if err != nil {
			return ExternalDeviceGrant{}, err
		}
		return s.GetExternalGrantByID(ctx, existing.ID)
	}
	if !errors.Is(err, ErrNotFound) {
		return ExternalDeviceGrant{}, err
	}
	fav := 0
	if g.Favorite {
		fav = 1
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO external_device_grants(id,controller_user_id,controller_email,target_device_id,target_owner_user_id,target_device_code,alias,group_name,favorite,grant_mode,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		g.ID, g.ControllerUserID, strings.TrimSpace(g.ControllerEmail),
		g.TargetDeviceID, g.TargetOwnerUserID, strings.TrimSpace(g.TargetDeviceCode),
		strings.TrimSpace(g.Alias), strings.TrimSpace(g.GroupName), fav, g.GrantMode,
		now.Unix(), now.Unix(),
	)
	if err != nil {
		return ExternalDeviceGrant{}, err
	}
	return s.GetExternalGrantByID(ctx, g.ID)
}

func (s *Store) GetExternalGrant(ctx context.Context, controllerUserID, targetDeviceID string) (ExternalDeviceGrant, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+extGrantSelectCols+` FROM external_device_grants WHERE controller_user_id = ? AND target_device_id = ?`,
		controllerUserID, targetDeviceID,
	)
	g, err := scanExternalGrant(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ExternalDeviceGrant{}, ErrNotFound
	}
	return g, err
}

func (s *Store) GetExternalGrantByID(ctx context.Context, grantID string) (ExternalDeviceGrant, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+extGrantSelectCols+` FROM external_device_grants WHERE id = ?`,
		grantID,
	)
	g, err := scanExternalGrant(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ExternalDeviceGrant{}, ErrNotFound
	}
	return g, err
}

func (s *Store) ListExternalGrantsForController(ctx context.Context, controllerUserID string) ([]ExternalDeviceGrant, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+extGrantSelectCols+` FROM external_device_grants WHERE controller_user_id = ? ORDER BY updated_at DESC`,
		controllerUserID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExternalDeviceGrant
	for rows.Next() {
		g, err := scanExternalGrant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) ListExternalGrantsForTarget(ctx context.Context, targetDeviceID string) ([]ExternalDeviceGrant, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+extGrantSelectCols+` FROM external_device_grants WHERE target_device_id = ? ORDER BY updated_at DESC`,
		targetDeviceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExternalDeviceGrant
	for rows.Next() {
		g, err := scanExternalGrant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) ListExternalGrantsForOwner(ctx context.Context, ownerUserID string) ([]ExternalDeviceGrant, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+extGrantSelectCols+` FROM external_device_grants WHERE target_owner_user_id = ? ORDER BY updated_at DESC`,
		ownerUserID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExternalDeviceGrant
	for rows.Next() {
		g, err := scanExternalGrant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) UpdateExternalGrantMetadata(ctx context.Context, controllerUserID, targetDeviceID string, alias, groupName *string, favorite *bool) (ExternalDeviceGrant, error) {
	g, err := s.GetExternalGrant(ctx, controllerUserID, targetDeviceID)
	if err != nil {
		return ExternalDeviceGrant{}, err
	}
	if alias != nil {
		g.Alias = strings.TrimSpace(*alias)
	}
	if groupName != nil {
		g.GroupName = strings.TrimSpace(*groupName)
	}
	if favorite != nil {
		g.Favorite = *favorite
	}
	fav := 0
	if g.Favorite {
		fav = 1
	}
	_, err = s.db.ExecContext(ctx,
		`UPDATE external_device_grants SET alias = ?, group_name = ?, favorite = ?, updated_at = ? WHERE id = ?`,
		g.Alias, g.GroupName, fav, time.Now().UTC().Unix(), g.ID,
	)
	if err != nil {
		return ExternalDeviceGrant{}, err
	}
	return s.GetExternalGrantByID(ctx, g.ID)
}

func (s *Store) DeleteExternalGrant(ctx context.Context, grantID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM external_device_grants WHERE id = ?`, grantID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteExternalGrantForController(ctx context.Context, controllerUserID, targetDeviceID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM external_device_grants WHERE controller_user_id = ? AND target_device_id = ?`, controllerUserID, targetDeviceID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
