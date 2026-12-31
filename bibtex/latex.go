package bibtex

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// accents are the combining characters for the LaTeX commands for accents.
var accents = map[string]rune{
	"`": '\u0300', "'": '\u0301', "^": '\u0302', "~": '\u0303', "=": '\u0304',
	"u": '\u0306', ".": '\u0307', `"`: '\u0308', "r": '\u030A', "H": '\u030B',
	"v": '\u030C', "d": '\u0323', "c": '\u0327', "k": '\u0328', "b": '\u0331',
}

// symbols are the characters for LaTeX commands without argument.
var symbols = map[string]string{
	"&": "&", "%": "%", "$": "$", "#": "#", "_": "_", "{": "{", "}": "}",
	" ": " ", `\`: " ", "-": "", "/": "", ",": " ", ";": " ", ":": " ", "!": "",
	"aa": "å", "AA": "Å", "ae": "æ", "AE": "Æ", "oe": "œ", "OE": "Œ", "o": "ø", "O": "Ø",
	"l": "ł", "L": "Ł", "ss": "ß", "i": "ı", "j": "ȷ", "dh": "ð", "DH": "Ð", "th": "þ", "TH": "Þ",
	"textbackslash": `\`, "textbraceleft": "{", "textbraceright": "}",
	"textasciitilde": "~", "textasciicircum": "^", "textless": "&lt;", "textgreater": "&gt;",
	"textendash": "–", "textemdash": "—", "textquoteright": "’", "textquoteleft": "‘",
	"textquotedblleft": "“", "textquotedblright": "”", "textregistered": "®",
	"texttrademark": "™", "copyright": "©", "textcopyright": "©", "textdegree": "°",
	"dots": "…", "ldots": "…", "textellipsis": "…", "S": "§", "P": "¶", "pounds": "£",
	"newline": " ", "par": " ", "quad": " ", "qquad": " ",
	"LaTeX": "LaTeX", "TeX": "TeX", "BibTeX": "BibTeX",
}

// tags are the HTML elements for LaTeX commands, see commands for the reverse.
var tags = map[string]string{
	"emph": "i", "textit": "i", "textsl": "i", "textbf": "b", "texttt": "code",
	"textsubscript": "sub", "textsuperscript": "sup",
}

// ligatures are the characters that LaTeX uses for a sequence of characters.
var ligatures = []struct{ from, to string }{
	{"---", "—"}, {"--", "–"}, {"``", "“"}, {"''", "”"}, {"~", " "},
}

// plain converts LaTeX to text with HTML elements. Formulas are kept as they are,
// and commands that are not known are dropped, but not their arguments.
func plain(s string) string {
	d := decoder{input: s}
	d.group(false)
	return strings.Join(strings.Fields(norm.NFC.String(d.out.String())), " ")
}

// literal returns a DOI or URL, where most characters have no special meaning.
func literal(s string) string {
	s = strings.TrimSpace(s)
	if v, ok := strings.CutPrefix(s, `\url`); ok {
		s = v
	}
	return strings.TrimSpace(literals.Replace(s))
}

var literals = strings.NewReplacer("{", "", "}", "", `\_`, "_", `\%`, "%", `\&`, "&", `\#`, "#", `\~`, "~", `\textasciitilde`, "~")

type decoder struct {
	input string
	pos   int
	out   strings.Builder
}

// group converts the input up to the end, or up to the closing brace.
func (d *decoder) group(braces bool) {
	for d.pos < len(d.input) {
		rest := d.input[d.pos:]
		switch c := rest[0]; c {
		case '}':
			d.pos++
			if braces {
				return
			}
		case '{':
			d.pos++
			d.group(true)
		case '\\':
			d.pos++
			d.command()
		case '$':
			// a formula up to the next dollar sign that is not escaped
			end := 1
			for end < len(rest) && (rest[end] != '$' || rest[end-1] == '\\') {
				end++
			}
			if end == len(rest) {
				end = 0 // only a dollar sign
			}
			d.out.WriteString(rest[:end+1])
			d.pos += end + 1
		default:
			if !d.ligature(rest) {
				d.out.WriteByte(c)
				d.pos++
			}
		}
	}
}

func (d *decoder) ligature(rest string) bool {
	for _, l := range ligatures {
		if strings.HasPrefix(rest, l.from) {
			d.out.WriteString(l.to)
			d.pos += len(l.from)
			return true
		}
	}
	return false
}

// command converts a command, after the backslash.
func (d *decoder) command() {
	if d.pos >= len(d.input) {
		return
	}
	start := d.pos
	for d.pos < len(d.input) && isLetter(d.input[d.pos]) {
		d.pos++
	}
	if d.pos == start {
		_, size := utf8.DecodeRuneInString(d.input[start:])
		d.pos += size // a single other character
	}
	name := d.input[start:d.pos]
	// the space after a command with letters only ends its name
	if isLetter(name[0]) {
		for d.pos < len(d.input) && unicode.IsSpace(rune(d.input[d.pos])) {
			d.pos++
		}
	}
	if accent, ok := accents[name]; ok {
		d.accent(accent)
		return
	}
	if tag, ok := tags[name]; ok {
		if text := d.argument(); strings.TrimSpace(text) != "" {
			d.out.WriteString("<" + tag + ">" + text + "</" + tag + ">")
		}
		return
	}
	d.out.WriteString(symbols[name])
}

// accent adds an accent to the first letter of the argument.
func (d *decoder) accent(accent rune) {
	text := d.argument()
	r, size := utf8.DecodeRuneInString(text)
	if size == 0 {
		return
	}
	// accents replace the dot of these letters
	switch r {
	case 'ı':
		r = 'i'
	case 'ȷ':
		r = 'j'
	}
	d.out.WriteRune(r)
	d.out.WriteRune(accent)
	d.out.WriteString(text[size:])
}

// argument converts the group, command or character that follows.
func (d *decoder) argument() string {
	for d.pos < len(d.input) && d.input[d.pos] == ' ' {
		d.pos++
	}
	if d.pos >= len(d.input) {
		return ""
	}
	sub := decoder{input: d.input, pos: d.pos + 1}
	switch d.input[d.pos] {
	case '{':
		sub.group(true)
	case '\\':
		sub.command()
	case '}':
		return "" // the end of the group around the command
	default:
		_, size := utf8.DecodeRuneInString(d.input[d.pos:])
		sub.pos = d.pos + size
		sub.out.WriteString(d.input[d.pos:sub.pos])
	}
	d.pos = sub.pos
	return sub.out.String()
}

func isLetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
