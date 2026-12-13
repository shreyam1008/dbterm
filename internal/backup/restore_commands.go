package backup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/shreyam1008/dbterm/internal/config"
)

const restoreOutputTailBytes = 64 << 10

type restoreInvocation struct {
	label     string
	toolPath  string
	args      []string
	env       []string
	inputPath string
	importing bool
	emit      func(string)
}

var runRestoreInvocation = defaultRunRestoreInvocation

func executePostgresArchiveRestore(ctx context.Context, plan *RestorePlan, payloadPath string, emit func(string)) error {
	args := append(postgresArchiveRestoreArgs(plan), payloadPath)
	invocation, cleanup, err := preparePostgresInvocation(&plan.Target, "pg_restore", args, filepath.Dir(payloadPath))
	if err != nil {
		return err
	}
	defer cleanup()

	emitRestore(emit, "Running pg_restore with the verified staged archive")
	return runRestoreInvocation(ctx, invocation)
}

func executePostgresSQLRestore(ctx context.Context, plan *RestorePlan, payloadPath string, emit func(string)) error {
	if err := validatePostgresSQLForRestore(ctx, payloadPath, plan.Target.Database); err != nil {
		return err
	}
	invocation, cleanup, err := preparePostgresInvocation(&plan.Target, "psql", postgresSQLRestoreArgs(plan, payloadPath), filepath.Dir(payloadPath))
	if err != nil {
		return err
	}
	defer cleanup()

	emitRestore(emit, "Running psql with the verified staged SQL file")
	return runRestoreInvocation(ctx, invocation)
}

func executeMySQLRestore(ctx context.Context, plan *RestorePlan, payloadPath string, emit func(string)) error {
	if err := validateMySQLSQLForRestore(ctx, payloadPath, plan.Target.Database); err != nil {
		return err
	}
	invocation, cleanup, err := prepareMySQLInvocation(plan, payloadPath, filepath.Dir(payloadPath))
	if err != nil {
		return err
	}
	defer cleanup()

	emitRestore(emit, "Running "+filepath.Base(invocation.toolPath)+" with the verified staged SQL file")
	return runRestoreInvocation(ctx, invocation)
}

func preparePostgresInvocation(target *config.ConnectionConfig, client string, args []string, credentialDir string) (restoreInvocation, func(), error) {
	tool, err := requireClientTool(client)
	if err != nil {
		return restoreInvocation{}, nil, err
	}
	passwordFile, cleanup, err := writePGPassFile(credentialDir, target)
	if err != nil {
		return restoreInvocation{}, nil, err
	}
	return restoreInvocation{
		label: client, toolPath: tool, args: args, env: postgresRestoreEnvironment(target, passwordFile),
	}, cleanup, nil
}

func prepareMySQLInvocation(plan *RestorePlan, payloadPath, credentialDir string) (restoreInvocation, func(), error) {
	// New MariaDB dumps start with a sandbox directive older mysql clients
	// cannot parse. Check the staged header, not the filename.
	maria := false
	if file, err := os.Open(payloadPath); err == nil {
		var header [512]byte
		n, _ := file.Read(header[:])
		_ = file.Close()
		maria = bytes.HasPrefix(header[:n], []byte("/*M!999999\\-")) || bytes.HasPrefix(header[:n], []byte("-- MariaDB dump"))
	}
	tool, err := mysqlFamilyTool("mysql", "mariadb", maria)
	if err != nil {
		return restoreInvocation{}, nil, err
	}
	defaultsFile, cleanup, err := writeMySQLDefaultsFile(credentialDir, plan.Target.Password)
	if err != nil {
		return restoreInvocation{}, nil, err
	}
	environment := environmentWithout(os.Environ(), "MYSQL_PWD")
	environment = append(environment, "LC_ALL=C")
	return restoreInvocation{
		label: "mysql", toolPath: tool, args: mysqlRestoreArgs(plan, defaultsFile), env: environment, inputPath: payloadPath,
	}, cleanup, nil
}

// ImportSQL runs trusted local SQL or a PostgreSQL archive using the same
// client settings and private credential files as Backup Center restore.
func ImportSQL(ctx context.Context, target config.ConnectionConfig, path string, postgresArchive, stopOnError bool, emit func(string)) error {
	if target.ReadOnly {
		return fmt.Errorf("SQL import is disabled for profiles marked read-only")
	}
	if strings.TrimSpace(target.Database) == "" {
		return fmt.Errorf("select a target database before importing SQL")
	}
	target.Host = nonEmpty(target.Host, "localhost")
	target.Port = defaultPort(&target)
	if target.Type == config.PostgreSQL && strings.TrimSpace(target.SSLMode) == "" {
		target.SSLMode = os.Getenv("PGSSLMODE")
	}
	plan := &RestorePlan{Target: target, Options: RestoreOptions{StopOnError: stopOnError}}
	var invocation restoreInvocation
	var cleanup func()
	var err error
	switch target.Type {
	case config.PostgreSQL:
		if postgresArchive {
			args := append(postgresArchiveRestoreArgs(plan), path)
			invocation, cleanup, err = preparePostgresInvocation(&target, "pg_restore", args, "")
		} else {
			invocation, cleanup, err = preparePostgresInvocation(&target, "psql", postgresSQLRestoreArgs(plan, path), "")
		}
	case config.MySQL:
		invocation, cleanup, err = prepareMySQLInvocation(plan, path, "")
	default:
		return fmt.Errorf("SQL import is not supported for %s", target.TypeLabel())
	}
	if err != nil {
		return err
	}
	defer cleanup()

	invocation.importing = true
	if target.Password == "" {
		// Profiles without a stored password may use the client's existing
		// authentication setup. A saved password still takes precedence and
		// reaches the client only through the private credential file.
		passwordEnv := "PGPASSWORD"
		if target.Type == config.MySQL {
			passwordEnv = "MYSQL_PWD"
		} else if passfile, ok := os.LookupEnv("PGPASSFILE"); ok {
			invocation.env = append(invocation.env, "PGPASSFILE="+passfile)
		}
		if password, ok := os.LookupEnv(passwordEnv); ok {
			invocation.env = append(invocation.env, passwordEnv+"="+password)
			target.Password = password // Use the same redaction for an inherited password.
		}
	}
	if emit != nil {
		emit("Running " + invocation.label)
		invocation.emit = func(line string) {
			emit(redactConnectionError(errors.New(line), &target).Error())
		}
	}
	return redactConnectionError(runRestoreInvocation(ctx, invocation), &target)
}

func postgresArchiveRestoreArgs(plan *RestorePlan) []string {
	target := &plan.Target
	args := []string{
		"--host", target.Host,
		"--port", target.Port,
		"--username", target.User,
		"--dbname", postgresDatabaseArg(target.Database),
		"--no-password",
		"--no-owner",
		"--no-privileges",
	}
	if plan.Options.StopOnError {
		args = append(args, "--exit-on-error")
	}
	if plan.Options.SingleTransaction {
		args = append(args, "--single-transaction")
	}
	if plan.Options.Mode == RestoreModeClean {
		args = append(args, "--clean", "--if-exists")
	}
	return args
}

func postgresSQLRestoreArgs(plan *RestorePlan, payloadPath string) []string {
	target := &plan.Target
	args := []string{
		"--host", target.Host,
		"--port", target.Port,
		"--username", target.User,
		"--dbname", postgresDatabaseArg(target.Database),
		"--no-password",
		"--no-psqlrc",
	}
	if plan.Options.StopOnError {
		args = append(args, "--set", "ON_ERROR_STOP=on")
	}
	if plan.Options.SingleTransaction {
		args = append(args, "--single-transaction")
	}
	return append(args, "--file", payloadPath)
}

func mysqlRestoreArgs(plan *RestorePlan, defaultsFile string) []string {
	target := &plan.Target
	args := make([]string, 0, 12)
	if defaultsFile != "" {
		// The mysql client only recognizes this option before every other flag.
		args = append(args, "--defaults-extra-file="+defaultsFile)
	}
	args = append(args,
		"--batch",
		"--binary-mode",
		"--protocol=TCP",
		"--host="+target.Host,
		"--port="+target.Port,
		"--user="+target.User,
		"--database="+target.Database,
		"--default-character-set=utf8mb4",
		"--local-infile=0",
		"--skip-auto-rehash",
		"--disable-pager",
	)
	if !plan.Options.StopOnError {
		args = append(args, "--force")
	}
	return args
}

func postgresRestoreEnvironment(target *config.ConnectionConfig, passwordFile string) []string {
	environment := environmentWithout(os.Environ(), "PGPASSWORD", "PGPASSFILE", "PGSSLMODE")
	environment = append(environment, "LC_ALL=C")
	if passwordFile != "" {
		environment = append(environment, "PGPASSFILE="+passwordFile)
	}
	if strings.TrimSpace(target.SSLMode) != "" {
		environment = append(environment, "PGSSLMODE="+strings.TrimSpace(target.SSLMode))
	}
	return environment
}

func environmentWithout(environment []string, names ...string) []string {
	filtered := make([]string, 0, len(environment))
	for _, entry := range environment {
		key, _, found := strings.Cut(entry, "=")
		remove := false
		if found {
			for _, name := range names {
				if strings.EqualFold(key, name) {
					remove = true
					break
				}
			}
		}
		if !remove {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

func defaultRunRestoreInvocation(ctx context.Context, invocation restoreInvocation) error {
	cmd := exec.CommandContext(ctx, invocation.toolPath, invocation.args...)
	// CommandContext reports an exit error for a killed client. Distinguish
	// that from an independent client error racing a late cancel request.
	var killed atomic.Bool
	kill := cmd.Cancel
	cmd.Cancel = func() error {
		err := kill()
		killed.Store(err == nil)
		return err
	}
	cmd.Env = invocation.env
	if invocation.inputPath != "" {
		input, err := os.Open(invocation.inputPath)
		if err != nil {
			return fmt.Errorf("open SQL input: %w", err)
		}
		defer input.Close()
		cmd.Stdin = input
	}
	tail := &restoreTailBuffer{limit: restoreOutputTailBytes}
	var output io.Writer = tail
	var lines *clientLineOutput
	if invocation.emit != nil {
		lines = &clientLineOutput{emit: invocation.emit}
		output = io.MultiWriter(tail, lines)
	}
	cmd.Stdout, cmd.Stderr = output, output
	err := cmd.Run()
	if lines != nil && len(lines.line) > 0 {
		lines.flush()
	}
	if err == nil {
		return nil
	}
	operation := "restore"
	if invocation.importing {
		operation = "import"
	}
	if killed.Load() {
		err = ctx.Err()
	}
	if errors.Is(err, context.Canceled) {
		return fmt.Errorf("%s %s canceled: %w", invocation.label, operation, context.Canceled)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%s %s timed out: %w", invocation.label, operation, context.DeadlineExceeded)
	}
	detail := strings.TrimSpace(tail.String())
	if detail == "" {
		detail = err.Error()
	}
	return fmt.Errorf("%s %s failed: %s", invocation.label, operation, detail)
}

// A client can print arbitrarily long lines. Keep draining its output and
// show a bounded preview per line, without stopping the running command.
type clientLineOutput struct {
	emit    func(string)
	line    []byte
	clipped bool
}

func (output *clientLineOutput) Write(data []byte) (int, error) {
	size := len(data)
	for len(data) != 0 {
		part, rest, complete := bytes.Cut(data, []byte{'\n'})
		const maxLineBytes = 8192
		fit := min(len(part), maxLineBytes-len(output.line))
		output.line = append(output.line, part[:fit]...)
		output.clipped = output.clipped || fit < len(part)
		if complete {
			output.flush()
		}
		data = rest
	}
	return size, nil
}

func (output *clientLineOutput) flush() {
	line := strings.TrimSuffix(string(output.line), "\r")
	if output.clipped {
		line += " … (truncated)"
	}
	output.emit(line)
	output.line = output.line[:0]
	output.clipped = false
}

type restoreTailBuffer struct {
	data  []byte
	limit int
}

func (buffer *restoreTailBuffer) Write(data []byte) (int, error) {
	written := len(data)
	if buffer.limit <= 0 || written == 0 {
		return written, nil
	}
	if len(data) >= buffer.limit {
		buffer.data = append(buffer.data[:0], data[len(data)-buffer.limit:]...)
		return written, nil
	}
	overflow := len(buffer.data) + len(data) - buffer.limit
	if overflow > 0 {
		copy(buffer.data, buffer.data[overflow:])
		buffer.data = buffer.data[:len(buffer.data)-overflow]
	}
	buffer.data = append(buffer.data, data...)
	return written, nil
}

func (buffer *restoreTailBuffer) String() string {
	return string(buffer.data)
}

var _ io.Writer = (*restoreTailBuffer)(nil)
