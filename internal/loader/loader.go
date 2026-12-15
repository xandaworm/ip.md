package loader

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/xandaworm/ip.md/internal/model"
	"github.com/xandaworm/ip.md/internal/parser"
)

// Load reads a project folder (docs/spec.md, "Project Layout"):
//
//   - _index.md in the root holds project settings and ## Networks
//   - top-level folders are racks; ones starting with "_" are groups
//   - every other .md file is a device, or a service if its type is "service"
//   - a folder named after a device holds what runs on it
//   - README.md and non-.md files are ignored
//
// It reports every problem it finds, not just the first.
func Load(root string) (*model.Project, error) {
	l := &loader{
		root:   root,
		p:      &model.Project{Name: filepath.Base(filepath.Clean(root)), Direction: "down", DefaultPolicy: "deny", Path: root},
		byStem: map[string]*model.Device{},
	}
	if err := l.walk(); err != nil {
		return nil, err
	}
	l.connect()
	if len(l.errs) > 0 {
		return nil, errors.Join(l.errs...)
	}
	if len(l.p.Devices) == 0 {
		return nil, fmt.Errorf("no device files found in %s", root)
	}
	return l.p, nil
}

type loader struct {
	root string
	p    *model.Project
	errs []error

	byStem   map[string]*model.Device  // "rack1/proxmox1" -> device
	svcStems map[*model.Service]string // service file -> its stem
	dirs     []string                  // nested folders, to check they belong to a device
	indexes  map[string]*parser.Doc
}

func (l *loader) errf(file string, line int, format string, args ...any) {
	loc := file
	if line > 0 {
		loc = fmt.Sprintf("%s:%d", file, line)
	}
	l.errs = append(l.errs, fmt.Errorf("%s: %s", loc, fmt.Sprintf(format, args...)))
}

func (l *loader) walk() error {
	l.svcStems = map[*model.Service]string{}
	l.indexes = map[string]*parser.Doc{}
	return filepath.WalkDir(l.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(l.root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)

		if d.IsDir() {
			if rel == "." {
				return nil
			}
			if strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			if !strings.Contains(rel, "/") {
				l.addContainer(rel, p)
			} else {
				l.dirs = append(l.dirs, rel)
			}
			return nil
		}

		if !strings.EqualFold(path.Ext(rel), ".md") || strings.EqualFold(d.Name(), "README.md") {
			return nil
		}
		doc, err := parseFile(p)
		if pe := (*parser.Error)(nil); errors.As(err, &pe) {
			l.errf(p, pe.Line, "%s", pe.Msg)
			return nil
		} else if err != nil {
			l.errs = append(l.errs, fmt.Errorf("%s: %w", p, err))
			return nil
		}

		dir := path.Dir(rel)
		if d.Name() == "_index.md" {
			l.indexes[dir] = doc
			if dir != "." && strings.Contains(dir, "/") {
				l.errf(p, 0, "_index.md only goes in the project root, a rack, or a group")
			}
			return nil
		}
		l.addFile(rel, p, doc)
		return nil
	})
}

func parseFile(p string) (*parser.Doc, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parser.Parse(f)
}

func (l *loader) addContainer(name, p string) {
	c := &model.Container{ID: name, Name: name, Kind: model.Rack, Height: 42, Path: p, Props: map[string]string{}}
	if strings.HasPrefix(name, "_") {
		c.Kind = model.Group
		c.Name = strings.TrimPrefix(name, "_")
	}
	l.p.Containers = append(l.p.Containers, c)
}

// addFile reads one device or service file.
func (l *loader) addFile(rel, p string, doc *parser.Doc) {
	stem := strings.TrimSuffix(rel, path.Ext(rel))
	id := path.Base(stem)
	if v, ok := doc.Prop("id"); ok && v != "" {
		id = v
	}
	typ, _ := doc.Prop("type")
	typ = strings.ToLower(typ)
	switch {
	case typ == "":
		l.errf(p, 0, "missing \"- type: ...\" (one of %s)", typeList())
		return
	case !model.DeviceTypes[typ]:
		l.errf(p, propLine(doc, "type"), "unknown type %q (one of %s)", typ, typeList())
		return
	}

	if typ == "service" {
		l.addServiceFile(stem, id, p, doc)
		return
	}

	d := &model.Device{ID: id, Name: doc.Name, Type: typ, Height: 1, Path: p, Props: map[string]string{}}
	if d.Name == "" {
		d.Name = id
	}
	if i := strings.Index(rel, "/"); i >= 0 {
		d.Container = rel[:i]
	}
	for _, pr := range doc.Props {
		d.Props[pr.Key] = pr.Value
		switch pr.Key {
		case "rack":
			d.RackUnit = l.positiveInt(p, pr)
		case "height":
			d.Height = l.positiveInt(p, pr)
		case "tags":
			d.Tags = parser.List(pr.Value)
		}
	}

	ip, hasIP := doc.Prop("ip")
	network, hasNet := doc.Prop("network")
	ifaces := doc.Sections["interfaces"]
	switch {
	case hasIP && ifaces != nil:
		l.errf(p, propLine(doc, "ip"), "use either the ip property or an ## Interfaces table, not both")
	case hasNet && !hasIP:
		l.errf(p, propLine(doc, "network"), "network needs an ip property next to it")
	case hasIP:
		d.Interfaces = append(d.Interfaces, model.Interface{IP: ip, Network: network, Line: propLine(doc, "ip")})
	}

	for _, name := range sectionNames(doc) {
		sec := doc.Sections[name]
		switch name {
		case "interfaces":
			l.interfaces(d, sec)
		case "links":
			l.links(d, sec)
		case "services":
			l.services(d, sec)
		case "rules":
			l.rules(d, sec)
		case "networks":
			l.errf(p, sec.Line, "## Networks only goes in the project root _index.md")
		}
	}

	l.byStem[stem] = d
	l.p.Devices = append(l.p.Devices, d)
}

func (l *loader) addServiceFile(stem, id, p string, doc *parser.Doc) {
	s := &model.Service{ID: id, Name: doc.Name, Path: p, Extra: map[string]string{}}
	if s.Name == "" {
		s.Name = id
	}
	fields := map[string]string{}
	for _, pr := range doc.Props {
		fields[pr.Key] = pr.Value
	}
	l.serviceFields(s, fields)
	for _, name := range sectionNames(doc) {
		sec := doc.Sections[name]
		l.errf(p, sec.Line, "a service file can't have a ## %s section", name)
	}
	l.svcStems[s] = stem
	l.p.ServiceFiles = append(l.p.ServiceFiles, s)
}

func (l *loader) interfaces(d *model.Device, sec *parser.Section) {
	if len(sec.List) > 0 {
		l.errf(d.Path, sec.List[0].Line, "## Interfaces needs a table with name, network and ip columns")
	}
	for _, r := range sec.Rows {
		ifc := model.Interface{Name: r.Cells["name"], Network: r.Cells["network"], IP: r.Cells["ip"], Line: r.Line}
		if ifc.Network == "" {
			l.errf(d.Path, r.Line, "interface needs a network")
			continue
		}
		d.Interfaces = append(d.Interfaces, ifc)
	}
}

var linkTypes = map[string]bool{"ethernet": true, "fiber": true, "wifi": true, "vpn": true}

func (l *loader) links(d *model.Device, sec *parser.Section) {
	for _, it := range sec.List {
		d.Links = append(d.Links, model.Link{From: d.ID, To: parser.Ref(it.Text), Type: "ethernet", Path: d.Path, Line: it.Line})
	}
	known := []string{"to", "port", "to port", "label", "type", "vlans"}
	for _, r := range sec.Rows {
		lk := model.Link{
			From: d.ID, To: parser.Ref(r.Cells["to"]),
			Port: r.Cells["port"], ToPort: r.Cells["to port"], Label: r.Cells["label"],
			Type: strings.ToLower(r.Cells["type"]), VLANs: parser.List(r.Cells["vlans"]),
			Extra: extra(r.Cells, known), Path: d.Path, Line: r.Line,
		}
		if lk.To == "" {
			l.errf(d.Path, r.Line, "link needs a \"to\" device")
			continue
		}
		if lk.Type == "" {
			lk.Type = "ethernet"
		}
		if !linkTypes[lk.Type] {
			l.errf(d.Path, r.Line, "link type %q should be ethernet, fiber, wifi or vpn", lk.Type)
		}
		d.Links = append(d.Links, lk)
	}
}

func (l *loader) services(d *model.Device, sec *parser.Section) {
	if len(sec.List) > 0 {
		l.errf(d.Path, sec.List[0].Line, "## Services needs a table with at least a name column")
	}
	for _, r := range sec.Rows {
		s := &model.Service{Name: r.Cells["name"], Host: d.ID, Path: d.Path, Line: r.Line, Extra: map[string]string{}}
		if s.Name == "" {
			l.errf(d.Path, r.Line, "service needs a name")
			continue
		}
		l.serviceFields(s, r.Cells)
		d.Services = append(d.Services, s)
	}
}

func (l *loader) serviceFields(s *model.Service, f map[string]string) {
	known := map[string]bool{"name": true, "id": true, "type": true}
	for k, v := range f {
		switch k {
		case "app":
			s.App = strings.ToLower(v)
		case "port":
			s.Ports = parser.List(v)
		case "protocol":
			s.Protocol = strings.ToLower(v)
		case "url":
			s.URL = v
		case "expose":
			s.Expose = v
		case "depends on":
			for _, dep := range parser.List(v) {
				s.DependsOn = append(s.DependsOn, parser.Ref(dep))
			}
		default:
			if !known[k] {
				s.Extra[k] = v
			}
		}
	}
	fillApp(s.App, &s.Ports, &s.Protocol)
}

func (l *loader) rules(d *model.Device, sec *parser.Section) {
	if len(sec.List) > 0 {
		l.errf(d.Path, sec.List[0].Line, "## Rules needs a table with from and to columns")
	}
	known := []string{"from", "to", "app", "port", "protocol", "action", "note"}
	for _, r := range sec.Rows {
		ru := &model.Rule{
			Device: d.ID, From: parser.Ref(r.Cells["from"]), To: parser.Ref(r.Cells["to"]),
			App: strings.ToLower(r.Cells["app"]), Ports: parser.List(r.Cells["port"]),
			Protocol: strings.ToLower(r.Cells["protocol"]), Action: strings.ToLower(r.Cells["action"]),
			Note: r.Cells["note"], Extra: extra(r.Cells, known), Path: d.Path, Line: r.Line,
		}
		if ru.From == "" || ru.To == "" {
			l.errf(d.Path, r.Line, "rule needs both from and to")
			continue
		}
		if ru.Action == "" {
			ru.Action = "allow"
		}
		fillApp(ru.App, &ru.Ports, &ru.Protocol)
		l.p.Rules = append(l.p.Rules, ru)
	}
}

// connect works out hosting, applies _index.md files, and checks folders.
func (l *loader) connect() {
	for stem, d := range l.byStem {
		if host := l.byStem[path.Dir(stem)]; host != nil {
			d.Host = host.ID
		}
	}
	for _, s := range l.p.ServiceFiles {
		host := l.byStem[path.Dir(l.svcStems[s])]
		if host == nil {
			l.errf(s.Path, 0, "a service file goes inside the folder of the device it runs on")
			continue
		}
		s.Host = host.ID
		host.Services = append(host.Services, s)
	}
	for _, dir := range l.dirs {
		if l.byStem[dir] == nil {
			l.errf(filepath.Join(l.root, filepath.FromSlash(dir)), 0,
				"folders inside a rack or group must be named after a device (add %s.md, or move the folder to the top level)", path.Base(dir))
		}
	}

	if doc := l.indexes["."]; doc != nil {
		l.projectIndex(doc)
	}
	for _, c := range l.p.Containers {
		doc := l.indexes[c.ID]
		if doc == nil {
			continue
		}
		file := filepath.Join(c.Path, "_index.md")
		if doc.Name != "" {
			c.Name = doc.Name
		}
		for _, pr := range doc.Props {
			c.Props[pr.Key] = pr.Value
			switch pr.Key {
			case "height":
				c.Height = l.positiveInt(file, pr)
			case "location":
				c.Location = pr.Value
			}
		}
		for _, name := range sectionNames(doc) {
			sec := doc.Sections[name]
			l.errf(file, sec.Line, "a rack or group _index.md can't have a ## %s section", name)
		}
	}
}

func (l *loader) projectIndex(doc *parser.Doc) {
	file := filepath.Join(l.root, "_index.md")
	if doc.Name != "" {
		l.p.Name = doc.Name
	}
	for _, pr := range doc.Props {
		v := strings.ToLower(pr.Value)
		switch pr.Key {
		case "direction":
			if v != "down" && v != "right" {
				l.errf(file, pr.Line, "direction should be down or right, got %q", pr.Value)
				continue
			}
			l.p.Direction = v
		case "default policy":
			if v != "deny" && v != "allow" {
				l.errf(file, pr.Line, "default policy should be deny or allow, got %q", pr.Value)
				continue
			}
			l.p.DefaultPolicy = v
		}
	}
	for _, name := range sectionNames(doc) {
		sec := doc.Sections[name]
		if name != "networks" {
			l.errf(file, sec.Line, "the project _index.md can't have a ## %s section", name)
			continue
		}
		known := []string{"id", "name", "vlan", "subnet", "color"}
		for _, r := range sec.Rows {
			n := &model.Network{ID: r.Cells["id"], Name: r.Cells["name"], VLAN: r.Cells["vlan"],
				Subnet: r.Cells["subnet"], Color: r.Cells["color"], Extra: extra(r.Cells, known), Line: r.Line}
			if n.ID == "" {
				l.errf(file, r.Line, "network needs an id")
				continue
			}
			if n.Name == "" {
				n.Name = n.ID
			}
			l.p.Networks = append(l.p.Networks, n)
		}
	}
}

func (l *loader) positiveInt(file string, pr parser.Prop) int {
	n, err := strconv.Atoi(pr.Value)
	if err != nil || n < 1 {
		l.errf(file, pr.Line, "%s should be a whole number of 1 or more, got %q", pr.Key, pr.Value)
		return 1
	}
	return n
}

func fillApp(app string, ports *[]string, proto *string) {
	def, ok := model.DefaultApps[app]
	if !ok {
		return
	}
	if len(*ports) == 0 {
		*ports = def.Ports
	}
	if *proto == "" {
		*proto = def.Protocol
	}
}

func extra(cells map[string]string, known []string) map[string]string {
	out := map[string]string{}
	for k, v := range cells {
		out[k] = v
	}
	for _, k := range known {
		delete(out, k)
	}
	return out
}

func propLine(doc *parser.Doc, key string) int {
	for _, p := range doc.Props {
		if p.Key == key {
			return p.Line
		}
	}
	return 0
}

func typeList() string {
	return strings.Join(model.DeviceTypeNames, ", ")
}

// sectionNames lists a file's data sections in the order they appear, so
// errors come out in file order instead of Go's random map order.
func sectionNames(doc *parser.Doc) []string {
	names := make([]string, 0, len(doc.Sections))
	for name := range doc.Sections {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool { return doc.Sections[names[i]].Line < doc.Sections[names[j]].Line })
	return names
}
