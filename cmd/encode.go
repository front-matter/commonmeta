/*
Copyright © 2024-2025 Front Matter <info@front-matter.io>
*/
package cmd

import (
	"fmt"

	"github.com/front-matter/commonmeta/doiutils"
	"github.com/spf13/cobra"
)

var encodeCmd = &cobra.Command{
	Use:   "encode <prefix>",
	Short: "Generate a random DOI string given a prefix",
	Long: `Generate a random DOI string given a prefix. Example usage:

commonmeta encode 10.5555`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		prefix, ok := doiutils.ValidatePrefix(args[0])
		if !ok {
			return fmt.Errorf("invalid prefix: %s", args[0])
		}
		cmd.Println(doiutils.EncodeDOI(prefix))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(encodeCmd)
}
