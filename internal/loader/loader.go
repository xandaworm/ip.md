package loader

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/xandaworm/ip.md/internal/model"
	"github.com/xandaworm/ip.md/internal/parser"
)

// Load reads every device file under root. Markdown files without
// frontmatter (like a README) are skipped.
//
// A folder that sits next to a device file with the same name holds the
// devices hosted on it: vm-server/pihole.md runs on vm-server.md.
func Load(root string) ([]*model.Device, error) {
	var devs []*model.Device
	byStem := map[string]*model.Device{} // "rack/vm-server" -> device

	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(p), ".md") {
			return nil
		}

		f, err := os.Open(p)
		if err != nil {
			return err
		}
		dev, ok, err := parser.Parse(f)
		f.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		if !ok {
			return nil
		}

		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		stem := strings.TrimSuffix(rel, path.Ext(rel))
		if dev.Name == "" {
			dev.Name = path.Base(stem)
		}
		dev.Path = p
		byStem[stem] = dev
		devs = append(devs, dev)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(devs) == 0 {
		return nil, fmt.Errorf("no device files found in %s (a device file starts with a --- frontmatter block)", root)
	}

	for stem, dev := range byStem {
		dir := path.Dir(stem)
		if host, ok := byStem[dir]; ok {
			dev.Host = host.Name
		}
		// Host folders aren't groups: a VM sits in its host's group.
		for dir != "." && byStem[dir] != nil {
			dir = path.Dir(dir)
		}
		if dir != "." {
			dev.Group = dir
		}
	}
	return devs, nil
}
