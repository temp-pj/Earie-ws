package catalogbuild

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"temp-ws/internal/matchmaking/criteria"
	"temp-ws/internal/music"
	musicv1 "temp-ws/internal/music/v1"
)

type checkResult struct {
	name string
	err  error
}

var errNotChecked = errors.New("REQ-CHK-01 실패로 검사하지 않음")

// Verify runs the REQ-CHK-01 and REQ-CHK-02 checks on the encoded files and
// returns the first violation. b supplies the artist gender of each ISRC.
func Verify(b Build, f Files) error {
	for _, c := range runChecks(b, f) {
		if c.err != nil {
			return fmt.Errorf("check failed: %s: %w", c.name, c.err)
		}
	}
	return nil
}

// runChecks evaluates every check item in REQ-CHK-01, 02 order. The report
// renders the same list.
func runChecks(b Build, f Files) []checkResult {
	results := []checkResult{
		{name: "REQ-CHK-01 서버 로더(music.LoadCatalog)가 catalog.json·manifest.json을 읽음"},
		{name: "REQ-CHK-02 모든 풀이 서로 다른 ISRC 300곡 이상"},
		{name: "REQ-CHK-02 모든 허용 조합의 자기 결합 칸에 풀이 있음"},
		{name: "REQ-CHK-02 projection의 버전·decades·genres·allowedRequests·songCount가 catalog.json과 같음"},
		{name: "REQ-CHK-02 projection에 ISRC·제목·아티스트가 없음"},
		{name: "REQ-CHK-02 male·female 풀에 REQ-CLS-03 위반 곡이 없음"},
		{name: "REQ-CHK-02 REQ-CLS-09 위반 허용 조합이 없음"},
	}

	store, err := music.LoadCatalog(bytes.NewReader(f.Catalog), bytes.NewReader(f.Manifest))
	var catalog musicv1.Catalog
	var manifest musicv1.Manifest
	if err == nil {
		err = decodeStrict(f.Catalog, &catalog)
	}
	if err == nil {
		err = decodeStrict(f.Manifest, &manifest)
	}
	if err != nil {
		results[0].err = err
		for i := 1; i < len(results); i++ {
			results[i].err = errNotChecked
		}
		return results
	}

	results[1].err = checkPoolSizes(catalog)
	results[2].err = checkSelfPools(catalog)
	results[3].err = checkProjectionMatches(catalog, f.Projection)
	if results[3].err == nil {
		if err := store.ValidateProjection(bytes.NewReader(f.Projection)); err != nil {
			results[3].err = err
		}
	}
	results[4].err = checkProjectionPrivate(f.Projection, manifest)
	results[5].err = checkGenderPools(catalog, b.genders)
	results[6].err = checkMergedGenreRequests(catalog)
	return results
}

func checkPoolSizes(c musicv1.Catalog) error {
	for _, p := range c.Pools {
		distinct := make(map[string]bool, len(p.SongIDs))
		for _, id := range p.SongIDs {
			distinct[id] = true
		}
		if len(distinct) < MinPoolSongs {
			return fmt.Errorf("pool %s has %d distinct ISRCs", categoryString(p.Category), len(distinct))
		}
	}
	return nil
}

func checkSelfPools(c musicv1.Catalog) error {
	pools := make(map[musicv1.Category]bool, len(c.Pools))
	for _, p := range c.Pools {
		pools[p.Category] = true
	}
	for _, r := range c.AllowedRequests {
		self, ok := criteria.MergeRequests(r, r)
		if !ok || !pools[self] {
			return fmt.Errorf("allowed request %s has no self pool", categoryString(r))
		}
	}
	return nil
}

func checkProjectionMatches(c musicv1.Catalog, data []byte) error {
	var p musicv1.CatalogProjection
	if err := decodeStrict(data, &p); err != nil {
		return fmt.Errorf("decode projection: %w", err)
	}
	switch {
	case p.Version != c.Version:
		return errors.New("version differs")
	case !slices.Equal(p.Decades, c.Decades):
		return errors.New("decades differ")
	case !slices.Equal(p.Genres, c.Genres):
		return errors.New("genres differ")
	case !slices.Equal(p.AllowedRequests, c.AllowedRequests):
		return errors.New("allowedRequests differ")
	case len(p.Pools) != len(c.Pools):
		return errors.New("pool count differs")
	}
	for i, pool := range c.Pools {
		if p.Pools[i].Category != pool.Category || p.Pools[i].SongCount != len(pool.SongIDs) {
			return fmt.Errorf("pool %s differs", categoryString(pool.Category))
		}
	}
	return nil
}

// checkProjectionPrivate rejects song keys anywhere in the projection and any
// manifest ISRC used as a value.
func checkProjectionPrivate(data []byte, m musicv1.Manifest) error {
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("decode projection: %w", err)
	}
	isrcs := make(map[string]bool, len(m.Songs))
	for _, s := range m.Songs {
		isrcs[s.ISRC] = true
	}
	forbidden := map[string]bool{"isrc": true, "title": true, "artist": true, "songids": true}
	var walk func(v any) error
	walk = func(v any) error {
		switch v := v.(type) {
		case map[string]any:
			for k, child := range v {
				if forbidden[strings.ToLower(k)] {
					return fmt.Errorf("projection has key %q", k)
				}
				if err := walk(child); err != nil {
					return err
				}
			}
		case []any:
			for _, child := range v {
				if err := walk(child); err != nil {
					return err
				}
			}
		case string:
			if isrcs[v] {
				return errors.New("projection contains a manifest ISRC")
			}
		}
		return nil
	}
	return walk(doc)
}

func checkGenderPools(c musicv1.Catalog, genders map[string]string) error {
	for _, p := range c.Pools {
		if p.Category.Gender != musicv1.GenderMale && p.Category.Gender != musicv1.GenderFemale {
			continue
		}
		for _, id := range p.SongIDs {
			if g, ok := genders[id]; !ok || g != p.Category.Gender {
				return fmt.Errorf("pool %s has ISRC %s whose artist gender is not %s", categoryString(p.Category), id, p.Category.Gender)
			}
		}
	}
	return nil
}

func checkMergedGenreRequests(c musicv1.Catalog) error {
	for _, r := range c.AllowedRequests {
		if genderMergedGenres[r.Genre] && r.Gender != musicv1.Any {
			return fmt.Errorf("allowed request %s splits a gender-merged genre", categoryString(r))
		}
	}
	return nil
}

func decodeStrict(data []byte, target any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		return err
	}
	if reflect.ValueOf(target).Elem().IsZero() {
		return errors.New("empty document")
	}
	return nil
}

func categoryString(c musicv1.Category) string {
	return fmt.Sprintf("{%s, %s, %s, %s}", c.Decade, c.ArtistType, c.Gender, c.Genre)
}
