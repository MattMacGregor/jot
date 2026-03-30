package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MattMacGregor/jot/internal/app"
	"github.com/MattMacGregor/jot/internal/sync/dns"
	"github.com/MattMacGregor/jot/internal/sync/packer"
	jsync "github.com/MattMacGregor/jot/internal/sync"
	"github.com/spf13/cobra"
)

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Sync notes to/from Cloudflare DNS TXT records",
	Long:  "Encrypt and store notes in DNS TXT records for free global backup.",
}

var pushCmd = &cobra.Command{
	Use:   "push",
	Short: "Encrypt and push all notes to DNS",
	RunE: func(cmd *cobra.Command, args []string) error {
		dryRun, _ := cmd.Flags().GetBool("dry-run")

		a, syncer, err := buildSyncer(true)
		if err != nil {
			return err
		}
		defer a.Close()

		idx, err := syncer.Push(context.Background(), dryRun)
		if err != nil {
			return err
		}

		if dryRun {
			fmt.Printf("\nDry run: would write %d chunks\n", idx.Chunks)
		} else {
			fmt.Printf("\nPushed %d chunks\n", idx.Chunks)
		}
		return nil
	},
}

var pullCmd = &cobra.Command{
	Use:   "pull",
	Short: "Pull notes from DNS, decrypt, and merge locally",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, syncer, err := buildSyncer(false)
		if err != nil {
			return err
		}
		defer a.Close()

		result, err := syncer.Pull(context.Background())
		if err != nil {
			return err
		}

		fmt.Printf("Merged %d notes from DNS (pushed %s)\n", result.Upserted, result.TS)
		return nil
	},
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show sync status from DNS",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, syncer, err := buildSyncer(false)
		if err != nil {
			return err
		}
		defer a.Close()

		status, err := syncer.Status(context.Background())
		if err != nil {
			return err
		}

		fmt.Printf("Last push:  %s\n", status.TS)
		fmt.Printf("Notes:      %d\n", status.Notes)
		fmt.Printf("Chunks:     %d\n", status.Chunks)
		fmt.Printf("SHA256:     %s\n", status.SHA256)
		return nil
	},
}

var keygenCmd = &cobra.Command{
	Use:   "keygen",
	Short: "Generate age encryption keypair for sync",
	RunE: func(cmd *cobra.Command, args []string) error {
		dir := app.JotDir()
		identityPath := filepath.Join(dir, "age-identity.txt")

		if _, err := os.Stat(identityPath); err == nil {
			return fmt.Errorf("identity already exists at %s (delete it first to regenerate)", identityPath)
		}

		pubKey, err := packer.GenerateKeypair(identityPath)
		if err != nil {
			return err
		}

		fmt.Printf("Generated age keypair\n")
		fmt.Printf("  Identity (private): %s\n", identityPath)
		fmt.Printf("  Recipient (public): %s\n", pubKey)
		fmt.Printf("\nAdd the recipient to your config with:\n")
		fmt.Printf("  Add \"age_recipient\": \"%s\" to the sync section of %s/config.json\n", pubKey, dir)
		return nil
	},
}

func init() {
	pushCmd.Flags().Bool("dry-run", false, "show what would be written without writing")
	syncCmd.AddCommand(pushCmd, pullCmd, statusCmd, keygenCmd)
	rootCmd.AddCommand(syncCmd)
}

// buildSyncer creates an App and Syncer from config. needsToken controls whether
// a Cloudflare API token is required (push needs it, pull/status don't).
func buildSyncer(needsToken bool) (*app.App, *jsync.Syncer, error) {
	a, err := app.New(app.JotDir())
	if err != nil {
		return nil, nil, err
	}

	sc := a.Config.Sync
	if sc == nil {
		a.Close()
		return nil, nil, fmt.Errorf("no sync config found in %s/config.json — add a \"sync\" section", a.Dir)
	}

	if sc.AgeRecipient == "" {
		a.Close()
		return nil, nil, fmt.Errorf("no age_recipient in sync config — run `jot sync keygen` first")
	}

	prefix := sc.Prefix
	if prefix == "" {
		prefix = "_jot"
	}

	identityPath := filepath.Join(a.Dir, "age-identity.txt")

	syncer := &jsync.Syncer{
		Store:        a.Store,
		DNS:          dns.NewResolver(sc.Domain, prefix),
		IdentityPath: identityPath,
		Recipient:    sc.AgeRecipient,
	}

	if needsToken {
		token := loadCFToken(a.Dir)
		if token == "" {
			a.Close()
			return nil, nil, fmt.Errorf("cloudflare API token required — set JOT_CF_API_TOKEN or create %s/cf-token", a.Dir)
		}
		syncer.CF = dns.NewClient(token, sc.ZoneID, sc.Domain, prefix)
	}

	return a, syncer, nil
}

// loadCFToken reads the Cloudflare API token from env or file.
func loadCFToken(dir string) string {
	if token := os.Getenv("JOT_CF_API_TOKEN"); token != "" {
		return token
	}

	tokenPath := filepath.Join(dir, "cf-token")
	data, err := os.ReadFile(tokenPath)
	if err != nil {
		return ""
	}
	return trimToken(string(data))
}

func trimToken(s string) string {
	return strings.TrimSpace(s)
}

