/*
Copyright © 2024-2025 Front Matter <info@front-matter.io>
*/
package cmd

import (
	"cmp"

	"github.com/spf13/cobra"
)

var putCmd = &cobra.Command{
	Use:   "put <input>",
	Short: "Register a single record with a service, same as push",
	Long: `Convert the metadata for a single record and register it with a service. This does
the same as push with one record. Example usage:

commonmeta put 10.5555/12345678 --to inveniordm --host rogue-scholar.org --token mytoken`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		to := cmp.Or(formatFlag(cmd, "to"), "inveniordm")
		if err := checkService(cmd, to); err != nil {
			return err
		}
		return pushInput(cmd, args[0], formatFlag(cmd, "from"), to)
	},
}

func init() {
	rootCmd.AddCommand(putCmd)
	addFromFlag(putCmd)
	addToFlag(putCmd, "inveniordm")
	addSourceFlags(putCmd)
	addClientFlag(putCmd)
	addServiceFlags(putCmd)
}
