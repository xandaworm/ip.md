package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"time"

	"github.com/xandaworm/ip.md/internal/loader"
	"github.com/xandaworm/ip.md/internal/model"
	"github.com/xandaworm/ip.md/internal/render"
	"github.com/xandaworm/ip.md/internal/server"
)

const usage = `usage:
  ipmd [-o out.svg] [--view physical] <project>   draw the project as SVG
  ipmd watch [--addr host:port] [--view physical] <project>
                                                  live preview in the browser
  ipmd check [--strict] <project>                 check the files without drawing
  ipmd --version                                  print the version

Views: physical (racks, devices, cables). The logical view comes in v0.2.

`

// version is set by GoReleaser (-X main.version=...). Builds from
// "go install ...@vX.Y.Z" get it from the module instead; see versionString.
var version = "dev"

// errUsage means the command line was wrong and the usage has been printed.
var errUsage = errors.New("usage")

func main() {
	err := run(os.Args[1:], os.Stdout)
	switch {
	case errors.Is(err, flag.ErrHelp): // asked for with -h
		os.Exit(0)
	case errors.Is(err, errUsage):
		os.Exit(2)
	case err != nil:
		fmt.Fprintln(os.Stderr, "ipmd:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	if len(args) > 0 {
		switch args[0] {
		case "watch":
			return watchCmd(args[1:])
		case "check":
			return checkCmd(args[1:])
		case "version", "-version", "--version":
			_, err := fmt.Fprintln(stdout, "ipmd", versionString())
			return err
		}
	}
	return drawCmd(args, stdout)
}

func versionString() string {
	if version != "dev" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return version
}

func drawCmd(args []string, stdout io.Writer) error {
	fs := newFlagSet("ipmd")
	out := fs.String("o", "", "write the SVG to this file instead of stdout")
	view := fs.String("view", "physical", "which view to draw")
	dir, err := parseProject(fs, args)
	if err != nil {
		return err
	}
	if err := checkView(*view); err != nil {
		return err
	}

	svg, err := draw(dir, os.Stderr)
	if err != nil {
		return err
	}
	if *out == "" {
		_, err = stdout.Write(svg)
		return err
	}
	if err := os.WriteFile(*out, svg, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "wrote %s\n", *out)
	return nil
}

func watchCmd(args []string) error {
	fs := newFlagSet("ipmd watch")
	addr := fs.String("addr", "localhost:8080", "address to listen on")
	view := fs.String("view", "physical", "which view to draw")
	dir, err := parseProject(fs, args)
	if err != nil {
		return err
	}
	if err := checkView(*view); err != nil {
		return err
	}
	if info, err := os.Stat(dir); err != nil {
		return err
	} else if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", dir)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	s := server.New(dir, func(dir string) ([]byte, error) { return draw(dir, os.Stderr) })
	s.Rebuild()
	if err := s.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "ipmd: the files have errors (shown in the browser):", err)
	}
	go s.Watch(ctx, 300*time.Millisecond)

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:     s.Handler(),
		BaseContext: func(net.Listener) context.Context { return ctx }, // ends open event streams on Ctrl-C
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()

	fmt.Fprintf(os.Stderr, "Watching %s at http://%s (Ctrl-C to stop)\n", dir, ln.Addr())
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// checkCmd validates a project without laying it out, so it is fast enough
// to run in CI or a pre-commit hook.
func checkCmd(args []string) error {
	fs := newFlagSet("ipmd check")
	strict := fs.Bool("strict", false, "treat warnings as errors")
	dir, err := parseProject(fs, args)
	if err != nil {
		return err
	}
	g, warnings, err := build(dir, os.Stderr)
	if err != nil {
		return err
	}
	if *strict && warnings > 0 {
		return fmt.Errorf("%d warning(s) with --strict", warnings)
	}
	fmt.Fprintf(os.Stderr, "%s: ok, %d devices, %d connections\n", dir, len(g.Devices), len(g.Edges))
	return nil
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(fs.Output(), usage); fs.PrintDefaults() }
	return fs
}

// parseProject parses the flags and returns the one project folder.
func parseProject(fs *flag.FlagSet, args []string) (string, error) {
	pos, err := parseArgs(fs, args)
	if err != nil {
		return "", err
	}
	if len(pos) != 1 {
		fs.Usage()
		return "", errUsage
	}
	return pos[0], nil
}

// parseArgs lets flags come before or after the project folder, so both
// "ipmd watch --view physical homelab" and "ipmd watch homelab --view physical" work.
// A bad flag returns errUsage: the flag package has already printed why.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
			return nil, err
		} else if err != nil {
			return nil, errUsage
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func checkView(v string) error {
	switch v {
	case "physical":
		return nil
	case "logical":
		return errors.New("the logical view isn't built yet (planned for v0.2); use --view physical")
	default:
		return fmt.Errorf("unknown view %q (use physical)", v)
	}
}

// build loads and checks a project. Warnings go to warn; they don't stop it.
func build(dir string, warn io.Writer) (g *model.Graph, warnings int, err error) {
	p, err := loader.Load(dir)
	if err != nil {
		return nil, 0, err
	}
	g, ws, err := model.Build(p)
	for _, w := range ws {
		fmt.Fprintln(warn, "warning:", w)
	}
	return g, len(ws), err
}

// draw runs the whole pipeline: folder -> project -> graph -> SVG.
func draw(dir string, warn io.Writer) ([]byte, error) {
	g, _, err := build(dir, warn)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := render.SVG(&buf, g); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
