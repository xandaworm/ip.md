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

Views: physical (racks, devices, cables). The logical view comes in v0.2.

`

func main() {
	var err error
	if len(os.Args) > 1 && os.Args[1] == "watch" {
		err = watchCmd(os.Args[2:])
	} else {
		err = drawCmd(os.Args[1:])
	}
	if errors.Is(err, flag.ErrHelp) {
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "ipmd:", err)
		os.Exit(1)
	}
}

func drawCmd(args []string) error {
	fs := flag.NewFlagSet("ipmd", flag.ContinueOnError)
	out := fs.String("o", "", "write the SVG to this file instead of stdout")
	view := fs.String("view", "physical", "which view to draw")
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage); fs.PrintDefaults() }
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		fs.Usage()
		return flag.ErrHelp
	}
	if err := checkView(*view); err != nil {
		return err
	}

	svg, err := draw(pos[0], os.Stderr)
	if err != nil {
		return err
	}
	if *out == "" {
		_, err = os.Stdout.Write(svg)
		return err
	}
	if err := os.WriteFile(*out, svg, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "wrote %s\n", *out)
	return nil
}

func watchCmd(args []string) error {
	fs := flag.NewFlagSet("ipmd watch", flag.ContinueOnError)
	addr := fs.String("addr", "localhost:8080", "address to listen on")
	view := fs.String("view", "physical", "which view to draw")
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage); fs.PrintDefaults() }
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		fs.Usage()
		return flag.ErrHelp
	}
	if err := checkView(*view); err != nil {
		return err
	}
	dir := pos[0]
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

// parseArgs lets flags come before or after the project folder, so both
// "ipmd watch --view physical homelab" and "ipmd watch homelab --view physical" work.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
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

// draw runs the whole pipeline: folder -> project -> graph -> SVG.
// Warnings go to warn; they don't stop the diagram.
func draw(dir string, warn io.Writer) ([]byte, error) {
	p, err := loader.Load(dir)
	if err != nil {
		return nil, err
	}
	g, warnings, err := model.Build(p)
	for _, w := range warnings {
		fmt.Fprintln(warn, "warning:", w)
	}
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := render.SVG(&buf, g); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
