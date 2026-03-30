package packer

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"filippo.io/age"
	"github.com/MattMacGregor/jot/internal/note"
)

// ChunkSize is the max bytes per base64-encoded chunk (fits in a DNS TXT record).
const ChunkSize = 1500

// ExportedNote is the wire format for a note (short JSON keys to save space).
type ExportedNote struct {
	Content   string `json:"c"`
	Bucket    string `json:"b"`
	SubBucket string `json:"sb,omitempty"`
	FilePath  string `json:"fp"`
	Done      bool   `json:"d,omitempty"`
	LinearURL string `json:"lu,omitempty"`
	PRURL     string `json:"pu,omitempty"`
	CreatedAt string `json:"ca"`
	UpdatedAt string `json:"ua"`
}

// IndexRecord is the metadata stored in the DNS index TXT record.
type IndexRecord struct {
	Version int    `json:"v"`
	Chunks  int    `json:"chunks"`
	TS      string `json:"ts"`
	SHA256  string `json:"sha256"`
	Notes   int    `json:"notes"`
}

// Pack serializes notes into compressed, encrypted, chunked base64 strings.
// Returns the index metadata and the data chunks.
func Pack(notes []note.Note, recipient string) (IndexRecord, []string, error) {
	// Convert to export format.
	exported := make([]ExportedNote, len(notes))
	for i, n := range notes {
		exported[i] = ExportedNote{
			Content:   n.Content,
			Bucket:    n.Bucket,
			SubBucket: n.SubBucket,
			FilePath:  n.FilePath,
			Done:      n.Done,
			LinearURL: n.LinearURL,
			PRURL:     n.PRURL,
			CreatedAt: n.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt: n.UpdatedAt.UTC().Format(time.RFC3339),
		}
	}

	// Serialize to JSON.
	jsonData, err := json.Marshal(exported)
	if err != nil {
		return IndexRecord{}, nil, fmt.Errorf("marshal notes: %w", err)
	}

	// Compress with zlib.
	var compressed bytes.Buffer
	w, err := zlib.NewWriterLevel(&compressed, zlib.BestCompression)
	if err != nil {
		return IndexRecord{}, nil, fmt.Errorf("create zlib writer: %w", err)
	}
	if _, err := w.Write(jsonData); err != nil {
		return IndexRecord{}, nil, fmt.Errorf("compress: %w", err)
	}
	if err := w.Close(); err != nil {
		return IndexRecord{}, nil, fmt.Errorf("close zlib: %w", err)
	}

	// Parse recipient and encrypt with age.
	r, err := age.ParseX25519Recipient(recipient)
	if err != nil {
		return IndexRecord{}, nil, fmt.Errorf("parse recipient: %w", err)
	}

	var encrypted bytes.Buffer
	ew, err := age.Encrypt(&encrypted, r)
	if err != nil {
		return IndexRecord{}, nil, fmt.Errorf("create age writer: %w", err)
	}
	if _, err := ew.Write(compressed.Bytes()); err != nil {
		return IndexRecord{}, nil, fmt.Errorf("encrypt: %w", err)
	}
	if err := ew.Close(); err != nil {
		return IndexRecord{}, nil, fmt.Errorf("close age: %w", err)
	}

	// Hash the encrypted blob for integrity.
	hash := sha256.Sum256(encrypted.Bytes())

	// Base64 encode and chunk.
	encoded := base64.StdEncoding.EncodeToString(encrypted.Bytes())
	chunks := chunk(encoded, ChunkSize)

	idx := IndexRecord{
		Version: 1,
		Chunks:  len(chunks),
		TS:      time.Now().UTC().Format(time.RFC3339),
		SHA256:  hex.EncodeToString(hash[:]),
		Notes:   len(notes),
	}

	return idx, chunks, nil
}

// EncryptIndex encrypts the index record as a single base64 blob.
func EncryptIndex(idx IndexRecord, recipient string) (string, error) {
	r, err := age.ParseX25519Recipient(recipient)
	if err != nil {
		return "", fmt.Errorf("parse recipient: %w", err)
	}
	return encryptJSON(idx, r)
}

// DecryptIndex decrypts a base64 blob back into an IndexRecord.
func DecryptIndex(encrypted string, identityPath string) (*IndexRecord, error) {
	identities, err := loadIdentities(identityPath)
	if err != nil {
		return nil, err
	}
	var idx IndexRecord
	if err := decryptJSON(encrypted, identities, &idx); err != nil {
		return nil, fmt.Errorf("decrypt index: %w", err)
	}
	return &idx, nil
}

// Unpack reassembles chunks, decrypts, decompresses, and deserializes notes.
// The idx parameter is already decrypted.
func Unpack(idx IndexRecord, chunks []string, identityPath string) ([]note.Note, error) {
	if idx.Version != 1 {
		return nil, fmt.Errorf("unsupported index version: %d", idx.Version)
	}

	// Reassemble base64.
	encoded := strings.Join(chunks, "")
	encrypted, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("base64 decode: %w", err)
	}

	// Verify hash.
	hash := sha256.Sum256(encrypted)
	if hex.EncodeToString(hash[:]) != idx.SHA256 {
		return nil, fmt.Errorf("integrity check failed: SHA256 mismatch")
	}

	// Load identity and decrypt.
	identities, err := loadIdentities(identityPath)
	if err != nil {
		return nil, err
	}

	dr, err := age.Decrypt(bytes.NewReader(encrypted), identities...)
	if err != nil {
		return nil, fmt.Errorf("decrypt: %w", err)
	}

	compressed, err := io.ReadAll(dr)
	if err != nil {
		return nil, fmt.Errorf("read decrypted: %w", err)
	}

	// Decompress.
	zr, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("create zlib reader: %w", err)
	}
	defer zr.Close()

	jsonData, err := io.ReadAll(zr)
	if err != nil {
		return nil, fmt.Errorf("decompress: %w", err)
	}

	// Deserialize.
	var exported []ExportedNote
	if err := json.Unmarshal(jsonData, &exported); err != nil {
		return nil, fmt.Errorf("unmarshal notes: %w", err)
	}

	notes := make([]note.Note, len(exported))
	for i, e := range exported {
		ca, _ := time.Parse(time.RFC3339, e.CreatedAt)
		ua, _ := time.Parse(time.RFC3339, e.UpdatedAt)
		notes[i] = note.Note{
			Content:   e.Content,
			Bucket:    e.Bucket,
			SubBucket: e.SubBucket,
			FilePath:  e.FilePath,
			Done:      e.Done,
			LinearURL: e.LinearURL,
			PRURL:     e.PRURL,
			CreatedAt: ca,
			UpdatedAt: ua,
		}
	}

	return notes, nil
}

// GenerateKeypair creates an age X25519 keypair and writes the identity to path.
// Returns the public key (recipient) string.
func GenerateKeypair(identityPath string) (string, error) {
	identity, err := age.GenerateX25519Identity()
	if err != nil {
		return "", fmt.Errorf("generate keypair: %w", err)
	}

	if err := os.WriteFile(identityPath, []byte(identity.String()+"\n"), 0o600); err != nil {
		return "", fmt.Errorf("write identity: %w", err)
	}

	return identity.Recipient().String(), nil
}

func loadIdentities(identityPath string) ([]age.Identity, error) {
	idFile, err := os.Open(identityPath)
	if err != nil {
		return nil, fmt.Errorf("open identity: %w", err)
	}
	defer idFile.Close()
	identities, err := age.ParseIdentities(idFile)
	if err != nil {
		return nil, fmt.Errorf("parse identity: %w", err)
	}
	return identities, nil
}

func encryptJSON(v any, recipient *age.X25519Recipient) (string, error) {
	plaintext, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	w, err := age.Encrypt(&buf, recipient)
	if err != nil {
		return "", err
	}
	if _, err := w.Write(plaintext); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func decryptJSON(sealed string, identities []age.Identity, v any) error {
	encrypted, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return err
	}
	dr, err := age.Decrypt(bytes.NewReader(encrypted), identities...)
	if err != nil {
		return err
	}
	plaintext, err := io.ReadAll(dr)
	if err != nil {
		return err
	}
	return json.Unmarshal(plaintext, v)
}

func chunk(s string, size int) []string {
	var chunks []string
	for len(s) > 0 {
		end := size
		if end > len(s) {
			end = len(s)
		}
		chunks = append(chunks, s[:end])
		s = s[end:]
	}
	return chunks
}
