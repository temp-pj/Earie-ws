// Command wssmoke checks a deployed server: two connections match with
// all-any requests, the host starts the game, both receive round 1
// PRELOAD_SONG with the same ISRC, and both leave (REQ-SMOKE-01~02).
//
//	wssmoke -url 'ws://<address>:8080/ws?protocolVersion=1' -version <version>
//
// On success it prints "OK room=<roomID> isrc=<ISRC>" and exits 0. On
// failure it prints "FAIL <stage>: <reason>" to standard error and exits 1.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	music "temp-ws/internal/music/v1"
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	cfg, err := parseFlags(args, stderr)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "FAIL flags: %v\n", err)
		return 1
	}
	res, err := smoke(ctx, cfg)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "FAIL %v\n", err)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "OK room=%s isrc=%s\n", res.RoomID, res.ISRC)
	return 0
}

func parseFlags(args []string, stderr io.Writer) (config, error) {
	fs := flag.NewFlagSet("wssmoke", flag.ContinueOnError)
	fs.SetOutput(stderr)
	url := fs.String("url", "", "server WebSocket URL, e.g. ws://<address>:8080/ws?protocolVersion=1 (required)")
	version := fs.String("version", "", "catalog version sent in MATCH_REQUEST (required)")
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	switch {
	case fs.NArg() > 0:
		return config{}, fmt.Errorf("unexpected arguments: %v", fs.Args())
	case *url == "":
		return config{}, errors.New("-url is required")
	case *version == "":
		return config{}, errors.New("-version is required")
	case !music.ValidCatalogVersion(*version):
		return config{}, fmt.Errorf("invalid -version %q", *version)
	}
	return config{URL: *url, Version: *version, Timeouts: defaultTimeouts}, nil
}
