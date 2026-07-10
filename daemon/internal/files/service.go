package files

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Config struct {
	Root               string
	MaxPreviewBytes    int64
	MaxSearchResults   int
	MaxSearchFileBytes int64
}

type Service struct {
	root               string
	maxPreviewBytes    int64
	maxSearchResults   int
	maxSearchFileBytes int64
}

type Entry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Kind  string `json:"kind"`
	Bytes int64  `json:"bytes"`
}

type Preview struct {
	Path      string `json:"path"`
	Content   string `json:"content"`
	Bytes     int64  `json:"bytes"`
	Truncated bool   `json:"truncated"`
}

type SearchResult struct {
	Path  string `json:"path"`
	Score int    `json:"score"`
}

func NewService(config Config) *Service {
	maxPreviewBytes := config.MaxPreviewBytes
	if maxPreviewBytes <= 0 {
		maxPreviewBytes = 64 * 1024
	}
	maxSearchResults := config.MaxSearchResults
	if maxSearchResults <= 0 {
		maxSearchResults = 50
	}
	maxSearchFileBytes := config.MaxSearchFileBytes
	if maxSearchFileBytes <= 0 {
		maxSearchFileBytes = 1024 * 1024
	}

	root, err := filepath.Abs(config.Root)
	if err != nil {
		root = config.Root
	}

	return &Service{
		root:               filepath.Clean(root),
		maxPreviewBytes:    maxPreviewBytes,
		maxSearchResults:   maxSearchResults,
		maxSearchFileBytes: maxSearchFileBytes,
	}
}

func (s *Service) Resolve(logicalPath string) (string, error) {
	cleanPath := filepath.Clean(filepath.FromSlash(logicalPath))
	if cleanPath == "." {
		cleanPath = ""
	}
	if filepath.IsAbs(cleanPath) {
		return "", errors.New("logical path must be relative")
	}

	resolved := filepath.Clean(filepath.Join(s.root, cleanPath))
	if !isInsideRoot(s.root, resolved) {
		return "", errors.New("path is outside workspace root")
	}

	return resolved, nil
}

func (s *Service) List(logicalPath string) ([]Entry, error) {
	resolved, err := s.Resolve(logicalPath)
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(resolved)
	if err != nil {
		return nil, err
	}

	result := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() && shouldSkipDirectory(entry.Name()) {
			continue
		}

		info, err := entry.Info()
		if err != nil {
			return nil, err
		}

		childPath := filepath.ToSlash(filepath.Join(logicalPath, entry.Name()))
		kind := "file"
		if entry.IsDir() {
			kind = "directory"
		}

		result = append(result, Entry{
			Name:  entry.Name(),
			Path:  strings.TrimPrefix(childPath, "./"),
			Kind:  kind,
			Bytes: info.Size(),
		})
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].Kind != result[j].Kind {
			return result[i].Kind == "directory"
		}
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})

	return result, nil
}

func (s *Service) Preview(logicalPath string) (Preview, error) {
	resolved, err := s.Resolve(logicalPath)
	if err != nil {
		return Preview{}, err
	}

	info, err := os.Stat(resolved)
	if err != nil {
		return Preview{}, err
	}
	if info.IsDir() {
		return Preview{}, errors.New("cannot preview a directory")
	}

	content, err := os.ReadFile(resolved)
	if err != nil {
		return Preview{}, err
	}

	truncated := int64(len(content)) > s.maxPreviewBytes
	if truncated {
		content = content[:s.maxPreviewBytes]
	}

	return Preview{
		Path:      filepath.ToSlash(logicalPath),
		Content:   string(content),
		Bytes:     info.Size(),
		Truncated: truncated,
	}, nil
}

func (s *Service) Search(query string) ([]SearchResult, error) {
	query = strings.TrimSpace(strings.ToLower(query))
	if query == "" {
		return []SearchResult{}, nil
	}

	var results []SearchResult
	err := filepath.WalkDir(s.root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != s.root && shouldSkipDirectory(entry.Name()) {
			return filepath.SkipDir
		}
		if entry.IsDir() {
			return nil
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Size() > s.maxSearchFileBytes {
			return nil
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		score := strings.Count(strings.ToLower(string(content)), query)
		if score == 0 {
			return nil
		}

		relative, err := filepath.Rel(s.root, path)
		if err != nil {
			return err
		}
		results = append(results, SearchResult{
			Path:  filepath.ToSlash(relative),
			Score: score,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		return results[i].Path < results[j].Path
	})

	if len(results) > s.maxSearchResults {
		results = results[:s.maxSearchResults]
	}

	return results, nil
}

func (s *Service) Write(logicalPath string, content string) (Entry, error) {
	resolved, err := s.Resolve(logicalPath)
	if err != nil {
		return Entry{}, err
	}
	if err := os.MkdirAll(filepath.Dir(resolved), 0o700); err != nil {
		return Entry{}, err
	}
	if err := os.WriteFile(resolved, []byte(content), 0o600); err != nil {
		return Entry{}, err
	}
	return entryForPath(s.root, resolved)
}

func (s *Service) CreateDirectory(logicalPath string) (Entry, error) {
	resolved, err := s.Resolve(logicalPath)
	if err != nil {
		return Entry{}, err
	}
	if err := os.MkdirAll(resolved, 0o700); err != nil {
		return Entry{}, err
	}
	return entryForPath(s.root, resolved)
}

func (s *Service) Delete(logicalPath string) (Entry, error) {
	resolved, err := s.Resolve(logicalPath)
	if err != nil {
		return Entry{}, err
	}
	entry, err := entryForPath(s.root, resolved)
	if err != nil {
		return Entry{}, err
	}
	if err := os.Remove(resolved); err != nil {
		return Entry{}, err
	}
	return entry, nil
}

func (s *Service) Move(fromPath string, toPath string) (Entry, error) {
	fromResolved, err := s.Resolve(fromPath)
	if err != nil {
		return Entry{}, err
	}
	toResolved, err := s.Resolve(toPath)
	if err != nil {
		return Entry{}, err
	}
	if err := os.MkdirAll(filepath.Dir(toResolved), 0o700); err != nil {
		return Entry{}, err
	}
	if err := os.Rename(fromResolved, toResolved); err != nil {
		return Entry{}, err
	}
	return entryForPath(s.root, toResolved)
}

func (s *Service) Copy(fromPath string, toPath string) (Entry, error) {
	fromResolved, err := s.Resolve(fromPath)
	if err != nil {
		return Entry{}, err
	}
	toResolved, err := s.Resolve(toPath)
	if err != nil {
		return Entry{}, err
	}
	info, err := os.Stat(fromResolved)
	if err != nil {
		return Entry{}, err
	}
	if info.IsDir() {
		if err := copyDirectory(fromResolved, toResolved); err != nil {
			return Entry{}, err
		}
		return entryForPath(s.root, toResolved)
	}
	if err := os.MkdirAll(filepath.Dir(toResolved), 0o700); err != nil {
		return Entry{}, err
	}
	if err := copyFile(fromResolved, toResolved); err != nil {
		return Entry{}, err
	}
	return entryForPath(s.root, toResolved)
}

func copyFile(fromPath string, toPath string) error {
	source, err := os.Open(fromPath)
	if err != nil {
		return err
	}
	defer source.Close()

	destination, err := os.OpenFile(toPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer destination.Close()

	_, err = io.Copy(destination, source)
	return err
}

func copyDirectory(fromPath string, toPath string) error {
	return filepath.WalkDir(fromPath, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(fromPath, path)
		if err != nil {
			return err
		}
		target := filepath.Join(toPath, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		return copyFile(path, target)
	})
}

func entryForPath(root string, path string) (Entry, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Entry{}, err
	}
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return Entry{}, err
	}
	kind := "file"
	if info.IsDir() {
		kind = "directory"
	}
	return Entry{
		Name:  info.Name(),
		Path:  filepath.ToSlash(relative),
		Kind:  kind,
		Bytes: info.Size(),
	}, nil
}

func isInsideRoot(root string, path string) bool {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return relative == "." || (!strings.HasPrefix(relative, "..") && !filepath.IsAbs(relative))
}

func shouldSkipDirectory(name string) bool {
	switch name {
	case ".git", "node_modules":
		return true
	default:
		return strings.HasPrefix(name, ".")
	}
}
