package parser

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/xandaworm/ip.md/internal/model"
)

// Parse reads one device file. A device file starts with a frontmatter
// block between two "---" lines (see docs/spec.md). Files without
// frontmatter are not devices: Parse returns ok=false and no error.
func Parse(r io.Reader) (dev *model.Device, ok bool, err error) {
	sc := bufio.NewScanner(r)
	if !sc.Scan() {
		return nil, false, sc.Err()
	}
	if strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\ufeff")) != "---" {
		return nil, false, nil
	}

	dev = &model.Device{}
	line := 1
	listKey := "" // key whose "- item" lines are being collected
	closed := false

	for sc.Scan() {
		line++
		t := strings.TrimSpace(sc.Text())
		if t == "---" {
			closed = true
			break
		}
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}

		if t == "-" || strings.HasPrefix(t, "- ") {
			if listKey == "" {
				return nil, false, fmt.Errorf("line %d: list item without a key above it", line)
			}
			if isScalar(listKey) {
				return nil, false, fmt.Errorf("line %d: %s takes one value, not a list", line, listKey)
			}
			if item := unquote(strings.TrimSpace(t[1:])); item != "" {
				setList(dev, listKey, []string{item})
			}
			continue
		}

		key, val, found := strings.Cut(t, ":")
		if !found {
			return nil, false, fmt.Errorf("line %d: expected \"key: value\", got %q", line, t)
		}
		key = strings.ToLower(strings.TrimSpace(key))
		val = strings.TrimSpace(val)
		listKey = ""
		if val == "" {
			listKey = key // a "- item" list may follow
			continue
		}

		vals := parseValue(val)
		if isScalar(key) {
			if len(vals) != 1 {
				return nil, false, fmt.Errorf("line %d: %s takes one value", line, key)
			}
			setScalar(dev, key, vals[0])
		} else {
			setList(dev, key, vals)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, false, err
	}
	if !closed {
		return nil, false, fmt.Errorf("frontmatter is missing its closing \"---\" line")
	}
	return dev, true, nil
}

func isScalar(key string) bool {
	return key == "name" || key == "type" || key == "ip"
}

func setScalar(d *model.Device, key, val string) {
	switch key {
	case "name":
		d.Name = val
	case "type":
		d.Type = val
	case "ip":
		d.IP = val
	}
}

// setList appends to a list field. Unknown keys are ignored so files can
// carry extra fields that later versions may use.
func setList(d *model.Device, key string, vals []string) {
	switch key {
	case "connects_to":
		d.ConnectsTo = append(d.ConnectsTo, vals...)
	case "services":
		d.Services = append(d.Services, vals...)
	}
}

// parseValue handles a plain value or an inline list like [a, b].
func parseValue(val string) []string {
	if strings.HasPrefix(val, "[") && strings.HasSuffix(val, "]") {
		var out []string
		for _, part := range strings.Split(val[1:len(val)-1], ",") {
			if p := unquote(strings.TrimSpace(part)); p != "" {
				out = append(out, p)
			}
		}
		return out
	}
	return []string{unquote(val)}
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}
