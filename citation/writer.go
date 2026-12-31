// Package citation writes commonmeta metadata as formatted citations, using
// Citation Style Language (CSL) styles.
package citation

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/front-matter/citeproc"
	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/csl"
	"github.com/front-matter/commonmeta/dateutils"
)

// DefaultStyle is the CSL style used if none is given.
const DefaultStyle = "apa"

// ErrUnknownStyle is returned for styles that are neither built in nor a file.
var ErrUnknownStyle = errors.New("unknown citation style")

// Options are the options for formatting citations.
type Options struct {
	// Style is the name of a built-in CSL style, see Styles, or the path of a
	// .csl file. The default is DefaultStyle.
	Style string
	// Locale is a BCP 47 language tag. The built-in locales are en-US, de-DE and
	// es-ES, others use the terms of en-US. The default is the locale of the
	// style, or en-US.
	Locale string
}

// item is a CSL item with the variables that styles use, but the CSL writer
// doesn't provide.
type item struct {
	csl.CSL
	ID              string       `json:"id"`
	Accessed        *date        `json:"accessed,omitempty"`
	Issued          *date        `json:"issued,omitempty"`
	Submit          *date        `json:"submitted,omitempty"`
	Editor          []csl.Author `json:"editor,omitempty"`
	Edition         string       `json:"edition,omitempty"`
	Number          string       `json:"number,omitempty"`
	CollectionTitle string       `json:"collection-title,omitempty"`
	ISBN            string       `json:"ISBN,omitempty"`
}

type date struct {
	DateParts []dateutils.DateSlice `json:"date-parts"`
}

// Styles returns the names of the built-in styles.
func Styles() ([]string, error) {
	files, err := fs.Glob(citeproc.Styles(), "*.csl")
	if err != nil {
		return nil, fmt.Errorf("listing citation styles: %w", err)
	}
	for i, v := range files {
		files[i] = strings.TrimSuffix(v, ".csl")
	}
	return files, nil
}

// Write writes the metadata of a work as formatted citation in HTML.
func Write(data commonmeta.Data, opts Options) ([]byte, error) {
	return WriteAll([]commonmeta.Data{data}, opts)
}

// WriteAll writes the metadata of works as formatted citations in HTML, one per
// line, in the order of the bibliography of the style.
func WriteAll(list []commonmeta.Data, opts Options) ([]byte, error) {
	style, err := loadStyle(opts.Style)
	if err != nil {
		return nil, err
	}
	items := make([]item, len(list))
	for i, data := range list {
		items[i], err = convert(data)
		if err != nil {
			return nil, err
		}
		// works in the list may have the same ID, or none
		items[i].ID = strconv.Itoa(i + 1)
	}
	b, err := json.Marshal(items)
	if err != nil {
		return nil, fmt.Errorf("writing citation: %w", err)
	}
	parsed, err := citeproc.ParseItems(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("writing citation: %w", err)
	}
	processor, err := citeproc.NewProcessor(style, parsed, citeproc.Options{
		Locale:   opts.Locale,
		LinkURLs: true,
	})
	if err != nil {
		return nil, fmt.Errorf("writing citation: %w", err)
	}
	if err := processor.Nocite("*"); err != nil {
		return nil, fmt.Errorf("writing citation: %w", err)
	}
	var lines []string
	for _, entry := range processor.Bibliography().Entries {
		// one line per citation, also for styles with display blocks
		line := strings.Join(strings.Fields(entry.Format(citeproc.HTML)), " ")
		lines = append(lines, line)
	}
	return []byte(strings.Join(lines, "\n")), nil
}

// loadStyle loads a built-in style by name, or a style from a .csl file.
func loadStyle(name string) (*citeproc.Style, error) {
	if name == "" {
		name = DefaultStyle
	}
	if style, err := citeproc.LoadStyle(citeproc.Styles(), name); err == nil {
		return style, nil
	} else if !errors.Is(err, citeproc.ErrUnknownStyle) && !errors.Is(err, fs.ErrInvalid) {
		return nil, fmt.Errorf("loading citation style: %w", err)
	}
	if !strings.HasSuffix(name, ".csl") {
		names, err := Styles()
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w %q: use the path of a .csl file, or one of %s", ErrUnknownStyle, name, strings.Join(names, ", "))
	}
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("reading citation style: %w", err)
	}
	style, err := citeproc.ParseStyle(b)
	if err != nil {
		return nil, fmt.Errorf("parsing citation style %s: %w", name, err)
	}
	return style, nil
}

// convert converts the metadata of a work to a CSL item.
func convert(data commonmeta.Data) (item, error) {
	c, err := csl.Convert(data)
	if err != nil {
		return item{}, fmt.Errorf("converting %s to CSL: %w", data.ID, err)
	}
	it := item{CSL: c, Edition: data.Edition}
	it.Number = data.Number

	// types that the CSL writer handles differently
	switch data.Type {
	case "ProceedingsArticle":
		it.Type = "paper-conference"
	case "Software":
		it.Type = "software"
	}

	// text is escaped by citeproc
	it.Title = html.UnescapeString(c.Title)
	it.ContainerTitle = html.UnescapeString(c.ContainerTitle)
	switch data.Container.Type {
	case "BookSeries":
		it.CollectionTitle, it.ContainerTitle = it.ContainerTitle, ""
	case "Repository", "DataRepository":
		// the repository is the publisher, the work isn't part of it
		it.ContainerTitle = ""
	}
	it.Publisher = html.UnescapeString(c.Publisher)
	it.ISSN = data.Container.Identifier("ISSN")
	it.ISBN = data.Container.Identifier("ISBN")
	// not used in citations
	it.Abstract, it.Keyword = "", ""

	for _, v := range data.Contributors {
		if !slices.Contains(v.Roles, "Editor") {
			continue
		}
		if v.FamilyName() != "" {
			it.Editor = append(it.Editor, csl.Author{Given: v.GivenName(), Family: v.FamilyName()})
		} else if v.Name() != "" {
			it.Editor = append(it.Editor, csl.Author{Literal: v.Name()})
		}
	}

	published := data.DatePublished
	if published == "" {
		published = data.Dates.Created
	}
	it.Issued = newDate(published)
	it.Accessed = newDate(data.Dates.Accessed)
	it.Submit = newDate(data.Dates.Submitted)
	return it, nil
}

// newDate returns a CSL date, or nil if there is none.
func newDate(value string) *date {
	if value == "" {
		return nil
	}
	return &date{DateParts: dateutils.GetDateParts(value)}
}
