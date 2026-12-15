package main

import (
	"errors"
	"flag"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestParseArgsFlagsAnywhere(t *testing.T) {
	for _, args := range [][]string{
		{"homelab", "--view", "physical", "--addr", ":9"},
		{"--view", "physical", "homelab", "--addr=:9"},
	} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		view := fs.String("view", "", "")
		addr := fs.String("addr", "", "")
		pos, err := parseArgs(fs, args)
		if err != nil || !reflect.DeepEqual(pos, []string{"homelab"}) || *view != "physical" || *addr != ":9" {
			t.Errorf("%v: pos=%v view=%q addr=%q err=%v", args, pos, *view, *addr, err)
		}
	}
}

func TestCheckView(t *testing.T) {
	if checkView("physical") != nil || checkView("logical") == nil || checkView("x") == nil {
		t.Error("checkView")
	}
}

func TestDrawExamples(t *testing.T) {
	for _, dir := range []string{"../../examples/homelab", "../../examples/office"} {
		var warn writerCount
		svg, err := draw(dir, &warn)
		if err != nil {
			t.Errorf("%s: %v", dir, err)
			continue
		}
		if len(svg) < 1000 || warn != 0 {
			t.Errorf("%s: %d bytes, %d warning writes", dir, len(svg), warn)
		}
	}
}

type writerCount int

func (w *writerCount) Write(p []byte) (int, error) { *w++; return len(p), nil }

func TestVersion(t *testing.T) {
	for _, arg := range []string{"version", "--version", "-version"} {
		var out strings.Builder
		if err := run([]string{arg}, &out); err != nil || !strings.HasPrefix(out.String(), "ipmd ") {
			t.Errorf("%s: out=%q err=%v", arg, out.String(), err)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{{}, {"a", "b"}, {"--nope", "a"}, {"check"}, {"watch"}} {
		if err := run(args, io.Discard); !errors.Is(err, errUsage) {
			t.Errorf("%v: err=%v, want errUsage", args, err)
		}
	}
	if err := run([]string{"-h"}, io.Discard); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("-h: err=%v, want flag.ErrHelp", err)
	}
}

func TestCheck(t *testing.T) {
	if err := checkCmd([]string{"--strict", "../../examples/office"}); err != nil {
		t.Error(err)
	}
	if err := checkCmd([]string{t.TempDir()}); err == nil {
		t.Error("want an error for a folder with no devices")
	}
}
