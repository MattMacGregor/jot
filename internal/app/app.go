package app

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/MattMacGregor/jot/internal/classifier"
	"github.com/MattMacGregor/jot/internal/config"
	"github.com/MattMacGregor/jot/internal/note"
	"github.com/MattMacGregor/jot/internal/repo"
	"github.com/MattMacGregor/jot/internal/store"
)

// App wires together all components.
type App struct {
	Config config.Config
	Store  *store.Store
	Repo   *repo.Repo
	Dir    string
}

// JotDir returns the default jot directory (~/.jot).
func JotDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".jot")
}

// Initialize sets up the jot directory, repo, db, and config.
func Initialize(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	// Init git repo.
	repoPath := filepath.Join(dir, "repo")
	if _, err := repo.Init(repoPath); err != nil {
		return fmt.Errorf("init repo: %w", err)
	}

	// Create default config if it doesn't exist.
	cfgPath := filepath.Join(dir, "config.json")
	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		cfg := config.DefaultConfig()
		if err := config.Save(cfg, cfgPath); err != nil {
			return fmt.Errorf("save config: %w", err)
		}
	}

	// Create default bucket directories.
	cfg, _ := config.Load(cfgPath)
	for _, b := range cfg.Buckets {
		os.MkdirAll(filepath.Join(repoPath, b.Name), 0o755)
	}

	// Open DB to ensure schema is created.
	dbPath := filepath.Join(dir, "jot.db")
	s, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("init db: %w", err)
	}
	s.Close()

	return nil
}

// New creates an App instance, auto-initializing if needed.
func New(dir string) (*App, error) {
	// Auto-init if directory doesn't exist.
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		if err := Initialize(dir); err != nil {
			return nil, err
		}
	}

	cfgPath := filepath.Join(dir, "config.json")
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	dbPath := filepath.Join(dir, "jot.db")
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	repoPath := filepath.Join(dir, "repo")
	r, err := repo.Open(repoPath)
	if err != nil {
		return nil, fmt.Errorf("open repo: %w", err)
	}

	return &App{
		Config: cfg,
		Store:  s,
		Repo:   r,
		Dir:    dir,
	}, nil
}

// Close releases resources.
func (a *App) Close() {
	if a.Store != nil {
		a.Store.Close()
	}
}

// CaptureNote classifies text, writes to repo, and indexes in SQLite.
func (a *App) CaptureNote(text string, bucketOverride string) (*note.Note, error) {
	var result classifier.Result

	if bucketOverride != "" {
		result = classifier.Result{Bucket: bucketOverride, Cleaned: text}
	} else {
		result = classifier.Classify(text, a.Config.Buckets)
	}

	n := &note.Note{
		Content:   text,
		Bucket:    result.Bucket,
		SubBucket: result.SubBucket,
		CreatedAt: time.Now().UTC(),
	}
	n.FilePath = n.RelativePath()

	// Write to git repo.
	md := n.ToMarkdown()
	if err := a.Repo.WriteAndCommit(n.FilePath, []byte(md), "jot: "+n.Bucket+"/"+n.FilePath); err != nil {
		return nil, fmt.Errorf("write note: %w", err)
	}

	// Index in SQLite.
	id, err := a.Store.Insert(n)
	if err != nil {
		return nil, fmt.Errorf("index note: %w", err)
	}
	n.ID = id

	return n, nil
}

// MoveNote moves a note to a different bucket/sub-bucket.
func (a *App) MoveNote(n *note.Note, bucket, subBucket string) error {
	oldPath := n.FilePath

	// Update the note's bucket and recompute path.
	n.Bucket = bucket
	n.SubBucket = subBucket
	n.FilePath = n.RelativePath()

	// Write the file at the new location and commit.
	md := n.ToMarkdown()
	if err := a.Repo.WriteAndCommit(n.FilePath, []byte(md), fmt.Sprintf("jot: move %s → %s", oldPath, n.FilePath)); err != nil {
		return fmt.Errorf("write new location: %w", err)
	}

	// Remove the old file and commit.
	if err := a.Repo.RemoveAndCommit(oldPath, fmt.Sprintf("jot: remove old %s", oldPath)); err != nil {
		return fmt.Errorf("remove old location: %w", err)
	}

	// Update the DB.
	if err := a.Store.UpdateBucket(n.ID, bucket, subBucket, n.FilePath); err != nil {
		return fmt.Errorf("update index: %w", err)
	}

	return nil
}

// DeleteNote removes a note from the repo and the index.
func (a *App) DeleteNote(n *note.Note) error {
	if err := a.Repo.RemoveAndCommit(n.FilePath, "jot: remove "+n.FilePath); err != nil {
		return fmt.Errorf("remove from repo: %w", err)
	}
	if err := a.Store.Delete(n.ID); err != nil {
		return fmt.Errorf("remove from index: %w", err)
	}
	return nil
}
