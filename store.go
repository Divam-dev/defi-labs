package main

import (
	"database/sql"
	"errors"

	_ "github.com/lib/pq"
)

// FileRecord mirrors a row in the PostgreSQL files table.
type FileRecord struct {
	ID       int
	Filename string
	CID      string
}

// FileStore defines metadata persistence operations for uploaded IPFS files.
type FileStore interface {
	SaveOrGet(filename, cid string) (id int, duplicate bool, err error)
	GetByID(id int) (*FileRecord, error)
}

// PostgresStore stores file metadata in PostgreSQL.
type PostgresStore struct {
	db *sql.DB
}

// InitDB opens a PostgreSQL connection, verifies connectivity, and creates the files table.
func InitDB(dsn string) (*PostgresStore, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}

	const createTableQuery = `
CREATE TABLE IF NOT EXISTS files (
	id SERIAL PRIMARY KEY,
	filename VARCHAR(255) NOT NULL,
	cid VARCHAR(255) NOT NULL UNIQUE,
	created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);`
	if _, err := db.Exec(createTableQuery); err != nil {
		db.Close()
		return nil, err
	}

	return &PostgresStore{db: db}, nil
}

// Close closes the underlying database connection pool.
func (s *PostgresStore) Close() error {
	return s.db.Close()
}

// SaveOrGet inserts a new (filename, cid) record or returns the existing ID if the CID already exists.
func (s *PostgresStore) SaveOrGet(filename, cid string) (int, bool, error) {
	var id int
	const insertQuery = `
INSERT INTO files (filename, cid)
VALUES ($1, $2)
ON CONFLICT (cid) DO NOTHING
RETURNING id;`

	err := s.db.QueryRow(insertQuery, filename, cid).Scan(&id)
	if err == nil {
		return id, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}

	const selectExistingQuery = `SELECT id FROM files WHERE cid = $1;`
	if err := s.db.QueryRow(selectExistingQuery, cid).Scan(&id); err != nil {
		return 0, false, err
	}
	return id, true, nil
}

// GetByID fetches file metadata by its primary key.
func (s *PostgresStore) GetByID(id int) (*FileRecord, error) {
	var rec FileRecord
	const selectQuery = `SELECT id, filename, cid FROM files WHERE id = $1;`
	if err := s.db.QueryRow(selectQuery, id).Scan(&rec.ID, &rec.Filename, &rec.CID); err != nil {
		return nil, err
	}
	return &rec, nil
}
