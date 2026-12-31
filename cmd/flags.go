package cmd

import (
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/front-matter/commonmeta/citation"
)

// normalizeFlag makes flags available with underscore and dash, and with their
// name in commonmeta-rs.
func normalizeFlag(_ *pflag.FlagSet, name string) pflag.NormalizedName {
	name = strings.ReplaceAll(name, "_", "-")
	switch name {
	case "test-mode":
		name = "development"
	case "clients", "journals", "sources":
		name = "containers"
	}
	return pflag.NormalizedName(name)
}

// formatAliases are other names for formats, including those in commonmeta-rs.
var formatAliases = map[string]string{
	"crossref_xml": "crossrefxml",
	"datacitexml":  "datacite_xml",
	"schema_org":   "schemaorg",
}

// formatFlag returns the format in the --from or --to flag.
func formatFlag(cmd *cobra.Command, flag string) string {
	name, _ := cmd.Flags().GetString(flag)
	name = strings.ToLower(name)
	if format, ok := formatAliases[name]; ok {
		return format
	}
	return name
}

func addFromFlag(cmd *cobra.Command) {
	cmd.Flags().StringP("from", "f", "", "the format to convert from")
}

func addToFlag(cmd *cobra.Command, format string) {
	cmd.Flags().StringP("to", "t", format, "the format to convert to")
}

// addSourceFlags adds the flags for reading metadata.
func addSourceFlags(cmd *cobra.Command) {
	cmd.Flags().String("from-host", "", "InvenioRDM host to read from")
	cmd.Flags().String("from-token", "", "API token for the InvenioRDM host to read from")
	cmd.Flags().Bool("match", true, "match affiliation names with ROR")
}

// addQueryFlags adds the flags for selecting metadata from an API.
func addQueryFlags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.IntP("number", "n", 0, "number of results")
	f.Int("page", 1, "page number")
	f.String("member", "", "Crossref member ID")
	f.String("type", "", "work type")
	f.String("year", "", "work publication year")
	f.String("language", "", "work language")
	f.String("orcid", "", "ORCID ID")
	f.String("affiliation", "", "affiliation name")
	f.String("ror", "", "ROR ID")
	f.String("community", "", "InvenioRDM community slug")
	f.String("subject", "", "subject area")
	f.Bool("sample", false, "random sample")
	f.Bool("has-orcid", false, "has one or more ORCID IDs")
	f.Bool("has-ror-id", false, "has one or more ROR IDs")
	f.Bool("has-references", false, "has references")
	f.Bool("has-relation", false, "has relation")
	f.Bool("has-abstract", false, "has abstract")
	f.Bool("has-award", false, "has award")
	f.Bool("has-license", false, "has license")
	f.Bool("has-archive", false, "has archive")
}

// addClientFlag adds the flag for the DataCite client, which is used to select
// metadata, and as account to register DOIs.
func addClientFlag(cmd *cobra.Command) {
	cmd.Flags().String("client", "", "DataCite client ID")
}

// addDepositorFlags adds the flags for the header of Crossref XML.
func addDepositorFlags(cmd *cobra.Command) {
	cmd.Flags().String("depositor", "", "Crossref account depositor")
	cmd.Flags().String("email", "info@front-matter.io", "account email")
	cmd.Flags().String("registrant", "", "Crossref account registrant")
}

// addServiceFlags adds the flags for registering metadata with a service.
func addServiceFlags(cmd *cobra.Command) {
	addDepositorFlags(cmd)
	addHostFlags(cmd)
	cmd.Flags().String("login-id", "", "Crossref account login")
	cmd.Flags().String("login-passwd", "", "Crossref account password")
	cmd.Flags().String("password", "", "DataCite client password")
	cmd.Flags().Bool("development", false, "use the test system")
}

func addHostFlags(cmd *cobra.Command) {
	cmd.Flags().String("host", "", "InvenioRDM host")
	cmd.Flags().String("token", "", "API token")
}

func addCitationFlags(cmd *cobra.Command) {
	cmd.Flags().StringP("style", "s", citation.DefaultStyle, "CSL style for citation output, by name or path of a .csl file")
	cmd.Flags().StringP("locale", "l", "", "locale for citation output: en-US, de-DE or es-ES")
}

func addNoNetworkFlag(cmd *cobra.Command) {
	cmd.Flags().Bool("no-network", false, "don't use the network, only files and the local database")
}
