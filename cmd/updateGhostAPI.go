/*
Copyright © 2024-2025 Front Matter <info@front-matter.io>
*/
package cmd

import (
	"github.com/front-matter/commonmeta/ghost"
	"github.com/spf13/cobra"
)

// updateGhostAPICmd represents the update-ghost-post command
var updateGhostAPICmd = &cobra.Command{
	Use:   "update-ghost-post <doi>",
	Short: "Update a Ghost post with its DOI",
	Long: `Update a Ghost post with its DOI. Example usage:

commonmeta update-ghost-post 10.59350/2shz7-ehx26 --api-key mykey --api-url https://example.org`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		apiKey, _ := cmd.Flags().GetString("api-key")
		apiURL, _ := cmd.Flags().GetString("api-url")
		output, err := ghost.UpdateGhostPost(args[0], apiKey, apiURL)
		if err != nil {
			return err
		}
		cmd.Println(output)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(updateGhostAPICmd)

	updateGhostAPICmd.Flags().String("api-key", "", "Ghost API key")
	updateGhostAPICmd.Flags().String("api-url", "", "Ghost API URL")
}
