// Package commonmeta provides functions to read and write commonmeta metadata.
package commonmeta

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"github.com/front-matter/commonmeta/jsonutils"
	"io"
	"os"
	"path"
)

type Reader struct {
	r *bufio.Reader
}

// NewReader returns a new Reader that reads from r.
func NewReader(r io.Reader) *Reader {
	return &Reader{
		r: bufio.NewReader(r),
	}
}

const Version = "v0.35.2"

// ContributorRoles list of contributor roles defined in the commonmeta schema.
var ContributorRoles = enum("contributor_role")

// ContainerTypes maps types to associated container types
var ContainerTypes = map[string]string{
	"BookChapter":        "Book",
	"Dataset":            "DataRepository",
	"JournalArticle":     "Journal",
	"JournalIssue":       "Journal",
	"Book":               "BookSeries",
	"ProceedingsArticle": "Proceedings",
	"Preprint":           "Periodical",
	"BlogPost":           "Blog",
}

// IdentifierTypes list of identifier types defined in the commonmeta schema.
var IdentifierTypes = enum("identifier", "identifier_type")

// WorkTypes are the types Commonmeta supports for works
var WorkTypes = []string{"DOI", "Wikidata", "Openalex", "PMID", "PMCID", "UUID"}

// PersonTypes are the types Commonmeta supports for people
var PersonTypes = []string{"ORCID", "ISNI", "Openalex", "Wikidata"}

// OrganizationTypes are the types Commonmeta supports for organizations
var OrganizationTypes = []string{"ROR", "Wikidata", "Openalex", "Crossref Funder ID", "GRID", "ISNI"}

// FOSKeyMappings maps OECD FOS keys to OECD FOS strings
var FOSKeyMappings = map[string]string{
	"naturalSciences":                      "Natural sciences",
	"mathematics":                          "Mathematics",
	"computerAndInformationSciences":       "Computer and information sciences",
	"physicalSciences":                     "Physical sciences",
	"chemicalSciences":                     "Chemical sciences",
	"earthAndRelatedEnvironmentalSciences": "Earth and related environmental sciences",
	"biologicalSciences":                   "Biological sciences",
	"otherNaturalSciences":                 "Other natural sciences",
	"engineeringAndTechnology":             "Engineering and technology",
	"civilEngineering":                     "Civil engineering",
	"electricalEngineering":                "Electrical engineering, electronic engineering, information engineering",
	"mechanicalEngineering":                "Mechanical engineering",
	"chemicalEngineering":                  "Chemical engineering",
	"materialsEngineering":                 "Materials engineering",
	"medicalEngineering":                   "Medical engineering",
	"environmentalEngineering":             "Environmental engineering",
	"environmentalBiotechnology":           "Environmental biotechnology",
	"industrialBiotechnology":              "Industrial biotechnology",
	"nanoTechnology":                       "Nano technology",
	"otherEngineeringAndTechnologies":      "Other engineering and technologies",
	"medicalAndHealthSciences":             "Medical and health sciences",
	"basicMedicine":                        "Basic medicine",
	"clinicalMedicine":                     "Clinical medicine",
	"healthSciences":                       "Health sciences",
	"healthBiotechnology":                  "Health biotechnology",
	"otherMedicalSciences":                 "Other medical sciences",
	"agriculturalSciences":                 "Agricultural sciences",
	"agricultureForestryAndFisheries":      "Agriculture, forestry, and fisheries",
	"animalAndDairyScience":                "Animal and dairy science",
	"veterinaryScience":                    "Veterinary science",
	"agriculturalBiotechnology":            "Agricultural biotechnology",
	"otherAgriculturalSciences":            "Other agricultural sciences",
	"socialScience":                        "Social science",
	"psychology":                           "Psychology",
	"economicsAndBusiness":                 "Economics and business",
	"educationalSciences":                  "Educational sciences",
	"sociology":                            "Sociology",
	"law":                                  "Law",
	"politicalScience":                     "Political science",
	"socialAndEconomicGeography":           "Social and economic geography",
	"mediaAndCommunications":               "Media and communications",
	"otherSocialSciences":                  "Other social sciences",
	"humanities":                           "Humanities",
	"historyAndArchaeology":                "History and archaeology",
	"languagesAndLiterature":               "Languages and literature",
	"philosophyEthicsAndReligion":          "Philosophy, ethics and religion",
	"arts":                                 "Arts (arts, history of arts, performing arts, music)",
	"otherHumanities":                      "Other humanities",
}

// DomainKeyMappings maps OpenAlex Domain keys to OpenAlex Domain names
var DomainKeyMappings = map[string]string{
	"1": "Life Sciences",
	"2": "Social Sciences",
	"3": "Physical Sciences",
	"4": "Health Sciences",
}

// FieldKeyMappings maps OpenAlex Field keys to OpenAlex Field names
var FieldKeyMappings = map[string]string{
	"11": "Agricultural and Biological Sciences",
	"12": "Arts and Humanities",
	"13": "Biochemistry, Genetics and Molecular Biology",
	"14": "Business, Management and Accounting",
	"15": "Chemical Engineering",
	"16": "Chemistry",
	"17": "Computer Science",
	"18": "Decision Sciences",
	"19": "Earth and Planetary Sciences",
	"20": "Economics, Econometrics and Finance",
	"21": "Energy",
	"22": "Engineering",
	"23": "Environmental Science",
	"24": "Immunology and Microbiology",
	"25": "Materials Science",
	"26": "Mathematics",
	"27": "Medicine",
	"28": "Neuroscience",
	"29": "Nursing",
	"30": "Pharmacology, Toxicology and Pharmaceutics",
	"31": "Physics and Astronomy",
	"32": "Psychology",
	"33": "Social Sciences",
	"34": "Veterinary",
	"35": "Dentistry",
	"36": "Health Professions",
}

// SubfieldKeyMappings maps OpenAlex Subfield keys to OpenAlex Subfield names
var SubfieldKeyMappings = map[string]string{
	"1402": "Accounting",
	"3102": "Acoustics and Ultrasonics",
	"2202": "Aerospace Engineering",
	"1302": "Aging",
	"1102": "Agronomy and Crop Science",
	"2602": "Algebra and Number Theory",
	"1602": "Analytical Chemistry",
	"2702": "Anatomy",
	"2703": "Anesthesiology and Pain Medicine",
	"1103": "Animal Science and Zoology",
	"3314": "Anthropology",
	"2604": "Applied Mathematics",
	"2402": "Applied Microbiology and Biotechnology",
	"3202": "Applied Psychology",
	"1104": "Aquatic Science",
	"1204": "Archeology",
	"3302": "Archeology",
	"2216": "Architecture",
	"1702": "Artificial Intelligence",
	"3103": "Astronomy and Astrophysics",
	"1902": "Atmospheric Science",
	"3107": "Atomic and Molecular Physics, and Optics",
	"2203": "Automotive Engineering",
	"2802": "Behavioral Neuroscience",
	"1303": "Biochemistry",
	"2704": "Biochemistry",
	"1502": "Bioengineering",
	"2803": "Biological Psychiatry",
	"2502": "Biomaterials",
	"2204": "Biomedical Engineering",
	"1304": "Biophysics",
	"1305": "Biotechnology",
	"2215": "Building and Construction",
	"1403": "Business and International Management",
	"1306": "Cancer Research",
	"2705": "Cardiology and Cardiovascular Medicine",
	"1503": "Catalysis",
	"1307": "Cell Biology",
	"2804": "Cellular and Molecular Neuroscience",
	"2503": "Ceramics and Composites",
	"1504": "Chemical Health and Safety",
	"2205": "Civil and Structural Engineering",
	"1205": "Classics",
	"1308": "Clinical Biochemistry",
	"3203": "Clinical Psychology",
	"2805": "Cognitive Neuroscience",
	"3315": "Communication",
	"3603": "Complementary and Manual Therapy",
	"2707": "Complementary and alternative medicine",
	"2605": "Computational Mathematics",
	"2206": "Computational Mechanics",
	"1703": "Computational Theory and Mathematics",
	"1704": "Computer Graphics and Computer-Aided Design",
	"1705": "Computer Networks and Communications",
	"1706": "Computer Science Applications",
	"1707": "Computer Vision and Pattern Recognition",
	"3104": "Condensed Matter Physics",
	"1206": "Conservation",
	"2207": "Control and Systems Engineering",
	"2706": "Critical Care and Intensive Care Medicine",
	"3316": "Cultural Studies",
	"3317": "Demography",
	"2708": "Dermatology",
	"3303": "Development",
	"1309": "Developmental Biology",
	"2806": "Developmental Neuroscience",
	"3204": "Developmental and Educational Psychology",
	"2607": "Discrete Mathematics and Combinatorics",
	"3002": "Drug Discovery",
	"1904": "Earth-Surface Processes",
	"2302": "Ecological Modeling",
	"2303": "Ecology",
	"1105": "Ecology, Evolution, Behavior and Systematics",
	"2002": "Economics and Econometrics",
	"3304": "Education",
	"2208": "Electrical and Electronic Engineering",
	"1603": "Electrochemistry",
	"2504": "Electronic, Optical and Magnetic Materials",
	"3604": "Emergency Medical Services",
	"2711": "Emergency Medicine",
	"2807": "Endocrine and Autonomic Systems",
	"1310": "Endocrinology",
	"2712": "Endocrinology, Diabetes and Metabolism",
	"2102": "Energy Engineering and Power Technology",
	"2304": "Environmental Chemistry",
	"2305": "Environmental Engineering",
	"2713": "Epidemiology",
	"3402": "Equine",
	"3205": "Experimental and Cognitive Psychology",
	"2714": "Family Practice",
	"1506": "Filtration and Separation",
	"2003": "Finance",
	"1507": "Fluid Flow and Transfer Processes",
	"1106": "Food Science",
	"1107": "Forestry",
	"2103": "Fuel Technology",
	"2715": "Gastroenterology",
	"3318": "Gender Studies",
	"1100": "General Agricultural and Biological Sciences",
	"1200": "General Arts and Humanities",
	"1800": "General Decision Sciences",
	"3500": "General Dentistry",
	"2000": "General Economics, Econometrics and Finance",
	"2100": "General Energy",
	"2200": "General Engineering",
	"3600": "General Health Professions",
	"2500": "General Materials Science",
	"3200": "General Psychology",
	"3300": "General Social Sciences",
	"1311": "Genetics",
	"2716": "Genetics",
	"1906": "Geochemistry and Petrology",
	"3305": "Geography, Planning and Development",
	"1907": "Geology",
	"2608": "Geometry and Topology",
	"1908": "Geophysics",
	"2717": "Geriatrics and Gerontology",
	"2306": "Global and Planetary Change",
	"1708": "Hardware and Architecture",
	"3306": "Health",
	"2718": "Health Informatics",
	"3605": "Health Information Management",
	"2307": "Health, Toxicology and Mutagenesis",
	"2720": "Hematology",
	"2721": "Hepatology",
	"1202": "History",
	"1207": "History and Philosophy of Science",
	"1108": "Horticulture",
	"3307": "Human Factors and Ergonomics",
	"1709": "Human-Computer Interaction",
	"2403": "Immunology",
	"2723": "Immunology and Allergy",
	"2209": "Industrial and Manufacturing Engineering",
	"2311": "Industrial and Manufacturing Engineering",
	"1410": "Industrial relations",
	"2725": "Infectious Diseases",
	"1710": "Information Systems",
	"1802": "Information Systems and Management",
	"1604": "Inorganic Chemistry",
	"1109": "Insect Science",
	"3105": "Instrumentation",
	"2724": "Internal Medicine",
	"2910": "Issues, ethics and legal aspects",
	"1203": "Language and Linguistics",
	"3308": "Law",
	"2911": "Leadership and Management",
	"3309": "Library and Information Sciences",
	"3319": "Life-span and Life-course Studies",
	"3310": "Linguistics and Language",
	"1208": "Literature and Literary Theory",
	"1404": "Management Information Systems",
	"1803": "Management Science and Operations Research",
	"1405": "Management of Technology and Innovation",
	"2308": "Management, Monitoring, Policy and Law",
	"1406": "Marketing",
	"2505": "Materials Chemistry",
	"2610": "Mathematical Physics",
	"2210": "Mechanical Engineering",
	"2211": "Mechanics of Materials",
	"2214": "Media Technology",
	"3607": "Medical Laboratory Technology",
	"3608": "Medical Terminology",
	"2506": "Metals and Alloys",
	"2404": "Microbiology",
	"2726": "Microbiology",
	"2611": "Modeling and Simulation",
	"1312": "Molecular Biology",
	"1313": "Molecular Medicine",
	"1209": "Museology",
	"1210": "Music",
	"2309": "Nature and Landscape Conservation",
	"2727": "Nephrology",
	"2728": "Neurology",
	"2808": "Neurology",
	"3206": "Neuropsychology and Physiological Psychology",
	"2104": "Nuclear Energy and Engineering",
	"3106": "Nuclear and High Energy Physics",
	"2612": "Numerical Analysis",
	"2916": "Nutrition and Dietetics",
	"2729": "Obstetrics and Gynecology",
	"3609": "Occupational Therapy",
	"2212": "Ocean Engineering",
	"1910": "Oceanography",
	"2730": "Oncology",
	"2731": "Ophthalmology",
	"3504": "Oral Surgery",
	"1605": "Organic Chemistry",
	"1407": "Organizational Behavior and Human Resource Management",
	"3505": "Orthodontics",
	"2732": "Orthopedics and Sports Medicine",
	"2733": "Otorhinolaryngology",
	"1911": "Paleontology",
	"2405": "Parasitology",
	"2734": "Pathology and Forensic Medicine",
	"2735": "Pediatrics, Perinatology and Child Health",
	"3506": "Periodontics",
	"3003": "Pharmaceutical Science",
	"2736": "Pharmacology",
	"3004": "Pharmacology",
	"3611": "Pharmacy",
	"1211": "Philosophy",
	"3612": "Physical Therapy, Sports Therapy and Rehabilitation",
	"1606": "Physical and Theoretical Chemistry",
	"2737": "Physiology",
	"1314": "Physiology",
	"1110": "Plant Science",
	"3320": "Political Science and International Relations",
	"2310": "Pollution",
	"2507": "Polymers and Plastics",
	"1508": "Process Chemistry and Technology",
	"2738": "Psychiatry and Mental health",
	"3321": "Public Administration",
	"2739": "Public Health, Environmental and Occupational Health",
	"2740": "Pulmonary and Respiratory Medicine",
	"3108": "Radiation",
	"3614": "Radiological and Ultrasound Technology",
	"2741": "Radiology, Nuclear Medicine and Imaging",
	"2742": "Rehabilitation",
	"1212": "Religious studies",
	"2105": "Renewable Energy, Sustainability and the Environment",
	"2743": "Reproductive Medicine",
	"2922": "Research and Theory",
	"2745": "Rheumatology",
	"3311": "Safety Research",
	"2213": "Safety, Risk, Reliability and Quality",
	"2809": "Sensory Systems",
	"1711": "Signal Processing",
	"3404": "Small Animals",
	"3207": "Social Psychology",
	"3312": "Sociology and Political Science",
	"1712": "Software",
	"1111": "Soil Science",
	"1912": "Space and Planetary Science",
	"1607": "Spectroscopy",
	"3616": "Speech and Hearing",
	"3109": "Statistical and Nonlinear Physics",
	"2613": "Statistics and Probability",
	"1804": "Statistics, Probability and Uncertainty",
	"1408": "Strategy and Management",
	"1315": "Structural Biology",
	"2508": "Surfaces, Coatings and Films",
	"2746": "Surgery",
	"2614": "Theoretical Computer Science",
	"1409": "Tourism, Leisure and Hospitality Management",
	"3005": "Toxicology",
	"2747": "Transplantation",
	"3313": "Transportation",
	"3322": "Urban Studies",
	"2748": "Urology",
	"2406": "Virology",
	"1213": "Visual Arts and Performing Arts",
	"2312": "Water Science and Technology",
}

// TopicKeyMappings wird zur Laufzeit aus YAML geladen
// Verwenden Sie LoadTopicKeyMappings() um die Daten zu erhalten
var TopicKeyMappings = map[string]string{}

// FOSStringMappings maps OECD FOS strings to OECD FOS keys
var FOSStringMappings = map[string]string{
	"Natural sciences":                         "naturalSciences",
	"Mathematics":                              "mathematics",
	"Computer and information sciences":        "computerAndInformationSciences",
	"Physical sciences":                        "physicalSciences",
	"Chemical sciences":                        "chemicalSciences",
	"Earth and related environmental sciences": "earthAndRelatedEnvironmentalSciences",
	"Biological sciences":                      "biologicalSciences",
	"Other natural sciences":                   "otherNaturalSciences",
	"Engineering and technology":               "engineeringAndTechnology",
	"Civil engineering":                        "civilEngineering",
	"Electrical engineering, electronic engineering, information engineering": "electricalEngineering",
	"Mechanical engineering":               "mechanicalEngineering",
	"Chemical engineering":                 "chemicalEngineering",
	"Materials engineering":                "materialsEngineering",
	"Medical engineering":                  "medicalEngineering",
	"Environmental engineering":            "environmentalEngineering",
	"Environmental biotechnology":          "environmentalBiotechnology",
	"Industrial biotechnology":             "industrialBiotechnology",
	"Nano technology":                      "nanoTechnology",
	"Other engineering and technologies":   "otherEngineeringAndTechnologies",
	"Medical and health sciences":          "medicalAndHealthSciences",
	"Basic medicine":                       "basicMedicine",
	"Clinical medicine":                    "clinicalMedicine",
	"Health sciences":                      "healthSciences",
	"Health biotechnology":                 "healthBiotechnology",
	"Other medical sciences":               "otherMedicalSciences",
	"Agricultural sciences":                "agriculturalSciences",
	"Agriculture, forestry, and fisheries": "agricultureForestryAndFisheries",
	"Animal and dairy science":             "animalAndDairyScience",
	"Veterinary science":                   "veterinaryScience",
	"Agricultural biotechnology":           "agriculturalBiotechnology",
	"Other agricultural sciences":          "otherAgriculturalSciences",
	"Social science":                       "socialScience",
	"Psychology":                           "psychology",
	"Economics and business":               "economicsAndBusiness",
	"Educational sciences":                 "educationalSciences",
	"Sociology":                            "sociology",
	"Law":                                  "law",
	"Political science":                    "politicalScience",
	"Social and economic geography":        "socialAndEconomicGeography",
	"Media and communications":             "mediaAndCommunications",
	"Other social sciences":                "otherSocialSciences",
	"Humanities":                           "humanities",
	"History and archaeology":              "historyAndArchaeology",
	"Languages and literature":             "languagesAndLiterature",
	"Philosophy, ethics and religion":      "philosophyEthicsAndReligion",
	"Arts (arts, history of arts, performing arts, music)": "arts",
	"Other humanities": "otherHumanities",
}

// Data represents a work, defined in the commonmeta JSON Schema.
type Data struct {
	// required fields
	ID   string `json:"id"`
	Type string `json:"type"`

	// optional fields
	AdditionalDescriptions []Description      `json:"additional_descriptions,omitempty"`
	AdditionalTitles       []Title            `json:"additional_titles,omitempty"`
	AdditionalType         string             `json:"additional_type,omitempty"`
	ArchiveLocations       []string           `json:"archive_locations,omitempty"`
	Container              Container          `json:"container,omitzero"`
	Content                string             `json:"content,omitempty"`
	Contributors           []Contributor      `json:"contributors,omitempty"`
	DatePublished          string             `json:"date_published,omitempty"`
	DateUpdated            string             `json:"date_updated,omitempty"`
	Dates                  Dates              `json:"dates,omitzero"`
	Description            string             `json:"description,omitempty"`
	Edition                string             `json:"edition,omitempty"`
	Files                  []File             `json:"files,omitempty"`
	FundingReferences      []FundingReference `json:"funding_references,omitempty"`
	GeoLocations           []GeoLocation      `json:"geo_locations,omitempty"`
	Identifiers            []Identifier       `json:"identifiers,omitempty"`
	Image                  string             `json:"image,omitempty"`
	Language               string             `json:"language,omitempty"`
	License                License            `json:"license,omitzero"`
	Number                 string             `json:"number,omitempty"`
	Provenance             map[string]string  `json:"provenance,omitempty"`
	Provider               string             `json:"provider,omitempty"`
	Publisher              Organization       `json:"publisher,omitzero"`
	References             []Reference        `json:"references,omitempty"`
	Relations              []Relation         `json:"relations,omitempty"`
	SchemaVersion          string             `json:"schema_version,omitempty"`
	Subjects               []Subject          `json:"subjects,omitempty"`
	Title                  string             `json:"title,omitempty"`
	URL                    string             `json:"url,omitempty"`
	Version                string             `json:"version,omitempty"`
}

// Affiliation represents the affiliation of a person, defined in the commonmeta JSON Schema.
type Affiliation struct {
	Identifier     string `json:"identifier,omitempty"`
	IdentifierType string `json:"identifier_type,omitempty"`
	Name           string `json:"name,omitempty"`
	Role           string `json:"role,omitempty"`
	StartDate      string `json:"start_date,omitempty"`
	EndDate        string `json:"end_date,omitempty"`
	AssertedBy     string `json:"asserted_by,omitempty"`
}

// Container represents the container of a publication, defined in the commonmeta JSON Schema.
type Container struct {
	Identifiers      []ContainerIdentifier `json:"identifiers,omitempty"`
	Type             string                `json:"type,omitempty"`
	Title            string                `json:"title,omitempty"`
	AdditionalTitles []string              `json:"additional_titles,omitempty"`
	Description      string                `json:"description,omitempty"`
	Language         string                `json:"language,omitempty"`
	License          *License              `json:"license,omitempty"`
	Platform         string                `json:"platform,omitempty"`
	Image            string                `json:"image,omitempty"`
	Publisher        *ContainerPublisher   `json:"publisher,omitempty"`
	Country          string                `json:"country,omitempty"`
	FirstPage        string                `json:"first_page,omitempty"`
	LastPage         string                `json:"last_page,omitempty"`
	Volume           string                `json:"volume,omitempty"`
	Issue            string                `json:"issue,omitempty"`
	Location         string                `json:"location,omitempty"`
	Event            string                `json:"event,omitempty"`
	Series           string                `json:"series,omitempty"`
	URL              string                `json:"url,omitempty"`
	DateUpdated      string                `json:"date_updated,omitempty"`
	AssertedBy       string                `json:"asserted_by,omitempty"`
}

// ContainerIdentifier represents an identifier of a container, defined in the commonmeta JSON Schema.
type ContainerIdentifier struct {
	Identifier     string `json:"identifier"`
	IdentifierType string `json:"identifier_type"`
}

// ContainerPublisher represents the publisher of a container, defined in the commonmeta JSON Schema.
type ContainerPublisher struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
}

// Contributor represents a contributor of a publication, defined in the commonmeta JSON Schema.
// Type is either Person or Organization and tells which of the two is set.
type Contributor struct {
	Type         string        `json:"type"`
	Person       *Person       `json:"person,omitempty"`
	Organization *Organization `json:"organization,omitempty"`
	Roles        []string      `json:"roles,omitempty"`
}

// Person represents a person, defined in the commonmeta JSON Schema.
type Person struct {
	ID              string        `json:"id,omitempty"`
	GivenName       string        `json:"given_name,omitempty"`
	FamilyName      string        `json:"family_name,omitempty"`
	Name            string        `json:"name,omitempty"`
	AdditionalNames []string      `json:"additional_names,omitempty"`
	Description     string        `json:"description,omitempty"`
	Affiliations    []Affiliation `json:"affiliations,omitempty"`
	Identifiers     []Identifier  `json:"identifiers,omitempty"`
	URLs            []NamedURL    `json:"urls,omitempty"`
	Country         string        `json:"country,omitempty"`
	DateUpdated     string        `json:"date_updated,omitempty"`
	AssertedBy      string        `json:"asserted_by,omitempty"`
}

// Organization represents an organization, defined in the commonmeta JSON Schema.
type Organization struct {
	ID              string        `json:"id,omitempty"`
	Name            string        `json:"name,omitempty"`
	Acronym         string        `json:"acronym,omitempty"`
	AdditionalNames []string      `json:"additional_names,omitempty"`
	Types           []string      `json:"types,omitempty"`
	Status          string        `json:"status,omitempty"`
	Established     int           `json:"established,omitzero"`
	DateUpdated     string        `json:"date_updated,omitempty"`
	Identifiers     []Identifier  `json:"identifiers,omitempty"`
	URLs            []NamedURL    `json:"urls,omitempty"`
	Country         string        `json:"country,omitempty"`
	GeoLocations    []GeoLocation `json:"geo_locations,omitempty"`
	Relations       []Relation    `json:"relations,omitempty"`
	AssertedBy      string        `json:"asserted_by,omitempty"`
}

// NamedURL represents a link of a person or organization, defined in the commonmeta JSON Schema.
type NamedURL struct {
	Name string `json:"name,omitempty"`
	URL  string `json:"url"`
}

// Dates represents the dates of a publication other than the dates it was
// published and updated, defined in the commonmeta JSON Schema.
type Dates struct {
	Created     string `json:"created,omitempty"`
	Submitted   string `json:"submitted,omitempty"`
	Accepted    string `json:"accepted,omitempty"`
	Accessed    string `json:"accessed,omitempty"`
	Available   string `json:"available,omitempty"`
	Withdrawn   string `json:"withdrawn,omitempty"`
	Collected   string `json:"collected,omitempty"`
	Valid       string `json:"valid,omitempty"`
	Copyrighted string `json:"copyrighted,omitempty"`
	Other       string `json:"other,omitempty"`
	Start       string `json:"start,omitempty"`
	End         string `json:"end,omitempty"`
}

// Description represents an additional description of a publication, defined in the commonmeta JSON Schema.
type Description struct {
	Description string `json:"description"`
	Type        string `json:"type,omitempty"`
	Language    string `json:"language,omitempty"`
}

// File represents a file of a publication, defined in the commonmeta JSON Schema.
type File struct {
	Bucket     string `json:"bucket,omitempty"`
	Key        string `json:"key,omitempty"`
	Checksum   string `json:"checksum,omitempty"`
	URL        string `json:"url"`
	Size       int    `json:"size,omitzero"`
	MimeType   string `json:"mime_type,omitempty"`
	AssertedBy string `json:"asserted_by,omitempty"`
}

// FundingReference represents the funding reference of a publication, defined in the commonmeta JSON Schema.
type FundingReference struct {
	FunderID    string `json:"funder_id,omitempty"`
	FunderName  string `json:"funder_name,omitempty"`
	GrantID     string `json:"grant_id,omitempty"`
	GrantTitle  string `json:"grant_title,omitempty"`
	GrantNumber string `json:"grant_number,omitempty"`
	Program     string `json:"program,omitempty"`
	AssertedBy  string `json:"asserted_by,omitempty"`
}

// GeoLocation represents the geographical location of a publication, defined in the commonmeta JSON Schema.
// Coordinates are pointers as zero is a valid longitude and latitude.
type GeoLocation struct {
	ID               string   `json:"id,omitempty"`
	Place            string   `json:"place,omitempty"`
	PointLongitude   *float64 `json:"point_longitude,omitempty"`
	PointLatitude    *float64 `json:"point_latitude,omitempty"`
	BoxWestLongitude *float64 `json:"box_west_longitude,omitempty"`
	BoxEastLongitude *float64 `json:"box_east_longitude,omitempty"`
	BoxSouthLatitude *float64 `json:"box_south_latitude,omitempty"`
	BoxNorthLatitude *float64 `json:"box_north_latitude,omitempty"`
	Polygon          string   `json:"polygon,omitempty"`
}

// Identifier represents the identifier of a publication, defined in the commonmeta JSON Schema.
// Scheme names the kind of identifier if the schema has no type for it.
type Identifier struct {
	Identifier     string `json:"identifier"`
	IdentifierType string `json:"identifier_type"`
	Scheme         string `json:"scheme,omitempty"`
	AssertedBy     string `json:"asserted_by,omitempty"`
}

// License represents the license of a publication, defined in the commonmeta JSON Schema.
type License struct {
	ID         string `json:"id,omitempty"`
	Title      string `json:"title,omitempty"`
	URL        string `json:"url,omitempty"`
	AssertedBy string `json:"asserted_by,omitempty"`
}

// Reference represents the reference of a publication, defined in the commonmeta JSON Schema.
type Reference struct {
	Key  string `json:"key,omitempty"`
	ID   string `json:"id,omitempty"`
	Type string `json:"type,omitempty"`
	// Reference is the reference formatted as a string.
	Reference  string `json:"reference,omitempty"`
	AssertedBy string `json:"asserted_by,omitempty"`
}

// Relation represents the relation of a publication, defined in the commonmeta JSON Schema.
type Relation struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Name       string `json:"name,omitempty"`
	AssertedBy string `json:"asserted_by,omitempty"`
}

// Subject represents the subject of a publication, defined in the commonmeta JSON Schema.
type Subject struct {
	ID         string `json:"id,omitempty"`
	Subject    string `json:"subject"`
	Scheme     string `json:"scheme,omitempty"`
	SchemeURI  string `json:"scheme_uri,omitempty"`
	Language   string `json:"language,omitempty"`
	AssertedBy string `json:"asserted_by,omitempty"`
}

// Title represents an additional title of a publication, defined in the commonmeta JSON Schema.
type Title struct {
	Title    string `json:"title"`
	Type     string `json:"type,omitempty"`
	Language string `json:"language,omitempty"`
}

// APIResponse represents the result of registering a work with a service.
type APIResponse struct {
	DOI         string `json:"doi"`
	ID          string `json:"id,omitempty"`
	DOIBatchID  string `json:"doi_batch_id,omitempty"`
	UUID        string `json:"uuid,omitempty"`
	Community   string `json:"community,omitempty"`
	CommunityID string `json:"community_id,omitempty"`
	Created     string `json:"created,omitempty"`
	Updated     string `json:"updated,omitempty"`
	Timestamp   string `json:"timestamp,omitempty"`
	Status      string `json:"status,omitempty"`
}

// CMToSOMappings maps Commonmeta types to Schema.org types.
var CMToSOMappings = map[string]string{
	"Preprint":       "Article",
	"Audiovisual":    "CreativeWork",
	"BlogPost":       "BlogPosting",
	"Book":           "Book",
	"BookChapter":    "BookChapter",
	"Collection":     "CreativeWork",
	"Dataset":        "Dataset",
	"Dissertation":   "Dissertation",
	"Document":       "CreativeWork",
	"Entry":          "CreativeWork",
	"Event":          "CreativeWork",
	"Figure":         "CreativeWork",
	"Image":          "CreativeWork",
	"Instrument":     "Instrument",
	"JournalArticle": "ScholarlyArticle",
	"LegalDocument":  "Legislation",
	"Software":       "SoftwareSourceCode",
	"Presentation":   "PresentationDigitalDocument",
}

// FOSMappings maps OECD FOS strings to OECD FOS identifiers
var FOSMappings = map[string]string{
	"Natural sciences":                         "http://www.oecd.org/science/inno/38235147.pdf?1",
	"Mathematics":                              "http://www.oecd.org/science/inno/38235147.pdf?1.1",
	"Computer and information sciences":        "http://www.oecd.org/science/inno/38235147.pdf?1.2",
	"Physical sciences":                        "http://www.oecd.org/science/inno/38235147.pdf?1.3",
	"Chemical sciences":                        "http://www.oecd.org/science/inno/38235147.pdf?1.4",
	"Earth and related environmental sciences": "http://www.oecd.org/science/inno/38235147.pdf?1.5",
	"Biological sciences":                      "http://www.oecd.org/science/inno/38235147.pdf?1.6",
	"Other natural sciences":                   "http://www.oecd.org/science/inno/38235147.pdf?1.7",
	"Engineering and technology":               "http://www.oecd.org/science/inno/38235147.pdf?2",
	"Civil engineering":                        "http://www.oecd.org/science/inno/38235147.pdf?2.1",
	"Electrical engineering, electronic engineering, information engineering": "http://www.oecd.org/science/inno/38235147.pdf?2.2",
	"Mechanical engineering":               "http://www.oecd.org/science/inno/38235147.pdf?2.3",
	"Chemical engineering":                 "http://www.oecd.org/science/inno/38235147.pdf?2.4",
	"Materials engineering":                "http://www.oecd.org/science/inno/38235147.pdf?2.5",
	"Medical engineering":                  "http://www.oecd.org/science/inno/38235147.pdf?2.6",
	"Environmental engineering":            "http://www.oecd.org/science/inno/38235147.pdf?2.7",
	"Environmental biotechnology":          "http://www.oecd.org/science/inno/38235147.pdf?2.8",
	"Industrial biotechnology":             "http://www.oecd.org/science/inno/38235147.pdf?2.9",
	"Nano technology":                      "http://www.oecd.org/science/inno/38235147.pdf?2.10",
	"Other engineering and technologies":   "http://www.oecd.org/science/inno/38235147.pdf?2.11",
	"Medical and health sciences":          "http://www.oecd.org/science/inno/38235147.pdf?3",
	"Basic medicine":                       "http://www.oecd.org/science/inno/38235147.pdf?3.1",
	"Clinical medicine":                    "http://www.oecd.org/science/inno/38235147.pdf?3.2",
	"Health sciences":                      "http://www.oecd.org/science/inno/38235147.pdf?3.3",
	"Health biotechnology":                 "http://www.oecd.org/science/inno/38235147.pdf?3.4",
	"Other medical sciences":               "http://www.oecd.org/science/inno/38235147.pdf?3.5",
	"Agricultural sciences":                "http://www.oecd.org/science/inno/38235147.pdf?4",
	"Agriculture, forestry, and fisheries": "http://www.oecd.org/science/inno/38235147.pdf?4.1",
	"Animal and dairy science":             "http://www.oecd.org/science/inno/38235147",
	"Veterinary science":                   "http://www.oecd.org/science/inno/38235147",
	"Agricultural biotechnology":           "http://www.oecd.org/science/inno/38235147",
	"Other agricultural sciences":          "http://www.oecd.org/science/inno/38235147",
	"Social science":                       "http://www.oecd.org/science/inno/38235147.pdf?5",
	"Psychology":                           "http://www.oecd.org/science/inno/38235147.pdf?5.1",
	"Economics and business":               "http://www.oecd.org/science/inno/38235147.pdf?5.2",
	"Educational sciences":                 "http://www.oecd.org/science/inno/38235147.pdf?5.3",
	"Sociology":                            "http://www.oecd.org/science/inno/38235147.pdf?5.4",
	"Law":                                  "http://www.oecd.org/science/inno/38235147.pdf?5.5",
	"Political science":                    "http://www.oecd.org/science/inno/38235147.pdf?5.6",
	"Social and economic geography":        "http://www.oecd.org/science/inno/38235147.pdf?5.7",
	"Media and communications":             "http://www.oecd.org/science/inno/38235147.pdf?5.8",
	"Other social sciences":                "http://www.oecd.org/science/inno/38235147.pdf?5.9",
	"Humanities":                           "http://www.oecd.org/science/inno/38235147.pdf?6",
	"History and archaeology":              "http://www.oecd.org/science/inno/38235147.pdf?6.1",
	"Languages and literature":             "http://www.oecd.org/science/inno/38235147.pdf?6.2",
	"Philosophy, ethics and religion":      "http://www.oecd.org/science/inno/38235147.pdf?6.3",
	"Arts (arts, history of arts, performing arts, music)": "http://www.oecd.org/science/inno/38235147.pdf?6.4",
	"Other humanities": "http://www.oecd.org/science/inno/38235147.pdf?6.5",
}

// ErrLegacySchema is returned for metadata in a version of commonmeta before v1.0.
var ErrLegacySchema = errors.New("commonmeta metadata before v1.0 is not supported")

// Load loads the metadata for a single work from a JSON file. If the file has a
// list, this is the first work.
func Load(filename string) (Data, error) {
	list, err := LoadAll(filename)
	if err != nil {
		return Data{}, err
	}
	if len(list) == 0 {
		return Data{}, errors.New("no work found in file")
	}
	return list[0], nil
}

// LoadAll loads a list of works from a JSON file. Persons, organizations and
// containers, which can be in the same list, are left out.
func LoadAll(filename string) ([]Data, error) {
	extension := path.Ext(filename)
	if extension != ".json" {
		return nil, errors.New("invalid file extension")
	}
	b, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("reading commonmeta file: %w", err)
	}

	items := []jsontext.Value{b}
	if trimmed := bytes.TrimSpace(b); len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(b, &items, jsonutils.External); err != nil {
			return nil, fmt.Errorf("parsing commonmeta: %w", err)
		}
	}
	var data []Data
	for i, item := range items {
		var fields map[string]jsontext.Value
		if err := json.Unmarshal(item, &fields, jsonutils.External); err != nil {
			return nil, fmt.Errorf("parsing commonmeta item %d: %w", i, err)
		}
		for _, name := range []string{"titles", "descriptions", "date", "contentHTML", "fundingReferences"} {
			if _, ok := fields[name]; ok {
				return nil, fmt.Errorf("item %d has field %q: %w", i, name, ErrLegacySchema)
			}
		}
		// only works have both an id and a type
		if fields["id"] == nil || fields["type"] == nil {
			continue
		}
		var work Data
		if err := json.Unmarshal(item, &work, json.RejectUnknownMembers(true)); err != nil {
			return nil, fmt.Errorf("parsing commonmeta item %d: %w", i, err)
		}
		data = append(data, work)
	}
	return data, nil
}

// Read reads commonmeta metadata.
func Read(content Data) (Data, error) {
	data := content
	return data, nil
}

// ReadAll reads commonmeta metadata in slice format.
func ReadAll(content []Data) ([]Data, error) {
	data := content
	return data, nil
}

// Pages returns the first and last page of a work as a string.
func (c Container) Pages() string {
	if c.FirstPage == "" {
		return c.LastPage
	}
	if c.LastPage == "" {
		return c.FirstPage
	}
	return c.FirstPage + "-" + c.LastPage
}
