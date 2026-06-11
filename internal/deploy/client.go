package deploy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"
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
	token      string
	httpClient *http.Client
}

type apiResponse struct {
	Status  string          `json:"status"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type DeployUploadResponse struct {
	DeploymentID string `json:"deployment_id"`
}

type DeployStatusResponse struct {
	ID       string `json:"deployment_id"`
	Status   string `json:"status"`
	Progress int    `json:"progress"`
	URL      string `json:"url,omitempty"`
	Message  string `json:"message,omitempty"`
}

func NewClient(token string) *Client {
	return &Client{
		baseURL: apiBaseURL(),
		token:   token,
		httpClient: &http.Client{
			Timeout: 10 * time.Minute,
		},
	}
}

func (c *Client) Upload(ctx context.Context, r io.Reader, size int64, name, env string, memory int) (*DeployUploadResponse, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)

	fw, err := w.CreateFormFile("file", "project.tar.gz")
	if err != nil {
		return nil, fmt.Errorf("create form file: %w", err)
	}
	if _, err := io.Copy(fw, r); err != nil {
		return nil, fmt.Errorf("copy file: %w", err)
	}

	w.WriteField("name", name)
	w.WriteField("env", env)
	w.WriteField("memory", strconv.Itoa(memory))
	w.Close()

	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/deployments", &buf)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("upload: %w", err)
	}
	defer resp.Body.Close()

	var envResp apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&envResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if envResp.Status != "ok" {
		return nil, fmt.Errorf("upload: %s", envResp.Message)
	}

	var result DeployUploadResponse
	if err := json.Unmarshal(envResp.Data, &result); err != nil {
		return nil, fmt.Errorf("parse upload response: %w", err)
	}
	if result.DeploymentID == "" {
		return nil, fmt.Errorf("upload: no deployment_id in response")
	}
	return &result, nil
}

func (c *Client) PollStatus(ctx context.Context, deployID string) (*DeployStatusResponse, error) {
	url := fmt.Sprintf("%s/deployments/%s/status", c.baseURL, deployID)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("poll status: %w", err)
	}
	defer resp.Body.Close()

	var envResp apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&envResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if envResp.Status != "ok" {
		return nil, fmt.Errorf("poll status: %s", envResp.Message)
	}

	var result DeployStatusResponse
	if err := json.Unmarshal(envResp.Data, &result); err != nil {
		return nil, fmt.Errorf("parse status: %w", err)
	}
	return &result, nil
}
