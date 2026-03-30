package sync

import (
	"context"
	"fmt"

	"github.com/MattMacGregor/jot/internal/store"
	"github.com/MattMacGregor/jot/internal/sync/dns"
	"github.com/MattMacGregor/jot/internal/sync/packer"
)

// Syncer orchestrates push/pull of notes to/from DNS.
type Syncer struct {
	Store        *store.Store
	CF           *dns.Client
	DNS          *dns.Resolver
	IdentityPath string
	Recipient    string
}

// Push encrypts all notes and writes them to Cloudflare DNS TXT records.
func (s *Syncer) Push(ctx context.Context, dryRun bool) (*packer.IndexRecord, error) {
	notes, err := s.Store.All()
	if err != nil {
		return nil, fmt.Errorf("fetch notes: %w", err)
	}

	if len(notes) == 0 {
		return nil, fmt.Errorf("no notes to sync")
	}

	idx, chunks, err := packer.Pack(notes, s.Recipient)
	if err != nil {
		return nil, fmt.Errorf("pack: %w", err)
	}

	fmt.Printf("Packed %d notes into %d chunks\n", len(notes), idx.Chunks)

	if dryRun {
		return &idx, nil
	}

	// List existing records to diff.
	existing, err := s.CF.ListJotRecords(ctx)
	if err != nil {
		return nil, fmt.Errorf("list existing records: %w", err)
	}

	fmt.Printf("Found %d existing records\n", len(existing))

	// Write data chunks first, then index (so readers see old index until new data is ready).
	for i, chunk := range chunks {
		name := s.CF.RecordName(fmt.Sprintf("%04d", i+1))
		var ex *dns.Record
		if r, ok := existing[name]; ok {
			ex = &r
			delete(existing, name)
		}
		fmt.Printf("  Writing chunk %d/%d (%s)\n", i+1, len(chunks), name)
		if err := s.CF.UpsertTXT(ctx, fmt.Sprintf("%s-%04d", s.CF.Prefix(), i+1), chunk, ex); err != nil {
			return nil, fmt.Errorf("write chunk %d: %w", i+1, err)
		}
	}

	// Encrypt and write the index record.
	encryptedIdx, err := packer.EncryptIndex(idx, s.Recipient)
	if err != nil {
		return nil, fmt.Errorf("encrypt index: %w", err)
	}
	idxName := s.CF.RecordName("idx")
	var exIdx *dns.Record
	if r, ok := existing[idxName]; ok {
		exIdx = &r
		delete(existing, idxName)
	}
	fmt.Printf("  Writing index (%s)\n", idxName)
	if err := s.CF.UpsertTXT(ctx, s.CF.Prefix()+"-idx", encryptedIdx, exIdx); err != nil {
		return nil, fmt.Errorf("write index: %w", err)
	}

	// Delete stale records (leftover from a previous larger push).
	for name, r := range existing {
		fmt.Printf("  Deleting stale record: %s\n", name)
		if err := s.CF.DeleteTXT(ctx, r.ID); err != nil {
			return nil, fmt.Errorf("delete stale %s: %w", name, err)
		}
	}

	return &idx, nil
}

// PullResult holds the outcome of a pull operation.
type PullResult struct {
	Chunks   int
	Notes    int
	TS       string
	Upserted int
}

// Pull reads notes from DNS, decrypts, and merges into the local store.
func (s *Syncer) Pull(ctx context.Context) (*PullResult, error) {
	encryptedIdx, err := s.DNS.ReadIndexRaw(ctx)
	if err != nil {
		return nil, fmt.Errorf("read index: %w", err)
	}

	idx, err := packer.DecryptIndex(encryptedIdx, s.IdentityPath)
	if err != nil {
		return nil, fmt.Errorf("decrypt index: %w", err)
	}

	fmt.Printf("Found %d notes in %d chunks (pushed %s)\n", idx.Notes, idx.Chunks, idx.TS)

	chunks, err := s.DNS.ReadChunks(ctx, idx.Chunks)
	if err != nil {
		return nil, fmt.Errorf("read chunks: %w", err)
	}

	notes, err := packer.Unpack(*idx, chunks, s.IdentityPath)
	if err != nil {
		return nil, fmt.Errorf("unpack: %w", err)
	}

	// Upsert into local store.
	var upserted int
	for _, n := range notes {
		if _, err := s.Store.Upsert(&n); err != nil {
			return nil, fmt.Errorf("upsert note %s: %w", n.FilePath, err)
		}
		upserted++
	}

	return &PullResult{
		Chunks:   idx.Chunks,
		Notes:    idx.Notes,
		TS:       idx.TS,
		Upserted: upserted,
	}, nil
}

// StatusResult holds the decrypted sync status.
type StatusResult struct {
	Chunks int
	Notes  int
	TS     string
	SHA256 string
}

// Status reads the index record from DNS, decrypts it, and returns the status.
func (s *Syncer) Status(ctx context.Context) (*StatusResult, error) {
	encryptedIdx, err := s.DNS.ReadIndexRaw(ctx)
	if err != nil {
		return nil, err
	}
	idx, err := packer.DecryptIndex(encryptedIdx, s.IdentityPath)
	if err != nil {
		return nil, err
	}
	return &StatusResult{
		Chunks: idx.Chunks,
		Notes:  idx.Notes,
		TS:     idx.TS,
		SHA256: idx.SHA256,
	}, nil
}
