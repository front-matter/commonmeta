package bibtex

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// entry is a BibTeX entry. Type and field names are in lower case. Values are
// LaTeX, without the delimiters.
type entry struct {
	type_, key string
	fields     map[string]string
}

var errUnexpectedEnd = errors.New("unexpected end of input")

type parser struct {
	input  string
	pos    int
	macros map[string]string
}

// parse parses the entries in a BibTeX file. Text between entries is a comment.
func parse(input string) ([]entry, error) {
	p := &parser{input: strings.ToValidUTF8(input, "\uFFFD"), macros: map[string]string{
		"jan": "January", "feb": "February", "mar": "March", "apr": "April",
		"may": "May", "jun": "June", "jul": "July", "aug": "August",
		"sep": "September", "oct": "October", "nov": "November", "dec": "December",
	}}
	var entries []entry
	for {
		i := strings.IndexByte(p.input[p.pos:], '@')
		if i < 0 {
			return entries, nil
		}
		p.pos += i + 1
		start := p.pos
		e, err := p.entry()
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", 1+strings.Count(p.input[:start], "\n"), err)
		}
		if e != nil {
			entries = append(entries, *e)
		}
	}
}

// entry parses what follows the @ sign. It returns nil for everything that is
// not an entry.
func (p *parser) entry() (*entry, error) {
	type_ := strings.ToLower(p.name())
	p.space()
	if type_ == "" || type_ == "comment" || p.peek() != '{' && p.peek() != '(' {
		return nil, nil // an @ sign in a comment, e.g. in an email address
	}
	end := byte('}')
	if p.peek() == '(' {
		end = ')'
	}
	p.pos++
	e := &entry{type_: type_, fields: map[string]string{}}
	switch type_ {
	case "preamble":
		if _, err := p.value(); err != nil {
			return nil, err
		}
		p.space()
		return nil, p.expect(end)
	case "string":
		if err := p.fields(p.macros, end); err != nil {
			return nil, err
		}
		return nil, nil
	}
	i := strings.IndexAny(p.input[p.pos:], ",}")
	if i < 0 {
		return nil, errUnexpectedEnd
	}
	e.key = strings.TrimSpace(p.input[p.pos : p.pos+i])
	p.pos += i
	if p.peek() == ',' {
		p.pos++
	}
	return e, p.fields(e.fields, end)
}

// fields parses "name = value" pairs until the end of the entry. The first of
// repeated fields is used, as in BibTeX.
func (p *parser) fields(target map[string]string, end byte) error {
	for {
		p.space()
		if p.peek() == ',' {
			p.pos++
			continue
		}
		if p.peek() == end {
			p.pos++
			return nil
		}
		name := strings.ToLower(p.name())
		if name == "" {
			if p.pos >= len(p.input) {
				return errUnexpectedEnd
			}
			return fmt.Errorf("unexpected %q instead of a field name", p.input[p.pos])
		}
		p.space()
		if err := p.expect('='); err != nil {
			return fmt.Errorf("field %s: %w", name, err)
		}
		value, err := p.value()
		if err != nil {
			return fmt.Errorf("field %s: %w", name, err)
		}
		if _, ok := target[name]; !ok {
			target[name] = strings.TrimSpace(value)
		}
	}
}

// value parses strings, numbers and macros, which can be joined with #.
func (p *parser) value() (string, error) {
	var b strings.Builder
	for {
		p.space()
		switch p.peek() {
		case '{', '"':
			s, err := p.quoted()
			if err != nil {
				return "", err
			}
			b.WriteString(s)
		default:
			name := p.name()
			if name == "" {
				return "", errors.New("value expected")
			}
			if value, ok := p.macros[strings.ToLower(name)]; ok {
				name = value
			}
			b.WriteString(name) // a number, or an unknown macro
		}
		p.space()
		if p.peek() != '#' {
			return b.String(), nil
		}
		p.pos++
	}
}

// quoted parses a string in braces or quotes. Braces need to be balanced, and
// quotes within braces don't end the string.
func (p *parser) quoted() (string, error) {
	quote := p.peek() == '"'
	p.pos++
	start := p.pos
	depth := 0
	for ; p.pos < len(p.input); p.pos++ {
		switch c := p.input[p.pos]; {
		case c == '\\' && p.pos+1 < len(p.input) && !strings.ContainsRune("{}", rune(p.input[p.pos+1])):
			p.pos++ // e.g. \" in quotes. BibTeX also counts braces after a backslash
		case c == '{':
			depth++
		case c == '}' && depth > 0:
			depth--
		case c == '}' && !quote, c == '"' && quote && depth == 0:
			p.pos++
			return p.input[start : p.pos-1], nil
		}
	}
	return "", errUnexpectedEnd
}

// name parses a type, field or macro name, or a number.
func (p *parser) name() string {
	start := p.pos
	for p.pos < len(p.input) {
		r, size := utf8.DecodeRuneInString(p.input[p.pos:])
		if unicode.IsSpace(r) || strings.ContainsRune(`"#%'(),={}@\`, r) {
			break
		}
		p.pos += size
	}
	return p.input[start:p.pos]
}

func (p *parser) space() {
	for p.pos < len(p.input) && strings.IndexByte(" \t\r\n", p.input[p.pos]) >= 0 {
		p.pos++
	}
}

// peek returns the next byte, or 0 at the end.
func (p *parser) peek() byte {
	if p.pos < len(p.input) {
		return p.input[p.pos]
	}
	return 0
}

func (p *parser) expect(c byte) error {
	if p.pos >= len(p.input) {
		return errUnexpectedEnd
	}
	if p.peek() != c {
		return fmt.Errorf("unexpected %q instead of %q", p.peek(), c)
	}
	p.pos++
	return nil
}

// split splits LaTeX at separators outside of braces. The function returns the
// length of the separator at the start of a string, or 0.
func split(s string, separator func(string) int) []string {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
		default:
			if n := separator(s[i:]); depth == 0 && n > 0 {
				parts = append(parts, strings.TrimSpace(s[start:i]))
				i += n - 1
				start = i + 1
			}
		}
	}
	return append(parts, strings.TrimSpace(s[start:]))
}

func prefixLength(s string, prefix string) int {
	if strings.HasPrefix(s, prefix) {
		return len(prefix)
	}
	return 0
}

// splitNames splits a list of names at the word "and".
func splitNames(s string) []string {
	return split(" "+strings.Join(strings.Fields(s), " ")+" ", func(s string) int {
		if len(s) >= 5 && strings.EqualFold(s[:5], " and ") {
			return 4 // the space can also start the next separator
		}
		return 0
	})
}

// splitWords splits a name into words.
func splitWords(s string) []string {
	var words []string
	for _, w := range split(s, func(s string) int { return max(prefixLength(s, " "), prefixLength(s, "~")) }) {
		if w != "" {
			words = append(words, w)
		}
	}
	return words
}
