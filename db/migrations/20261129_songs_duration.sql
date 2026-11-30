ALTER TABLE songs
  ADD COLUMN duration_ms integer,
  ADD COLUMN apple_song_id text,
  ADD CONSTRAINT songs_duration_apple_pair CHECK ((duration_ms IS NULL) = (apple_song_id IS NULL));
