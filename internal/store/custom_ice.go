package store

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	CustomICEModeOff        = "off"
	CustomICEModeCustomOnly = "custom_only"
	CustomICEModeMerge      = "merge"

	CustomTURNAuthSecret = "secret"
	CustomTURNAuthStatic = "static"
)

type CustomTURNNode struct {
	Host       string   `json:"host"`
	Label      string   `json:"label,omitempty"`
	URLs       []string `json:"urls"`
	MaxKbps    int      `json:"max_kbps,omitempty"`
	AuthType   string   `json:"auth_type"`
	AuthSecret string   `json:"auth_secret,omitempty"`
	Username   string   `json:"username,omitempty"`
	Password   string   `json:"password,omitempty"`
}

type CustomICEConfig struct {
	Mode      string           `json:"mode"`
	STUNURLs  []string         `json:"stun_urls,omitempty"`
	TurnNodes []CustomTURNNode `json:"turn_nodes,omitempty"`
	UpdatedAt time.Time        `json:"updated_at,omitempty"`
}

func DefaultCustomICEConfig() CustomICEConfig {
	return CustomICEConfig{Mode: CustomICEModeOff}
}

func deriveCustomICEKey(keyMaterial string) ([]byte, error) {
	if strings.TrimSpace(keyMaterial) == "" {
		return nil, errors.New("custom ICE encryption key material is required")
	}
	h := sha256.New()
	_, _ = h.Write([]byte("deskpeer:user-custom-ice:v1:"))
	_, _ = h.Write([]byte(keyMaterial))
	return h.Sum(nil), nil
}

func encryptCustomICEPayload(userID string, cfg CustomICEConfig, keyMaterial string) ([]byte, error) {
	key, err := deriveCustomICEKey(keyMaterial)
	if err != nil {
		return nil, err
	}
	plain, err := json.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("marshal custom ICE config: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}
	aad := []byte("user_custom_ice:" + userID)
	ciphertext := gcm.Seal(nonce, nonce, plain, aad)
	return ciphertext, nil
}

func decryptCustomICEPayload(userID string, raw []byte, keyMaterial string) (CustomICEConfig, error) {
	key, err := deriveCustomICEKey(keyMaterial)
	if err != nil {
		return CustomICEConfig{}, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return CustomICEConfig{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return CustomICEConfig{}, err
	}
	nonceSize := gcm.NonceSize()
	if len(raw) <= nonceSize {
		return CustomICEConfig{}, errors.New("corrupted custom ICE payload")
	}
	nonce, ciphertext := raw[:nonceSize], raw[nonceSize:]
	aad := []byte("user_custom_ice:" + userID)
	plain, err := gcm.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return CustomICEConfig{}, fmt.Errorf("decrypt custom ICE config: %w", err)
	}
	var cfg CustomICEConfig
	if err := json.Unmarshal(plain, &cfg); err != nil {
		return CustomICEConfig{}, fmt.Errorf("unmarshal custom ICE config: %w", err)
	}
	return cfg, nil
}

func (s *Store) GetUserCustomICE(ctx context.Context, userID, keyMaterial string) (CustomICEConfig, error) {
	var mode string
	var enc []byte
	var updatedUnix int64
	err := s.db.QueryRowContext(ctx,
		`SELECT mode, payload_enc, updated_at FROM user_custom_ice WHERE user_id = ?`,
		userID,
	).Scan(&mode, &enc, &updatedUnix)
	if errors.Is(err, sql.ErrNoRows) {
		return DefaultCustomICEConfig(), nil
	}
	if err != nil {
		return CustomICEConfig{}, fmt.Errorf("query user custom ICE: %w", err)
	}
	cfg, err := decryptCustomICEPayload(userID, enc, keyMaterial)
	if err != nil {
		return CustomICEConfig{}, err
	}
	if cfg.Mode == "" {
		cfg.Mode = mode
	}
	if updatedUnix > 0 {
		cfg.UpdatedAt = time.Unix(updatedUnix, 0).UTC()
	}
	return cfg, nil
}

func (s *Store) SetUserCustomICE(ctx context.Context, userID string, cfg CustomICEConfig, keyMaterial string) (CustomICEConfig, error) {
	now := time.Now().UTC()
	cfg.UpdatedAt = now
	enc, err := encryptCustomICEPayload(userID, cfg, keyMaterial)
	if err != nil {
		return CustomICEConfig{}, err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO user_custom_ice (user_id, mode, payload_enc, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			mode = excluded.mode,
			payload_enc = excluded.payload_enc,
			updated_at = excluded.updated_at
	`, userID, cfg.Mode, enc, now.Unix())
	if err != nil {
		return CustomICEConfig{}, fmt.Errorf("upsert user custom ICE: %w", err)
	}
	return cfg, nil
}

func (s *Store) DeleteUserCustomICE(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM user_custom_ice WHERE user_id = ?`, userID)
	if err != nil {
		return fmt.Errorf("delete user custom ICE: %w", err)
	}
	return nil
}
