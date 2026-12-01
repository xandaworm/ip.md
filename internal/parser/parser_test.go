package parser

import (
	"reflect"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	src := `---
# comment
name: switch
type: switch
ip: "10.0.0.2"
connects_to: [nas, 'vm-server']
services:
  - ssh
  - snmp
extra: ignored
---
Notes go here.
`
	d, ok, err := Parse(strings.NewReader(src))
	if err != nil || !ok {
		t.Fatalf("Parse: ok=%v err=%v", ok, err)
	}
	if d.Name != "switch" || d.Type != "switch" || d.IP != "10.0.0.2" {
		t.Errorf("scalars = %q %q %q", d.Name, d.Type, d.IP)
	}
	if want := []string{"nas", "vm-server"}; !reflect.DeepEqual(d.ConnectsTo, want) {
		t.Errorf("ConnectsTo = %v, want %v", d.ConnectsTo, want)
	}
	if want := []string{"ssh", "snmp"}; !reflect.DeepEqual(d.Services, want) {
		t.Errorf("Services = %v, want %v", d.Services, want)
	}
}

func TestParseIPv6(t *testing.T) {
	d, _, err := Parse(strings.NewReader("---\nip: fe80::1\n---\n"))
	if err != nil || d.IP != "fe80::1" {
		t.Fatalf("IP = %q, err = %v", d.IP, err)
	}
}

func TestParseNoFrontmatter(t *testing.T) {
	d, ok, err := Parse(strings.NewReader("# Just a README\n"))
	if d != nil || ok || err != nil {
		t.Fatalf("got %v %v %v, want nil false nil", d, ok, err)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"unclosed":        "---\nname: a\n",
		"list for scalar": "---\nname: [a, b]\n---\n",
		"items scalar":    "---\nip:\n  - 1.1.1.1\n---\n",
		"orphan item":     "---\n- a\n---\n",
		"no colon":        "---\njust words\n---\n",
	}
	for name, src := range cases {
		if _, _, err := Parse(strings.NewReader(src)); err == nil {
			t.Errorf("%s: want error, got nil", name)
		}
	}
}
