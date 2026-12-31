/*
Copyright © 2025 Front Matter <info@front-matter.io>
*/
package cmd

import (
	"errors"
	"fmt"

	"github.com/front-matter/commonmeta/inveniordm"
	"github.com/front-matter/commonmeta/jsonutils"
	"github.com/spf13/cobra"
)

// setupCmd represents the setup command
var setupCmd = &cobra.Command{
	Use:   "setup",
	Short: "Set up communities in InvenioRDM",
	Long: `Setup metadata, currently only InvenioRDM is supported. Example usage:

	commonmeta setup --to inveniordm --host example.org --token mytoken`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		fromHost, _ := cmd.Flags().GetString("from-host")
		fromToken, _ := cmd.Flags().GetString("from-token")
		host, _ := cmd.Flags().GetString("host")
		token, _ := cmd.Flags().GetString("token")
		action, _ := cmd.Flags().GetString("action")
		if to := formatFlag(cmd, "to"); to != "inveniordm" {
			return fmt.Errorf("%s: only inveniordm is supported", to)
		}
		if host == "" || token == "" {
			return errors.New("please provide an InvenioRDM host and token with --host and --token")
		}

		client := newInvenioClient(host)
		var output []byte
		var err error
		switch action {
		case "create_subject_communities":
			output, err = inveniordm.CreateSubjectCommunities(token, client)
		case "transfer_blog_communities":
			output, err = inveniordm.TransferCommunities("blog", token, fromToken, newInvenioClient(fromHost), client)
		case "transfer_topic_communities":
			output, err = inveniordm.TransferCommunities("topic", token, fromToken, newInvenioClient(fromHost), client)
		default:
			err = fmt.Errorf("%s: unknown action", action)
		}
		if err != nil {
			return err
		}
		if output, err = jsonutils.Indent(output); err != nil {
			return err
		}
		cmd.Println(string(output))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(setupCmd)
	addToFlag(setupCmd, "inveniordm")
	addHostFlags(setupCmd)
	setupCmd.Flags().String("from-host", "", "InvenioRDM host to transfer communities from")
	setupCmd.Flags().String("from-token", "", "API token for the InvenioRDM host to transfer from")
	setupCmd.Flags().String("action", "create_subject_communities", "create_subject_communities, transfer_blog_communities or transfer_topic_communities")
}
