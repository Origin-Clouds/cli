package auth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const DefaultAPIBaseURL = "http://localhost:8085/api/v1"

func apiBaseURL() string {
	if url := os.Getenv("OC_API_URL"); url != "" {
		return strings.TrimRight(url, "/")
	}
	return DefaultAPIBaseURL
}

type Client struct {
	baseURL    string
	httpClient *http.Client
}

type apiResponse struct {
	Status  string          `json:"status"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type CreateCLISessionResponse struct {
	SessionID       string `json:"session_id"`
	VerificationURL string `json:"verification_url"`
}

type PollCLISessionResponse struct {
	Status    string     `json:"status"`
	TokenPair *TokenPair `json:"token_pair,omitempty"`
}

func NewClient() *Client {
	return &Client{
		baseURL: apiBaseURL(),
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *Client) CreateCLISession() (*CreateCLISessionResponse, error) {
	resp, err := c.httpClient.Post(c.baseURL+"/auth/cli-sessions", "application/json", nil)
	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}
	defer resp.Body.Close()

	var env apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if env.Status != "ok" {
		return nil, fmt.Errorf("create session: %s", env.Message)
	}

	var result CreateCLISessionResponse
	if err := json.Unmarshal(env.Data, &result); err != nil {
		return nil, fmt.Errorf("parse session data: %w", err)
	}
	return &result, nil
}

func (c *Client) PollCLISession(sessionID string) (*PollCLISessionResponse, error) {
	url := fmt.Sprintf("%s/auth/cli-sessions/%s/status", c.baseURL, sessionID)
	resp, err := c.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("poll session: %w", err)
	}
	defer resp.Body.Close()

	var env apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if env.Status != "ok" {
		return nil, fmt.Errorf("poll session: %s", env.Message)
	}

	var result PollCLISessionResponse
	if err := json.Unmarshal(env.Data, &result); err != nil {
		return nil, fmt.Errorf("parse poll data: %w", err)
	}
	return &result, nil
}

func (c *Client) RefreshToken(refreshToken string) (*TokenPair, error) {
	body := map[string]string{"token": refreshToken}
	payload, _ := json.Marshal(body)

	resp, err := c.httpClient.Post(c.baseURL+"/auth/refresh-token", "application/json", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("refresh token: %w", err)
	}
	defer resp.Body.Close()

	var env apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if env.Status != "ok" {
		return nil, fmt.Errorf("refresh token: %s", env.Message)
	}

	var refreshResp struct {
		TokenPair *TokenPair `json:"token_pair"`
	}
	if err := json.Unmarshal(env.Data, &refreshResp); err != nil {
		return nil, fmt.Errorf("parse token data: %w", err)
	}
	if refreshResp.TokenPair == nil {
		return nil, fmt.Errorf("refresh token: no token pair in response")
	}
	return refreshResp.TokenPair, nil
}

func (c *Client) GetProfile(accessToken string) (map[string]any, error) {
	req, err := http.NewRequest("GET", c.baseURL+"/profile/me", nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get profile: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read profile: %w", err)
	}

	var env apiResponse
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if env.Status != "ok" {
		return nil, fmt.Errorf("get profile: %s", env.Message)
	}

	var result map[string]any
	if err := json.Unmarshal(env.Data, &result); err != nil {
		return nil, fmt.Errorf("parse profile: %w", err)
	}
	return result, nil
}
