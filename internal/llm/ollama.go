package llm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/MattMacGregor/jot/internal/app"
)

const defaultModel = "qwen3:4b"

const (
	colorDim     = "\033[2m"
	colorReset   = "\033[0m"
	colorCyan    = "\033[36m"
	colorYellow  = "\033[33m"
	colorMagenta = "\033[35m"
)

type chatRequest struct {
	Model    string           `json:"model"`
	Messages []message        `json:"messages"`
	Stream   bool             `json:"stream"`
	Think    bool             `json:"think,omitempty"`
	Tools    []map[string]any `json:"tools,omitempty"`
}

type message struct {
	Role      string     `json:"role"`
	Content   string     `json:"content"`
	Thinking  string     `json:"thinking,omitempty"`
	ToolCalls []toolCall `json:"tool_calls,omitempty"`
}

type chatResponse struct {
	Message message `json:"message"`
	Done    bool    `json:"done"`
	Error   string  `json:"error,omitempty"`
}

func endpoint() string {
	if e := os.Getenv("OLLAMA_HOST"); e != "" {
		return e
	}
	return "http://localhost:11434"
}

func ensureServing() error {
	client := &http.Client{Timeout: 500 * time.Millisecond}
	if resp, err := client.Get(endpoint()); err == nil {
		resp.Body.Close()
		return nil
	}

	cmd := exec.Command("ollama", "serve")
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start ollama serve: %w", err)
	}
	go cmd.Wait()

	for range 20 {
		time.Sleep(500 * time.Millisecond)
		if resp, err := client.Get(endpoint()); err == nil {
			resp.Body.Close()
			return nil
		}
	}
	return fmt.Errorf("ollama serve started but not responding after 10s")
}

const systemPrompt = `You have access to a note-taking system. Use tools to look up information before answering. Never guess note content or IDs.

Before giving a final answer, ALWAYS use search_notes to search for relevant keywords across ALL buckets. Do not rely only on listing a single bucket — notes may be spread across multiple buckets. If the user asks about a topic, search for it by name to ensure you find every mention.`

// doChat makes a single non-streaming chat request to ollama.
func doChat(model string, messages []message, think bool, tools []map[string]any) (*chatResponse, error) {
	reqBody := chatRequest{
		Model:    model,
		Messages: messages,
		Stream:   false,
		Think:    think,
		Tools:    tools,
	}
	data, _ := json.Marshal(reqBody)

	resp, err := http.Post(endpoint()+"/api/chat", "application/json", bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("ollama API error: %w", err)
	}
	defer resp.Body.Close()

	var result chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return &result, nil
}

// Ask runs an agentic tool-calling loop: the model explores jot via tools
// until it has enough context to answer the question.
func Ask(a *app.App, model, question string, showThink bool) error {
	if model == "" {
		model = defaultModel
	}

	if err := ensureServing(); err != nil {
		return fmt.Errorf("%w\nIs ollama installed? https://ollama.com", err)
	}

	// Pre-load bucket list so the model can skip the list_buckets call.
	bucketInfo := execListBuckets(a)
	fmt.Printf("%s%s[tool] list_buckets()%s\n", colorDim, colorYellow, colorReset)

	messages := []message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: question},
		{Role: "assistant", Content: "", ToolCalls: []toolCall{{Function: struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}{Name: "list_buckets", Arguments: json.RawMessage(`{}`)}}}},
		{Role: "tool", Content: bucketInfo},
	}

	// Track whether the model supports thinking (some don't).
	thinkEnabled := showThink

	maxRounds := 10
	for round := range maxRounds {
		_ = round

		result, err := doChat(model, messages, thinkEnabled, toolDefs)
		if err != nil {
			return err
		}

		// If model doesn't support thinking, disable and retry.
		if result.Error != "" {
			if thinkEnabled && strings.Contains(result.Error, "does not support thinking") {
				thinkEnabled = false
				if showThink {
					fmt.Printf("%s%s[note] model %s does not support --think, continuing without it%s\n", colorDim, colorYellow, model, colorReset)
				}
				result, err = doChat(model, messages, false, toolDefs)
				if err != nil {
					return err
				}
			}
			if result.Error != "" {
				return fmt.Errorf("ollama: %s", result.Error)
			}
		}

		// Show thinking if present.
		if result.Message.Thinking != "" && showThink {
			fmt.Printf("%s%s[thinking] %s%s\n\n", colorDim, colorCyan, result.Message.Thinking, colorReset)
		}

		// No tool calls — this is the final answer.
		if len(result.Message.ToolCalls) == 0 {
			fmt.Println(RenderMarkdown(result.Message.Content))
			return nil
		}

		// Add assistant message with tool calls to history.
		messages = append(messages, result.Message)

		// Execute each tool call.
		for _, tc := range result.Message.ToolCalls {
			argsJSON, _ := json.Marshal(tc.Function.Arguments)

			// Log the tool call.
			fmt.Printf("%s%s[tool] %s(%s)%s\n", colorDim, colorYellow, tc.Function.Name, string(argsJSON), colorReset)

			toolResult := executeTool(a, tc)

			// Add tool result to message history.
			messages = append(messages, message{
				Role:    "tool",
				Content: toolResult,
			})
		}
	}

	return fmt.Errorf("agent loop exceeded %d rounds without a final answer", maxRounds)
}

// StreamResponse sends a simple (non-agentic) chat and streams to stdout.
func StreamResponse(model, system, userMsg string, showThink bool) error {
	if model == "" {
		model = defaultModel
	}

	if err := ensureServing(); err != nil {
		return fmt.Errorf("%w\nIs ollama installed? https://ollama.com", err)
	}

	reqBody := chatRequest{
		Model: model,
		Messages: []message{
			{Role: "system", Content: system},
			{Role: "user", Content: userMsg},
		},
		Stream: true,
		Think:  showThink,
	}
	data, _ := json.Marshal(reqBody)

	resp, err := http.Post(endpoint()+"/api/chat", "application/json", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("ollama API error: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("ollama error (%d): %s", resp.StatusCode, string(body))
	}

	decoder := json.NewDecoder(resp.Body)
	wasThinking := false

	for {
		var chunk chatResponse
		if err := decoder.Decode(&chunk); err != nil {
			if err == io.EOF {
				break
			}
			return err
		}

		if chunk.Message.Thinking != "" && showThink {
			if !wasThinking {
				fmt.Print(colorDim + colorCyan + "[thinking] ")
				wasThinking = true
			}
			fmt.Print(chunk.Message.Thinking)
		}

		if chunk.Message.Content != "" {
			if wasThinking {
				fmt.Print(colorReset + "\n\n")
				wasThinking = false
			}
			fmt.Print(chunk.Message.Content)
		}

		if chunk.Done {
			if wasThinking {
				fmt.Print(colorReset)
			}
			break
		}
	}
	fmt.Println()
	return nil
}
