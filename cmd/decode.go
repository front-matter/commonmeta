/*
Copyright © 2024-2025 Front Matter <info@front-matter.io>
*/
package cmd

import (
	"github.com/front-matter/commonmeta/utils"
	"github.com/spf13/cobra"
)

var decodeCmd = &cobra.Command{
	Use:   "decode <identifier>",
	Short: "Decode an identifier",
	Long: `Decode a DOI, ROR or ORCID identifier. For DOIs only Crockford base32-encoding is
supported, used by Rogue Scholar and some DataCite members. Example usage:

commonmeta decode 10.54900/d3ck1-skq19`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		number, err := utils.DecodeID(args[0])
		if err != nil {
			return err
		}
		cmd.Println(number)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(decodeCmd)
}
