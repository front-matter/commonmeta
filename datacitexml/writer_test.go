package datacitexml_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/datacitexml"
	"github.com/google/go-cmp/cmp"
)

func dataset() commonmeta.Data {
	return commonmeta.Data{
		ID:            "https://doi.org/10.5555/12345678",
		Type:          "Dataset",
		Title:         "Cats & <Dogs>",
		DatePublished: "2024-05-01",
		Publisher:     commonmeta.Organization{ID: "https://ror.org/05gq02987", Name: "Brown University"},
		Contributors:  []commonmeta.Contributor{commonmeta.NewPerson("https://orcid.org/0000-0002-1825-0097", "Josiah", "Carberry", "", nil, "Author")},
	}
}

func TestWrite(t *testing.T) {
	t.Parallel()
	want := `<?xml version="1.0" encoding="UTF-8"?>
<resource xmlns="http://datacite.org/schema/kernel-4" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="http://datacite.org/schema/kernel-4 https://schema.datacite.org/meta/kernel-4.7/metadata.xsd">
  <identifier identifierType="DOI">10.5555/12345678</identifier>
  <creators>
    <creator>
      <creatorName nameType="Personal">Carberry, Josiah</creatorName>
      <givenName>Josiah</givenName>
      <familyName>Carberry</familyName>
      <nameIdentifier nameIdentifierScheme="ORCID" schemeURI="https://orcid.org">https://orcid.org/0000-0002-1825-0097</nameIdentifier>
    </creator>
  </creators>
  <titles>
    <title>Cats &amp; &lt;Dogs&gt;</title>
  </titles>
  <publisher publisherIdentifier="https://ror.org/05gq02987" publisherIdentifierScheme="ROR" schemeURI="https://ror.org">Brown University</publisher>
  <publicationYear>2024</publicationYear>
  <resourceType resourceTypeGeneral="Dataset"></resourceType>
  <dates>
    <date dateType="Issued">2024-05-01</date>
  </dates>
</resource>`
	got, err := datacitexml.Write(dataset())
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, string(got)); diff != "" {
		t.Errorf("Write mismatch (-want +got):\n%s", diff)
	}
}

func TestWriteProperties(t *testing.T) {
	t.Parallel()
	zero := 0.0
	tests := []struct {
		name   string
		change func(*commonmeta.Data)
		want   string
		absent string
	}{
		{"blog post", func(d *commonmeta.Data) { d.Type = "BlogPost" },
			`<resourceType resourceTypeGeneral="Text">blogpost</resourceType>`, ""},
		{"contributor role", func(d *commonmeta.Data) {
			d.Contributors = append(d.Contributors, commonmeta.NewPerson("", "Ada", "Lovelace", "", nil, "DataCuration"))
		}, `<contributor contributorType="DataCurator">`, ""},
		{"review", func(d *commonmeta.Data) {
			d.Relations = []commonmeta.Relation{{ID: "https://doi.org/10.5555/2", Type: "IsReviewOf"}}
		}, `<relatedIdentifier relatedIdentifierType="DOI" relationType="Reviews">10.5555/2</relatedIdentifier>`, ""},
		{"relation unknown to DataCite", func(d *commonmeta.Data) {
			d.Relations = []commonmeta.Relation{{ID: "https://doi.org/10.5555/2", Type: "IsPreprintOf"}}
		}, `relationType="Other" relationTypeInformation="IsPreprintOf">`, ""},
		{"retraction", func(d *commonmeta.Data) {
			d.Relations = []commonmeta.Relation{{ID: "https://doi.org/10.5555/2", Type: "IsRetractedBy"}}
		}, "", "relatedIdentifier"},
		{"reference", func(d *commonmeta.Data) {
			d.References = []commonmeta.Reference{{ID: "https://doi.org/10.5555/2", Type: "JournalArticle"}}
		}, `relationType="References" resourceTypeGeneral="JournalArticle">10.5555/2<`, ""},
		{"license", func(d *commonmeta.Data) {
			d.License = commonmeta.License{ID: "CC-BY-4.0", URL: "https://creativecommons.org/licenses/by/4.0/legalcode"}
		}, `rightsIdentifier="cc-by-4.0" rightsIdentifierScheme="SPDX"`, ""},
		{"zero coordinates", func(d *commonmeta.Data) {
			d.GeoLocations = []commonmeta.GeoLocation{{PointLongitude: &zero, PointLatitude: &zero}}
		}, "<pointLongitude>0</pointLongitude>", ""},
		{"journal", func(d *commonmeta.Data) {
			d.Container = commonmeta.Container{Type: "Journal", Title: "Examples", Identifiers: commonmeta.ContainerIdentifiers("1234-5678", "ISSN")}
		}, `<relatedItemIdentifier relatedItemIdentifierType="ISSN">1234-5678</relatedItemIdentifier>`, ""},
		{"registering repository", func(d *commonmeta.Data) {
			d.Container = commonmeta.Container{Type: "Repository", Title: "Zenodo", Identifiers: commonmeta.ContainerIdentifiers("cern.zenodo", "DataCite")}
		}, "", "relatedItem"},
		{"grant", func(d *commonmeta.Data) {
			d.Type = "Grant"
			d.Contributors = nil
			d.Dates.Start, d.Dates.End = "2020-01-01", "2022-12-31"
			d.FundingReferences = []commonmeta.FundingReference{{FunderName: "NSF"}, {FunderName: "NSF"}}
		}, `<date dateType="Coverage">2020-01-01/2022-12-31</date>`, "<givenName>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data := dataset()
			tt.change(&data)
			got, err := datacitexml.Write(data)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(got), tt.want) {
				t.Errorf("want %s in\n%s", tt.want, got)
			}
			if tt.absent != "" && strings.Contains(string(got), tt.absent) {
				t.Errorf("don't want %s in\n%s", tt.absent, got)
			}
		})
	}
}

func TestWriteMissing(t *testing.T) {
	t.Parallel()
	data := dataset()
	data.Contributors = nil
	data.Publisher = commonmeta.Organization{}
	_, err := datacitexml.WriteAll([]commonmeta.Data{dataset(), data})
	if !errors.Is(err, datacitexml.ErrMissing) || !strings.HasSuffix(err.Error(), "creator, publisher") {
		t.Errorf("want missing creator and publisher, got %v", err)
	}
}
