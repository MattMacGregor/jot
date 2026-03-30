package repo

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// Repo wraps git operations on the jot repository.
type Repo struct {
	path string
	repo *git.Repository
}

// Init creates a new git repository at the given path.
func Init(path string) (*Repo, error) {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return nil, err
	}
	r, err := git.PlainInit(path, false)
	if err != nil {
		// If already initialized, just open it.
		return Open(path)
	}
	return &Repo{path: path, repo: r}, nil
}

// Open opens an existing git repository.
func Open(path string) (*Repo, error) {
	r, err := git.PlainOpen(path)
	if err != nil {
		return nil, fmt.Errorf("open repo at %s: %w", path, err)
	}
	return &Repo{path: path, repo: r}, nil
}

// WriteAndCommit writes a file to the repo, stages it, and commits.
func (r *Repo) WriteAndCommit(relPath string, content []byte, message string) error {
	absPath := filepath.Join(r.path, relPath)

	// Ensure parent directory exists.
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}

	if err := os.WriteFile(absPath, content, 0o644); err != nil {
		return fmt.Errorf("write file: %w", err)
	}

	wt, err := r.repo.Worktree()
	if err != nil {
		return fmt.Errorf("worktree: %w", err)
	}

	if _, err := wt.Add(relPath); err != nil {
		return fmt.Errorf("git add: %w", err)
	}

	_, err = wt.Commit(message, &git.CommitOptions{
		Author: &object.Signature{
			Name:  "jot",
			Email: "jot@local",
			When:  time.Now(),
		},
	})
	if err != nil {
		return fmt.Errorf("git commit: %w", err)
	}

	return nil
}

// RemoveAndCommit deletes a file from the repo and commits.
func (r *Repo) RemoveAndCommit(relPath string, message string) error {
	absPath := filepath.Join(r.path, relPath)

	if err := os.Remove(absPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove file: %w", err)
	}

	wt, err := r.repo.Worktree()
	if err != nil {
		return fmt.Errorf("worktree: %w", err)
	}

	if _, err := wt.Remove(relPath); err != nil {
		return fmt.Errorf("git rm: %w", err)
	}

	_, err = wt.Commit(message, &git.CommitOptions{
		Author: &object.Signature{
			Name:  "jot",
			Email: "jot@local",
			When:  time.Now(),
		},
	})
	if err != nil {
		return fmt.Errorf("git commit: %w", err)
	}

	return nil
}

// Path returns the repository path.
func (r *Repo) Path() string {
	return r.path
}
