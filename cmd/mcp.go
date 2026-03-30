package cmd

import (
	"github.com/MattMacGregor/jot/internal/app"
	"github.com/MattMacGregor/jot/internal/mcpserver"
	"github.com/mark3labs/mcp-go/server"
	"github.com/spf13/cobra"
)

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Start the MCP server (stdio transport)",
	Long: `Start a Model Context Protocol server over stdio.

This allows AI models (via Ollama, Claude Desktop, etc.) to browse
buckets, search notes, create notes, and complete tasks agentically.

Configure in your MCP client:
  {
    "mcpServers": {
      "jot": {
        "command": "jot",
        "args": ["mcp"]
      }
    }
  }`,
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.New(app.JotDir())
		if err != nil {
			return err
		}
		defer a.Close()

		s := mcpserver.New(a)
		return server.ServeStdio(s)
	},
}

func init() {
	rootCmd.AddCommand(mcpCmd)
}
