// Command catalogbuild reads gamedb and writes one catalog file set:
//
//	catalogbuild -version <버전> -out <상위 폴더>
//
// DATABASE_URL is required. The result is <out>/<version>/ with catalog.json,
// manifest.json, catalog-projection.json and report.md, or nothing at all.
// See docs/specs/real-catalog/design.md.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"temp-ws/internal/catalogbuild" // also registers the lib/pq "postgres" driver
)

const (
	defaultOut     = "/opt/earie/catalog"
	connectTimeout = 10 * time.Second
	loadTimeout    = 60 * time.Second
	usage          = "usage: catalogbuild -version <버전> -out <상위 폴더>"
)

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	start := time.Now()
	flags := flag.NewFlagSet("catalogbuild", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	version := flags.String("version", "", "catalog version, e.g. 2026.11.1 (required)")
	out := flags.String("out", defaultOut, "parent folder of the version folder")
	if err := flags.Parse(args); err != nil {
		return fail(stderr, fmt.Errorf("%v; %s", err, usage), "")
	}
	if flags.NArg() > 0 {
		return fail(stderr, fmt.Errorf("unexpected arguments; %s", usage), "")
	}
	if *version == "" {
		return fail(stderr, fmt.Errorf("-version is required; %s", usage), "")
	}
	dbURL := getenv("DATABASE_URL")
	if dbURL == "" {
		return fail(stderr, errors.New("DATABASE_URL is required"), "")
	}

	dir, err := generate(context.Background(), options{
		version:  *version,
		out:      *out,
		start:    start,
		now:      time.Now,
		revision: revision(),
		load:     databaseLoader(dbURL),
		fs:       osFS{},
	})
	if err != nil {
		return fail(stderr, err, dbURL)
	}
	_, _ = fmt.Fprintf(stdout, "wrote %s\n", dir)
	return 0
}

// fail writes one stderr line without the database URL or its password.
func fail(stderr io.Writer, err error, dbURL string) int {
	msg := strings.Join(strings.Fields(redact(err.Error(), dbURL)), " ")
	_, _ = fmt.Fprintf(stderr, "catalogbuild: %s\n", msg)
	return 1
}

func redact(msg, dbURL string) string {
	if dbURL == "" {
		return msg
	}
	msg = strings.ReplaceAll(msg, dbURL, "<DATABASE_URL>")
	if u, err := url.Parse(dbURL); err == nil && u.User != nil {
		if password, ok := u.User.Password(); ok && password != "" {
			msg = strings.ReplaceAll(msg, password, "<redacted>")
		}
	}
	return msg
}

type loader func(ctx context.Context) ([]catalogbuild.SourceRow, error)

func databaseLoader(dbURL string) loader {
	return func(ctx context.Context) ([]catalogbuild.SourceRow, error) {
		db, err := sql.Open("postgres", dbURL)
		if err != nil {
			return nil, fmt.Errorf("open database: %w", err)
		}
		defer func() { _ = db.Close() }()

		connectCtx, cancel := context.WithTimeout(ctx, connectTimeout)
		err = db.PingContext(connectCtx)
		cancel()
		if err != nil {
			return nil, fmt.Errorf("connect database: %w", err)
		}
		loadCtx, cancel := context.WithTimeout(ctx, loadTimeout)
		defer cancel()
		return catalogbuild.LoadRows(loadCtx, db)
	}
}

func revision() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && s.Value != "" {
				return s.Value
			}
		}
	}
	return "unknown"
}

// fileSystem is the injection point for writing the output folder.
type fileSystem interface {
	Lstat(name string) (fs.FileInfo, error)
	Mkdir(name string, perm fs.FileMode) error
	WriteFile(name string, data []byte, perm fs.FileMode) error
	Rename(oldpath, newpath string) error
	RemoveAll(path string) error
}

type osFS struct{}

func (osFS) Lstat(name string) (fs.FileInfo, error)    { return os.Lstat(name) }
func (osFS) Mkdir(name string, perm fs.FileMode) error { return os.Mkdir(name, perm) }
func (osFS) Rename(oldpath, newpath string) error      { return os.Rename(oldpath, newpath) }
func (osFS) RemoveAll(path string) error               { return os.RemoveAll(path) }

func (osFS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

type options struct {
	version  string
	out      string
	start    time.Time
	now      func() time.Time
	revision string
	load     loader
	fs       fileSystem
}

type outputFile struct {
	name string
	data []byte
}

// generate follows design.md 8장. It returns the version folder, or an error
// after which neither the version folder nor the temp folder exists.
func generate(ctx context.Context, o options) (string, error) {
	if err := catalogbuild.ValidateVersion(o.version); err != nil {
		return "", err
	}
	target := filepath.Join(o.out, o.version)
	if err := ensureAbsent(o.fs, target); err != nil {
		return "", err
	}
	rows, err := o.load(ctx)
	if err != nil {
		return "", fmt.Errorf("load rows: %w", err)
	}
	songs, exclusions, err := catalogbuild.SelectSongs(rows)
	if err != nil {
		return "", fmt.Errorf("select songs: %w", err)
	}
	build, err := catalogbuild.BuildCatalog(o.version, songs)
	if err != nil {
		return "", fmt.Errorf("build catalog: %w", err)
	}
	files, err := catalogbuild.Encode(build)
	if err != nil {
		return "", err
	}
	if err := catalogbuild.Verify(build, files); err != nil {
		return "", fmt.Errorf("verify: %w", err)
	}
	samples, err := catalogbuild.PickSamples(o.version, build, songs)
	if err != nil {
		return "", fmt.Errorf("pick samples: %w", err)
	}
	now := o.now()
	report := catalogbuild.RenderReport(catalogbuild.ReportInput{
		Version:     o.version,
		GeneratedAt: now.UTC(),
		Elapsed:     now.Sub(o.start),
		Revision:    o.revision,
		Rows:        rows,
		Songs:       songs,
		Exclusions:  exclusions,
		Build:       build,
		Files:       files,
		Samples:     samples,
	})
	err = writeOutput(o.fs, o.out, o.version, []outputFile{
		{name: "catalog.json", data: files.Catalog},
		{name: "manifest.json", data: files.Manifest},
		{name: "catalog-projection.json", data: files.Projection},
		{name: "report.md", data: report},
	})
	if err != nil {
		return "", err
	}
	return target, nil
}

func ensureAbsent(fsys fileSystem, path string) error {
	_, err := fsys.Lstat(path)
	switch {
	case err == nil:
		return fmt.Errorf("output folder %s already exists", path)
	case errors.Is(err, fs.ErrNotExist):
		return nil
	default:
		return fmt.Errorf("check output folder: %w", err)
	}
}

// writeOutput writes every file into <out>/.<version>.tmp-<pid> and renames it
// to <out>/<version> inside the same parent. On failure the temp folder is removed.
func writeOutput(fsys fileSystem, out, version string, files []outputFile) error {
	tmp := filepath.Join(out, fmt.Sprintf(".%s.tmp-%d", version, os.Getpid()))
	if err := fsys.Mkdir(tmp, 0o755); err != nil {
		return fmt.Errorf("create temp folder: %w", err)
	}
	cleanup := func(cause error) error {
		if err := fsys.RemoveAll(tmp); err != nil {
			return fmt.Errorf("%w (also failed to remove temp folder %s: %v)", cause, tmp, err)
		}
		return cause
	}
	for _, f := range files {
		if err := fsys.WriteFile(filepath.Join(tmp, f.name), f.data, 0o644); err != nil {
			return cleanup(fmt.Errorf("write %s: %w", f.name, err))
		}
	}
	target := filepath.Join(out, version)
	if err := ensureAbsent(fsys, target); err != nil {
		return cleanup(err)
	}
	if err := fsys.Rename(tmp, target); err != nil {
		return cleanup(fmt.Errorf("rename temp folder: %w", err))
	}
	return nil
}
