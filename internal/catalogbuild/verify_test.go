package catalogbuild

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	musicv1 "temp-ws/internal/music/v1"
)

// fullRows opens every genre pool and the male/female hiphop cells.
func fullRows(g *rowGen) []SourceRow {
	rows := allGenreRows(g)
	rows = append(rows, g.songs("FHH", MinPoolSongs, 2005, "여성", "힙합")...)
	rows = append(rows, g.songs("MIX", 50, 1995, "혼성", "댄스", "트로트")...)
	return rows
}

// INV-07, REQ-FILE-03: same rows (in any order) and version give equal bytes.
func TestEncodeDeterministic(t *testing.T) {
	g := &rowGen{}
	rows := fullRows(g)
	b1, _ := mustBuild(t, testVersion, rows)
	reversed := slices.Clone(rows)
	slices.Reverse(reversed)
	b2, _ := mustBuild(t, testVersion, reversed)
	b3, _ := mustBuild(t, testVersion, rows)
	f1, f2, f3 := mustEncode(t, b1), mustEncode(t, b2), mustEncode(t, b3)
	again := mustEncode(t, b1)
	for _, f := range []Files{f2, f3, again} {
		if !bytes.Equal(f1.Catalog, f.Catalog) || !bytes.Equal(f1.Manifest, f.Manifest) || !bytes.Equal(f1.Projection, f.Projection) {
			t.Fatal("Encode output differs for the same input")
		}
	}
}

// design.md 2장: no HTML escaping, two-space indent, exactly one trailing newline.
func TestEncodeFormat(t *testing.T) {
	g := &rowGen{}
	rows := append(fullRows(g), g.row("KRAMP0000001", withTitle("Tom & Jerry <3>"), withGenres("R&B")))
	b, _ := mustBuild(t, testVersion, rows)
	f := mustEncode(t, b)
	for name, data := range map[string][]byte{"catalog": f.Catalog, "manifest": f.Manifest, "projection": f.Projection} {
		if !bytes.HasPrefix(data, []byte("{\n  \"")) || !bytes.HasSuffix(data, []byte("}\n")) || bytes.HasSuffix(data, []byte("\n\n")) {
			t.Fatalf("%s: bad layout", name)
		}
		if bytes.Contains(data, []byte(`\`+"u0026")) || bytes.Contains(data, []byte(`\`+"u003c")) {
			t.Fatalf("%s: HTML escaped", name)
		}
	}
	if !bytes.Contains(f.Catalog, []byte(`"label": "R&B"`)) || !bytes.Contains(f.Manifest, []byte(`"title": "Tom & Jerry <3>"`)) {
		t.Fatal("raw characters missing")
	}
	// The manifest song carries exactly the five REQ-CON-01 fields.
	var m struct{ Songs []map[string]any }
	if err := json.Unmarshal(f.Manifest, &m); err != nil {
		t.Fatal(err)
	}
	for k := range m.Songs[0] {
		if !slices.Contains([]string{"isrc", "title", "artist", "releaseDate", "duration"}, k) || len(m.Songs[0]) != 5 {
			t.Fatalf("manifest song keys = %v", m.Songs[0])
		}
	}
}

// REQ-CHK-01 with the real loader, and the projection with the server's own check.
func TestVerifyPassesOnBuiltFiles(t *testing.T) {
	g := &rowGen{}
	b, _ := mustBuild(t, testVersion, fullRows(g))
	f := mustEncode(t, b)
	if err := Verify(b, f); err != nil {
		t.Fatal(err)
	}
	store := mustLoad(t, f)
	if err := store.ValidateProjection(bytes.NewReader(f.Projection)); err != nil {
		t.Fatal(err)
	}
	if !store.Available() {
		t.Fatal("catalog unavailable")
	}
	for _, c := range runChecks(b, f) {
		if c.err != nil {
			t.Fatalf("%s: %v", c.name, c.err)
		}
	}
}

// DONE-08: each check fails on an input built to break exactly that check.
func TestVerifyFailures(t *testing.T) {
	removeID := func(b *Build, c musicv1.Category) {
		for i := range b.Catalog.Pools {
			if b.Catalog.Pools[i].Category == c {
				b.Catalog.Pools[i].SongIDs = slices.Clone(b.Catalog.Pools[i].SongIDs[1:])
			}
		}
	}
	cases := []struct {
		name   string
		check  int // index in runChecks
		mutate func(b *Build, f *Files)
	}{
		{"REQ-CHK-01 loader rejects empty title", 0, func(b *Build, f *Files) {
			b.Manifest.Songs[0].Title = ""
			*f = mustEncodeNoT(*b)
		}},
		{"REQ-CHK-01 loader rejects version mismatch", 0, func(b *Build, f *Files) {
			b.Manifest.CatalogVersion = "2026.11.9"
			*f = mustEncodeNoT(*b)
		}},
		{"pool below 300", 1, func(b *Build, f *Files) {
			removeID(b, cat(all, all, "ballad"))
			syncProjection(b)
			*f = mustEncodeNoT(*b)
		}},
		{"allowed request without self pool", 2, func(b *Build, f *Files) {
			b.Catalog.Pools = slices.DeleteFunc(b.Catalog.Pools, func(p musicv1.Pool) bool { return p.Category == cat("2010s", all, "ballad") })
			syncProjection(b)
			*f = mustEncodeNoT(*b)
		}},
		{"projection songCount differs", 3, func(b *Build, f *Files) {
			b.Projection.Pools[0].SongCount++
			*f = mustEncodeNoT(*b)
		}},
		{"projection allowedRequests differ", 3, func(b *Build, f *Files) {
			b.Projection.AllowedRequests = b.Projection.AllowedRequests[1:]
			*f = mustEncodeNoT(*b)
		}},
		{"projection version differs", 3, func(b *Build, f *Files) {
			b.Projection.Version = "2026.11.2"
			*f = mustEncodeNoT(*b)
		}},
		{"projection has a song key", 3, func(b *Build, f *Files) {
			f.Projection = bytes.Replace(f.Projection, []byte(`"version"`), []byte(`"isrc": "x", "version"`), 1)
		}},
		{"projection contains an ISRC", 4, func(b *Build, f *Files) {
			b.Catalog.Genres[0].Label = b.Manifest.Songs[0].ISRC
			syncProjection(b)
			*f = mustEncodeNoT(*b)
		}},
		{"female song in male pool", 5, func(b *Build, f *Files) {
			female := ""
			for isrc, g := range b.genders {
				if g == "female" {
					female = isrc
					break
				}
			}
			for i := range b.Catalog.Pools {
				if b.Catalog.Pools[i].Category == cat(all, male, all) {
					b.Catalog.Pools[i].SongIDs = append(b.Catalog.Pools[i].SongIDs, female)
				}
			}
			syncProjection(b)
			*f = mustEncodeNoT(*b)
		}},
		{"unknown gender in female pool", 5, func(b *Build, f *Files) {
			b.genders = nil
		}},
		{"REQ-CLS-09 allowed request", 6, func(b *Build, f *Files) {
			b.Catalog.AllowedRequests = append(b.Catalog.AllowedRequests, req(any_, female, "hiphop"))
			syncProjection(b)
			*f = mustEncodeNoT(*b)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := &rowGen{}
			b, _ := mustBuild(t, testVersion, fullRows(g))
			f := mustEncode(t, b)
			tc.mutate(&b, &f)
			if err := Verify(b, f); err == nil {
				t.Fatal("Verify passed")
			}
			results := runChecks(b, f)
			if results[tc.check].err == nil {
				t.Fatalf("check %q passed", results[tc.check].name)
			}
			for i, c := range results {
				if i < tc.check && c.err != nil {
					t.Fatalf("earlier check %q failed: %v", c.name, c.err)
				}
			}
		})
	}
}

func mustEncodeNoT(b Build) Files {
	f, err := Encode(b)
	if err != nil {
		panic(err)
	}
	return f
}

func TestVerifyFailureNamesCheck(t *testing.T) {
	g := &rowGen{}
	b, _ := mustBuild(t, testVersion, fullRows(g))
	b.genders = map[string]string{}
	err := Verify(b, mustEncode(t, b))
	if err == nil || !strings.Contains(err.Error(), "REQ-CLS-03") {
		t.Fatalf("err = %v", err)
	}
}
