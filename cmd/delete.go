/*
Copyright © 2025 Front Matter <info@front-matter.io>
*/
package cmd

import (
	"encoding/json/v2"
	"fmt"
	"time"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/inveniordm"
	"github.com/front-matter/commonmeta/jsonutils"
	"github.com/front-matter/commonmeta/utils"
	"github.com/spf13/cobra"
	"golang.org/x/time/rate"
)

// deleteCmd represents the decode command
var deleteCmd = &cobra.Command{
	Use:   "delete",
	Short: "Deletes a InvenioRDM record.",
	Long: `Deletes a InvenioRDM record by id.
	
	Example usage:
	
	commonmeta delete fh8y2-aef76`,
	Run: func(cmd *cobra.Command, args []string) {
		host, _ := cmd.Flags().GetString("host")
		token, _ := cmd.Flags().GetString("token")

		var record commonmeta.APIResponse

		if len(args) == 0 {
			fmt.Println("Please provide an input")
			return
		}
		input := args[0]
		rid, ok := utils.ValidateRID(input)
		if !ok {
			fmt.Println("Please provide a valid input")
			return
		}
		if host == "" || token == "" {
			fmt.Println("Please provide an inveniordm host and token")
			return
		}
		rl := rate.NewLimiter(rate.Every(10*time.Second), 100)
		client := inveniordm.NewClient(rl, host)
		record.ID = rid
		record, err := inveniordm.DeleteDraftRecord(record, token, client)
		if err != nil {
			cmd.PrintErr(err)
		}

		var output []byte
		output, err = json.Marshal(record)
		if err != nil {
			cmd.PrintErr(err)
		}

		out, indentErr := jsonutils.Indent(output)
		if indentErr != nil {
			cmd.PrintErrln(indentErr)
		}
		cmd.Println(string(out))

		if err != nil {
			cmd.PrintErr(err)
		}
	},
}

func init() {
	rootCmd.AddCommand(deleteCmd)
}
