package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	_ "modernc.org/sqlite"

	"github.com/eduvhc/connectors/kit/cliapp"
	"github.com/eduvhc/connectors/teams/internal/app"
)

type Store struct {
	db       *sql.DB
	path     string
	closed   atomic.Bool
	readOnly bool
	compact  func(context.Context) error
}

func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("cache path is required")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := cliapp.EnsurePrivateDir(filepath.Dir(absolute)); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(absolute, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", datasourceName(absolute))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := migrate(context.Background(), db); err != nil {
		_ = db.Close()
		return nil, err
	}
	store := &Store{db: db, path: absolute}
	store.compact = store.compactFile
	return store, nil
}

func OpenReadOnly(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("cache path is required")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(absolute); err != nil {
		if os.IsNotExist(err) {
			return nil, app.ErrCacheNotFound
		}
		return nil, err
	}
	db, err := openReadOnlyDB(absolute, false)
	if err == nil {
		err = checkVersion(db)
	}
	if err != nil {
		if db != nil {
			_ = db.Close()
		}
		if !isOpenFailure(err) {
			return nil, err
		}
		if db, err = openReadOnlyDB(absolute, true); err == nil {
			err = checkVersion(db)
		}
		if err != nil {
			if db != nil {
				_ = db.Close()
			}
			return nil, err
		}
	}
	return &Store{db: db, path: absolute, readOnly: true}, nil
}

func isOpenFailure(err error) bool {
	var mismatch *versionError
	return !errors.As(err, &mismatch)
}

func openReadOnlyDB(path string, immutable bool) (*sql.DB, error) {
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	query := uri.Query()
	query.Set("mode", "ro")
	if immutable {
		query.Set("immutable", "1")
	}
	uri.RawQuery = query.Encode()
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

type versionError struct {
	found, want int
}

func (e *versionError) Error() string {
	if e.found > e.want {
		return fmt.Sprintf("cache schema version %d is newer than this tms (supports %d): update tms or run tms cache clear", e.found, e.want)
	}
	return fmt.Sprintf("cache schema version %d is older than this tms (needs %d): run tms sync to upgrade it", e.found, e.want)
}

func checkVersion(db *sql.DB) error {
	for _, pragma := range []string{"PRAGMA busy_timeout=5000", "PRAGMA query_only=ON"} {
		if _, err := db.Exec(pragma); err != nil {
			return err
		}
	}
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if expected := migrations[len(migrations)-1].version; version != expected {
		return &versionError{found: version, want: expected}
	}
	return nil
}

func datasourceName(path string) string {
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	query := url.Values{}
	query.Add("_pragma", "busy_timeout(5000)")
	query.Add("_pragma", "journal_mode(WAL)")
	query.Add("_pragma", "foreign_keys(1)")
	uri.RawQuery = query.Encode()
	return uri.String()
}

func (s *Store) Close() error {
	if s == nil || s.db == nil || !s.closed.CompareAndSwap(false, true) {
		return nil
	}
	return s.db.Close()
}
