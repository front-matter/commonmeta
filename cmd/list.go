/*
Copyright © 2024-2025 Front Matter <info@front-matter.io>
*/
package cmd

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/front-matter/commonmeta/bibtex"
	"github.com/front-matter/commonmeta/citation"
	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/containers"
	"github.com/front-matter/commonmeta/crossref"
	"github.com/front-matter/commonmeta/crossrefxml"
	"github.com/front-matter/commonmeta/csl"
	"github.com/front-matter/commonmeta/datacite"
	"github.com/front-matter/commonmeta/datacitexml"
	"github.com/front-matter/commonmeta/inveniordm"
	"github.com/front-matter/commonmeta/ioutils"
	"github.com/front-matter/commonmeta/jsonutils"
	"github.com/front-matter/commonmeta/openalex"
	"github.com/front-matter/commonmeta/ris"
	"github.com/front-matter/commonmeta/ror"
	"github.com/front-matter/commonmeta/schemaorg"
	"github.com/front-matter/commonmeta/sqlite"

	"github.com/spf13/cobra"
)

// listCmd represents the list command
var listCmd = &cobra.Command{
	Use:   "list [input]",
	Short: "A list of scholarly metadata",
	Long: `A list of scholarly metadata retrieved via file or API. The input is a file with a
list of records, or a SQLite database, where the first 10 records are shown
unless --number is used (0 for all). With the ISSN, OpenAlex source ID, DataCite
client ID or DOI of a journal, repository or other container as input, this is the
container and its latest works. Example usage:

commonmeta list --number 10 --member 78 --type journal-article --from crossref
commonmeta list --number 10 --client cern.zenodo --type dataset --from datacite
commonmeta list --number 10 --from inveniordm --from-host rogue-scholar.org --community front_matter
commonmeta list records.json --from commonmeta --to bibtex
commonmeta list crossref-2026-06-15.sqlite3.zst --number 100 --to csl
commonmeta list 2749-9952 --number 20`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var input string // a file, content is fetched via API without it
		var err error
		var data []commonmeta.Data
		var entities []commonmeta.Entity // also has persons, organizations and containers
		var orgdata []ror.ROR
		var output []byte

		number, _ := cmd.Flags().GetInt("number")
		page, _ := cmd.Flags().GetInt("page")
		from, to := formatFlag(cmd, "from"), cmp.Or(formatFlag(cmd, "to"), "commonmeta")
		type_, _ := cmd.Flags().GetString("type")
		country, _ := cmd.Flags().GetString("country")
		dateUpdated, _ := cmd.Flags().GetString("date-updated")
		dataVersion, _ := cmd.Flags().GetString("data-version")
		vocabulary, _ := cmd.Flags().GetBool("vocabulary")
		file, _ := cmd.Flags().GetString("file")
		match, _ := cmd.Flags().GetBool("match")
		noNetwork, _ := cmd.Flags().GetBool("no-network")
		if noNetwork {
			ioutils.DisableNetwork()
			match = false
		}

		// extract the file extension and check if output file should be compressed
		// if the file name is empty, set it to the default value
		file, extension, compress := ioutils.GetExtension(file, ".json")

		if len(args) > 0 {
			input = args[0]
			if _, type_ := containers.ParseIdentifier(input); !inputFile(input) && type_ == "" {
				return fmt.Errorf("file not found: %s", input)
			}
		}

		container := input != "" && !inputFile(input)
		if container && !slices.Contains([]string{"", "commonmeta", "crossref", "datacite", "openalex"}, from) {
			return fmt.Errorf("%s: containers are not available in this format", from)
		}
		if input != "" && !container && from == "" && !sqlite.IsDatabase(input) {
			from = findFormat(input)
		}
		if container {
			entities, err = listContainer(cmd, input, number, page, match)
			data = commonmeta.Works(entities)
		} else if input != "" && sqlite.IsDatabase(input) {
			entities, err = listStored(cmd, input, from)
			data = commonmeta.Works(entities)
			if from == "ror" && !cmd.Flags().Changed("to") {
				to = "commonmeta"
			}
		} else if from == "ror" {
			// organizations from ROR stay in ROR format unless asked otherwise
			if !cmd.Flags().Changed("to") {
				to = "ror"
			}
			if type_ != "" && !slices.Contains(ror.RORTypes, type_) {
				return fmt.Errorf("%s: please provide a valid type, one of %s", type_, strings.Join(ror.RORTypes, ", "))
			}
			switch {
			case input != "":
				orgdata, err = ror.LoadAll(input)
			default:
				orgdata, input, err = listOrganizations(cmd, dataVersion)
			}
		} else if input != "" && (from == "" || from == "commonmeta") {
			entities, err = commonmeta.LoadEntities(input)
			data = commonmeta.Works(entities)
		} else if input != "" && isContainer(from) {
			entities, err = loadContainers(input, from)
		} else if input != "" && isORCID(from) {
			entities, err = loadPersons(input)
		} else if input != "" {
			data, err = loadWorks(input, from, match)
		} else {
			data, err = fetchWorks(cmd, from)
		}
		if err != nil {
			return err
		}

		// optionally filter orgdata by type, country, number and page
		if len(orgdata) > 0 && (type_ != "" || country != "" || file != "" || dateUpdated != "" || number != 0) {
			orgdata, err = ror.FilterList(orgdata, type_, country, dateUpdated, file, number, page)
			if err != nil {
				return err
			}
		}
		if from == "ror" && len(entities) == 0 && slices.Contains([]string{"commonmeta", "schemaorg"}, to) {
			entities = ror.ReadAll(orgdata)
		}

		others := len(entities) - len(data)
		if others > 0 && canWriteEntities(entities, to) {
			output, err = writeEntities(entities, to, extension)
		} else if others > 0 && len(data) == 0 {
			err = fmt.Errorf("%s: %w", to, errEntityFormat)
		} else if from == "ror" && to == "ror" {
			output, err = ror.WriteAll(orgdata, extension)
		} else if from == "ror" && to == "inveniordm" {
			output, err = ror.WriteAllInvenioRDM(orgdata, extension)
		} else {
			output, err = writeWorks(cmd, data, to, extension)
		}
		if err != nil {
			return err
		}
		if others > 0 && !canWriteEntities(entities, to) {
			cmd.PrintErrf("%d item(s) left out, %s only supports works\n", others, to)
		}

		if isJSON(to) && extension == ".json" {
			output, err = jsonutils.Indent(output)
			if err != nil {
				return err
			}
		}

		if file != "" {
			if input != "" && extension == ".yaml" {
				output = append([]byte("# file generated from "+input+"\n\n"), output...)
			}
			switch compress {
			case "gz":
				err = ioutils.WriteGZFile(file, output)
			case "zip":
				err = ioutils.WriteZIPFile(file, output)
			default:
				err = ioutils.WriteFile(file, output)
			}
			if err != nil {
				return fmt.Errorf("writing output: %w", err)
			}
		} else if to == "bibtex" || to == "ris" {
			cmd.Print(string(output))
		} else {
			cmd.Println(string(output))
		}

		if to == "inveniordm" && vocabulary {
			return writeAffiliations(cmd, data, from)
		}
		return nil
	},
}

// listOrganizations returns all organizations in ROR, and the name of the data
// release. They are downloaded if ROR is not in the local database, or if a
// version is given.
func listOrganizations(cmd *cobra.Command, version string) ([]ror.ROR, string, error) {
	if version == "" {
		s, err := sqlite.Open(cmd.Context(), sqlite.Path(""))
		if err == nil {
			defer func() { _ = s.Close() }() // only read
			var list []ror.ROR
			list, version, err = s.Organizations(cmd.Context())
			if err == nil {
				return list, version + "-ror-data", nil
			}
		}
		if !errors.Is(err, sqlite.ErrNoDatabase) && !errors.Is(err, sqlite.ErrNotFound) {
			return nil, "", err
		}
		cmd.PrintErrln("Downloading ROR, use \"commonmeta import --from ror\" to keep it in the local database")
	}
	release, err := ror.FindRelease(version)
	if err != nil {
		return nil, "", err
	}
	list, err := ror.Download(release)
	return list, release.Name(), err
}

// writeWorks writes a list of works.
func writeWorks(cmd *cobra.Command, data []commonmeta.Data, to string, extension string) ([]byte, error) {
	switch to {
	case "commonmeta":
		return commonmeta.WriteAll(data, extension)
	case "citation":
		return citation.WriteAll(data, citationOptions(cmd))
	case "bibtex":
		return bibtex.WriteAll(data)
	case "ris":
		return ris.WriteAll(data)
	case "datacite_xml":
		return datacitexml.WriteAll(data)
	case "openalex":
		return openalex.WriteAll(data)
	case "csl":
		return csl.WriteAll(data)
	case "crossref":
		return crossref.WriteAll(data)
	case "datacite":
		return datacite.WriteAll(data)
	case "crossrefxml":
		return crossrefxml.WriteAll(data, depositAccount(cmd))
	case "schemaorg":
		return schemaorg.WriteAll(data)
	case "inveniordm":
		host, _ := cmd.Flags().GetString("from-host")
		return inveniordm.WriteAll(data, host)
	}
	return nil, fmt.Errorf("%s: please provide a valid output format with --to", to)
}

// writeAffiliations writes the organizations with ROR ID in a list of works to
// a vocabulary file for InvenioRDM.
func writeAffiliations(cmd *cobra.Command, data []commonmeta.Data, from string) error {
	const file = "affiliations_ror.yaml"
	output, err := ror.ExtractAll(data)
	if err != nil {
		return err
	}
	today := time.Now().UTC().Format(time.DateOnly)
	output = append([]byte("# file generated from "+from+" query on "+today+".\n\n"), output...)
	if err := ioutils.WriteFile(file, output); err != nil {
		return fmt.Errorf("writing affiliations: %w", err)
	}
	cmd.PrintErrf("Found ROR IDs written to %s\n", file)
	return nil
}

func init() {
	rootCmd.AddCommand(listCmd)
	addFromFlag(listCmd)
	addToFlag(listCmd, "commonmeta")
	addSourceFlags(listCmd)
	addQueryFlags(listCmd)
	addClientFlag(listCmd)
	addDepositorFlags(listCmd)
	addCitationFlags(listCmd)
	addNoNetworkFlag(listCmd)
	listCmd.Flags().String("file", "", "file to write to")
	listCmd.Flags().String("country", "", "country code (only ror)")
	listCmd.Flags().String("date-updated", "", "date updated (only ror)")
	listCmd.Flags().String("data-version", "", "data version to download (only ror)")
	listCmd.Flags().Bool("vocabulary", false, "also write a vocabulary with the affiliations (only inveniordm)")
}
