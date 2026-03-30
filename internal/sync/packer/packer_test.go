package packer

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MattMacGregor/jot/internal/note"
)

func TestPackUnpackRoundTrip(t *testing.T) {
	dir := t.TempDir()
	identityPath := filepath.Join(dir, "age-identity.txt")
	recipient, err := GenerateKeypair(identityPath)
	if err != nil {
		t.Fatalf("GenerateKeypair: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	notes := []note.Note{
		{
			Content:   "first note",
			Bucket:    "inbox",
			FilePath:  "inbox/2026-03-30T12-00-00.000Z.md",
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			Content:   "second note with links",
			Bucket:    "todo",
			SubBucket: "work",
			FilePath:  "todo/work/2026-03-30T12-01-00.000Z.md",
			Done:      true,
			LinearURL: "https://linear.app/team/ENG-123",
			PRURL:     "https://github.com/org/repo/pull/42",
			CreatedAt: now.Add(-time.Hour),
			UpdatedAt: now,
		},
	}

	// Pack.
	idx, chunks, err := Pack(notes, recipient)
	if err != nil {
		t.Fatalf("Pack: %v", err)
	}

	if idx.Version != 1 {
		t.Errorf("Version = %d, want 1", idx.Version)
	}
	if idx.Chunks != len(chunks) {
		t.Errorf("Chunks = %d, want %d", idx.Chunks, len(chunks))
	}
	if idx.Notes != 2 {
		t.Errorf("Notes = %d, want 2", idx.Notes)
	}
	if idx.SHA256 == "" {
		t.Error("SHA256 is empty")
	}

	// Test encrypt/decrypt index round-trip.
	encryptedIdx, err := EncryptIndex(idx, recipient)
	if err != nil {
		t.Fatalf("EncryptIndex: %v", err)
	}
	decryptedIdx, err := DecryptIndex(encryptedIdx, identityPath)
	if err != nil {
		t.Fatalf("DecryptIndex: %v", err)
	}
	if decryptedIdx.Chunks != idx.Chunks {
		t.Errorf("decrypted Chunks = %d, want %d", decryptedIdx.Chunks, idx.Chunks)
	}
	if decryptedIdx.Notes != idx.Notes {
		t.Errorf("decrypted Notes = %d, want %d", decryptedIdx.Notes, idx.Notes)
	}

	// Unpack.
	got, err := Unpack(idx, chunks, identityPath)
	if err != nil {
		t.Fatalf("Unpack: %v", err)
	}

	if len(got) != len(notes) {
		t.Fatalf("got %d notes, want %d", len(got), len(notes))
	}

	for i, want := range notes {
		g := got[i]
		if g.Content != want.Content {
			t.Errorf("note[%d].Content = %q, want %q", i, g.Content, want.Content)
		}
		if g.Bucket != want.Bucket {
			t.Errorf("note[%d].Bucket = %q, want %q", i, g.Bucket, want.Bucket)
		}
		if g.SubBucket != want.SubBucket {
			t.Errorf("note[%d].SubBucket = %q, want %q", i, g.SubBucket, want.SubBucket)
		}
		if g.FilePath != want.FilePath {
			t.Errorf("note[%d].FilePath = %q, want %q", i, g.FilePath, want.FilePath)
		}
		if g.Done != want.Done {
			t.Errorf("note[%d].Done = %v, want %v", i, g.Done, want.Done)
		}
		if g.LinearURL != want.LinearURL {
			t.Errorf("note[%d].LinearURL = %q, want %q", i, g.LinearURL, want.LinearURL)
		}
		if g.PRURL != want.PRURL {
			t.Errorf("note[%d].PRURL = %q, want %q", i, g.PRURL, want.PRURL)
		}
		if !g.CreatedAt.Equal(want.CreatedAt) {
			t.Errorf("note[%d].CreatedAt = %v, want %v", i, g.CreatedAt, want.CreatedAt)
		}
	}
}

func TestPackEmpty(t *testing.T) {
	dir := t.TempDir()
	identityPath := filepath.Join(dir, "age-identity.txt")
	recipient, err := GenerateKeypair(identityPath)
	if err != nil {
		t.Fatalf("GenerateKeypair: %v", err)
	}

	idx, chunks, err := Pack(nil, recipient)
	if err != nil {
		t.Fatalf("Pack: %v", err)
	}

	got, err := Unpack(idx, chunks, identityPath)
	if err != nil {
		t.Fatalf("Unpack: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("got %d notes, want 0", len(got))
	}
}

func TestGenerateKeypair(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "id.txt")

	pubKey, err := GenerateKeypair(path)
	if err != nil {
		t.Fatalf("GenerateKeypair: %v", err)
	}

	if pubKey == "" {
		t.Error("public key is empty")
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("permissions = %o, want 600", info.Mode().Perm())
	}
}

func TestChunk(t *testing.T) {
	s := "abcdefghij"
	got := chunk(s, 3)
	want := []string{"abc", "def", "ghi", "j"}
	if len(got) != len(want) {
		t.Fatalf("got %d chunks, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("chunk[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestCorruptedIndexFails(t *testing.T) {
	dir := t.TempDir()
	identityPath := filepath.Join(dir, "age-identity.txt")
	_, err := GenerateKeypair(identityPath)
	if err != nil {
		t.Fatalf("GenerateKeypair: %v", err)
	}

	_, err = DecryptIndex("corrupted-data", identityPath)
	if err == nil {
		t.Fatal("expected error from corrupted index, got nil")
	}
}

func TestCorruptedChunksFails(t *testing.T) {
	dir := t.TempDir()
	identityPath := filepath.Join(dir, "age-identity.txt")
	recipient, err := GenerateKeypair(identityPath)
	if err != nil {
		t.Fatalf("GenerateKeypair: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	notes := []note.Note{
		{Content: "test", Bucket: "inbox", FilePath: "inbox/test.md", CreatedAt: now, UpdatedAt: now},
	}

	idx, _, err := Pack(notes, recipient)
	if err != nil {
		t.Fatalf("Pack: %v", err)
	}

	// Pass corrupted chunks — SHA256 mismatch.
	_, err = Unpack(idx, []string{"baddata"}, identityPath)
	if err == nil {
		t.Fatal("expected error from corrupted chunks, got nil")
	}
}
