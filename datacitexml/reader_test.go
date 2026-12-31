package datacitexml

import (
	"errors"
	"testing"
)

func TestRead(t *testing.T) {
	t.Parallel()
	const open, end = `<resource xmlns="http://datacite.org/schema/kernel-4">`, `</resource>`
	data, err := Read([]byte(`<?xml version="1.0"?><OAI-PMH><record>` + open + `
<identifier identifierType="DOI">10.5555/ABC</identifier>
<creators><creator><creatorName nameType="Organizational">CERN</creatorName></creator>
<creator><creatorName nameType="Personal">Lovelace, Ada</creatorName><nameIdentifier nameIdentifierScheme="ORCID">0000-0002-1825-0097</nameIdentifier></creator></creators>
<contributors><contributor contributorType="Editor"><contributorName>Lovelace, Ada</contributorName><nameIdentifier nameIdentifierScheme="ORCID">0000-0002-1825-0097</nameIdentifier></contributor></contributors>
<titles><title titleType="Subtitle">Sub</title><title>Main
  title</title></titles>
<publicationYear>2024</publicationYear>
<resourceType resourceTypeGeneral="Text">Blog post</resourceType>
<descriptions><description descriptionType="Abstract">one<br/>two</description></descriptions>
<geoLocations><geoLocation><geoLocationPoint><pointLongitude>0</pointLongitude><pointLatitude>0</pointLatitude></geoLocationPoint></geoLocation></geoLocations>
<relatedIdentifiers>
<relatedIdentifier relatedIdentifierType="DOI" relationType="References">10.5555/ref</relatedIdentifier>
<relatedIdentifier relatedIdentifierType="ISSN" relationType="IsPartOf">1234-5678</relatedIdentifier>
<relatedIdentifier relatedIdentifierType="arXiv" relationType="IsVersionOf">arXiv:2401.00001</relatedIdentifier>
</relatedIdentifiers>` + end + `</record></OAI-PMH>`))
	if err != nil {
		t.Fatal(err)
	}
	if data.ID != "https://doi.org/10.5555/abc" || data.Type != "BlogPost" || data.DatePublished != "2024" {
		t.Errorf("unexpected work %s %s %s", data.ID, data.Type, data.DatePublished)
	}
	if data.Title != "Main title" || len(data.AdditionalTitles) != 1 || data.Description != "one two" {
		t.Errorf("unexpected text %q %v %q", data.Title, data.AdditionalTitles, data.Description)
	}
	if len(data.Contributors) != 2 || data.Contributors[0].Organization == nil || data.Contributors[1].Person.FamilyName != "Lovelace" {
		t.Errorf("unexpected contributors %+v", data.Contributors)
	}
	if len(data.GeoLocations) != 1 || data.GeoLocations[0].PointLatitude == nil {
		t.Error("coordinates of 0 are lost")
	}
	if len(data.References) != 1 || len(data.Relations) != 1 || data.Relations[0].ID != "https://arxiv.org/abs/2401.00001" {
		t.Errorf("unexpected references %v and relations %v", data.References, data.Relations)
	}
}

func TestReadErrors(t *testing.T) {
	t.Parallel()
	for _, input := range []string{"", "text", "<resource/>", "<html></html>"} {
		if _, err := Read([]byte(input)); !errors.Is(err, ErrNoResource) {
			t.Errorf("%q: want ErrNoResource, got %v", input, err)
		}
	}
	if _, err := Read([]byte(`<resource xmlns="http://datacite.org/schema/kernel-4"><titles>`)); err == nil {
		t.Error("want an error for incomplete XML")
	}
}
