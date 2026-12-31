package datacite

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/front-matter/commonmeta/bibtex"
	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/csl"
	"github.com/front-matter/commonmeta/doiutils"
	"github.com/front-matter/commonmeta/jsonutils"
	"github.com/front-matter/commonmeta/ris"
	"github.com/front-matter/commonmeta/schemautils"
	"github.com/front-matter/commonmeta/utils"
	"github.com/samber/lo"
)

type Account struct {
	Client      string
	Password    string
	Development bool
}

// trigger creation of findable or registered DOI
type DataciteWithEvent struct {
	Datacite
	Event string `json:"event"`
}

// Convert converts Commonmeta metadata to DataCite metadata
func Convert(data commonmeta.Data) (Datacite, error) {
	var datacite Datacite

	// required properties
	// datacite.ID = data.ID
	datacite.DOI, _ = doiutils.ValidateDOI(data.ID)
	datacite.Types.ResourceTypeGeneral = CMToDCMappings[data.Type]
	datacite.Types.SchemaOrg = commonmeta.CMToSOMappings[data.Type]
	datacite.Types.Citeproc = csl.CMToCSLMappings[data.Type]
	datacite.Types.Bibtex = bibtex.CMToBibMappings[data.Type]
	datacite.Types.Ris = ris.CMToRISMappings[data.Type]
	if data.AdditionalType != "" {
		datacite.Types.ResourceType = data.AdditionalType
	}
	if data.Type == "BlogPost" {
		datacite.Types.ResourceType = "BlogPost"
	}
	if datacite.Types.ResourceTypeGeneral == "" {
		datacite.Types.ResourceTypeGeneral = "Other"
	}

	if len(data.DatePublished) >= 4 {
		datacite.PublicationYear, _ = strconv.Atoi(data.DatePublished[:4])
	}

	if data.Title != "" {
		datacite.Titles = append(datacite.Titles, Title{Title: data.Title})
	}
	for _, v := range data.AdditionalTitles {
		datacite.Titles = append(datacite.Titles, Title{
			Title:     v.Title,
			TitleType: v.Type,
			Lang:      v.Language,
		})
	}

	if len(data.Contributors) > 0 {
		for _, v := range data.Contributors {
			var name string
			if v.Name() != "" {
				name = v.Name()
			} else {
				name = strings.Join([]string{v.GivenName(), v.FamilyName()}, ", ")
			}
			var nameIdentifiers []NameIdentifier
			if v.ID() != "" {
				nameIdentifier := NameIdentifier{
					NameIdentifier:       v.ID(),
					NameIdentifierScheme: "ORCID",
					SchemeURI:            "https://orcid.org",
				}
				if v.Type == "Organization" {
					nameIdentifier.NameIdentifierScheme = "ROR"
					nameIdentifier.SchemeURI = "https://ror.org"
				}
				nameIdentifiers = append(nameIdentifiers, nameIdentifier)
			}
			var affiliations []string
			for _, a := range v.Affiliations() {
				affiliation := a.Name
				affiliations = append(affiliations, affiliation)
			}
			if slices.Contains(v.Roles, "Author") {
				contributor := Contributor{
					Name:            name,
					GivenName:       v.GivenName(),
					FamilyName:      v.FamilyName(),
					NameType:        v.Type + "al",
					NameIdentifiers: nameIdentifiers,
					Affiliation:     affiliations,
				}
				datacite.Creators = append(datacite.Creators, contributor)
			} else if len(v.Roles) > 0 {
				contributorType := v.Roles[0]
				contributor := Contributor{
					Name:            name,
					GivenName:       v.GivenName(),
					FamilyName:      v.FamilyName(),
					NameType:        v.Type + "al",
					NameIdentifiers: nameIdentifiers,
					Affiliation:     affiliations,
					ContributorType: contributorType,
				}
				datacite.Contributors = append(datacite.Contributors, contributor)
			}
		}
	}

	datacite.Publisher = Publisher{
		Name: data.Publisher.Name,
	}
	datacite.URL = data.URL
	// datacite.SchemaVersion = "http://datacite.org/schema/kernel-4"

	// optional properties

	datacite.Container = Container{
		// Type:           data.Container.Type,
		// Identifier:     data.Container.Identifier,
		// IdentifierType: data.Container.IdentifierType,
		Title: data.Container.Title,
		// Volume:         data.Container.Volume,
		// Issue:          data.Container.Issue,
		// FirstPage:      data.Container.FirstPage,
		//LastPage:       data.Container.LastPage,
	}

	if len(data.Identifiers) > 0 {
		for _, v := range data.Identifiers {
			if v.Identifier != data.ID {
				Identifier := Identifier{
					Identifier:     v.Identifier,
					IdentifierType: v.Kind(),
				}
				datacite.Identifiers = append(datacite.Identifiers, Identifier)
			}
		}
	}

	if data.Dates.Created != "" {
		datacite.Dates = append(datacite.Dates, Date{
			Date:     data.Dates.Created,
			DateType: "Created",
		})
	} else if data.Dates.Submitted != "" {
		datacite.Dates = append(datacite.Dates, Date{
			Date:     data.Dates.Submitted,
			DateType: "Submitted",
		})
	} else if data.Dates.Accepted != "" {
		datacite.Dates = append(datacite.Dates, Date{
			Date:     data.Dates.Accepted,
			DateType: "Accepted",
		})
	} else if data.DatePublished != "" {
		datacite.Dates = append(datacite.Dates, Date{
			Date:     data.DatePublished,
			DateType: "Issued",
		})
	} else if data.DateUpdated != "" {
		datacite.Dates = append(datacite.Dates, Date{
			Date:     data.DateUpdated,
			DateType: "Updated",
		})
	} else if data.Dates.Accessed != "" {
		datacite.Dates = append(datacite.Dates, Date{
			Date:     data.Dates.Accessed,
			DateType: "Accessed",
		})
	} else if data.Dates.Available != "" {
		datacite.Dates = append(datacite.Dates, Date{
			Date:     data.Dates.Available,
			DateType: "Available",
		})
	} else if data.Dates.Collected != "" {
		datacite.Dates = append(datacite.Dates, Date{
			Date:     data.Dates.Collected,
			DateType: "Collected",
		})
	} else if data.Dates.Valid != "" {
		datacite.Dates = append(datacite.Dates, Date{
			Date:     data.Dates.Valid,
			DateType: "Valid",
		})
	} else if data.Dates.Withdrawn != "" {
		datacite.Dates = append(datacite.Dates, Date{
			Date:     data.Dates.Withdrawn,
			DateType: "Withdrawn",
		})
	} else if data.Dates.Other != "" {
		datacite.Dates = append(datacite.Dates, Date{
			Date:     data.Dates.Other,
			DateType: "Other",
		})
	}

	if data.Description != "" {
		datacite.Descriptions = append(datacite.Descriptions, Description{
			Description:     data.Description,
			DescriptionType: "Abstract",
		})
	}
	for _, v := range data.AdditionalDescriptions {
		datacite.Descriptions = append(datacite.Descriptions, Description{
			Description:     v.Description,
			DescriptionType: v.Type,
			Lang:            v.Language,
		})
	}

	if len(data.FundingReferences) > 0 {
		for _, v := range data.FundingReferences {
			fundingReference := FundingReference{
				FunderName:           v.FunderName,
				FunderIdentifier:     v.FunderID,
				FunderIdentifierType: v.FunderType(),
				AwardNumber:          v.GrantNumber,
				AwardTitle:           v.GrantTitle,
				AwardURI:             v.GrantID,
			}
			datacite.FundingReferences = append(datacite.FundingReferences, fundingReference)
		}
	}
	if len(data.GeoLocations) > 0 {
		for _, v := range data.GeoLocations {
			geoLocation := GeoLocation{
				GeoLocationPlace: v.Place,
				GeoLocationPoint: GeoLocationPoint{
					PointLongitude: lo.FromPtr(v.PointLongitude),
					PointLatitude:  lo.FromPtr(v.PointLatitude),
				},
				GeoLocationBox: GeoLocationBox{
					WestBoundLongitude: lo.FromPtr(v.BoxWestLongitude),
					EastBoundLongitude: lo.FromPtr(v.BoxEastLongitude),
					SouthBoundLatitude: lo.FromPtr(v.BoxSouthLatitude),
					NorthBoundLatitude: lo.FromPtr(v.BoxNorthLatitude),
				},
			}
			datacite.GeoLocations = append(datacite.GeoLocations, geoLocation)
		}
	}
	datacite.Language = data.Language
	if len(data.Subjects) > 0 {
		for _, v := range data.Subjects {
			subject := Subject{Subject: v.Subject}
			datacite.Subjects = append(datacite.Subjects, subject)
		}
	}
	if data.License.URL != "" {
		var rightsIdentifier string
		if data.License.ID != "" {
			rightsIdentifier = strings.ToLower(data.License.ID)
		}
		rights := Rights{
			RightsURI:              data.License.URL,
			RightsIdentifier:       rightsIdentifier,
			RightsIdentifierScheme: "SPDX",
			SchemeURI:              "https://spdx.org/licenses/",
		}
		datacite.RightsList = append(datacite.RightsList, rights)
	}
	if len(data.Relations) > 0 {
		for _, v := range data.Relations {
			identifier, identifierType := utils.ValidateID(v.ID)
			relationType := CMToDataciteRelationTypeMappings[v.Type]
			if relationType == "" {
				relationType = v.Type
			}
			RelatedIdentifier := RelatedIdentifier{
				RelatedIdentifier:     identifier,
				RelatedIdentifierType: identifierType,
				RelationType:          relationType,
			}
			datacite.RelatedIdentifiers = append(datacite.RelatedIdentifiers, RelatedIdentifier)
		}
	}

	if len(data.References) > 0 {
		for _, v := range data.References {
			identifier, identifierType := utils.ValidateID(v.ID)
			resourceTypeGeneral := CMToDCMappings[v.Type]
			RelatedIdentifier := RelatedIdentifier{
				RelatedIdentifier:     identifier,
				RelatedIdentifierType: identifierType,
				RelationType:          "References",
				ResourceTypeGeneral:   resourceTypeGeneral,
			}
			datacite.RelatedIdentifiers = append(datacite.RelatedIdentifiers, RelatedIdentifier)
		}
	}

	datacite.Version = data.Version

	return datacite, nil
}

// Write writes commonmeta metadata.
func Write(data commonmeta.Data) ([]byte, error) {
	datacite, err := Convert(data)
	dataciteWithEvent := DataciteWithEvent{
		Datacite: datacite,
		Event:    "publish",
	}
	if err != nil {
		fmt.Println(err)
	}
	output, err := json.Marshal(dataciteWithEvent)
	if err != nil {
		fmt.Println(err)
	}
	err = schemautils.JSONSchemaErrors(output, "datacite-v4.5")
	return output, err
}

// WriteAll writes a list of commonmeta metadata.
func WriteAll(list []commonmeta.Data) ([]byte, error) {
	var dataciteList []DataciteWithEvent
	for _, data := range list {
		datacite, err := Convert(data)
		if err != nil {
			fmt.Println(err)
		}

		dataciteWithEvent := DataciteWithEvent{
			Datacite: datacite,
			Event:    "publish",
		}
		dataciteList = append(dataciteList, dataciteWithEvent)
	}
	output, err := json.Marshal(dataciteList)
	if err != nil {
		fmt.Println(err)
	}
	err = schemautils.JSONSchemaErrors(output, "datacite-v4.5")
	return output, err
}

// Upsert updates or creates datacite metadata.
func Upsert(record commonmeta.APIResponse, account Account, data commonmeta.Data) (commonmeta.APIResponse, error) {
	isDatacite, ok := doiutils.GetDOIRA(data.ID)
	if !ok {
		record.Status = "failed_missing_doi"
		return record, nil
	} else if isDatacite != "DataCite" {
		record.Status = "failed_not_datacite_doi"
		return record, nil
	}

	datacite, err := Write(data)
	if err != nil {
		return record, errors.New("JSON schema validation failed")
	}

	type Response struct {
		*Datacite
	}
	var response Response

	var requestURL string
	var req *http.Request
	var resp *http.Response
	client := &http.Client{
		Timeout: 10 * time.Second,
	}
	if account.Development {
		requestURL = "https://api.test.datacite.org/dois"
	} else {
		requestURL = "https://api.datacite.org/dois"
	}
	var output = []byte(`{"data":{"type":"dois","attributes":` + string(datacite) + `}}`)
	req, _ = http.NewRequest(http.MethodPost, requestURL, bytes.NewReader(output))
	req.Header.Add("Content-Type", "application/vnd.api+json")
	req.SetBasicAuth(account.Client, account.Password)
	resp, err = client.Do(req)
	if err != nil {
		return record, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		fmt.Println(resp.StatusCode)
		// return record, fmt.Errorf("status code error: %d %s", resp.StatusCode, resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return record, err
	}
	err = json.Unmarshal(body, &response, jsonutils.External)
	if err != nil {
		return record, err
	}
	record.Status = "submitted"

	return record, nil
}

// UpsertAll updates or creates a list of DataCite metadata.
func UpsertAll(list []commonmeta.Data, account Account) ([]commonmeta.APIResponse, error) {
	var records []commonmeta.APIResponse
	for _, data := range list {
		record := commonmeta.APIResponse{
			DOI: data.ID,
		}
		record, err := Upsert(record, account, data)
		if err != nil {
			fmt.Println(err)
		}
		records = append(records, record)
	}

	return records, nil
}
