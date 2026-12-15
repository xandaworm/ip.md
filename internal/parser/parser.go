package parser

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// Doc is the structure of one .md file, before any meaning is attached:
// the H1 name, the property list under it, and the known H2 sections.
// See docs/spec.md, "How a file is read".
type Doc struct {
	Name     string              // first "# H1", "" if none
	Props    []Prop              // first bullet list before any H2
	Sections map[string]*Section // known H2 sections, by lower-case name
}

// Prop is one "- key: value" line. Key is normalized (see NormKey).
type Prop struct {
	Key, Value string
	Line       int
}

// Section is a known H2 section holding a table or a list.
type Section struct {
	Name string
	Line int
	Rows []Row      // table rows, if the section holds a table
	List []ListItem // list items, if it holds a list
}

// Row is one table row: cells by normalized column name. Empty cells are
// left out, since the spec says they mean "not set".
type Row struct {
	Cells map[string]string
	Line  int
}

// ListItem is one "- item" line in a section.
type ListItem struct {
	Text string
	Line int
}

// DataSections are the H2 headings that hold data. Any other heading is notes.
var DataSections = map[string]bool{
	"interfaces": true, "links": true, "services": true, "rules": true, "networks": true,
}

// Error is a problem at a line of a file. The caller adds the file's path.
type Error struct {
	Line int
	Msg  string
}

func (e *Error) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

func errorf(line int, format string, args ...any) error {
	return &Error{Line: line, Msg: fmt.Sprintf(format, args...)}
}

// Parse reads one Markdown file.
func Parse(r io.Reader) (*Doc, error) {
	doc := &Doc{Sections: map[string]*Section{}}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)

	var (
		line      int
		inFence   bool
		sawH2     bool
		propsDone bool     // the property list has been read (or can't come any more)
		inProps   bool     // currently inside the property list
		sec       *Section // current data section, nil in notes
		header    []string // current table's columns
		tableLine int      // line of the current table's header
		needSep   bool     // header read, "| --- |" row expected next
	)

	// A table header must be followed by its separator row. Without one,
	// it isn't a table (often a row cut off from its table by a blank line).
	checkSep := func() error {
		if needSep {
			return errorf(tableLine, "table row has no \"| --- |\" line under it; if it belongs to the table above, remove the blank line before it")
		}
		return nil
	}

	for sc.Scan() {
		line++
		raw := strings.TrimRight(sc.Text(), " \t")
		if line == 1 {
			raw = strings.TrimPrefix(raw, "\ufeff")
		}
		t := strings.TrimSpace(raw)

		// Code fences are always notes.
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inFence = !inFence
			inProps = false
			continue
		}
		if inFence {
			continue
		}

		if level, text, ok := heading(t); ok {
			if err := checkSep(); err != nil {
				return nil, err
			}
			needSep = false
			inProps = false
			header = nil
			sec = nil
			if level == 1 && doc.Name == "" && !sawH2 {
				doc.Name = text
				continue
			}
			if level <= 2 {
				propsDone = true
			}
			if level == 2 {
				sawH2 = true
				name := strings.ToLower(text)
				if DataSections[name] {
					if doc.Sections[name] != nil {
						return nil, errorf(line, "section \"## %s\" appears twice", text)
					}
					sec = &Section{Name: name, Line: line}
					doc.Sections[name] = sec
				}
			}
			continue
		}

		bullet, isBullet := bulletText(t)

		// Properties: the first bullet list before any H2.
		if !propsDone && sec == nil {
			if isBullet {
				inProps = true
				key, val, ok := splitProp(bullet)
				if !ok {
					return nil, errorf(line, "property should be \"- key: value\", got %q", t)
				}
				doc.Props = append(doc.Props, Prop{Key: key, Value: val, Line: line})
				continue
			}
			if inProps && t != "" {
				propsDone = true // the list ended; the rest is notes
				inProps = false
			}
			continue
		}

		if sec == nil {
			continue // notes
		}

		switch {
		case strings.HasPrefix(t, "|"):
			cells := splitRow(t)
			if header == nil {
				header = make([]string, len(cells))
				for i, c := range cells {
					header[i] = NormKey(c)
				}
				tableLine = line
				needSep = true
				continue
			}
			if needSep {
				if !isSeparator(cells) {
					return nil, checkSep()
				}
				needSep = false
				continue
			}
			if len(cells) > len(header) {
				return nil, errorf(line, "row has %d cells but the table header (line %d) has %d columns", len(cells), tableLine, len(header))
			}
			row := Row{Cells: map[string]string{}, Line: line}
			for i, c := range cells {
				if c != "" {
					row.Cells[header[i]] = c
				}
			}
			if len(row.Cells) > 0 {
				sec.Rows = append(sec.Rows, row)
			}
		case isBullet:
			if err := checkSep(); err != nil {
				return nil, err
			}
			header = nil
			if bullet != "" {
				sec.List = append(sec.List, ListItem{Text: bullet, Line: line})
			}
		default:
			if err := checkSep(); err != nil {
				return nil, err
			}
			header = nil // blank line or text ends a table; text is notes
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if err := checkSep(); err != nil {
		return nil, err
	}
	return doc, nil
}

// Prop returns the value of a property and whether it was set.
func (d *Doc) Prop(key string) (string, bool) {
	for _, p := range d.Props {
		if p.Key == key {
			return p.Value, true
		}
	}
	return "", false
}

var headingRe = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)

func heading(t string) (level int, text string, ok bool) {
	m := headingRe.FindStringSubmatch(t)
	if m == nil {
		return 0, "", false
	}
	return len(m[1]), strings.TrimSpace(m[2]), true
}

func bulletText(t string) (string, bool) {
	for _, p := range []string{"- ", "* ", "+ "} {
		if strings.HasPrefix(t, p) {
			return strings.TrimSpace(t[len(p):]), true
		}
	}
	if t == "-" || t == "*" || t == "+" {
		return "", true
	}
	return "", false
}

// splitProp splits "key: value", allowing bold keys like "**type:** server"
// or "**type**: server".
func splitProp(s string) (key, val string, ok bool) {
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	k, v, found := strings.Cut(s, ":")
	if !found || strings.TrimSpace(k) == "" {
		return "", "", false
	}
	return NormKey(k), strings.TrimSpace(v), true
}

// NormKey lower-cases a key or column name and treats "_", "-" and runs of
// spaces as one space, so "To_Port", "to-port" and "to port" all match.
func NormKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer("_", " ", "-", " ").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

// splitRow splits "| a | b |" into cells. "\|" is a literal pipe.
func splitRow(t string) []string {
	const esc = "\x00"
	t = strings.ReplaceAll(t, `\|`, esc)
	t = strings.TrimPrefix(t, "|")
	t = strings.TrimSuffix(t, "|")
	parts := strings.Split(t, "|")
	for i, p := range parts {
		parts[i] = strings.TrimSpace(strings.ReplaceAll(p, esc, "|"))
	}
	return parts
}

var sepRe = regexp.MustCompile(`^:?-{1,}:?$`)

func isSeparator(cells []string) bool {
	for _, c := range cells {
		if !sepRe.MatchString(c) {
			return false
		}
	}
	return true
}

// Ref strips wikilink brackets and any alias: "[[switch|Core]]" -> "switch".
func Ref(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[[") && strings.HasSuffix(s, "]]") {
		s = s[2 : len(s)-2]
		if i := strings.Index(s, "|"); i >= 0 {
			s = s[:i]
		}
	}
	return strings.TrimSpace(s)
}

// List splits a comma-separated cell or property into trimmed values.
func List(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
