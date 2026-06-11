package deploy

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	gitignore "github.com/sabhiram/go-gitignore"
)

func ignoreFilePath(root string) string {
	p := filepath.Join(root, ".deployignore")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	p = filepath.Join(root, ".gitignore")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}

func CreateTarball(root string, w io.Writer) (int64, error) {
	ignoreFile := ignoreFilePath(root)
	if ignoreFile == "" {
		fmt.Fprintf(os.Stderr, "Warning: no .deployignore or .gitignore found, packaging all files\n")
	}

	var matcher *gitignore.GitIgnore
	if ignoreFile != "" {
		var err error
		matcher, err = gitignore.CompileIgnoreFile(ignoreFile)
		if err != nil {
			return 0, fmt.Errorf("compile ignore file: %w", err)
		}
	}

	gw := gzip.NewWriter(w)
	defer gw.Close()

	tw := tar.NewWriter(gw)
	defer tw.Close()

	var total int64

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}

		if matcher != nil && matcher.MatchesPath(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return err
		}

		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name = rel
		if d.IsDir() {
			header.Name += "/"
		}

		if err := tw.WriteHeader(header); err != nil {
			return fmt.Errorf("write header for %s: %w", rel, err)
		}

		if !d.IsDir() {
			f, err := os.Open(path)
			if err != nil {
				return fmt.Errorf("open %s: %w", rel, err)
			}
			n, err := io.Copy(tw, f)
			f.Close()
			if err != nil {
				return fmt.Errorf("write %s: %w", rel, err)
			}
			total += n
		}

		return nil
	})

	return total, err
}
