// Package readsql provides the single-statement policy shared by the
// selected-query action and the local MCP server.
package readsql

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/shreyam1008/dbterm/internal/config"
)

var safeIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_$]*$`)

func SimpleIdentifier(s string) bool { return safeIdentifier.MatchString(s) }

var forbiddenSQLWords = map[string]struct{}{
	"ALTER": {}, "ANALYZE": {}, "ATTACH": {}, "BEGIN": {}, "CALL": {},
	"COMMIT": {}, "COPY": {}, "CREATE": {}, "DEALLOCATE": {}, "DELETE": {},
	"DETACH": {}, "DO": {}, "DROP": {}, "EXEC": {}, "EXECUTE": {},
	"GRANT": {}, "INSERT": {}, "INSTALL": {}, "INTO": {}, "LOAD": {},
	"LOCK": {}, "MERGE": {}, "PREPARE": {}, "REINDEX": {}, "RELEASE": {},
	"REPLACE": {}, "RESET": {}, "REVOKE": {}, "ROLLBACK": {}, "SAVEPOINT": {},
	"SET": {}, "TRUNCATE": {}, "UPDATE": {}, "UPSERT": {}, "VACUUM": {},
}

var noArgumentPragmas = map[string]struct{}{
	"COLLATION_LIST": {}, "COMPILE_OPTIONS": {}, "DATABASE_LIST": {},
	"FOREIGN_KEYS": {}, "TABLE_LIST": {},
}

var identifierArgumentPragmas = map[string]struct{}{
	"FOREIGN_KEY_LIST": {}, "INDEX_INFO": {}, "INDEX_LIST": {},
	"INDEX_XINFO": {}, "TABLE_INFO": {}, "TABLE_XINFO": {},
}

// Explain builds a non-ANALYZE plan for one read. Keep the validation and
// engine-specific prefix together for both terminal and MCP callers.
func Explain(query string, maxBytes int, dbType config.DBType) (string, error) {
	if err := Validate(query, maxBytes, dbType, true); err != nil {
		return "", err
	}
	prefix := "EXPLAIN "
	switch dbType {
	case config.SQLite, config.Turso, config.CloudflareD1:
		prefix = "EXPLAIN QUERY PLAN "
	}
	return prefix + strings.TrimSuffix(strings.TrimSpace(query), ";"), nil
}

// Validate intentionally accepts a small, auditable SQL surface.
// The database's read-only transaction/credential is still the final safety
// boundary because SQL functions can have side effects that syntax alone
// cannot determine.
func Validate(query string, maxBytes int, dbType config.DBType, explainOnly bool) error {
	if strings.TrimSpace(query) == "" {
		return fmt.Errorf("SQL is required")
	}
	if len(query) > maxBytes {
		return fmt.Errorf("SQL exceeds the %d-byte limit", maxBytes)
	}
	cleaned, statements, err := lexSQL(query, dbType)
	if err != nil {
		return err
	}
	if statements > 1 {
		return fmt.Errorf("only one SQL statement is allowed")
	}
	words := sqlWords(cleaned)
	if len(words) == 0 {
		return fmt.Errorf("SQL statement is empty")
	}
	if explainOnly && words[0] != "SELECT" && words[0] != "WITH" && words[0] != "VALUES" {
		return fmt.Errorf("only SELECT, WITH SELECT, or VALUES can be explained")
	}
	switch words[0] {
	case "SELECT", "WITH", "VALUES":
	case "EXPLAIN":
		if len(words) < 2 || (words[1] != "SELECT" && words[1] != "WITH" && words[1] != "VALUES") {
			return fmt.Errorf("EXPLAIN is limited to SELECT, WITH SELECT, or VALUES")
		}
	case "PRAGMA":
		if err := validatePragma(cleaned, words); err != nil {
			return err
		}
	default:
		return fmt.Errorf("statement type %s is not allowed; use SELECT, WITH SELECT, VALUES, EXPLAIN SELECT, or an introspection PRAGMA", words[0])
	}
	for _, word := range words[1:] {
		if _, forbidden := forbiddenSQLWords[word]; forbidden {
			return fmt.Errorf("SQL keyword %s is not allowed by the read-only policy", word)
		}
	}
	return nil
}

func validatePragma(cleaned string, words []string) error {
	if strings.Contains(cleaned, "=") || len(words) < 2 {
		return fmt.Errorf("only read-only introspection PRAGMAs are allowed")
	}
	statement := strings.TrimSpace(cleaned)
	rest := strings.TrimSpace(statement[len("PRAGMA"):])
	nameEnd := strings.IndexAny(rest, " \t\r\n(")
	if nameEnd < 0 {
		nameEnd = len(rest)
	}
	name := strings.ToUpper(rest[:nameEnd])
	tail := strings.TrimSpace(rest[nameEnd:])
	if _, ok := noArgumentPragmas[name]; ok {
		if tail != "" {
			return fmt.Errorf("PRAGMA %s does not accept an argument in the read-only policy", name)
		}
		return nil
	}
	if _, ok := identifierArgumentPragmas[name]; !ok {
		return fmt.Errorf("PRAGMA %s is not in the read-only allowlist", name)
	}
	if len(tail) < 3 || tail[0] != '(' || tail[len(tail)-1] != ')' {
		return fmt.Errorf("PRAGMA %s requires one table or index identifier", name)
	}
	identifier := strings.TrimSpace(tail[1 : len(tail)-1])
	if len(identifier) >= 2 && ((identifier[0] == '"' && identifier[len(identifier)-1] == '"') || (identifier[0] == '`' && identifier[len(identifier)-1] == '`')) {
		identifier = identifier[1 : len(identifier)-1]
	}
	if !safeIdentifier.MatchString(identifier) {
		return fmt.Errorf("PRAGMA %s requires one safe table or index identifier", name)
	}
	return nil
}

// lexSQL removes comments and quoted contents while preserving identifiers.
// It also counts semicolon-separated statements outside quoted regions.
func lexSQL(input string, dbType config.DBType) (string, int, error) {
	var out strings.Builder
	statements := 1
	hasAfterSemicolon := false
	semicolonSeen := false
	for i := 0; i < len(input); {
		c := input[i]
		switch {
		case c == '-' && strings.HasPrefix(input[i:], "--") &&
			(dbType != config.MySQL || i+2 == len(input) || input[i+2] <= ' ' || input[i+2] == 0x7f):
			i += 2
			for i < len(input) && input[i] != '\n' {
				i++
			}
			out.WriteByte(' ')
		case c == '/' && i+1 < len(input) && input[i+1] == '*':
			mysqlExecutable := i+2 < len(input) && input[i+2] == '!'
			mariaDBExecutable := i+3 < len(input) && (input[i+2] == 'M' || input[i+2] == 'm') && input[i+3] == '!'
			if mysqlExecutable || mariaDBExecutable {
				return "", 0, fmt.Errorf("MySQL/MariaDB executable comments are not allowed")
			}
			i += 2
			depth := 1
			for i+1 < len(input) && depth > 0 {
				switch {
				case input[i] == '*' && input[i+1] == '/':
					depth--
					i += 2
				case dbType == config.PostgreSQL && input[i] == '/' && input[i+1] == '*':
					depth++
					i += 2
				default:
					i++
				}
			}
			if depth != 0 {
				return "", 0, fmt.Errorf("unterminated SQL block comment")
			}
			out.WriteByte(' ')
		case c == '#' && dbType == config.MySQL:
			for i < len(input) && input[i] != '\n' {
				i++
			}
			out.WriteByte(' ')
		case c == '\'' || c == '"' || c == '`':
			hasAfterSemicolon = hasAfterSemicolon || semicolonSeen
			quote := c
			backslashEscapes := quote == '\'' && (dbType == config.MySQL ||
				(dbType == config.PostgreSQL && i > 0 && (input[i-1] == 'e' || input[i-1] == 'E') &&
					(i == 1 || !postgresIdentifierByte(input[i-2]))))
			if quote != '\'' {
				out.WriteByte(quote)
			}
			i++
			closed := false
			for i < len(input) {
				if input[i] == quote {
					if i+1 < len(input) && input[i+1] == quote {
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				if input[i] == '\\' && backslashEscapes && i+1 < len(input) {
					i += 2
					continue
				}
				if quote != '\'' {
					out.WriteByte(input[i])
				}
				i++
			}
			if !closed {
				return "", 0, fmt.Errorf("unterminated quoted SQL value")
			}
			if quote != '\'' {
				out.WriteByte(quote)
			} else {
				out.WriteByte(' ')
			}
		case c == '$' && dbType == config.PostgreSQL:
			hasAfterSemicolon = hasAfterSemicolon || semicolonSeen
			delimiter := postgresDollarDelimiter(input, i)
			if delimiter == "" {
				out.WriteByte(c)
				i++
				continue
			}
			i += len(delimiter)
			end := strings.Index(input[i:], delimiter)
			if end < 0 {
				return "", 0, fmt.Errorf("unterminated dollar-quoted SQL value")
			}
			i += end + len(delimiter)
			out.WriteByte(' ')
		case c == ';':
			semicolonSeen = true
			i++
		case strings.ContainsRune(" \t\r\n\f\v", rune(c)):
			out.WriteByte(' ')
			i++
		default:
			hasAfterSemicolon = hasAfterSemicolon || semicolonSeen
			out.WriteByte(c)
			i++
		}
	}
	if hasAfterSemicolon {
		statements = 2
	}
	return out.String(), statements, nil
}

func postgresDollarDelimiter(input string, start int) string {
	if start > 0 && postgresIdentifierByte(input[start-1]) {
		return ""
	}
	for i := start + 1; i < len(input); i++ {
		c := input[i]
		if c == '$' {
			return input[start : i+1]
		}
		if !postgresIdentifierByte(c) || (i == start+1 && '0' <= c && c <= '9') {
			break
		}
	}
	return ""
}

func postgresIdentifierByte(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '_' || c == '$' || c >= 0x80
}

func sqlWords(cleaned string) []string {
	return strings.FieldsFunc(strings.ToUpper(cleaned), func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_')
	})
}
