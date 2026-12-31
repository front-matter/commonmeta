/*
Copyright © 2024-2025 Front Matter <info@front-matter.io>
*/
package cmd

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/crossrefxml"
	"github.com/front-matter/commonmeta/datacite"
	"github.com/front-matter/commonmeta/inveniordm"
	"github.com/front-matter/commonmeta/jsonutils"
	"github.com/front-matter/commonmeta/utils"
)

var pushCmd = &cobra.Command{
	Use:   "push [input]",
	Short: "Register scholarly metadata with a service",
	Long: `Convert scholarly metadata and register them with a service. This can be
InvenioRDM (the default), Crossref (crossref_xml) or DataCite (datacite). The input
is a DOI, URL or file with one record, or a file with a list of records. Without
input the records are selected with --from and the query flags. One record prints
one result, a list prints a list of results. Example usage:

commonmeta push 10.5555/12345678 --to inveniordm --host rogue-scholar.org --token mytoken
commonmeta push records.json --from commonmeta --host rogue-scholar.org --token mytoken
commonmeta push --sample --from crossref --host rogue-scholar.org --token mytoken`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		from := formatFlag(cmd, "from")
		to := cmp.Or(formatFlag(cmd, "to"), "inveniordm")
		if err := checkService(cmd, to); err != nil {
			return err
		}
		if len(args) == 0 {
			data, err := fetchWorks(cmd, from)
			if err != nil {
				return err
			}
			return pushWorks(cmd, data, to)
		}
		if inputFile(args[0]) {
			list, err := isList(args[0])
			if err != nil {
				return err
			}
			if list {
				match, _ := cmd.Flags().GetBool("match")
				data, err := loadWorks(args[0], from, match)
				if err != nil {
					return err
				}
				return pushWorks(cmd, data, to)
			}
		}
		return pushInput(cmd, args[0], from, to)
	},
}

// isList reports whether a file has a list of records.
func isList(filename string) (bool, error) {
	switch filepath.Ext(filename) {
	case ".jsonl", ".jsonlines":
		return true, nil
	case ".json":
	default:
		return false, nil
	}
	b, err := os.ReadFile(filename)
	if err != nil {
		return false, fmt.Errorf("reading input: %w", err)
	}
	if strings.HasPrefix(strings.TrimSpace(string(b)), "[") {
		return true, nil
	}
	// lists in the format of the Crossref, DataCite and InvenioRDM APIs
	var list struct {
		Items []any `json:"items"`
		Data  []any `json:"data"`
		Hits  struct {
			Hits []any `json:"hits"`
		} `json:"hits"`
	}
	if err := json.Unmarshal(b, &list, jsonutils.Partial); err != nil {
		// a single record can use these names for something else
		return false, nil
	}
	return list.Items != nil || list.Data != nil || list.Hits.Hits != nil, nil
}

// checkService checks the service before metadata are retrieved.
func checkService(cmd *cobra.Command, to string) error {
	switch to {
	case "crossrefxml", "datacite":
		return nil
	case "inveniordm":
		host, _ := cmd.Flags().GetString("host")
		token, _ := cmd.Flags().GetString("token")
		if host == "" || token == "" {
			return errors.New("please provide an InvenioRDM host and token with --host and --token")
		}
		return nil
	}
	return fmt.Errorf("%s: please provide a valid service with --to: inveniordm, crossref_xml or datacite", to)
}

// pushInput registers a single record from a file, or for an identifier.
func pushInput(cmd *cobra.Command, input string, from string, to string) error {
	var data commonmeta.Data
	var err error
	if inputFile(input) {
		match, _ := cmd.Flags().GetBool("match")
		data, err = loadWork(input, from, match)
	} else if id := utils.NormalizeID(input); id != "" {
		data, err = fetchWork(cmd, id, from)
	} else {
		err = fmt.Errorf("file not found: %s", input)
	}
	if err != nil {
		return err
	}

	var record commonmeta.APIResponse
	switch to {
	case "crossrefxml":
		record, err = crossrefxml.Upsert(record, crossrefAccount(cmd), data)
	case "datacite":
		record, err = datacite.Upsert(record, dataciteAccount(cmd), data)
	case "inveniordm":
		host, _ := cmd.Flags().GetString("host")
		fromHost, _ := cmd.Flags().GetString("from-host")
		token, _ := cmd.Flags().GetString("token")
		record, err = inveniordm.Upsert(record, fromHost, token, data, newInvenioClient(host))
	}
	return printResult(cmd, record, err)
}

// pushWorks registers a list of records.
func pushWorks(cmd *cobra.Command, data []commonmeta.Data, to string) error {
	if len(data) == 0 {
		return errors.New("no works found")
	}
	var records []commonmeta.APIResponse
	var err error
	switch to {
	case "crossrefxml":
		records, err = crossrefxml.UpsertAll(data, crossrefAccount(cmd))
	case "datacite":
		records, err = datacite.UpsertAll(data, dataciteAccount(cmd))
	case "inveniordm":
		host, _ := cmd.Flags().GetString("host")
		fromHost, _ := cmd.Flags().GetString("from-host")
		token, _ := cmd.Flags().GetString("token")
		records, err = inveniordm.UpsertAll(data, fromHost, token, newInvenioClient(host))
	}
	return printResult(cmd, records, err)
}

func crossrefAccount(cmd *cobra.Command) crossrefxml.Account {
	account := depositAccount(cmd)
	account.LoginID, _ = cmd.Flags().GetString("login-id")
	account.LoginPasswd, _ = cmd.Flags().GetString("login-passwd")
	return account
}

func dataciteAccount(cmd *cobra.Command) datacite.Account {
	client, _ := cmd.Flags().GetString("client")
	password, _ := cmd.Flags().GetString("password")
	development, _ := cmd.Flags().GetBool("development")
	return datacite.Account{Client: client, Password: password, Development: development}
}

// printResult prints the response of a service, also if there was an error, as
// some of the records can be registered.
func printResult(cmd *cobra.Command, result any, err error) error {
	output, jsonErr := json.Marshal(result)
	if jsonErr == nil {
		output, jsonErr = jsonutils.Indent(output)
	}
	if jsonErr == nil {
		cmd.Println(string(output))
	}
	return errors.Join(err, jsonErr)
}

func init() {
	rootCmd.AddCommand(pushCmd)
	addFromFlag(pushCmd)
	addToFlag(pushCmd, "inveniordm")
	addSourceFlags(pushCmd)
	addQueryFlags(pushCmd)
	addClientFlag(pushCmd)
	addServiceFlags(pushCmd)
}
