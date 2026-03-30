package dns

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
)

// Resolver reads jot data from DNS TXT records.
type Resolver struct {
	domain   string
	prefix   string
	resolver *net.Resolver
}

// NewResolver creates a DNS resolver that queries Cloudflare's 1.1.1.1 directly
// to avoid stale cache issues.
func NewResolver(domain, prefix string) *Resolver {
	return &Resolver{
		domain: domain,
		prefix: prefix,
		resolver: &net.Resolver{
			PreferGo: true,
			Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
				d := net.Dialer{}
				// Use TCP to handle large TXT records that exceed UDP limits.
				return d.DialContext(ctx, "tcp", "1.1.1.1:53")
			},
		},
	}
}

// ReadIndexRaw fetches the index TXT record and returns the raw encrypted string.
func (r *Resolver) ReadIndexRaw(ctx context.Context) (string, error) {
	name := fmt.Sprintf("%s-idx.%s", r.prefix, r.domain)
	txts, err := r.resolver.LookupTXT(ctx, name)
	if err != nil {
		return "", fmt.Errorf("lookup index %s: %w", name, err)
	}

	// TXT records may be split into multiple strings; concatenate them.
	return strings.Join(txts, ""), nil
}

// ReadChunks fetches all data chunks in parallel.
func (r *Resolver) ReadChunks(ctx context.Context, count int) ([]string, error) {
	chunks := make([]string, count)
	errs := make([]error, count)

	var wg sync.WaitGroup
	// Limit concurrency to avoid overwhelming the resolver.
	sem := make(chan struct{}, 10)

	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			name := fmt.Sprintf("%s-%04d.%s", r.prefix, i+1, r.domain)
			txts, err := r.resolver.LookupTXT(ctx, name)
			if err != nil {
				errs[i] = fmt.Errorf("lookup chunk %s: %w", name, err)
				return
			}
			chunks[i] = strings.Join(txts, "")
		}(i)
	}

	wg.Wait()

	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}

	return chunks, nil
}
