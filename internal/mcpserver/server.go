package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/MattMacGregor/jot/internal/app"
	"github.com/MattMacGregor/jot/internal/note"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// New creates an MCP server wired to the jot app.
func New(a *app.App) *server.MCPServer {
	s := server.NewMCPServer(
		"jot",
		"1.0.0",
		server.WithToolCapabilities(true),
		server.WithResourceCapabilities(true, false),
	)

	// Tools for agentic navigation.
	s.AddTool(mcp.NewTool("list_buckets",
		mcp.WithDescription("List all note buckets with their descriptions, types, keywords, and sub-buckets"),
	), listBucketsHandler(a))

	s.AddTool(mcp.NewTool("list_notes",
		mcp.WithDescription("List notes in a bucket, optionally filtered by sub-bucket. Hides completed tasks by default."),
		mcp.WithString("bucket",
			mcp.Description("Bucket name (e.g. 'versions', 'todo', 'inbox')"),
			mcp.Required(),
		),
		mcp.WithString("sub_bucket",
			mcp.Description("Optional sub-bucket name (e.g. 'd-rebase')"),
		),
		mcp.WithBoolean("include_done",
			mcp.Description("Include completed tasks (default false)"),
		),
		mcp.WithNumber("limit",
			mcp.Description("Max notes to return (default 50)"),
		),
	), listNotesHandler(a))

	s.AddTool(mcp.NewTool("search_notes",
		mcp.WithDescription("Full-text search across all notes. Returns matching notes with content, bucket, links, and status."),
		mcp.WithString("query",
			mcp.Description("Search query (supports partial matches)"),
			mcp.Required(),
		),
		mcp.WithBoolean("include_done",
			mcp.Description("Include completed tasks (default false)"),
		),
		mcp.WithNumber("limit",
			mcp.Description("Max results (default 20)"),
		),
	), searchNotesHandler(a))

	s.AddTool(mcp.NewTool("get_note",
		mcp.WithDescription("Get the full details of a specific note by its ID"),
		mcp.WithNumber("id",
			mcp.Description("Note ID"),
			mcp.Required(),
		),
	), getNoteHandler(a))

	s.AddTool(mcp.NewTool("create_note",
		mcp.WithDescription("Create a new note. Text is auto-classified into buckets, or you can specify a bucket manually."),
		mcp.WithString("text",
			mcp.Description("Note content"),
			mcp.Required(),
		),
		mcp.WithString("bucket",
			mcp.Description("Optional bucket override (skip auto-classification)"),
		),
		mcp.WithString("linear_url",
			mcp.Description("Optional Linear ticket URL to attach"),
		),
		mcp.WithString("pr_url",
			mcp.Description("Optional pull request URL to attach"),
		),
	), createNoteHandler(a))

	s.AddTool(mcp.NewTool("complete_task",
		mcp.WithDescription("Mark a note/task as done"),
		mcp.WithNumber("id",
			mcp.Description("Note ID to mark complete"),
			mcp.Required(),
		),
	), completeTaskHandler(a))

	s.AddTool(mcp.NewTool("attach_links",
		mcp.WithDescription("Attach a Linear ticket URL and/or PR URL to an existing note"),
		mcp.WithNumber("id",
			mcp.Description("Note ID"),
			mcp.Required(),
		),
		mcp.WithString("linear_url",
			mcp.Description("Linear ticket URL"),
		),
		mcp.WithString("pr_url",
			mcp.Description("Pull request URL"),
		),
	), attachLinksHandler(a))

	return s
}

func listBucketsHandler(a *app.App) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		type subBucketInfo struct {
			Name        string   `json:"name"`
			Description string   `json:"description,omitempty"`
			Keywords    []string `json:"keywords,omitempty"`
		}
		type bucketInfo struct {
			Name        string          `json:"name"`
			Description string          `json:"description,omitempty"`
			Type        string          `json:"type"`
			Keywords    []string        `json:"keywords,omitempty"`
			SubBuckets  []subBucketInfo `json:"sub_buckets,omitempty"`
		}

		var buckets []bucketInfo
		for _, b := range a.Config.Buckets {
			bi := bucketInfo{
				Name:        b.Name,
				Description: b.Description,
				Type:        b.Type,
				Keywords:    b.Keywords,
			}
			if bi.Type == "" {
				bi.Type = "note"
			}
			for _, sb := range b.SubBuckets {
				bi.SubBuckets = append(bi.SubBuckets, subBucketInfo{
					Name:        sb.Name,
					Description: sb.Description,
					Keywords:    sb.Keywords,
				})
			}
			buckets = append(buckets, bi)
		}

		data, _ := json.MarshalIndent(buckets, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func listNotesHandler(a *app.App) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		bucket := req.GetString("bucket", "")
		subBucket := req.GetString("sub_bucket", "")
		includeDone := req.GetBool("include_done", false)
		limit := int(req.GetFloat("limit", 50))

		notes, err := a.Store.List(bucket, subBucket, limit, includeDone)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("list error: %v", err)), nil
		}

		return mcp.NewToolResultText(formatNotesJSON(notes)), nil
	}
}

func searchNotesHandler(a *app.App) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		query := req.GetString("query", "")
		if query == "" {
			return mcp.NewToolResultError("query is required"), nil
		}
		includeDone := req.GetBool("include_done", false)
		limit := int(req.GetFloat("limit", 20))

		notes, err := a.Store.Search(query, limit, includeDone)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("search error: %v", err)), nil
		}

		return mcp.NewToolResultText(formatNotesJSON(notes)), nil
	}
}

func getNoteHandler(a *app.App) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id := int64(req.GetFloat("id", 0))
		if id == 0 {
			return mcp.NewToolResultError("id is required"), nil
		}

		n, err := a.Store.GetByID(id)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("note %d not found", id)), nil
		}

		data, _ := json.MarshalIndent(n, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func createNoteHandler(a *app.App) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		text := req.GetString("text", "")
		if text == "" {
			return mcp.NewToolResultError("text is required"), nil
		}
		bucket := req.GetString("bucket", "")
		linearURL := req.GetString("linear_url", "")
		prURL := req.GetString("pr_url", "")

		n, err := a.CaptureNote(text, bucket)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("create error: %v", err)), nil
		}

		if linearURL != "" || prURL != "" {
			n.LinearURL = linearURL
			n.PRURL = prURL
			a.Store.SetLinks(n.ID, linearURL, prURL)
		}

		data, _ := json.MarshalIndent(n, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func completeTaskHandler(a *app.App) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id := int64(req.GetFloat("id", 0))
		if id == 0 {
			return mcp.NewToolResultError("id is required"), nil
		}

		if err := a.Store.MarkDone(id); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("complete error: %v", err)), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Note %d marked as done", id)), nil
	}
}

func attachLinksHandler(a *app.App) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id := int64(req.GetFloat("id", 0))
		if id == 0 {
			return mcp.NewToolResultError("id is required"), nil
		}
		linearURL := req.GetString("linear_url", "")
		prURL := req.GetString("pr_url", "")

		if linearURL == "" && prURL == "" {
			return mcp.NewToolResultError("provide linear_url and/or pr_url"), nil
		}

		if err := a.Store.SetLinks(id, linearURL, prURL); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("link error: %v", err)), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Links attached to note %d", id)), nil
	}
}

type noteJSON struct {
	ID        int64  `json:"id"`
	Content   string `json:"content"`
	Bucket    string `json:"bucket"`
	SubBucket string `json:"sub_bucket,omitempty"`
	Done      bool   `json:"done,omitempty"`
	LinearURL string `json:"linear_url,omitempty"`
	PRURL     string `json:"pr_url,omitempty"`
	CreatedAt string `json:"created_at"`
}

func formatNotesJSON(notes []note.Note) string {
	if len(notes) == 0 {
		return "[]"
	}
	items := make([]noteJSON, len(notes))
	for i, n := range notes {
		items[i] = noteJSON{
			ID:        n.ID,
			Content:   n.Content,
			Bucket:    n.Bucket,
			SubBucket: n.SubBucket,
			Done:      n.Done,
			LinearURL: n.LinearURL,
			PRURL:     n.PRURL,
			CreatedAt: n.CreatedAt.Format("2006-01-02T15:04:05Z"),
		}
	}
	data, _ := json.MarshalIndent(items, "", "  ")
	return string(data)
}
