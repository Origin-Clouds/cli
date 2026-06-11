internal/
    ├── deploy/
    │   ├── archive.go        # tarball creation + .deployignore
    │   ├── upload.go         # authenticated upload client
    │   └── progress.go       # progress tracking
    ├── auth/
    │   └── token.go          # auth token management
    server/
    └── handler/
        └── deploy.go         # upload endpoint handler


1.⁠ ⁠.deployignore Parser + Directory Walker (archive.go)

package deploy

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/gobwas/glob"
)

// ignoreList parses .deployignore and matches paths
type ignoreList struct {
	patterns []glob.Glob
}

var defaultIgnored = []string{
	".git", ".git/**",
	"node_modules", "node_modules/**",
	".env", ".env.*",           // never upload secrets
	"*/.log",
	"dist", "dist/**",
	"build", "build/**",
	".DS_Store",
}

func loadIgnoreList(rootDir string) (*ignoreList, error) {
	il := &ignoreList{}

	// Always apply defaults
	for _, p := range defaultIgnored {
		g, err := glob.Compile(p, '/')
		if err != nil {
			return nil, err
		}
		il.patterns = append(il.patterns, g)
	}

	// Load .deployignore if present
	ignorePath := filepath.Join(rootDir, ".deployignore")
	data, err := os.ReadFile(ignorePath)
	if err != nil {
		if os.IsNotExist(err) {
			return il, nil // no file, just use defaults
		}
		return nil, err
	}

	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// Support both "foo" and "foo/**" style patterns
		patterns := []string{line}
		if !strings.Contains(line, "*") {
			patterns = append(patterns, line+"/**") // auto-expand dirs
		}
		for _, p := range patterns {
			g, err := glob.Compile(p, '/')
			if err != nil {
				continue // skip malformed patterns
			}
			il.patterns = append(il.patterns, g)
		}
	}
	return il, nil
}

func (il *ignoreList) Match(relPath string) bool {
	relPath = filepath.ToSlash(relPath)
	for _, g := range il.patterns {
		if g.Match(relPath) {
			return true
		}
	}
	return false
}

// ArchiveOptions controls tarball creation
type ArchiveOptions struct {
	RootDir     string
	MaxBytes    int64         // 0 = no limit; recommend 100MB default
	OnFile      func(path string, size int64) // progress callback per file
}

// CreateArchive walks rootDir, applies ignore rules, and writes a .tar.gz
// to the returned ReadCloser (streamed — no temp file needed).
// The caller must close the reader when done.
func CreateArchive(opts ArchiveOptions) (io.ReadCloser, int64, error) {
	if opts.MaxBytes == 0 {
		opts.MaxBytes = 100 * 1024 * 1024 // 100MB default
	}

	ignores, err := loadIgnoreList(opts.RootDir)
	if err != nil {
		return nil, 0, err
	}

	// Collect files first so we can report accurate totals
	type entry struct {
		absPath string
		relPath string
		info    fs.FileInfo
	}
	var entries []entry
	var totalSize int64

	err = filepath.WalkDir(opts.RootDir, func(absPath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		relPath, err := filepath.Rel(opts.RootDir, absPath)
		if err != nil {
			return err
		}
		relPath = filepath.ToSlash(relPath)

		if relPath == "." {
			return nil
		}

		if ignores.Match(relPath) {
			if d.IsDir() {
				return filepath.SkipDir // prune entire directory
			}
			return nil
		}

		if d.IsDir() {
			return nil // directories are implicit in tar
		}

		info, err := d.Info()
		if err != nil {
			return err
		}

		totalSize += info.Size()
		if totalSize > opts.MaxBytes {
			return fmt.Errorf("project exceeds size limit of %s (reduce size or update .deployignore)",
				formatBytes(opts.MaxBytes))
		}

		entries = append(entries, entry{absPath, relPath, info})
		return nil
	})
	if err != nil {
		return nil, 0, err
	}

	// Stream: pipe writer → gzip → tar, reader returned to caller
	pr, pw := io.Pipe()

	go func() {
		gw, _ := gzip.NewWriterLevel(pw, gzip.BestSpeed) // BestSpeed: fast compress, ~30% smaller
		tw := tar.NewWriter(gw)

		for _, e := range entries {
			if opts.OnFile != nil {
				opts.OnFile(e.relPath, e.info.Size())
			}

			hdr := &tar.Header{
				Name:    e.relPath,
				Size:    e.info.Size(),
				Mode:    int64(e.info.Mode()),
				ModTime: e.info.ModTime(),
			}

			if err := tw.WriteHeader(hdr); err != nil {
				pw.CloseWithError(err)
				return
			}

			f, err := os.Open(e.absPath)
			if err != nil {
				pw.CloseWithError(err)
				return
			}

			if _, err := io.Copy(tw, f); err != nil {
				f.Close()
				pw.CloseWithError(err)
				return
			}
			f.Close()
		}

		tw.Close()
		gw.Close()
		pw.Close()
	}()

	return pr, totalSize, nil
}

func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}


2.⁠ ⁠Progress Tracker (progress.go)

package deploy

import (
	"fmt"
	"io"
	"sync/atomic"
	"time"
)

type ProgressReader struct {
	r         io.Reader
	uploaded  atomic.Int64
	total     int64
	startTime time.Time
	onUpdate  func(uploaded, total int64, rate float64)
}

func NewProgressReader(r io.Reader, total int64, onUpdate func(uploaded, total int64, rate float64)) *ProgressReader {
	return &ProgressReader{
		r:         r,
		total:     total,
		startTime: time.Now(),
		onUpdate:  onUpdate,
	}
}

func (pr *ProgressReader) Read(p []byte) (int, error) {
	n, err := pr.r.Read(p)
	if n > 0 {
		uploaded := pr.uploaded.Add(int64(n))
		elapsed := time.Since(pr.startTime).Seconds()
		rate := float64(uploaded) / elapsed // bytes/sec
		if pr.onUpdate != nil {
			pr.onUpdate(uploaded, pr.total, rate)
		}
	}
	return n, err
}

// DefaultProgressPrinter prints a simple terminal progress line
func DefaultProgressPrinter(uploaded, total int64, rate float64) {
	pct := float64(uploaded) / float64(total) * 100
	rateMB := rate / (1024 * 1024)

	bar := progressBar(int(pct), 30)
	fmt.Printf("\r  Uploading  [%s] %.0f%%  %s/s  %s / %s   ",
		bar,
		pct,
		formatBytes(int64(rateMB*1024*1024)),
		formatBytes(uploaded),
		formatBytes(total),
	)
	if uploaded >= total {
		fmt.Println() // newline when done
	}
}

func progressBar(pct, width int) string {
	filled := pct * width / 100
	bar := make([]byte, width)
	for i := range bar {
		if i < filled {
			bar[i] = '='
		} else if i == filled {
			bar[i] = '>'
		} else {
			bar[i] = ' '
		}
	}
	return string(bar)
}


3.⁠ ⁠Authenticated Upload Client (upload.go)

package deploy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	BaseURL    string
	Token      string       // Bearer token
	HTTPClient *http.Client
}

func NewClient(baseURL, token string) *Client {
	return &Client{
		BaseURL: baseURL,
		Token:   token,
		HTTPClient: &http.Client{
			Timeout: 10 * time.Minute, // long timeout for large uploads
		},
	}
}

type DeployOptions struct {
	ProjectDir string
	Env        map[string]string // key=value env vars (encrypted server-side)
	Runtime    string            // "go", "node", "python"
	Region     string
}

type DeployResponse struct {
	DeployID  string ⁠ json:"deploy_id" ⁠
	StatusURL string ⁠ json:"status_url" ⁠
	LogsURL   string ⁠ json:"logs_url" ⁠
}

func (c *Client) Deploy(ctx context.Context, opts DeployOptions) (*DeployResponse, error) {
	// 1. Create archive (streamed, no temp file)
	var fileCount int
	archive, rawSize, err := CreateArchive(ArchiveOptions{
		RootDir:  opts.ProjectDir,
		MaxBytes: 100 * 1024 * 1024,
		OnFile: func(path string, size int64) {
			fileCount++
		},
	})
	if err != nil {
		return nil, fmt.Errorf("archiving project: %w", err)
	}
	defer archive.Close()

	fmt.Printf("  Deploying %d files (%s uncompressed)\n", fileCount, formatBytes(rawSize))

	// 2. Wrap with progress tracking
	// Note: rawSize is uncompressed; compressed will be smaller.
	// We use it as an upper bound for the progress bar.
	progress := NewProgressReader(archive, rawSize, DefaultProgressPrinter)

	// 3. Build request
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.BaseURL+"/v1/deploy", progress)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/x-tar+gzip")
	req.Header.Set("X-Deploy-Runtime", opts.Runtime)
	req.Header.Set("X-Deploy-Region", opts.Region)

	// Encode env vars as JSON header (small, avoid multipart overhead)
	if len(opts.Env) > 0 {
		envJSON, err := json.Marshal(opts.Env)
		if err != nil {
			return nil, err
		}
		req.Header.Set("X-Deploy-Env", string(envJSON))
		// NOTE: In production, send env vars in a separate encrypted endpoint
		// or use TLS + server-side envelope encryption (KMS). Never log this header.
	}

	// Transfer-Encoding: chunked (no Content-Length since stream size is unknown post-gzip)
	req.ContentLength = -1
	req.TransferEncoding = []string{"chunked"}

	// 4. Send
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("upload failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusAccepted {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("server error %d: %s", resp.StatusCode, body)
	}

	var deployResp DeployResponse
	if err := json.NewDecoder(resp.Body).Decode(&deployResp); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}

	return &deployResp, nil
}

// StreamLogs tails deploy logs over SSE until deployment completes or fails
func (c *Client) StreamLogs(ctx context.Context, logsURL string, w io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, logsURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			w.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	return nil
}


4.⁠ ⁠Server-side Upload Handler (server/handler/deploy.go)

package handler

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yourorg/yourapp/auth"
	"github.com/yourorg/yourapp/deploy"
)

const (
	maxUploadBytes = 150 * 1024 * 1024 // 150MB compressed ceiling
	deployBaseDir  = "/var/deploys"
)

type DeployHandler struct {
	Auth    *auth.Verifier
	Queue   deploy.JobQueue
}

func (h *DeployHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// 1. Authenticate
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	claims, err := h.Auth.Verify(token)
	if err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	// 2. Cap incoming stream size
	limited := http.MaxBytesReader(w, r.Body, maxUploadBytes)

	// 3. Stream-extract the tarball — no writing to a temp file
	deployID := newDeployID()
	destDir := filepath.Join(deployBaseDir, claims.UserID, deployID, "app")

	if err := os.MkdirAll(destDir, 0755); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	checksum, fileCount, err := extractTar(limited, destDir)
	if err != nil {
		os.RemoveAll(destDir)
		http.Error(w, fmt.Sprintf("extraction failed: %v", err), http.StatusBadRequest)
		return
	}

	// 4. Parse metadata from headers
	runtime := r.Header.Get("X-Deploy-Runtime")
	region := r.Header.Get("X-Deploy-Region")
	var env map[string]string
	if envHeader := r.Header.Get("X-Deploy-Env"); envHeader != "" {
		json.Unmarshal([]byte(envHeader), &env)
		// TODO: Envelope-encrypt env vars before persisting
	}

	// 5. Enqueue deploy job (non-blocking)
	job := deploy.Job{
		ID:        deployID,
		UserID:    claims.UserID,
		AppDir:    destDir,
		Runtime:   runtime,
		Region:    region,
		Env:       env,
		Checksum:  checksum,
		FileCount: fileCount,
		CreatedAt: time.Now(),
	}
	if err := h.Queue.Enqueue(job); err != nil {
		http.Error(w, "queue unavailable", http.StatusServiceUnavailable)
		return
	}

	// 6. Respond immediately — client polls/streams logs separately
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]string{
		"deploy_id":  deployID,
		"status_url": fmt.Sprintf("/v1/deploy/%s/status", deployID),
		"logs_url":   fmt.Sprintf("/v1/deploy/%s/logs", deployID),
	})
}

// extractTar streams and extracts a .tar.gz, returning sha256 checksum and file count.
// Enforces path traversal protection and symlink restrictions.
func extractTar(r io.Reader, destDir string) (checksum string, fileCount int, err error) {
	hash := sha256.New()
	tr := io.TeeReader(r, hash)

	gr, err := gzip.NewReader(tr)
	if err != nil {
		return "", 0, fmt.Errorf("invalid gzip: %w", err)
	}
	defer gr.Close()

	tw := tar.NewReader(gr)
	const maxFileSize = 50 * 1024 * 1024 // 50MB per file

	for {
		hdr, err := tw.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", 0, fmt.Errorf("tar read: %w", err)
		}

		// --- Security: path traversal guard ---
		cleanName := filepath.Clean(hdr.Name)
		if strings.HasPrefix(cleanName, "..") || filepath.IsAbs(cleanName) {
			return "", 0, fmt.Errorf("unsafe path in archive: %s", hdr.Name)
		}

		// No symlinks — they can escape the sandbox
		if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
			continue // silently skip
		}

		destPath := filepath.Join(destDir, cleanName)

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(destPath, 0755); err != nil {
				return "", 0, err
			}
		case tar.TypeReg:
			if hdr.Size > maxFileSize {
				return "", 0, fmt.Errorf("file %s exceeds 50MB limit", hdr.Name)
			}
			if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
				return "", 0, err
			}
			f, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode)&0755)
			if err != nil {
				return "", 0, err
			}
			// LimitReader guards against zip bombs / oversized files
			if _, err := io.Copy(f, io.LimitReader(tw, maxFileSize+1)); err != nil {
				f.Close()
				return "", 0, err
			}
			f.Close()
			fileCount++
		}
	}

	return hex.EncodeToString(hash.Sum(nil)), fileCount, nil
}

func newDeployID() string {
	b := make([]byte, 8)
	// Use crypto/rand in production
	return hex.EncodeToString(b)
}


5.⁠ ⁠CLI Entry Point (cmd/deploy.go)

package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/yourorg/sdk/auth"
	"github.com/yourorg/sdk/deploy"
)

func RunDeploy(projectDir string) error {
	token, err := auth.LoadToken() // reads from ~/.config/yourapp/token
	if err != nil {
		return fmt.Errorf("not logged in — run ⁠ yourapp login ⁠ first")
	}

	client := deploy.NewClient("https://api.yourapp.dev", token)

	fmt.Printf("→ Deploying %s\n", projectDir)

	resp, err := client.Deploy(context.Background(), deploy.DeployOptions{
		ProjectDir: projectDir,
		Runtime:    detectRuntime(projectDir), // looks for go.mod, package.json, etc.
		Region:     "us-east-1",
	})
	if err != nil {
		return err
	}

	fmt.Printf("✓ Upload complete — deploy ID: %s\n", resp.DeployID)
	fmt.Println("→ Building...")

	return client.StreamLogs(context.Background(), resp.LogsURL, os.Stdout)
}

func detectRuntime(dir string) string {
	checks := map[string]string{
		"go.mod":       "go",
		"package.json": "node",
		"requirements.txt": "python",
		"Cargo.toml":   "rust",
	}
	for file, runtime := range checks {
		if _, err := os.Stat(dir + "/" + file); err == nil {
			return runtime
		}
	}
	return "unknown"
}


Key Design Decisions Summary



|Decision             |Choice                         |Why                                                   |
|---------------------|-------------------------------|------------------------------------------------------|
|Temp file for tarball|No — pipe stream               |Zero disk I/O on client, lower memory                 |
|Compression level    |⁠ BestSpeed ⁠                    |~30% smaller, negligible CPU vs network time          |
|Upload encoding      |Chunked transfer               |No need to buffer full archive to get Content-Length  |
|Path traversal       |⁠ filepath.Clean ⁠ + prefix check|Prevents ⁠ ../../etc/passwd ⁠ attacks                   |
|Symlinks             |Silently skipped               |Can escape chroot/rootfs boundaries                   |
|Zip bomb protection  |⁠ LimitReader ⁠ per file         |Caps decompressed size regardless of compressed size  |
|Env vars             |JSON header                    |Simple for now; move to encrypted endpoint before prod|
|Deploy response      |⁠ 202 Accepted ⁠ + IDs           |Non-blocking; client streams logs separately          |