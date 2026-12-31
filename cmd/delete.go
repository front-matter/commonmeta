/*
Copyright © 2025 Front Matter <info@front-matter.io>
*/
package cmd

import (
	"errors"
	"fmt"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/inveniordm"
	"github.com/front-matter/commonmeta/utils"
	"github.com/spf13/cobra"
)

var deleteCmd = &cobra.Command{
	Use:   "delete <id>",
	Short: "Delete the draft of an InvenioRDM record",
	Long: `Delete the draft of an InvenioRDM record. Example usage:

commonmeta delete fh8y2-aef76 --host rogue-scholar.org --token mytoken`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		host, _ := cmd.Flags().GetString("host")
		token, _ := cmd.Flags().GetString("token")
		rid, ok := utils.ValidateRID(args[0])
		if !ok {
			return fmt.Errorf("invalid record id: %s", args[0])
		}
		if host == "" || token == "" {
			return errors.New("please provide an InvenioRDM host and token with --host and --token")
		}
		record, err := inveniordm.DeleteDraftRecord(commonmeta.APIResponse{ID: rid}, token, newInvenioClient(host))
		return printResult(cmd, record, err)
	},
}

func init() {
	rootCmd.AddCommand(deleteCmd)
	addHostFlags(deleteCmd)
}
