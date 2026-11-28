package database

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mattn/go-sqlite3"
)

const perfDriverName = "sqlite3_sukamoto"

var registerPerfDriverOnce sync.Once

// Open membuka SQLite dengan pengaturan yang cocok untuk server ringan (STB ~1 GB RAM).
//
// Strategi:
//   - WAL: pembaca tidak saling blokir dengan penulis
//   - synchronous=NORMAL: aman di WAL, lebih cepat dari FULL
//   - cache_size negatif: batas page cache dalam KiB (dari SQLITE_CACHE_KB)
//   - mmap_size terbatas: mempercepat baca tanpa memakan RAM berlebih
//   - temp_store=MEMORY: temp query tidak ke disk
//   - journal_size_limit: cegah file WAL membengkak
//   - busy_timeout: tunggu singkat saat lock, hindari error SQLITE_BUSY
//   - pool kecil (2 open / 1 idle): SQLite + CGO di ARM64 hemat memori
//   - ConnectHook: setiap koneksi baru di pool mendapat PRAGMA yang sama
func Open(path string, cacheKB int) (*sql.DB, error) {
	if cacheKB <= 0 {
		return nil, fmt.Errorf("SQLITE_CACHE_KB tidak valid")
	}
	if path == "" || strings.ContainsAny(path, "\r\n?") {
		return nil, fmt.Errorf("SQLITE_PATH tidak valid")
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}

	registerPerfDriverOnce.Do(func() {
		sql.Register(perfDriverName, &sqlite3.SQLiteDriver{
			ConnectHook: applyConnectionPragmas,
		})
	})

	// DSN: parameter driver diterapkan per koneksi (termasuk cache_size).
	// _txlock=immediate mengurangi deadlock writer di mode WAL.
	dsn := fmt.Sprintf(
		"file:%s?_foreign_keys=on&_journal_mode=WAL&_synchronous=NORMAL&_busy_timeout=8000&_cache_size=-%d&_txlock=immediate",
		path, cacheKB,
	)

	db, err := sql.Open(perfDriverName, dsn)
	if err != nil {
		return nil, err
	}

	// Pool ketat: cocok untuk monolit + SQLite di perangkat terbatas.
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(30 * time.Minute)
	db.SetConnMaxIdleTime(5 * time.Minute)

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	if err := tightenDataFile(path); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func applyConnectionPragmas(c *sqlite3.SQLiteConn) error {
	// cache_size sudah dari DSN (_cache_size). Hook melengkapi PRAGMA runtime.
	stmts := []string{
		`PRAGMA foreign_keys = ON`,
		`PRAGMA journal_mode = WAL`,
		`PRAGMA synchronous = NORMAL`,
		`PRAGMA busy_timeout = 8000`,
		`PRAGMA temp_store = MEMORY`,
		// 32 MiB mmap: cukup untuk undangan/katalog, aman di RAM ~1 GB.
		`PRAGMA mmap_size = 33554432`,
		// Batasi pertumbuhan WAL (64 MiB). Checkpoint tetap otomatis.
		`PRAGMA journal_size_limit = 67108864`,
		`PRAGMA wal_autocheckpoint = 1000`,
		// Lebih cepat di flash/eMMC STB; data tetap aman dengan WAL + NORMAL.
		`PRAGMA secure_delete = OFF`,
	}
	for _, s := range stmts {
		if _, err := c.Exec(s, nil); err != nil {
			return fmt.Errorf("%s: %w", s, err)
		}
	}
	return nil
}

func tightenDataFile(path string) error {
	if err := os.Chmod(path, 0o600); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("izin database: %w", err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		err := os.Chmod(path+suffix, 0o600)
		if err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("izin database: %w", err)
		}
	}
	return nil
}
