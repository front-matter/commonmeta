/*
Copyright © 2024-2025 Front Matter <info@front-matter.io>
*/
package cmd

import (
	"os"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/ror"
	"github.com/front-matter/commonmeta/sqlite"
	"github.com/spf13/cobra"
)

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:     "commonmeta",
	Version: commonmeta.Version,
	Short:   "Convert scholarly metadata between formats",
	Long: `Convert scholarly metadata between formats. Currently
supported formats include Crossref, DataCite, Schema.org, OpenAlex, CSL, InvenioRDM,
and ROR. Example usage:

commonmeta convert 10.5555/12345678
commonmeta list --from crossref --number 10 --to bibtex
commonmeta import 10.5555/12345678`,
	SilenceUsage: true,
}

// Execute runs the command line interface.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.SetOut(os.Stdout)
	rootCmd.SetErr(os.Stderr)
	rootCmd.SetGlobalNormalizationFunc(normalizeFlag)
	rootCmd.AddCommand(sqlite.Commands()...)
	ror.SetFinder(sqlite.Finder(sqlite.Path("")))
}
