package cmd

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MattMacGregor/jot/internal/app"
	"github.com/MattMacGregor/jot/internal/config"
	"github.com/spf13/cobra"
)

var bucketCmd = &cobra.Command{
	Use:     "bucket",
	Aliases: []string{"b"},
	Short:   "Manage buckets",
}

var bucketListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all buckets",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.New(app.JotDir())
		if err != nil {
			return err
		}
		defer a.Close()

		for _, b := range a.Config.Buckets {
			desc := ""
			if b.Description != "" {
				desc = " — " + b.Description
			}
			fmt.Printf("  %s%s\n", b.Name, desc)
			if len(b.Keywords) > 0 {
				fmt.Printf("    keywords: %s\n", strings.Join(b.Keywords, ", "))
			}
			for _, sb := range b.SubBuckets {
				sdesc := ""
				if sb.Description != "" {
					sdesc = " — " + sb.Description
				}
				fmt.Printf("    └─ %s%s\n", sb.Name, sdesc)
				if len(sb.Keywords) > 0 {
					fmt.Printf("       keywords: %s\n", strings.Join(sb.Keywords, ", "))
				}
			}
		}
		return nil
	},
}

var bucketAddCmd = &cobra.Command{
	Use:   "add <name|parent/child> [keywords...]",
	Short: "Add a bucket or sub-bucket (use / for sub-buckets, e.g. versions/d-rebase)",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		name := strings.ToLower(args[0])
		keywords := args[1:]

		dir := app.JotDir()
		cfgPath := filepath.Join(dir, "config.json")

		cfg, err := config.Load(cfgPath)
		if err != nil {
			return err
		}

		reader := bufio.NewReader(os.Stdin)
		fmt.Print("Description: ")
		description, _ := reader.ReadString('\n')
		description = strings.TrimSpace(description)

		// Check for sub-bucket syntax: parent/child
		if parts := strings.SplitN(name, "/", 2); len(parts) == 2 {
			parent := parts[0]
			child := parts[1]

			bucket := cfg.FindBucket(parent)
			if bucket == nil {
				return fmt.Errorf("parent bucket %q does not exist — create it first with: jot bucket add %s", parent, parent)
			}

			for _, sb := range bucket.SubBuckets {
				if sb.Name == child {
					return fmt.Errorf("sub-bucket %q already exists in %q", child, parent)
				}
			}

			if len(keywords) == 0 {
				keywords = config.GenerateKeywords(child, description)
			}

			bucket.SubBuckets = append(bucket.SubBuckets, config.SubBucket{
				Name:        child,
				Description: description,
				Keywords:    keywords,
			})

			if err := config.Save(cfg, cfgPath); err != nil {
				return err
			}

			repoPath := filepath.Join(dir, "repo", parent, child)
			os.MkdirAll(repoPath, 0o755)

			fmt.Printf("Added sub-bucket: %s/%s\n", parent, child)
			return nil
		}

		// Top-level bucket.
		if cfg.FindBucket(name) != nil {
			return fmt.Errorf("bucket %q already exists", name)
		}

		if len(keywords) == 0 {
			keywords = config.GenerateKeywords(name, description)
		}

		cfg.Buckets = append(cfg.Buckets, config.Bucket{
			Name:        name,
			Description: description,
			Keywords:    keywords,
		})

		if err := config.Save(cfg, cfgPath); err != nil {
			return err
		}

		repoPath := filepath.Join(dir, "repo", name)
		os.MkdirAll(repoPath, 0o755)

		fmt.Printf("Added bucket: %s\n", name)
		return nil
	},
}

var bucketRemoveCmd = &cobra.Command{
	Use:   "remove <name>",
	Short: "Remove a bucket",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		name := strings.ToLower(args[0])
		if name == "inbox" {
			return fmt.Errorf("cannot remove the inbox bucket")
		}

		dir := app.JotDir()
		cfgPath := filepath.Join(dir, "config.json")

		cfg, err := config.Load(cfgPath)
		if err != nil {
			return err
		}

		found := false
		filtered := make([]config.Bucket, 0, len(cfg.Buckets))
		for _, b := range cfg.Buckets {
			if b.Name == name {
				found = true
				continue
			}
			filtered = append(filtered, b)
		}

		if !found {
			return fmt.Errorf("bucket %q not found", name)
		}

		cfg.Buckets = filtered
		if err := config.Save(cfg, cfgPath); err != nil {
			return err
		}

		fmt.Printf("Removed bucket: %s (files in repo preserved)\n", name)
		return nil
	},
}

var bucketShowCmd = &cobra.Command{
	Use:   "show <name>",
	Short: "Show bucket details as JSON",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.New(app.JotDir())
		if err != nil {
			return err
		}
		defer a.Close()

		b := a.Config.FindBucket(strings.ToLower(args[0]))
		if b == nil {
			return fmt.Errorf("bucket %q not found", args[0])
		}

		data, _ := json.MarshalIndent(b, "", "  ")
		fmt.Println(string(data))
		return nil
	},
}

func init() {
	bucketCmd.AddCommand(bucketListCmd)
	bucketCmd.AddCommand(bucketAddCmd)
	bucketCmd.AddCommand(bucketRemoveCmd)
	bucketCmd.AddCommand(bucketShowCmd)
	rootCmd.AddCommand(bucketCmd)
}
