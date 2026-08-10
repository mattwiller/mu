//go:build ucumgen

// The embedded XML and its decoder are generator-only: shipped builds load the generated tables (tables_gen.go)
// instead. Build with -tags ucumgen.
package mu

import (
	"bytes"
	_ "embed"
	"strconv"
	"strings"
	"unicode/utf8"
)

//go:embed ucum-essence.xml
var ucumEssenceXML []byte

type xmlFunction struct {
	Name  string
	Value string
	Unit  string
}

type xmlValue struct {
	Value    string
	Unit     string
	Function *xmlFunction
}

// xmlMeta is the display metadata every prefix, base unit and unit carries as child elements. A unit may declare
// several <name> elements (e.g. gon/grade).
type xmlMeta struct {
	Names       []string
	PrintSymbol string
	Property    string
}

type xmlPrefix struct {
	Code   string
	CodeCI string
	Meta   xmlMeta
	Value  xmlValue
}

type xmlBaseUnit struct {
	Code   string
	CodeCI string
	Dim    string
	Meta   xmlMeta
}

type xmlUnit struct {
	Code      string
	CodeCI    string
	Metric    string
	Special   string
	Arbitrary string
	Class     string
	Meta      xmlMeta
	Value     xmlValue
}

// decodeTables extracts the release attributes and the prefix, base-unit and unit elements from the embedded XML, using
// a byte-level tag/attribute scan instead of a reflection-driven unmarshal to keep init well under 1 ms. Malformed data
// panics at build time.
func decodeTables() (rel xmlRelease, prefixes []xmlPrefix, bases []xmlBaseUnit, units []xmlUnit) {
	s := ucumEssenceXML
	var curP *xmlPrefix
	var curB *xmlBaseUnit
	var curU *xmlUnit
	// meta returns the metadata block of whichever element is currently open,
	// or nil outside one.
	meta := func() *xmlMeta {
		switch {
		case curP != nil:
			return &curP.Meta
		case curB != nil:
			return &curB.Meta
		case curU != nil:
			return &curU.Meta
		}
		return nil
	}
	flush := func() {
		if curP != nil {
			prefixes = append(prefixes, *curP)
			curP = nil
		}
		if curB != nil {
			bases = append(bases, *curB)
			curB = nil
		}
		if curU != nil {
			units = append(units, *curU)
			curU = nil
		}
	}
	i := 0
	for i < len(s) {
		j := bytes.IndexByte(s[i:], '<')
		if j < 0 {
			break
		}
		i += j
		var tag []byte
		switch {
		case bytes.HasPrefix(s[i:], []byte("<root ")):
			tag = scanTag(s, i)
			rel = xmlRelease{Version: attrVal(tag, `version`), Revision: attrVal(tag, `revision-date`)}
		case bytes.HasPrefix(s[i:], []byte("<prefix ")):
			tag = scanTag(s, i)
			flush()
			curP = &xmlPrefix{Code: attrVal(tag, `Code`), CodeCI: attrVal(tag, `CODE`)}
		case bytes.HasPrefix(s[i:], []byte("<base-unit ")):
			tag = scanTag(s, i)
			flush()
			curB = &xmlBaseUnit{Code: attrVal(tag, `Code`), CodeCI: attrVal(tag, `CODE`), Dim: attrVal(tag, `dim`)}
		case bytes.HasPrefix(s[i:], []byte("<unit ")):
			tag = scanTag(s, i)
			flush()
			curU = &xmlUnit{
				Code:      attrVal(tag, `Code`),
				CodeCI:    attrVal(tag, `CODE`),
				Metric:    attrVal(tag, `isMetric`),
				Special:   attrVal(tag, `isSpecial`),
				Arbitrary: attrVal(tag, `isArbitrary`),
				Class:     attrVal(tag, `class`),
			}
		case bytes.HasPrefix(s[i:], []byte("<name>")):
			text, next := elemText(s, i, "name")
			if m := meta(); m != nil {
				m.Names = append(m.Names, text)
			}
			i = next
			continue
		case bytes.HasPrefix(s[i:], []byte("<printSymbol>")):
			text, next := elemText(s, i, "printSymbol")
			if m := meta(); m != nil {
				m.PrintSymbol = text
			}
			i = next
			continue
		case bytes.HasPrefix(s[i:], []byte("<property>")):
			text, next := elemText(s, i, "property")
			if m := meta(); m != nil {
				m.Property = text
			}
			i = next
			continue
		case bytes.HasPrefix(s[i:], []byte("<value ")):
			tag = scanTag(s, i)
			switch {
			case curP != nil:
				curP.Value.Value = attrVal(tag, `value`)
				curP.Value.Unit = attrVal(tag, `Unit`)
			case curU != nil:
				curU.Value.Value = attrVal(tag, `value`)
				curU.Value.Unit = attrVal(tag, `Unit`)
			}
		case bytes.HasPrefix(s[i:], []byte("<function ")):
			tag = scanTag(s, i)
			if curU != nil {
				curU.Value.Function = &xmlFunction{
					Name:  attrVal(tag, `name`),
					Value: attrVal(tag, `value`),
					Unit:  attrVal(tag, `Unit`),
				}
			}
		default:
			i++
			continue
		}
		i += len(tag)
	}
	flush()
	if len(prefixes) == 0 || len(bases) == 0 || len(units) == 0 {
		panic("decoding ucum-essence.xml: got " + strconv.Itoa(len(prefixes)) + " prefixes, " +
			strconv.Itoa(len(bases)) + " base units, " + strconv.Itoa(len(units)) + " units")
	}
	if rel.Version == "" || rel.Revision == "" {
		panic("mu: ucum-essence.xml: missing version or revision-date on <root>")
	}
	return rel, prefixes, bases, units
}

// scanTag returns the bytes of the tag starting at s[i] (which must be '<') up to and including the closing '>',
// respecting quoted attribute values.
func scanTag(s []byte, i int) []byte {
	for j := i + 1; j < len(s); j++ {
		switch s[j] {
		case '"':
			k := bytes.IndexByte(s[j+1:], '"')
			if k < 0 {
				panic("mu: ucum-essence.xml: unterminated attribute value")
			}
			j += k + 1
		case '>':
			return s[i : j+1]
		}
	}
	panic("mu: ucum-essence.xml: unterminated tag")
}

// elemText returns the text content of the element whose open tag starts at s[i], together with the offset just past
// its closing tag. Nested presentation markup (<sup>, <sub>, <i>, <r>) is dropped and character references are decoded,
// so <i>&#949;<sub><r>0</r></sub></i> yields "ε0".
func elemText(s []byte, i int, name string) (string, int) {
	open := scanTag(s, i)
	end := []byte("</" + name + ">")
	var b strings.Builder
	for j := i + len(open); j < len(s); {
		if s[j] != '<' {
			b.WriteByte(s[j])
			j++
			continue
		}
		if bytes.HasPrefix(s[j:], end) {
			return normalizeText(b.String()), j + len(end)
		}
		j += len(scanTag(s, j))
	}
	panic("mu: ucum-essence.xml: unterminated <" + name + ">")
}

// normalizeText decodes character references and removes the XML's layout whitespace. A whitespace run containing a
// newline is pure indentation between markup — dropping it rather than collapsing it is what keeps
// "ε<sub><r>0</r></sub>" as "ε0" and not "ε 0". Runs within a line are meaningful (e.g. the print symbol "arb. U") and
// collapse to one space.
func normalizeText(s string) string {
	s = decodeRefs(s)
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if !isSpace(s[i]) {
			b.WriteByte(s[i])
			i++
			continue
		}
		nl := false
		j := i
		for j < len(s) && isSpace(s[j]) {
			nl = nl || s[j] == '\n'
			j++
		}
		if !nl {
			b.WriteByte(' ')
		}
		i = j
	}
	return strings.TrimSpace(b.String())
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// decodeRefs expands XML character references. The embedded file is ASCII, so numeric references are the only source of
// non-ASCII text; the five predefined names are handled for completeness.
func decodeRefs(s string) string {
	if !strings.ContainsRune(s, '&') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] != '&' {
			b.WriteByte(s[i])
			i++
			continue
		}
		j := strings.IndexByte(s[i:], ';')
		if j < 0 {
			panic("mu: ucum-essence.xml: unterminated entity in " + strconv.Quote(s))
		}
		ref := s[i+1 : i+j]
		switch {
		case strings.HasPrefix(ref, "#x"), strings.HasPrefix(ref, "#X"):
			b.WriteRune(mustRune(ref[2:], 16, s))
		case strings.HasPrefix(ref, "#"):
			b.WriteRune(mustRune(ref[1:], 10, s))
		case ref == "amp":
			b.WriteByte('&')
		case ref == "lt":
			b.WriteByte('<')
		case ref == "gt":
			b.WriteByte('>')
		case ref == "quot":
			b.WriteByte('"')
		case ref == "apos":
			b.WriteByte('\'')
		default:
			panic("mu: ucum-essence.xml: unknown entity &" + ref + ";")
		}
		i += j + 1
	}
	return b.String()
}

func mustRune(digits string, base int, in string) rune {
	n, err := strconv.ParseUint(digits, base, 32)
	if err != nil || !utf8.ValidRune(rune(n)) {
		panic("mu: ucum-essence.xml: bad character reference in " + strconv.Quote(in))
	}
	return rune(n)
}

// attrVal extracts the value of attribute name from a tag, or "" if absent.
func attrVal(tag []byte, name string) string {
	i := bytes.Index(tag, []byte(` `+name+`="`))
	if i < 0 {
		return ""
	}
	rest := tag[i+len(name)+3:]
	j := bytes.IndexByte(rest, '"')
	if j < 0 {
		panic("mu: ucum-essence.xml: malformed attribute " + strconv.Quote(name))
	}
	return string(rest[:j])
}
