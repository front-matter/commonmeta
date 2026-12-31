/*
Copyright © 2024-2025 Front Matter <info@front-matter.io>
*/
package cmd

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/spf13/cobra"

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
	"github.com/front-matter/commonmeta/orcid"
	"github.com/front-matter/commonmeta/ris"
	"github.com/front-matter/commonmeta/ror"
	"github.com/front-matter/commonmeta/schemaorg"
	"github.com/front-matter/commonmeta/utils"
)

var convertCmd = &cobra.Command{
	Use:   "convert <input>",
	Short: "Convert scholarly metadata from one format to another",
	Long: `Convert scholarly metadata between formats. The input is a file, DOI, URL,
ROR ID or ORCID iD, or the ISSN, OpenAlex source ID or DataCite client ID of a
journal, repository or other container. The format is detected if --from is not
used. Metadata in the local database (see import) are read from there, use --force
to always get them from the source. Example usage:

commonmeta convert 10.5555/12345678
commonmeta convert 10.5555/12345678 --from crossref --to citation --style vancouver --locale de-DE
commonmeta convert https://ror.org/02nr0ka47 --to inveniordm
commonmeta convert 0000-0003-1419-2405 --to schemaorg
commonmeta convert 2749-9952
commonmeta convert record.json --from commonmeta --to csl --file out.json`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		input := args[0]
		from, to := formatFlag(cmd, "from"), cmp.Or(formatFlag(cmd, "to"), "commonmeta")
		match, _ := cmd.Flags().GetBool("match")
		force, _ := cmd.Flags().GetBool("force")
		noNetwork, _ := cmd.Flags().GetBool("no-network")
		file, _ := cmd.Flags().GetString("file")
		if force && noNetwork {
			return errors.New("--force and --no-network can't be used together")
		}
		if noNetwork {
			ioutils.DisableNetwork()
			match = false
		}

		var data commonmeta.Data
		var orgdata ror.ROR
		var entity commonmeta.Entity // a person, organization or container
		var err error

		var fromContainer bool // the input is an identifier of a container
		id, identifierType := utils.ValidateID(input)
		if inputFile(input) {
			id = ""
		} else if fromContainer = containers.IsIdentifier(input) && slices.Contains([]string{"", "crossref", "datacite", "openalex", containers.FormatOpenAlex, containers.FormatDataCite}, from); fromContainer {
			id = input
			identifierType = ""
		} else if id == "" {
			return fmt.Errorf("file not found: %s", input)
		}
		if id != "" && from == "" && slices.Contains(commonmeta.OrganizationTypes, identifierType) {
			from = "ror"
		}
		if id != "" && from == "" && identifierType == "ORCID" {
			from = "orcid"
		}
		if id == "" && from == "" {
			from = findFormat(input)
		}
		// organizations from ROR stay in ROR format unless asked otherwise
		if from == "ror" && !cmd.Flags().Changed("to") {
			to = "ror"
		}

		stored := false
		if (identifierType == "DOI" || from == "orcid") && id != "" && !force {
			entity, stored, err = findStored(cmd.Context(), id, from, match)
			if entity.Work != nil {
				data, entity = *entity.Work, commonmeta.Entity{}
			}
			if err != nil && !noNetwork {
				cmd.PrintErrln("Not using the local database:", err)
				err = nil
			}
		}
		switch {
		case err != nil || stored:
		case fromContainer:
			var container commonmeta.Container
			container, err = findContainer(cmd, input)
			entity.Container = &container
		case id == "" && from == "ror":
			orgdata, err = ror.Load(input)
		case id == "" && from == "commonmeta":
			data, entity, err = loadEntity(input)
		case id == "" && isContainer(from):
			var list []commonmeta.Entity
			if list, err = loadContainers(input, from); err == nil && len(list) == 0 {
				err = errors.New("no metadata found in file")
			} else if err == nil {
				entity = list[0]
			}
		case id == "" && isORCID(from):
			var person commonmeta.Person
			person, err = orcid.Load(input)
			entity.Person = &person
		case id == "":
			data, err = loadWork(input, from, match)
		case from == "ror" && force && !noNetwork:
			orgdata, err = ror.Get(id)
		case from == "ror":
			orgdata, err = ror.Search(id)
		case noNetwork:
			err = fmt.Errorf("%s is not in the local database, and --no-network is used", input)
		case isORCID(from):
			var person commonmeta.Person
			person, err = orcid.Fetch(id)
			entity.Person = &person
		default:
			data, err = fetchWork(cmd, id, from)
		}
		if err != nil {
			return err
		}

		// the DOI of a journal or other container
		if containers.IsContainer(data) && (to == "commonmeta" || to == "schemaorg") {
			container := containers.FromWork(data)
			if id != "" && !stored && !noNetwork {
				if container, err = containersClient(cmd).Complete(cmd.Context(), data); err != nil {
					return err
				}
			}
			entity = commonmeta.Entity{Container: &container}
		}

		if orgdata.ID != "" && (to == "commonmeta" || to == "schemaorg") {
			org := ror.Read(orgdata)
			entity.Organization = &org
		}

		var output []byte
		if entity != (commonmeta.Entity{}) {
			output, err = writeEntity(entity, to)
		} else if orgdata.ID != "" {
			output, err = writeOrganization(orgdata, to)
		} else {
			output, err = writeWork(cmd, data, to)
		}
		if err != nil {
			return err
		}
		if isJSON(to) {
			if output, err = jsonutils.Indent(output); err != nil {
				return err
			}
		}
		if file != "" {
			return writeOutput(file, output)
		}
		if to == "bibtex" || to == "ris" {
			cmd.Print(string(output))
		} else {
			cmd.Println(string(output))
		}
		return nil
	},
}

// isJSON reports whether the output format is JSON.
func isJSON(to string) bool {
	return !slices.Contains([]string{"crossrefxml", "citation", "bibtex", "ris", "datacite_xml"}, to)
}

func writeOrganization(org ror.ROR, to string) ([]byte, error) {
	switch to {
	case "ror":
		return ror.Write(org)
	case "inveniordm":
		return ror.WriteInvenioRDM(org)
	}
	return nil, fmt.Errorf("%s: %w", to, errEntityFormat)
}

// writeWork writes a single work.
func writeWork(cmd *cobra.Command, data commonmeta.Data, to string) ([]byte, error) {
	switch to {
	case "commonmeta":
		return commonmeta.Write(data)
	case "citation":
		return citation.Write(data, citationOptions(cmd))
	case "bibtex":
		return bibtex.Write(data)
	case "ris":
		return ris.Write(data)
	case "datacite_xml":
		return datacitexml.Write(data)
	case "openalex":
		return openalex.Write(data)
	case "csl":
		return csl.Write(data)
	case "crossref":
		return crossref.Write(data)
	case "datacite":
		return datacite.Write(data)
	case "schemaorg":
		return schemaorg.Write(data)
	case "crossrefxml":
		return crossrefxml.Write(data, depositAccount(cmd))
	case "inveniordm":
		host, _ := cmd.Flags().GetString("from-host")
		return inveniordm.Write(data, host)
	}
	return nil, fmt.Errorf("%s: please provide a valid output format with --to", to)
}

func citationOptions(cmd *cobra.Command) citation.Options {
	style, _ := cmd.Flags().GetString("style")
	locale, _ := cmd.Flags().GetString("locale")
	return citation.Options{Style: style, Locale: locale}
}

// depositAccount is the account for the header of Crossref XML.
func depositAccount(cmd *cobra.Command) crossrefxml.Account {
	depositor, _ := cmd.Flags().GetString("depositor")
	email, _ := cmd.Flags().GetString("email")
	registrant, _ := cmd.Flags().GetString("registrant")
	return crossrefxml.Account{Depositor: depositor, Email: email, Registrant: registrant}
}

// writeOutput writes to a file, which is compressed if the extension is .gz or
// .zip.
func writeOutput(filename string, output []byte) error {
	name, _, compress := ioutils.GetExtension(filename, ".json")
	var err error
	switch compress {
	case "gz":
		err = ioutils.WriteGZFile(name, output)
	case "zip":
		err = ioutils.WriteZIPFile(name, output)
	default:
		err = ioutils.WriteFile(filename, output)
	}
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
	return nil
}

func init() {
	rootCmd.AddCommand(convertCmd)
	addFromFlag(convertCmd)
	addToFlag(convertCmd, "commonmeta")
	addSourceFlags(convertCmd)
	addDepositorFlags(convertCmd)
	addCitationFlags(convertCmd)
	addNoNetworkFlag(convertCmd)
	convertCmd.Flags().String("file", "", "file to write to")
	convertCmd.Flags().Bool("force", false, "always get the metadata from the source instead of the local database")
}
