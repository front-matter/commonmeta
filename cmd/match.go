/*
Copyright © 2024-2025 Front Matter <info@front-matter.io>
*/
package cmd

import (
	"cmp"
	"errors"
	"fmt"

	"github.com/front-matter/commonmeta/jsonutils"
	"github.com/front-matter/commonmeta/ror"
	"github.com/spf13/cobra"
)

var matchCmd = &cobra.Command{
	Use:   "match <input>",
	Short: "Match a string to an identifier",
	Long: `Match a string to an identifier. Supports affiliation matching with the ROR API.
Example usage:

commonmeta match "Leibniz Universität Hannover"
commonmeta match "MIT" --to inveniordm`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if from := cmp.Or(formatFlag(cmd, "from"), "ror"); from != "ror" {
			return fmt.Errorf("%s: only ror is supported as input format", from)
		}
		to := cmp.Or(formatFlag(cmd, "to"), "ror")
		if to != "ror" && to != "inveniordm" {
			return fmt.Errorf("%s: only ror and inveniordm are supported as output format", to)
		}
		org, err := ror.MatchOrganization(args[0])
		if err != nil {
			return err
		}
		if org.ID == "" {
			return errors.New("no match found")
		}
		output, err := writeOrganization(org, to)
		if err != nil {
			return err
		}
		if to == "ror" {
			if output, err = jsonutils.Indent(output); err != nil {
				return err
			}
		}
		cmd.Println(string(output))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(matchCmd)
	matchCmd.Flags().StringP("from", "f", "ror", "the format to match against, only ror is supported")
	addToFlag(matchCmd, "ror")
}
