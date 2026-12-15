package model

// Project is everything read from one project folder. See docs/spec.md.
type Project struct {
	Name          string // H1 of the root _index.md, or the folder name
	Direction     string // "down" (default) or "right"
	DefaultPolicy string // "deny" (default) or "allow"
	Networks      []*Network
	Containers    []*Container // racks and groups, in folder order
	Devices       []*Device    // in file order
	ServiceFiles  []*Service   // services that have their own .md file
	Rules         []*Rule      // from every device's ## Rules
	Path          string
}

// Network is one row of the root _index.md "## Networks" table.
type Network struct {
	ID, Name, VLAN, Subnet, Color string
	Extra                         map[string]string
	Line                          int
}

// ContainerKind says whether a top-level folder is a rack or a group.
type ContainerKind int

const (
	// Rack is a top-level folder: devices sit in it by rack unit.
	Rack ContainerKind = iota
	// Group is a top-level folder starting with "_": unracked devices.
	Group
)

// Container is a rack or group folder.
type Container struct {
	ID       string // folder name, like "rack1" or "_closet"
	Name     string // H1 of its _index.md, or the folder name without "_"
	Kind     ContainerKind
	Height   int // rack units, racks only (default 42)
	Location string
	Props    map[string]string
	Path     string
}

// Device is one device file.
type Device struct {
	ID         string // file name without .md, or the "id" property
	Name       string // H1, or the ID
	Type       string
	Container  string // ID of the rack or group it is in, "" at the top
	Host       string // ID of the device it runs on, "" if none
	RackUnit   int    // bottom rack unit, 0 if not set
	Height     int    // rack units (default 1)
	Tags       []string
	Interfaces []Interface
	Links      []Link
	Services   []*Service // from its ## Services table and service files on it
	Props      map[string]string
	Path       string
}

// Interface is a network a device sits on.
type Interface struct {
	Name, Network, IP string
	Line              int
}

// Link is a physical connection, written on either end.
type Link struct {
	From, To     string // device IDs; From is the file it was written in
	Port, ToPort string
	Label, Type  string
	VLANs        []string
	Extra        map[string]string
	Path         string
	Line         int
}

// Service is something running on a device.
type Service struct {
	ID        string // service files only: file name or "id" property
	Name      string
	Host      string // device ID it runs on
	App       string
	Ports     []string
	Protocol  string
	URL       string
	Expose    string
	DependsOn []string
	Extra     map[string]string
	Path      string
	Line      int
}

// Rule is one row of a "## Rules" table: allowed or denied traffic.
type Rule struct {
	Device           string // device it was written on
	From, To         string
	App              string
	Ports            []string
	Protocol, Action string
	Note             string
	Extra            map[string]string
	Path             string
	Line             int
}

// DeviceTypeNames are the allowed values of the "type" property, in the
// order the spec lists them.
var DeviceTypeNames = []string{
	"router", "firewall", "switch", "server", "nas", "ap",
	"vm", "container", "service", "pdu", "patch-panel", "other",
}

// DeviceTypes is DeviceTypeNames as a set, for lookups.
var DeviceTypes = func() map[string]bool {
	m := make(map[string]bool, len(DeviceTypeNames))
	for _, t := range DeviceTypeNames {
		m[t] = true
	}
	return m
}()

// App is a well-known application's default port and protocol.
type App struct {
	Ports    []string
	Protocol string
}

// DefaultApps fill in port and protocol when only "app" is written.
var DefaultApps = map[string]App{
	"http":      {[]string{"80"}, "tcp"},
	"https":     {[]string{"443"}, "tcp"},
	"dns":       {[]string{"53"}, "tcp + udp"},
	"ssh":       {[]string{"22"}, "tcp"},
	"smb":       {[]string{"445"}, "tcp"},
	"dhcp":      {[]string{"67"}, "udp"},
	"nfs":       {[]string{"2049"}, "tcp + udp"},
	"wireguard": {[]string{"51820"}, "udp"},
}

// EdgeKind says what a drawn edge means.
type EdgeKind int

const (
	// Cable is a physical link from ## Links.
	Cable EdgeKind = iota
	// Hosted means From runs To (a hypervisor running a VM).
	Hosted
)

// Edge joins two devices by ID.
type Edge struct {
	From, To string
	Kind     EdgeKind
	Label    string
}

// Graph is what gets drawn: devices, the containers they sit in, and edges.
type Graph struct {
	Project *Project
	Devices []*Device
	Edges   []Edge
	byID    map[string]*Device
	cByID   map[string]*Container
}

// Device returns the device with the given ID, or nil.
func (g *Graph) Device(id string) *Device { return g.byID[id] }

// Container returns the rack or group with the given ID, or nil.
func (g *Graph) Container(id string) *Container { return g.cByID[id] }
