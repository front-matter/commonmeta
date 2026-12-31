[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Go Reference](https://pkg.go.dev/badge/github.com/front-matter/commonmeta.svg)](https://pkg.go.dev/github.com/front-matter/commonmeta)

# commonmeta
commonmeta is a Go library to implement Commonmeta, the common Metadata Model for Scholarly Metadata. Use commonmeta to convert scholarly metadata, in a variety of formats, listed below. The first release was on April 19, 2024. Implementations in other languages are also available ([Ruby](https://github.com/front-matter/commonmeta-ruby), [Python](https://github.com/front-matter/commonmeta-py), and [Rust](https://github.com/front-matter/commonmeta-rs)). The [commonmeta-schema](https://codeberg.org/front-matter/commonmeta-schema) provides a canonical schema and test fixtures for all language versions.

commonmeta uses semantic versioning. Currently, its major version number is still at 0, meaning the API is not yet stable, and breaking changes are expected in the internal API. The commonmeta JSON schema is at version 1.0 since September 2026.

## Supported Metadata Formats

Commonmeta reads and/or writes these metadata formats:

| Format                                                                                           | Name          | Content Type                           | Read    | Write   |
| ------------------------------------------------------------------------------------------------ | ------------- | -------------------------------------- | ------- | ------- |
| [Commonmeta](https://docs.commonmeta.org)  | commonmeta    | application/vnd.commonmeta+json        | yes     | yes     |
| [CrossRef XML](https://www.crossref.org/schema/documentation/unixref1.1/unixref1.1.html) | crossrefxml      | application/vnd.crossref.unixref+xml   | yes | yes |
| [Crossref](https://api.crossref.org)                                                             | crossref | application/vnd.crossref+json          | yes     | yes     |
| [DataCite](https://api.datacite.org/)                                                            | datacite | application/vnd.datacite.datacite+json | yes     | yes |
| [DataCite XML](https://schema.datacite.org/) | datacite_xml | application/vnd.datacite.datacite+xml | yes     | yes |
| [Schema.org (in JSON-LD)](http://schema.org/)                                                    | schemaorg    | application/vnd.schemaorg.ld+json      | yes   | yes   |
| [RDF XML](http://www.w3.org/TR/rdf-syntax-grammar/)                                              | rdf       | application/rdf+xml                    | no      | later   |
| [RDF Turtle](http://www.w3.org/TeamSubmission/turtle/)                                           | turtle        | text/turtle                            | no      | later   |
| [CSL-JSON](https://citationstyles.org/)                                                     | csl      | application/vnd.citationstyles.csl+json | yes | yes   |
| [Formatted text citation](https://citationstyles.org/)                                           | citation      | text/x-bibliography                    | n/a     | yes |
| [Codemeta](https://codemeta.github.io/)                                                          | codemeta      | application/vnd.codemeta.ld+json       | later | later |
| [Citation File Format (CFF)](https://citation-file-format.github.io/)                            | cff           | application/vnd.cff+yaml               | later | later |
| [JATS](https://jats.nlm.nih.gov/)                                                                | jats          | application/vnd.jats+xml               | later   | later   |
| [CSV](ttps://en.wikipedia.org/wiki/Comma-separated_values)                                       | csv           | text/csv                               | no      | later   |
| [BibTex](http://en.wikipedia.org/wiki/BibTeX)                                                    | bibtex        | application/x-bibtex                   | yes     | yes     |
| [RIS](http://en.wikipedia.org/wiki/RIS_(file_format))                                            | ris           | application/x-research-info-systems    | yes     | yes     |
| [InvenioRDM](https://inveniordm.docs.cern.ch/reference/metadata/)                                | inveniordm    | application/vnd.inveniordm.v1+json     | yes | yes   |
| [ORCID](https://info.orcid.org/documentation/)                                                  | orcid         | application/vnd.orcid+json             | yes     | yes     |
| [ORCID XML](https://info.orcid.org/documentation/)                                              | orcid_xml     | application/vnd.orcid+xml              | yes     | no      |
| [OpenAlex sources](https://developers.openalex.org/)                                           | openalex_source | application/json                      | yes     | no      |
| [DataCite clients](https://support.datacite.org/docs/api)                                       | datacite_client | application/json                      | yes     | no      |
| [OpenAlex](https://www.openalex.org/)                                                           | openalex     |    | yes | yes    |

_commonmeta_: the Commonmeta format is the native format for the library and used internally.
_Later_: we plan to implement this format in a later release.

## Installation

Commonmeta is a single Go binary, available for download from the [releases page](https://github.com/front-matter/commonmeta/releases). Download the binary for your platform (Linux, Mac, Windows; X86 or ARM architecture), and place it in your PATH. Linux packages in deb, rpm and apk formats are also available from the releases page.

### Homebrew

To install commonmeta on macOS using [Homebrew](https://brew.sh/), run:

```bash
brew install --cask front-matter/commonmeta/commonmeta
```

The binaries are not signed, so the cask removes macOS's quarantine flag from the installed binary. Users of the earlier formula (v0.35.2 and earlier) should run `brew uninstall commonmeta` first.

### Go

To install commonmeta using Go, run:

```bash
go install github.com/front-matter/commonmeta@latest
```

### Other implementations

The Rust, Python and Ruby implementations install a command with the same name. If you use more than one, the first one in your `PATH` runs; `type -a commonmeta` lists them all.

## Local database

The `import` command stores metadata from Crossref, DataCite, ROR and ORCID in a local SQLite database, in the same format as [commonmeta-rs](https://github.com/front-matter/commonmeta-rs). The `convert` command looks there first, and `--no-network` uses only the database:

```bash
commonmeta import 10.7554/elife.01567
commonmeta convert 10.7554/elife.01567 --to bibtex --no-network
```

Run `commonmeta import --from ror` once to store all organizations in [ROR](https://ror.org), and again to update to the latest ROR release. Organizations that are not in the database are looked up with the ROR API.

### Journals, blogs and repositories

Containers of works are available from OpenAlex, Crossref and DataCite. Use the ISSN, OpenAlex source ID, DataCite client ID or DOI of a container to show it, list its latest works, or import it together with its works:

```bash
commonmeta convert 2749-9952
commonmeta list 2749-9952 --number 20
commonmeta import 2749-9952
```

Use `--containers` to import all of them. Containers with the same identifier are combined:

```bash
commonmeta import --from openalex --containers
commonmeta import --from datacite --containers
commonmeta import --from crossref --containers
```

The location of the database is set with the `COMMONMETA_DB` environment variable. By default, commonmeta-rs uses the same file, so set a different location to keep the databases separate. The commands `stats`, `settings`, `validate` and `export` also work with the database.

## Meta

Please note that this project is released with a [Contributor Code of Conduct](https://github.com/front-matter/commonmeta/blob/main/CODE_OF_CONDUCT.md). By participating in this project you agree to abide by its terms.

License: [MIT](https://github.com/front-matter/commonmeta/blob/main/LICENSE)
