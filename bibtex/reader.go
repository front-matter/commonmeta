package bibtex

var CMToBibMappings = map[string]string{
	"Preprint":           "article",
	"Book":               "book",
	"BookChapter":        "inbook",
	"Dissertation":       "phdthesis",
	"JournalArticle":     "article",
	"Manuscript":         "unpublished",
	"Other":              "misc",
	"Proceedings":        "proceedings",
	"ProceedingsArticle": "inproceedings",
	"Report":             "techreport",
}
