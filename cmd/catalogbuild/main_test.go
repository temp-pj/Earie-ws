package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"temp-ws/internal/catalogbuild"
	"temp-ws/internal/music"
)

var dbGenres = []string{"발라드", "댄스", "힙합", "R&B", "락", "인디", "POP"}

func ptr[T any](v T) *T { return &v }

// validRows opens every genre's {all, all, all, <genre>} pool.
func validRows() []catalogbuild.SourceRow {
	var rows []catalogbuild.SourceRow
	id := 0
	for g, name := range dbGenres {
		for i := 0; i < catalogbuild.MinPoolSongs; i++ {
			id++
			rows = append(rows, catalogbuild.SourceRow{
				SongID:       id,
				ISRC:         ptr(fmt.Sprintf("KRG%02d%07d", g, i)),
				Title:        fmt.Sprintf("Song %d", id),
				ArtistID:     id,
				ArtistName:   fmt.Sprintf("Artist %d", id),
				ArtistGender: ptr([]string{"남성", "여성", "혼성"}[i%3]),
				ReleaseDate:  ptr(fmt.Sprintf("%04d.03.%02d", 1995+i%35, 1+i%28)),
				DurationMS:   ptr(120_000 + i),
				AppleSongID:  ptr(fmt.Sprint(5_000_000 + id)),
				GenreNames:   []string{name},
			})
		}
	}
	return rows
}

func rowsLoader(rows []catalogbuild.SourceRow, calls *int) loader {
	return func(context.Context) ([]catalogbuild.SourceRow, error) {
		if calls != nil {
			*calls++
		}
		return rows, nil
	}
}

func testOptions(out, version string, load loader) options {
	return options{
		version:  version,
		out:      out,
		start:    time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
		now:      func() time.Time { return time.Date(2026, 11, 30, 0, 0, 3, 0, time.UTC) },
		revision: "test",
		load:     load,
		fs:       osFS{},
	}
}

func entries(t *testing.T, dir string) []string {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range list {
		names = append(names, e.Name())
	}
	return names
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestGenerateWritesVersionFolder(t *testing.T) {
	out := t.TempDir()
	dir, err := generate(context.Background(), testOptions(out, "2026.11.1", rowsLoader(validRows(), nil)))
	if err != nil {
		t.Fatal(err)
	}
	if dir != filepath.Join(out, "2026.11.1") || !slices.Equal(entries(t, out), []string{"2026.11.1"}) {
		t.Fatalf("out = %v", entries(t, out))
	}
	want := []string{"catalog-projection.json", "catalog.json", "manifest.json", "report.md"}
	if got := entries(t, dir); !slices.Equal(got, want) {
		t.Fatalf("files = %v", got)
	}
	store, err := music.LoadCatalog(bytes.NewReader(readFile(t, filepath.Join(dir, "catalog.json"))), bytes.NewReader(readFile(t, filepath.Join(dir, "manifest.json"))))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ValidateProjection(bytes.NewReader(readFile(t, filepath.Join(dir, "catalog-projection.json")))); err != nil {
		t.Fatal(err)
	}
	report := string(readFile(t, filepath.Join(dir, "report.md")))
	if !strings.Contains(report, "- 소요 시간: 3s\n") || !strings.Contains(report, "- 도구 커밋: test\n") || strings.Contains(report, "실패") {
		t.Fatalf("report:\n%s", report)
	}
}

// REQ-FILE-03, DONE-09 (local form): two folders from the same input are equal.
func TestGenerateTwiceGivesSameFiles(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	for _, out := range []string{a, b} {
		if _, err := generate(context.Background(), testOptions(out, "2026.11.1", rowsLoader(validRows(), nil))); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"catalog.json", "manifest.json", "catalog-projection.json"} {
		if !bytes.Equal(readFile(t, filepath.Join(a, "2026.11.1", name)), readFile(t, filepath.Join(b, "2026.11.1", name))) {
			t.Fatalf("%s differs", name)
		}
	}
}

// REQ-FILE-06, EDGE-08, EDGE-10: an existing version folder is never overwritten
// and the database is not read.
func TestGenerateRefusesExistingFolder(t *testing.T) {
	out := t.TempDir()
	target := filepath.Join(out, "2026.11.1")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(target, "catalog.json")
	if err := os.WriteFile(marker, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	calls := 0
	if _, err := generate(context.Background(), testOptions(out, "2026.11.1", rowsLoader(validRows(), &calls))); err == nil {
		t.Fatal("generate overwrote an existing folder")
	}
	if calls != 0 || string(readFile(t, marker)) != "old" || !slices.Equal(entries(t, out), []string{"2026.11.1"}) || len(entries(t, target)) != 1 {
		t.Fatalf("calls=%d out=%v target=%v", calls, entries(t, out), entries(t, target))
	}
}

// 11장 REQ-FILE-02: a new version goes to a new folder; the old one is kept.
func TestGenerateNewVersionNewFolder(t *testing.T) {
	out := t.TempDir()
	rows := validRows()
	if _, err := generate(context.Background(), testOptions(out, "2026.11.1", rowsLoader(rows, nil))); err != nil {
		t.Fatal(err)
	}
	first := readFile(t, filepath.Join(out, "2026.11.1", "manifest.json"))
	extra := rows[0]
	extra.SongID, extra.ISRC = 999_999, ptr("KRNEW0000001")
	if _, err := generate(context.Background(), testOptions(out, "2026.11.2", rowsLoader(append(slices.Clone(rows), extra), nil))); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(entries(t, out), []string{"2026.11.1", "2026.11.2"}) || !bytes.Equal(first, readFile(t, filepath.Join(out, "2026.11.1", "manifest.json"))) {
		t.Fatal("old version changed or new version missing")
	}
	if !bytes.Contains(readFile(t, filepath.Join(out, "2026.11.2", "manifest.json")), []byte("KRNEW0000001")) {
		t.Fatal("new song missing")
	}
}

// EDGE-06~09, EDGE-13, DONE-08: every failure leaves nothing in out.
func TestGenerateFailuresLeaveNothing(t *testing.T) {
	edge06 := validRows()
	edge06[5].AppleSongID = nil
	badISRC := validRows()
	badISRC[0].ISRC = ptr("bad-isrc") // passes selection, rejected by the server loader (REQ-CHK-01)
	noRock := slices.DeleteFunc(validRows(), func(r catalogbuild.SourceRow) bool {
		return r.GenreNames[0] == "락" && strings.HasSuffix(*r.ISRC, "0000000")
	})
	unknownGenre := validRows()
	unknownGenre[0].GenreNames = []string{"OST"}

	cases := map[string]options{
		"EDGE-08 DB failure": testOptions("", "2026.11.1", func(context.Context) ([]catalogbuild.SourceRow, error) {
			return nil, errors.New("connect database: dial tcp: connection refused")
		}),
		"EDGE-06 duration without apple ID": testOptions("", "2026.11.1", rowsLoader(edge06, nil)),
		"REQ-CHK-01 loader rejects files":   testOptions("", "2026.11.1", rowsLoader(badISRC, nil)),
		"EDGE-07 genre without sample pool": testOptions("", "2026.11.1", rowsLoader(noRock, nil)),
		"EDGE-13 no target songs":           testOptions("", "2026.11.1", rowsLoader(nil, nil)),
		"genre outside the table":           testOptions("", "2026.11.1", rowsLoader(unknownGenre, nil)),
		"invalid version":                   testOptions("", "..", rowsLoader(validRows(), nil)),
	}
	for name, o := range cases {
		t.Run(name, func(t *testing.T) {
			o.out = t.TempDir()
			if _, err := generate(context.Background(), o); err == nil {
				t.Fatal("generate succeeded")
			}
			if got := entries(t, o.out); len(got) != 0 {
				t.Fatalf("out has %v", got)
			}
		})
	}
}

type failingFS struct {
	osFS
	failWriteAt int
	failRename  bool
	writes      int
}

func (f *failingFS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	f.writes++
	if f.writes == f.failWriteAt {
		return errors.New("disk full")
	}
	return f.osFS.WriteFile(name, data, perm)
}

func (f *failingFS) Rename(oldpath, newpath string) error {
	if f.failRename {
		return errors.New("rename failed")
	}
	return f.osFS.Rename(oldpath, newpath)
}

// EDGE-09, design.md 9장: write or rename errors remove the temp folder.
func TestGenerateWriteFailureRemovesTempFolder(t *testing.T) {
	for name, fsys := range map[string]*failingFS{
		"first write":  {failWriteAt: 1},
		"report write": {failWriteAt: 4},
		"rename":       {failRename: true},
	} {
		t.Run(name, func(t *testing.T) {
			out := t.TempDir()
			o := testOptions(out, "2026.11.1", rowsLoader(validRows(), nil))
			o.fs = fsys
			if _, err := generate(context.Background(), o); err == nil {
				t.Fatal("generate succeeded")
			}
			if got := entries(t, out); len(got) != 0 {
				t.Fatalf("out has %v", got)
			}
		})
	}
}

func TestRunArguments(t *testing.T) {
	const secretURL = "postgres://app:s3cr3t-pw@localhost:5432/gamedb?sslmode=disable"
	existing := t.TempDir()
	if err := os.Mkdir(filepath.Join(existing, "2026.11.1"), 0o755); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		args []string
		env  string
		want string
	}{
		{"missing version", []string{"-out", t.TempDir()}, secretURL, "-version is required"},
		{"missing DATABASE_URL", []string{"-version", "2026.11.1", "-out", t.TempDir()}, "", "DATABASE_URL is required"},
		{"unknown flag", []string{"-nope"}, secretURL, "flag provided but not defined"},
		{"extra argument", []string{"-version", "2026.11.1", "x"}, secretURL, "unexpected arguments"},
		{"invalid version", []string{"-version", "../x", "-out", t.TempDir()}, secretURL, "invalid version"},
		{"existing folder", []string{"-version", "2026.11.1", "-out", existing}, secretURL, "already exists"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tc.args, func(k string) string {
				if k == "DATABASE_URL" {
					return tc.env
				}
				return ""
			}, &stdout, &stderr)
			msg := stderr.String()
			if code != 1 || !strings.Contains(msg, tc.want) || strings.Count(msg, "\n") != 1 || !strings.HasSuffix(msg, "\n") {
				t.Fatalf("code=%d stderr=%q", code, msg)
			}
			if strings.Contains(msg, "s3cr3t-pw") || stdout.Len() != 0 {
				t.Fatalf("leaked or wrote stdout: %q %q", msg, stdout.String())
			}
		})
	}
}

func TestRedact(t *testing.T) {
	const u = "postgres://app:pw-123@db:5432/gamedb"
	got := redact(`cannot parse "postgres://app:pw-123@db:5432/gamedb": bad; password pw-123`, u)
	if strings.Contains(got, "pw-123") || !strings.Contains(got, "<DATABASE_URL>") {
		t.Fatalf("redact = %q", got)
	}
}

func TestDefaults(t *testing.T) {
	if defaultOut != "/opt/earie/catalog" || connectTimeout != 10*time.Second || loadTimeout != 60*time.Second {
		t.Fatal("design.md 7장·11장 values changed")
	}
}
