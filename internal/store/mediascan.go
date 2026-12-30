package store

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand/v2"
)

const chunksPerScan = 256 << 20 / MediaChunkSize

type MediaScan struct {
	db      *DB
	started bool
	id      int64
	part    int
}

func (d *DB) ScanMedia() *MediaScan { return &MediaScan{db: d} }

func (s *MediaScan) Next(ctx context.Context) error {
	if !s.started {
		var last int64
		if err := s.db.R.QueryRowContext(ctx, `SELECT coalesce(max(id), 0) FROM media`).Scan(&last); err != nil {
			return err
		}
		s.id, s.started = rand.Int64N(last+1), true
	}
	read, err := s.readChunks(ctx, chunksPerScan)
	if err == nil && read < chunksPerScan {
		s.id, s.part = 0, 0
	}
	if err != nil {
		return fmt.Errorf("reading media %d after part %d: %w", s.id, s.part, err)
	}
	return nil
}

func (s *MediaScan) readChunks(ctx context.Context, limit int) (read int, err error) {
	rows, err := s.db.R.QueryContext(ctx, `SELECT media_id, part, data FROM media_chunks
		WHERE (media_id, part) > (?, ?) ORDER BY media_id, part LIMIT ?`, s.id, s.part, limit)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var data sql.RawBytes
		if err := rows.Scan(&s.id, &s.part, &data); err != nil {
			return read, err
		}
		read++
	}
	return read, rows.Err()
}
