/*
Copyright © 2024-2025 Front Matter <info@front-matter.io>
*/
package cmd

import (
	"fmt"

	"github.com/front-matter/commonmeta/ror"
	"github.com/front-matter/commonmeta/spdx"
	"github.com/spf13/cobra"
)

// installCmd represents the install command
var installCmd = &cobra.Command{
	Use:   "install <vocabulary>",
	Short: "Install a vocabulary",
	Long: `Install a vocabulary. Example usage:

commonmeta install spdx`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dataVersion, _ := cmd.Flags().GetString("data-version")
		var fileName string
		var err error
		switch args[0] {
		case "spdx":
			_, err = spdx.FetchAll()
			fileName = spdx.SPDXFilename
		case "ror":
			var release ror.Release
			if release, err = ror.FindRelease(dataVersion); err == nil {
				fileName, err = ror.Save(release)
			}
		default:
			err = fmt.Errorf("%s: unsupported vocabulary, please use spdx or ror", args[0])
		}
		if err != nil {
			return err
		}
		cmd.Printf("Saved %s file: %s\n", args[0], fileName)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(installCmd)
	installCmd.Flags().String("data-version", "", "data version (only ror)")
}
