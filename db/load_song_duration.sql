\set ON_ERROR_STOP on
BEGIN;
CREATE TEMP TABLE song_duration_raw (song_id integer, isrc text, apple_song_id text, duration_ms integer) ON COMMIT DROP;
\copy song_duration_raw FROM '/tmp/song_duration.txt'
SELECT count(*) AS raw_rows, count(DISTINCT song_id) AS raw_songs, count(DISTINCT isrc) AS raw_isrcs FROM song_duration_raw;
SELECT count(*) AS unknown_song_rows FROM song_duration_raw r LEFT JOIN songs s ON s.id = r.song_id WHERE s.id IS NULL;
SELECT count(*) AS isrc_mismatch_rows FROM song_duration_raw r JOIN songs s ON s.id = r.song_id WHERE s.isrc IS DISTINCT FROM r.isrc;
UPDATE songs s
SET duration_ms = d.duration_ms, apple_song_id = d.apple_song_id
FROM (
  SELECT DISTINCT ON (r.song_id) r.song_id, r.duration_ms, r.apple_song_id
  FROM song_duration_raw r
  JOIN songs s2 ON s2.id = r.song_id AND s2.isrc = r.isrc
  ORDER BY r.song_id, r.duration_ms, r.apple_song_id
) d
WHERE s.id = d.song_id;
SELECT count(*) AS songs_with_duration, count(DISTINCT isrc) AS isrcs_with_duration FROM songs WHERE duration_ms IS NOT NULL;
COMMIT;
