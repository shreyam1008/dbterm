package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestImportSQLUsesNativeRestoreSettings(t *testing.T) {
	t.Setenv("PGPASSWORD", "ambient-fixture-password")
	t.Setenv("PGPASSFILE", "ambient-fixture-pgpass")
	t.Setenv("PGSSLMODE", "verify-full")
	originalFind, originalRun := findRestoreTool, runRestoreInvocation
	t.Cleanup(func() { findRestoreTool, runRestoreInvocation = originalFind, originalRun })
	findRestoreTool = func(name string) (string, error) { return name, nil }
	input := filepath.Join(t.TempDir(), "trusted-input")

	t.Run("PostgreSQL archive uses a saved password without cleaning", func(t *testing.T) {
		target := restorePostgresTarget()
		target.Password = "saved-fixture-password"
		var privatePath string
		runRestoreInvocation = func(_ context.Context, received restoreInvocation) error {
			if received.label != "pg_restore" || !slices.Contains(received.args, "--exit-on-error") ||
				slices.Contains(received.args, "--clean") || !slices.Contains(received.args, input) {
				t.Fatalf("archive import args = %v", received.args)
			}
			privatePath = environmentValue(received.env, "PGPASSFILE")
			if privatePath == "" || privatePath == "ambient-fixture-pgpass" || environmentValue(received.env, "PGPASSWORD") != "" {
				t.Fatal("archive import did not prefer the private password file")
			}
			if environmentValue(received.env, "PGSSLMODE") != target.SSLMode {
				t.Fatal("archive import did not prefer the profile TLS mode")
			}
			if file := mustReadRestoreFile(t, privatePath); !strings.Contains(string(file), target.Password) {
				t.Fatal("private credential file did not contain the configured credential")
			}
			received.emit("client repeated " + target.Password)
			return fmt.Errorf("client repeated %s: %w", target.Password, context.Canceled)
		}
		var messages []string
		err := ImportSQL(t.Context(), target, input, true, true, func(line string) { messages = append(messages, line) })
		if !errors.Is(err, context.Canceled) || strings.Contains(err.Error()+" "+strings.Join(messages, " "), target.Password) {
			t.Fatalf("import cancellation or redaction failed: %v, %v", err, messages)
		}
		if _, err := os.Stat(privatePath); !os.IsNotExist(err) {
			t.Fatalf("private import credential was not removed: %v", err)
		}
	})

	t.Run("PostgreSQL SQL retains explicitly configured ambient credentials", func(t *testing.T) {
		target := restorePostgresTarget()
		target.Password = ""
		target.SSLMode = ""
		runRestoreInvocation = func(_ context.Context, received restoreInvocation) error {
			if received.label != "psql" || !slices.Contains(received.args, "--no-psqlrc") ||
				environmentValue(received.env, "PGPASSWORD") != "ambient-fixture-password" ||
				environmentValue(received.env, "PGPASSFILE") != "ambient-fixture-pgpass" ||
				environmentValue(received.env, "PGSSLMODE") != "verify-full" {
				t.Fatal("plain SQL import did not retain ambient authentication and TLS settings")
			}
			return nil
		}
		if err := ImportSQL(t.Context(), target, input, false, false, nil); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("MySQL SQL can continue after errors", func(t *testing.T) {
		runRestoreInvocation = func(_ context.Context, received restoreInvocation) error {
			if received.label != "mysql" || received.inputPath != input {
				t.Fatalf("MySQL invocation did not stream the SQL file: %q, %q", received.label, received.inputPath)
			}
			for _, option := range []string{"--force", "--local-infile=0", "--default-character-set=utf8mb4", "--binary-mode"} {
				if !slices.Contains(received.args, option) {
					t.Errorf("MySQL import is missing %s: %v", option, received.args)
				}
			}
			return context.DeadlineExceeded
		}
		if err := ImportSQL(t.Context(), restoreMySQLTarget(), input, false, false, nil); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("import error = %v, want deadline exceeded", err)
		}
	})
}

func TestRestoreClientFailureSurvivesCancelDuringOutputFlush(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("requires a shell for the failing client fixture")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err = defaultRunRestoreInvocation(ctx, restoreInvocation{
		label: "client", toolPath: sh, args: []string{"-c", "printf 'duplicate record' >&2; exit 1"},
		// With no trailing newline the last diagnostic is delivered after Wait.
		emit: func(string) { cancel() },
	})
	if ctx.Err() == nil || err == nil || errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "duplicate record") {
		t.Fatalf("late cancellation hid the client failure: %v", err)
	}
}

func TestClientLineOutputDrainsAfterLongLine(t *testing.T) {
	var lines []string
	output := clientLineOutput{emit: func(line string) { lines = append(lines, line) }}
	_, _ = output.Write([]byte(strings.Repeat("a", 16*1024)))
	_, _ = output.Write([]byte("\nnext line\r\n"))
	if len(lines) != 2 || !strings.HasSuffix(lines[0], "(truncated)") || lines[1] != "next line" {
		t.Fatal("overlong output obscured the following line or lost its truncation marker")
	}
}
