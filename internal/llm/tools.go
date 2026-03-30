package llm

import (
	"encoding/json"
	"fmt"

	"github.com/MattMacGregor/jot/internal/app"
	"github.com/MattMacGregor/jot/internal/note"
)

// Tool definitions for ollama's tool calling API.
var toolDefs = []map[string]any{
	{
		"type": "function",
		"function": map[string]any{
			"name":        "list_buckets",
			"description": "List all note buckets with their descriptions, types, keywords, and sub-buckets",
			"parameters": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
				"required":   []string{},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "list_notes",
			"description": "List notes in a bucket, optionally filtered by sub-bucket. Hides completed tasks by default.",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"bucket":       map[string]any{"type": "string", "description": "Bucket name (e.g. 'versions', 'todo', 'inbox')"},
					"sub_bucket":   map[string]any{"type": "string", "description": "Optional sub-bucket name (e.g. 'd-rebase')"},
					"include_done": map[string]any{"type": "boolean", "description": "Include completed tasks (default false)"},
					"limit":        map[string]any{"type": "number", "description": "Max notes to return (default 50)"},
				},
				"required": []string{"bucket"},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "search_notes",
			"description": "Full-text search across all notes. Supports partial matches and substring search.",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":        map[string]any{"type": "string", "description": "Search query"},
					"include_done": map[string]any{"type": "boolean", "description": "Include completed tasks (default false)"},
					"limit":        map[string]any{"type": "number", "description": "Max results (default 20)"},
				},
				"required": []string{"query"},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "get_note",
			"description": "Get the full details of a specific note by its ID",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id": map[string]any{"type": "number", "description": "Note ID"},
				},
				"required": []string{"id"},
			},
		},
	},
}

type toolCall struct {
	ID       string `json:"id,omitempty"`
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

// executeTool runs a tool call against the app and returns the result as a string.
func executeTool(a *app.App, tc toolCall) string {
	var args map[string]any
	json.Unmarshal(tc.Function.Arguments, &args)

	switch tc.Function.Name {
	case "list_buckets":
		return execListBuckets(a)
	case "list_notes":
		return execListNotes(a, args)
	case "search_notes":
		return execSearchNotes(a, args)
	case "get_note":
		return execGetNote(a, args)
	default:
		return fmt.Sprintf("unknown tool: %s", tc.Function.Name)
	}
}

func execListBuckets(a *app.App) string {
	type sub struct {
		Name        string   `json:"name"`
		Description string   `json:"description,omitempty"`
		Keywords    []string `json:"keywords,omitempty"`
	}
	type bucket struct {
		Name        string   `json:"name"`
		Description string   `json:"description,omitempty"`
		Type        string   `json:"type"`
		Keywords    []string `json:"keywords,omitempty"`
		SubBuckets  []sub    `json:"sub_buckets,omitempty"`
	}
	var buckets []bucket
	for _, b := range a.Config.Buckets {
		bi := bucket{Name: b.Name, Description: b.Description, Type: b.Type, Keywords: b.Keywords}
		if bi.Type == "" {
			bi.Type = "note"
		}
		for _, sb := range b.SubBuckets {
			bi.SubBuckets = append(bi.SubBuckets, sub{Name: sb.Name, Description: sb.Description, Keywords: sb.Keywords})
		}
		buckets = append(buckets, bi)
	}
	data, _ := json.MarshalIndent(buckets, "", "  ")
	return string(data)
}

func execListNotes(a *app.App, args map[string]any) string {
	bucket, _ := args["bucket"].(string)
	subBucket, _ := args["sub_bucket"].(string)
	includeDone, _ := args["include_done"].(bool)
	limit := 50
	if l, ok := args["limit"].(float64); ok {
		limit = int(l)
	}
	notes, err := a.Store.List(bucket, subBucket, limit, includeDone)
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	return formatNotes(notes)
}

func execSearchNotes(a *app.App, args map[string]any) string {
	query, _ := args["query"].(string)
	includeDone, _ := args["include_done"].(bool)
	limit := 20
	if l, ok := args["limit"].(float64); ok {
		limit = int(l)
	}
	notes, err := a.Store.Search(query, limit, includeDone)
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	if len(notes) == 0 {
		return "no results found"
	}
	return formatNotes(notes)
}

func execGetNote(a *app.App, args map[string]any) string {
	id := int64(0)
	if f, ok := args["id"].(float64); ok {
		id = int64(f)
	}
	n, err := a.Store.GetByID(id)
	if err != nil {
		return fmt.Sprintf("note %d not found", id)
	}
	data, _ := json.MarshalIndent(n, "", "  ")
	return string(data)
}

type noteCompact struct {
	ID        int64  `json:"id"`
	Content   string `json:"content"`
	Bucket    string `json:"bucket"`
	SubBucket string `json:"sub_bucket,omitempty"`
	Done      bool   `json:"done,omitempty"`
	LinearURL string `json:"linear_url,omitempty"`
	PRURL     string `json:"pr_url,omitempty"`
	Created   string `json:"created"`
}

func formatNotes(notes []note.Note) string {
	items := make([]noteCompact, len(notes))
	for i, n := range notes {
		items[i] = noteCompact{
			ID: n.ID, Content: n.Content, Bucket: n.Bucket,
			SubBucket: n.SubBucket, Done: n.Done,
			LinearURL: n.LinearURL, PRURL: n.PRURL,
			Created: n.CreatedAt.Format("2006-01-02T15:04:05Z"),
		}
	}
	data, _ := json.MarshalIndent(items, "", "  ")
	return string(data)
}
