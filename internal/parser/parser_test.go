package parser

import (
	"reflect"
	"strings"
	"testing"
)

const device = `# Proxmox 01

- **type:** server
- Rack: 10
- to_port: x

Some intro text.

## Interfaces
| name | network | ip |
| --- | :---: | --- |
| eno1 | servers | 10.0.20.11 |
| ipmi | mgmt | |

## Links
- [[switch]]
- router

## Services
| port | name | app | extra col |
| --- | --- | --- | --- |
| 8006 | proxmox-ui | https | kept |
| | a\|b | | |

### Small heading
| not | data |
| --- | --- |
| x | y |

## Notes
- notes are not properties
` + "```" + `
## Links
- [[ignored-in-fence]]
` + "```" + `
`

func TestParse(t *testing.T) {
	d, err := Parse(strings.NewReader(device))
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "Proxmox 01" {
		t.Errorf("Name = %q", d.Name)
	}
	wantProps := []Prop{{"type", "server", 3}, {"rack", "10", 4}, {"to port", "x", 5}}
	if !reflect.DeepEqual(d.Props, wantProps) {
		t.Errorf("Props = %+v", d.Props)
	}

	ifc := d.Sections["interfaces"]
	if ifc == nil || len(ifc.Rows) != 2 {
		t.Fatalf("interfaces = %+v", ifc)
	}
	if got := ifc.Rows[1].Cells; !reflect.DeepEqual(got, map[string]string{"name": "ipmi", "network": "mgmt"}) {
		t.Errorf("empty cell should be left out: %v", got)
	}

	links := d.Sections["links"]
	if links == nil || len(links.List) != 2 || Ref(links.List[0].Text) != "switch" {
		t.Errorf("links = %+v (fenced block must be ignored)", links)
	}

	svc := d.Sections["services"]
	if svc == nil || len(svc.Rows) != 2 {
		t.Fatalf("services = %+v (H3 table must not be added)", svc)
	}
	if svc.Rows[0].Cells["extra col"] != "kept" || svc.Rows[0].Cells["port"] != "8006" {
		t.Errorf("columns in any order, unknown kept: %v", svc.Rows[0].Cells)
	}
	if svc.Rows[1].Cells["name"] != "a|b" {
		t.Errorf("escaped pipe: %q", svc.Rows[1].Cells["name"])
	}
	if _, ok := d.Sections["notes"]; ok {
		t.Error("## Notes is not a data section")
	}
}

func TestParseNoH1(t *testing.T) {
	d, err := Parse(strings.NewReader("- type: vm\n- ip: 10.0.0.5\n"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "" || len(d.Props) != 2 {
		t.Errorf("got %+v", d)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"bad property":   "# X\n\n- just words\n",
		"twice":          "# X\n\n## Links\n- a\n\n## Links\n- b\n",
		"too many cells": "# X\n\n## Links\n| to |\n| --- |\n| a | b |\n",
		"orphan row":     "# X\n\n## Links\n| to |\n| --- |\n| a |\n\n| [[b]] |\n",
		"no separator":   "# X\n\n## Links\n| to |\n| a |\n",
	}
	for name, src := range cases {
		if _, err := Parse(strings.NewReader(src)); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestHelpers(t *testing.T) {
	if Ref("[[switch|Core]]") != "switch" || Ref(" nas ") != "nas" {
		t.Error("Ref")
	}
	if !reflect.DeepEqual(List("80, 443,,"), []string{"80", "443"}) {
		t.Error("List")
	}
	if NormKey(" Depends_On ") != "depends on" {
		t.Error("NormKey")
	}
}
