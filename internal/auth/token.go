package auth

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

var (
	ErrNotAuthenticated = errors.New("not authenticated: run 'oc auth login' first")
	ErrRefreshFailed    = errors.New("token refresh failed: please re-authenticate")
)

type TokenPair struct {
	AccessToken  string `yaml:"access_token" json:"access_token"`
	RefreshToken string `yaml:"refresh_token" json:"refresh_token"`
	RefreshID    string `yaml:"refresh_id" json:"refresh_id"`
}

type tokenFile struct {
	TokenPair `yaml:",inline"`
}

type jwtPayload struct {
	Exp int64 `json:"exp"`
}

func configDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "originclouds"), nil
}

func configFilePath() (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.yml"), nil
}

func ensureConfigDir() (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return dir, nil
}

func LoadTokenPair() (*TokenPair, error) {
	path, err := configFilePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotAuthenticated
		}
		return nil, err
	}
	var tf tokenFile
	if err := yaml.Unmarshal(data, &tf); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}
	if tf.AccessToken == "" {
		return nil, ErrNotAuthenticated
	}
	return &tf.TokenPair, nil
}

func SaveTokenPair(pair *TokenPair) error {
	dir, err := ensureConfigDir()
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "config.yml")
	tf := tokenFile{TokenPair: *pair}
	data, err := yaml.Marshal(&tf)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func DeleteTokenPair() error {
	path, err := configFilePath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func GetValidAccessToken(client *Client) (string, error) {
	if token := os.Getenv("OC_ACCESS_TOKEN"); token != "" {
		return token, nil
	}
	pair, err := LoadTokenPair()
	if err != nil {
		return "", err
	}
	if isTokenExpired(pair.AccessToken) {
		newPair, err := client.RefreshToken(pair.RefreshToken)
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrRefreshFailed, err)
		}
		if err := SaveTokenPair(newPair); err != nil {
			return "", err
		}
		return newPair.AccessToken, nil
	}
	return pair.AccessToken, nil
}

func TokenExpiresAt(token string) (time.Time, error) {
	parts := splitJWT(token)
	if len(parts) != 3 {
		return time.Time{}, errors.New("invalid token format")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid token payload: %w", err)
	}
	var claims jwtPayload
	if err := json.Unmarshal(payload, &claims); err != nil {
		return time.Time{}, fmt.Errorf("invalid token claims: %w", err)
	}
	if claims.Exp == 0 {
		return time.Time{}, errors.New("token has no exp claim")
	}
	return time.Unix(claims.Exp, 0), nil
}

func isTokenExpired(token string) bool {
	t, err := TokenExpiresAt(token)
	if err != nil {
		return true
	}
	return time.Now().After(t)
}

func splitJWT(token string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(token); i++ {
		if token[i] == '.' {
			parts = append(parts, token[start:i])
			start = i + 1
		}
	}
	if start < len(token) {
		parts = append(parts, token[start:])
	}
	return parts
}
