package orcid

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strconv"
	"time"
)

// record is an ORCID record. ORCID provides records as JSON and XML with the
// same structure, except for the affiliation groups.
type record struct {
	Identifier struct {
		URI  string `json:"uri" xml:"uri"`
		Path string `json:"path" xml:"path"`
		Host string `json:"host" xml:"host"`
	} `json:"orcid-identifier" xml:"orcid-identifier"`
	History    *history   `json:"history,omitzero" xml:"history"`
	Person     person     `json:"person" xml:"person"`
	Activities activities `json:"activities-summary" xml:"activities-summary"`
	Path       string     `json:"path" xml:"path,attr"`
}

type history struct {
	Modified timestamp `json:"last-modified-date" xml:"last-modified-date"`
}

type person struct {
	Modified   timestamp `json:"last-modified-date" xml:"last-modified-date"`
	Name       *name     `json:"name" xml:"name"`
	OtherNames struct {
		Items []content `json:"other-name" xml:"other-name"`
		Path  string    `json:"path" xml:"path,attr"`
	} `json:"other-names" xml:"other-names"`
	Biography *content `json:"biography" xml:"biography"`
	URLs      struct {
		Items []researcherURL `json:"researcher-url" xml:"researcher-url"`
		Path  string          `json:"path" xml:"path,attr"`
	} `json:"researcher-urls" xml:"researcher-urls"`
	Addresses struct {
		Items []address `json:"address" xml:"address"`
		Path  string    `json:"path" xml:"path,attr"`
	} `json:"addresses" xml:"addresses"`
	ExternalIDs struct {
		Items []externalID `json:"external-identifier" xml:"external-identifier"`
		Path  string       `json:"path" xml:"path,attr"`
	} `json:"external-identifiers" xml:"external-identifiers"`
	Path string `json:"path" xml:"path,attr"`
}

type name struct {
	GivenNames value  `json:"given-names" xml:"given-names"`
	FamilyName value  `json:"family-name" xml:"family-name"`
	CreditName value  `json:"credit-name" xml:"credit-name"`
	Visibility string `json:"visibility" xml:"visibility,attr"`
	Path       string `json:"path" xml:"path,attr"`
}

type content struct {
	Content    string `json:"content" xml:"content"`
	Visibility string `json:"visibility" xml:"visibility,attr"`
}

type researcherURL struct {
	Name       string `json:"url-name" xml:"url-name"`
	URL        value  `json:"url" xml:"url"`
	Visibility string `json:"visibility" xml:"visibility,attr"`
}

type address struct {
	Country    value  `json:"country" xml:"country"`
	Visibility string `json:"visibility" xml:"visibility,attr"`
}

type externalID struct {
	Type         string `json:"external-id-type" xml:"external-id-type"`
	Value        string `json:"external-id-value" xml:"external-id-value"`
	Relationship string `json:"external-id-relationship" xml:"external-id-relationship"`
	Visibility   string `json:"visibility" xml:"visibility,attr"`
}

type activities struct {
	Employments affiliations `json:"employments" xml:"employments"`
	Educations  affiliations `json:"educations" xml:"educations"`
	Path        string       `json:"path" xml:"path,attr"`
}

type affiliations struct {
	Groups []group `json:"affiliation-group" xml:"affiliation-group"`
	Path   string  `json:"path" xml:"path,attr"`
}

// group has the summaries in a list in JSON, and directly in XML.
type group struct {
	Summaries     []groupItem `json:"summaries" xml:"-"`
	XMLEmployment []summary   `json:"-" xml:"employment-summary"`
	XMLEducation  []summary   `json:"-" xml:"education-summary"`
}

type groupItem struct {
	Employment *summary `json:"employment-summary,omitzero"`
	Education  *summary `json:"education-summary,omitzero"`
}

type summary struct {
	Department   string       `json:"department-name,omitzero" xml:"department-name"`
	Role         string       `json:"role-title" xml:"role-title"`
	Start        *fuzzyDate   `json:"start-date" xml:"start-date"`
	End          *fuzzyDate   `json:"end-date" xml:"end-date"`
	Organization organization `json:"organization" xml:"organization"`
	Visibility   string       `json:"visibility" xml:"visibility,attr"`
}

type organization struct {
	Name          string         `json:"name" xml:"name"`
	Disambiguated *disambiguated `json:"disambiguated-organization" xml:"disambiguated-organization"`
}

type disambiguated struct {
	Identifier string `json:"disambiguated-organization-identifier" xml:"disambiguated-organization-identifier"`
	Source     string `json:"disambiguation-source" xml:"disambiguation-source"`
}

type fuzzyDate struct {
	Year  value `json:"year" xml:"year"`
	Month value `json:"month" xml:"month"`
	Day   value `json:"day" xml:"day"`
}

// value is a text, which is {"value": "text"} or null in JSON.
type value string

// MarshalJSON writes the value as object, or null if it is empty.
func (v value) MarshalJSON() ([]byte, error) {
	if v == "" {
		return []byte("null"), nil
	}
	return json.Marshal(map[string]string{"value": string(v)})
}

// UnmarshalJSON reads the value from an object or null.
func (v *value) UnmarshalJSON(b []byte) error {
	var object struct {
		Value *string `json:"value"`
	}
	if err := json.Unmarshal(b, &object); err != nil {
		return err
	}
	*v = ""
	if object.Value != nil {
		*v = value(*object.Value)
	}
	return nil
}

// timestamp is a date and time in ISO 8601 format, which is expressed as
// milliseconds in JSON.
type timestamp string

// MarshalJSON writes the time in milliseconds, or null if there is no time.
func (t timestamp) MarshalJSON() ([]byte, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", time.DateOnly} {
		if parsed, err := time.Parse(layout, string(t)); err == nil {
			return fmt.Appendf(nil, `{"value":%d}`, parsed.UnixMilli()), nil
		}
	}
	return []byte("null"), nil
}

// UnmarshalJSON reads the time in milliseconds. The result is in seconds.
func (t *timestamp) UnmarshalJSON(b []byte) error {
	var object struct {
		Value jsontext.Value `json:"value"`
	}
	if err := json.Unmarshal(b, &object); err != nil {
		return err
	}
	*t = ""
	if len(object.Value) == 0 || object.Value.Kind() == 'n' {
		return nil
	}
	ms, err := strconv.ParseInt(string(object.Value), 10, 64)
	if err != nil {
		return fmt.Errorf("parsing time: %w", err)
	}
	if ms > 0 {
		*t = timestamp(time.UnixMilli(ms).UTC().Format(time.RFC3339))
	}
	return nil
}
