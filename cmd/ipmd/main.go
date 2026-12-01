package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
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
  ipmd [-o out.svg] <folder>          draw the network as SVG
  ipmd serve [-addr host:port] <folder>  live preview in the browser

`

func main() {
	var err error
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		err = serveCmd(os.Args[2:])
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
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage); fs.PrintDefaults() }
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return flag.ErrHelp
	}

	svg, err := draw(fs.Arg(0))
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

func serveCmd(args []string) error {
	fs := flag.NewFlagSet("ipmd serve", flag.ContinueOnError)
	addr := fs.String("addr", "localhost:8080", "address to listen on")
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage); fs.PrintDefaults() }
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return flag.ErrHelp
	}
	dir := fs.Arg(0)
	if info, err := os.Stat(dir); err != nil {
		return err
	} else if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", dir)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	s := server.New(dir, draw)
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

	fmt.Fprintf(os.Stderr, "Live preview of %s at http://%s (Ctrl-C to stop)\n", dir, ln.Addr())
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// draw runs the whole pipeline: folder -> devices -> graph -> SVG.
func draw(dir string) ([]byte, error) {
	devs, err := loader.Load(dir)
	if err != nil {
		return nil, err
	}
	g, err := model.Build(devs)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := render.SVG(&buf, g); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
