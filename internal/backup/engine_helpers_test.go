package backup

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shreyam1008/dbterm/internal/config"
)

func TestRedactConnectionErrorRemovesStoredSecrets(t *testing.T) {
	cfg := &config.ConnectionConfig{Password: "database-password", AuthToken: "cloud-token"}
	err := redactConnectionError(fmt.Errorf("connect failed with %s and %s", cfg.Password, cfg.AuthToken), cfg)
	if err == nil {
		t.Fatal("redactConnectionError returned nil")
	}
	for _, secret := range []string{cfg.Password, cfg.AuthToken} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("redacted error still contains %q: %s", secret, err)
		}
	}
	if count := strings.Count(err.Error(), "[redacted]"); count != 2 {
		t.Fatalf("redacted error contains %d markers, want 2: %s", count, err)
	}
	wrapped := redactConnectionError(fmt.Errorf("%s: %w", cfg.Password, context.Canceled), cfg)
	if !errors.Is(wrapped, context.Canceled) {
		t.Fatalf("redaction lost the cancellation cause: %v", wrapped)
	}
}

func TestVerifyNativeBackupRequiresRecognizableLogicalStructure(t *testing.T) {
	tests := []struct {
		name    string
		dbType  config.DBType
		payload string
		wantErr bool
	}{
		{name: "mysql dump header", dbType: config.MySQL, payload: "-- MySQL dump 10.13\nCREATE TABLE users(id INT);\n"},
		{name: "mariadb sandbox header", dbType: config.MySQL, payload: "/*M!999999\\- enable the sandbox mode */\nCREATE TABLE users(id INT);\n"},
		{name: "turso exporter header", dbType: config.Turso, payload: "PRAGMA foreign_keys=OFF;\nBEGIN TRANSACTION;\nCOMMIT;\n"},
		{name: "d1 recognizable sqlite sql", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE users(id INTEGER);\nINSERT INTO users VALUES(1);\n"},
		{name: "d1 multiline column", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE orders(id INTEGER,\n  delimiter TEXT NOT NULL);"},
		{name: "d1 engine constraint", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE orders(engine TEXT CHECK(engine = 'electric'));"},
		{name: "d1 partial index", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE orders(engine TEXT); CREATE INDEX idx ON orders(engine) WHERE engine='diesel';"},
		{name: "d1 view", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE VIEW electric AS SELECT * FROM orders WHERE engine = 'electric';"},
		{name: "d1 stdin table", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE VIEW sample AS SELECT * FROM stdin;"},
		{name: "d1 trigger", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE jobs(engine TEXT, client_encoding TEXT); CREATE TRIGGER updated AFTER INSERT ON jobs BEGIN UPDATE jobs SET client_encoding = NEW.engine; END;"},
		{name: "d1 expression and blob", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE notes(note TEXT, data BLOB); INSERT INTO notes VALUES('left'||char(0)||'right',X'00FF');"},
		{name: "d1 mysql delimiter", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE orders(id INT);\nDELIMITER //\n", wantErr: true},
		{name: "d1 mysql delimiter inline", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE orders(id INT); DELIMITER ;;\n", wantErr: true},
		{name: "d1 postgres copy", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE orders(id INT);\nCOPY \"orders\" (id) FROM stdin;\n", wantErr: true},
		{name: "d1 empty export", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\n", wantErr: true},
		{name: "d1 missing dialect", dbType: config.CloudflareD1, payload: "CREATE TABLE users(id INTEGER);\nINSERT INTO users VALUES(1);\n", wantErr: true},
		{name: "d1 conflicting dialect", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE users(id INT) ENGINE=InnoDB;\n", wantErr: true},
		{name: "d1 conflicting options before engine", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE users(id INT) DEFAULT CHARSET=utf8mb4 ENGINE=InnoDB;\n", wantErr: true},
		{name: "d1 mysql charset without equals", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE users(id INT) DEFAULT CHARSET utf8mb4 ENGINE=InnoDB;", wantErr: true},
		{name: "d1 mysql bare charset", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE users(id INT) CHARSET utf8mb4 ENGINE=InnoDB;", wantErr: true},
		{name: "d1 mysql later character set", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE cars(id INT); CREATE TABLE IF NOT EXISTS store . `user; data`(id INT) CHARACTER SET utf8mb4 ENGINE = InnoDB;", wantErr: true},
		{name: "d1 mysql row format", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE users(id INT) ROW_FORMAT=DYNAMIC ENGINE=InnoDB;", wantErr: true},
		{name: "d1 mysql table comment", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE users(id INT) COMMENT='names' ENGINE=InnoDB;", wantErr: true},
		{name: "d1 bare default after constraint", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE users(id TEXT CHECK(length(id)>0) DEFAULT charset);"},
		{name: "d1 charset table alias", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE cars(engine TEXT); CREATE VIEW v AS SELECT * FROM (SELECT * FROM cars) charset WHERE engine = 'diesel';"},
		{name: "d1 charset alias in select", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE TABLE result AS SELECT * FROM (SELECT 'diesel' AS engine) charset WHERE engine = 'diesel';"},
		{name: "d1 sqlite collation", dbType: config.CloudflareD1, payload: "PRAGMA defer_foreign_keys=TRUE;\nCREATE VIEW names AS SELECT lower(name) COLLATE nocase FROM users;"},
		{name: "html is not mysql", dbType: config.MySQL, payload: "<html><body>upstream error</body></html>", wantErr: true},
		{name: "sqlite header is not mysql", dbType: config.MySQL, payload: "PRAGMA foreign_keys=OFF;\nBEGIN TRANSACTION;\nCOMMIT;\n", wantErr: true},
		{name: "comments are not d1 sql", dbType: config.CloudflareD1, payload: "-- export completed without a payload\n", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "native.sql")
			if err := os.WriteFile(path, []byte(test.payload), 0o600); err != nil {
				t.Fatal(err)
			}
			err := verifyNativeBackup(context.Background(), &config.ConnectionConfig{Type: test.dbType}, path)
			if test.wantErr && err == nil {
				t.Fatal("verifyNativeBackup() accepted a structurally invalid logical artifact")
			}
			if !test.wantErr && err != nil {
				t.Fatalf("verifyNativeBackup() error = %v", err)
			}
			if test.dbType == config.CloudflareD1 {
				manifest := ArtifactManifest{Engine: test.dbType, Format: string(FormatSQLiteSQL), Compression: CompressionNone}
				manifest.SizeBytes, manifest.SHA256 = int64(len(test.payload)), fmt.Sprintf("%x", sha256.Sum256([]byte(test.payload)))
				if err := verifyLocalCopyCandidate(t.Context(), localCopyCandidate{artifactPath: path, manifest: manifest}); (err != nil) != test.wantErr {
					t.Fatalf("recovery copy disagrees with native verification: %v", err)
				}
				inspection, err := Inspect(t.Context(), path, InspectOptions{})
				if err != nil {
					t.Fatal(err)
				}
				if (inspection.Format == FormatSQLiteSQL && inspection.Engine == config.SQLite) == test.wantErr {
					t.Fatalf("unexpected inspection: %s/%s", inspection.Format, inspection.Engine)
				}
			}
		})
	}
}
