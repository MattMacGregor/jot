package dns

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const cfAPI = "https://api.cloudflare.com/client/v4"

// Record represents a Cloudflare DNS record.
type Record struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Content string `json:"content"`
}

// Client is a Cloudflare DNS API client.
type Client struct {
	token  string
	zoneID string
	domain string
	prefix string
	http   *http.Client
}

// NewClient creates a new Cloudflare API client.
func NewClient(token, zoneID, domain, prefix string) *Client {
	return &Client{
		token:  token,
		zoneID: zoneID,
		domain: domain,
		prefix: prefix,
		http:   &http.Client{},
	}
}

// ListJotRecords returns all TXT records matching the jot prefix.
func (c *Client) ListJotRecords(ctx context.Context) (map[string]Record, error) {
	records := make(map[string]Record)
	page := 1
	prefix := c.prefix + "-"

	for {
		url := fmt.Sprintf("%s/zones/%s/dns_records?type=TXT&per_page=100&page=%d",
			cfAPI, c.zoneID, page)

		var result struct {
			Result     []Record `json:"result"`
			ResultInfo struct {
				TotalPages int `json:"total_pages"`
			} `json:"result_info"`
			Success bool `json:"success"`
		}

		if err := c.doJSON(ctx, "GET", url, nil, &result); err != nil {
			return nil, fmt.Errorf("list records: %w", err)
		}

		for _, r := range result.Result {
			// Match records like "_jot-0001.mmac.dev" or "_jot-idx.mmac.dev".
			if strings.HasPrefix(r.Name, prefix) {
				records[r.Name] = r
			}
		}

		if page >= result.ResultInfo.TotalPages {
			break
		}
		page++
	}

	return records, nil
}

// UpsertTXT creates or updates a TXT record.
func (c *Client) UpsertTXT(ctx context.Context, name, content string, existing *Record) error {
	fqdn := name + "." + c.domain

	body := map[string]any{
		"type":    "TXT",
		"name":    fqdn,
		"content": content,
		"ttl":     60,
	}

	if existing != nil {
		url := fmt.Sprintf("%s/zones/%s/dns_records/%s", cfAPI, c.zoneID, existing.ID)
		var result struct {
			Success bool `json:"success"`
		}
		return c.doJSON(ctx, "PUT", url, body, &result)
	}

	url := fmt.Sprintf("%s/zones/%s/dns_records", cfAPI, c.zoneID)
	var result struct {
		Success bool `json:"success"`
	}
	return c.doJSON(ctx, "POST", url, body, &result)
}

// DeleteTXT removes a DNS record by ID.
func (c *Client) DeleteTXT(ctx context.Context, recordID string) error {
	url := fmt.Sprintf("%s/zones/%s/dns_records/%s", cfAPI, c.zoneID, recordID)
	var result struct {
		Success bool `json:"success"`
	}
	return c.doJSON(ctx, "DELETE", url, nil, &result)
}

// RecordName returns the FQDN for a given jot record suffix (e.g., "idx" -> "_jot-idx.mmac.dev").
func (c *Client) RecordName(suffix string) string {
	return fmt.Sprintf("%s-%s.%s", c.prefix, suffix, c.domain)
}

// Prefix returns the configured record prefix.
func (c *Client) Prefix() string {
	return c.prefix
}

// Domain returns the configured domain.
func (c *Client) Domain() string {
	return c.domain
}

func (c *Client) doJSON(ctx context.Context, method, url string, body any, result any) error {
	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	if resp.StatusCode >= 400 {
		return fmt.Errorf("cloudflare API %s %d: %s", method, resp.StatusCode, string(respBody))
	}

	if result != nil {
		return json.Unmarshal(respBody, result)
	}
	return nil
}
