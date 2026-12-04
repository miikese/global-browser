package accounts

import (
	"database/sql"
	"embed"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000000Z") }
func nullableTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return stamp(*t)
}
func readTime(v sql.NullString) (*time.Time, error) {
	if !v.Valid {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339Nano, v.String)
	return &t, err
}
func (s *Store) fileLock(fn func() error) error {
	fd, err := syscall.Open(filepath.Join(s.dir, "accounts.lock"), syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return ErrStorage
	}
	f := os.NewFile(uintptr(fd), "account lock")
	defer f.Close()
	if err = syscall.Flock(fd, syscall.LOCK_EX); err != nil {
		return ErrStorage
	}
	defer syscall.Flock(fd, syscall.LOCK_UN)
	return fn()
}

// One browser server owns the local database's live reservations. Maintenance
// commands remain usable, but a second server cannot reset the first's usage.
func (s *Store) AcquireServerLease() (func(), error) {
	fd, err := syscall.Open(filepath.Join(s.dir, "server.lock"), syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, ErrStorage
	}
	f := os.NewFile(uintptr(fd), "server lease")
	if err = syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, ErrStorage
	}
	return func() { syscall.Flock(fd, syscall.LOCK_UN); f.Close() }, nil
}
func (s *Store) openDatabase() error {
	return s.fileLock(func() error {
		path := filepath.Join(s.dir, "global-browser.sqlite")
		if info, err := os.Lstat(path); err == nil {
			if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
				return ErrStorage
			}
		} else if !os.IsNotExist(err) {
			return ErrStorage
		}
		fd, err := syscall.Open(path, syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW, 0600)
		if err != nil {
			return ErrStorage
		}
		syscall.Close(fd)
		absolute, err := filepath.Abs(path)
		if err != nil {
			return ErrStorage
		}
		uri := url.URL{Scheme: "file", Path: absolute}
		db, err := sql.Open("sqlite", uri.String()+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=synchronous(FULL)")
		if err != nil {
			return ErrStorage
		}
		s.sql = db
		db.SetMaxOpenConns(1)
		tx, err := db.Begin()
		if err != nil {
			db.Close()
			return ErrStorage
		}
		defer tx.Rollback()
		schema, err := migrations.ReadFile("migrations/001_business.sql")
		if err != nil {
			return ErrStorage
		}
		if _, err = tx.Exec(string(schema)); err != nil {
			return ErrStorage
		}
		var migrated int
		if err = tx.QueryRow("SELECT count(*) FROM schema_migrations WHERE version=1").Scan(&migrated); err != nil {
			return ErrStorage
		}
		if migrated == 0 {
			legacy, err := s.readLegacy()
			if err != nil {
				return err
			}
			for _, u := range legacy.Users {
				if u.UpdatedAt.IsZero() {
					u.UpdatedAt = u.CreatedAt
				}
				if err = saveUser(tx, u); err != nil {
					return ErrStorage
				}
			}
			settings, _ := json.Marshal(initialSettings())
			if _, err = tx.Exec("INSERT INTO system_settings(id,value,updated_at) VALUES(1,?,?)", string(settings), stamp(time.Now())); err != nil {
				return ErrStorage
			}
			if _, err = tx.Exec("INSERT INTO schema_migrations(version,applied_at) VALUES(1,?)", stamp(time.Now())); err != nil {
				return ErrStorage
			}
		}
		preferencesSchema, err := migrations.ReadFile("migrations/002_preferences.sql")
		if err != nil {
			return ErrStorage
		}
		if _, err = tx.Exec(string(preferencesSchema)); err != nil {
			return ErrStorage
		}
		if _, err = tx.Exec("INSERT OR IGNORE INTO schema_migrations(version,applied_at) VALUES(2,?)", stamp(time.Now())); err != nil {
			return ErrStorage
		}
		aiSchema, err := migrations.ReadFile("migrations/003_ai.sql")
		if err != nil {
			return ErrStorage
		}
		if _, err = tx.Exec(string(aiSchema)); err != nil {
			return ErrStorage
		}
		if _, err = tx.Exec("INSERT OR IGNORE INTO schema_migrations(version,applied_at) VALUES(3,?)", stamp(time.Now())); err != nil {
			return ErrStorage
		}
		if err = tx.Commit(); err != nil {
			return ErrStorage
		}
		return nil
	})
}

// Import is atomic and keeps the original private JSON file as a recovery copy.
// Subsequent starts use SQLite, including the existing owner's bcrypt hash.
func (s *Store) readLegacy() (database, error) {
	var db database
	path := filepath.Join(s.dir, "accounts.json")
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return db, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 8<<20 {
		return db, ErrStorage
	}
	f, err := os.Open(path)
	if err != nil {
		return db, ErrStorage
	}
	defer f.Close()
	decoder := json.NewDecoder(io.LimitReader(f, 8<<20))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&db) != nil || decoder.Decode(new(any)) != io.EOF {
		return db, ErrStorage
	}
	if err = validateUsers(db.Users); err != nil {
		return db, err
	}
	return db, nil
}

func validateUsers(users []record) error {
	seenID, seenEmail := map[string]bool{}, map[string]bool{}
	owners := 0
	if len(users) > 10000 {
		return ErrStorage
	}
	for _, u := range users {
		email, err := NormalizeEmail(u.Email)
		if err != nil || email != u.Email || u.ID == "" || seenID[u.ID] || seenEmail[email] || len(u.PasswordHash) == 0 || u.AuthVersion == 0 ||
			(u.Role != UserRole && u.Role != AdminRole && u.Role != SuperAdminRole) || (u.Status != Enabled && u.Status != Disabled && u.Status != Suspended) {
			return ErrStorage
		}
		if u.ProtectedOwner {
			owners++
			if u.Role != SuperAdminRole || u.Status != Enabled {
				return ErrStorage
			}
		}
		seenID[u.ID] = true
		seenEmail[email] = true
	}
	if owners > 1 {
		return ErrStorage
	}
	return nil
}
func loadUsers(tx *sql.Tx) ([]record, error) {
	rows, err := tx.Query("SELECT id,email,password_hash,role,status,auth_version,protected_owner,created_at,updated_at,last_login,total_sessions,free_started_at,free_expires_at,complimentary FROM users ORDER BY email")
	if err != nil {
		return nil, ErrStorage
	}
	defer rows.Close()
	users := []record{}
	for rows.Next() {
		var u record
		var created, updated string
		var last, started, expires sql.NullString
		if err = rows.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.Status, &u.AuthVersion, &u.ProtectedOwner, &created, &updated, &last, &u.TotalSessions, &started, &expires, &u.Complimentary); err != nil {
			return nil, ErrStorage
		}
		if u.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
			return nil, ErrStorage
		}
		if u.UpdatedAt, err = time.Parse(time.RFC3339Nano, updated); err != nil {
			return nil, ErrStorage
		}
		if u.LastLogin, err = readTime(last); err != nil {
			return nil, ErrStorage
		}
		if u.FreeStartedAt, err = readTime(started); err != nil {
			return nil, ErrStorage
		}
		if u.FreeExpiresAt, err = readTime(expires); err != nil {
			return nil, ErrStorage
		}
		users = append(users, u)
	}
	if rows.Err() != nil {
		return nil, ErrStorage
	}
	return users, validateUsers(users)
}
func saveUser(tx *sql.Tx, u record) error {
	_, err := tx.Exec(`INSERT INTO users(id,email,password_hash,role,status,auth_version,protected_owner,created_at,updated_at,last_login,total_sessions,free_started_at,free_expires_at,complimentary)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET email=excluded.email,password_hash=excluded.password_hash,role=excluded.role,status=excluded.status,auth_version=excluded.auth_version,
 protected_owner=excluded.protected_owner,updated_at=excluded.updated_at,last_login=excluded.last_login,total_sessions=excluded.total_sessions,free_started_at=excluded.free_started_at,free_expires_at=excluded.free_expires_at,complimentary=excluded.complimentary`,
		u.ID, u.Email, u.PasswordHash, u.Role, u.Status, u.AuthVersion, u.ProtectedOwner, stamp(u.CreatedAt), stamp(u.UpdatedAt), nullableTime(u.LastLogin), u.TotalSessions, nullableTime(u.FreeStartedAt), nullableTime(u.FreeExpiresAt), u.Complimentary)
	return err
}

// Authentication and business changes share one serialized transaction. The
// OS lock retains safe coordination with the existing owner command.
func (s *Store) withDB(write bool, fn func(*database) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil {
		return ErrStorage
	}
	return s.fileLock(func() error {
		info, err := os.Lstat(filepath.Join(s.dir, "global-browser.sqlite"))
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return ErrStorage
		}
		tx, err := s.sql.Begin()
		if err != nil {
			return ErrStorage
		}
		defer tx.Rollback()
		users, err := loadUsers(tx)
		if err != nil {
			return err
		}
		old := map[string]record{}
		for _, u := range users {
			old[u.ID] = u
		}
		db := database{Users: users, tx: tx}
		if err = fn(&db); err != nil {
			return err
		}
		if !write {
			return nil
		}
		if err = validateUsers(db.Users); err != nil {
			return err
		}
		for _, u := range db.Users {
			if previous, ok := old[u.ID]; !ok || !reflect.DeepEqual(u, previous) {
				if err = saveUser(tx, u); err != nil {
					return ErrStorage
				}
			}
		}
		if err = tx.Commit(); err != nil {
			return ErrStorage
		}
		return nil
	})
}
