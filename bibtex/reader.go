package bibtex

// CMToBibMappings maps Commonmeta types to BibTeX entry types. Other types are
// misc.
var CMToBibMappings = map[string]string{
	"Preprint":           "article",
	"BlogPost":           "article",
	"Book":               "book",
	"BookChapter":        "inbook",
	"Dissertation":       "phdthesis",
	"Erratum":            "article",
	"JournalArticle":     "article",
	"Manuscript":         "unpublished",
	"Other":              "misc",
	"Proceedings":        "proceedings",
	"ProceedingsArticle": "inproceedings",
	"Report":             "techreport",
	"Retraction":         "article",
}
