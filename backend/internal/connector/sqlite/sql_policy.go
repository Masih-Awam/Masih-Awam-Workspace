package sqlite

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// sqlToken is a lexed SQL token. Quoted identifiers/string literals are kept
// distinct so keywords inside literals never affect the authorization decision.
type sqlToken struct {
	kind   byte // 'w' word, 'q' quoted, 's' string, 'p' punctuation, ';' semicolon
	upper  string
	quoted bool
}

func isSQLIdentStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }
func isSQLIdentPart(r rune) bool {
	return r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func lexSQLiteSQL(src string) ([]sqlToken, error) {
	var out []sqlToken
	for i := 0; i < len(src); {
		r := rune(src[i])
		if r < utf8RuneSelf {
			if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' || r == '\v' {
				i++
				continue
			}
			if r == '-' && i+1 < len(src) && src[i+1] == '-' {
				i += 2
				for i < len(src) && src[i] != '\n' {
					i++
				}
				continue
			}
			if r == '/' && i+1 < len(src) && src[i+1] == '*' {
				i += 2
				closed := false
				for i+1 < len(src) {
					if src[i] == '*' && src[i+1] == '/' {
						i += 2
						closed = true
						break
					}
					i++
				}
				if !closed {
					return nil, errors.New("unterminated SQL comment")
				}
				continue
			}
		}
		switch src[i] {
		case '\'':
			j := i + 1
			for j < len(src) {
				if src[j] == '\'' {
					if j+1 < len(src) && src[j+1] == '\'' {
						j += 2
						continue
					}
					j++
					break
				}
				j++
			}
			if j > len(src) || src[j-1] != '\'' {
				return nil, errors.New("unterminated SQL string literal")
			}
			out = append(out, sqlToken{kind: 's', upper: strings.ToUpper(src[i:j]), quoted: true})
			i = j
		case '"', '`', '[':
			quote := src[i]
			closeCh := quote
			if quote == '[' {
				closeCh = ']'
			}
			j := i + 1
			var b strings.Builder
			for j < len(src) {
				if src[j] == closeCh {
					if closeCh != ']' && j+1 < len(src) && src[j+1] == closeCh {
						b.WriteByte(closeCh)
						j += 2
						continue
					}
					j++
					break
				}
				b.WriteByte(src[j])
				j++
			}
			if j > len(src) || src[j-1] != closeCh {
				return nil, errors.New("unterminated quoted SQL identifier")
			}
			out = append(out, sqlToken{kind: 'q', upper: strings.ToUpper(b.String()), quoted: true})
			i = j
		case ';':
			out = append(out, sqlToken{kind: ';', upper: ";"})
			i++
		default:
			if src[i] >= 0x80 {
				rr, size := utf8.DecodeRuneInString(src[i:])
				if isSQLIdentStart(rr) {
					j := i + size
					for j < len(src) {
						rn, sz := utf8.DecodeRuneInString(src[j:])
						if !isSQLIdentPart(rn) {
							break
						}
						j += sz
					}
					out = append(out, sqlToken{kind: 'w', upper: strings.ToUpper(src[i:j])})
					i = j
					continue
				}
			} else if isSQLIdentStart(rune(src[i])) {
				j := i + 1
				for j < len(src) && src[j] < utf8RuneSelf && isSQLIdentPart(rune(src[j])) {
					j++
				}
				out = append(out, sqlToken{kind: 'w', upper: strings.ToUpper(src[i:j])})
				i = j
				continue
			}
			if src[i] >= '0' && src[i] <= '9' {
				j := i + 1
				for j < len(src) && ((src[j] >= '0' && src[j] <= '9') || src[j] == '.' || src[j] == 'x' || (src[j] >= 'a' && src[j] <= 'f') || (src[j] >= 'A' && src[j] <= 'F')) {
					j++
				}
				out = append(out, sqlToken{kind: 'w', upper: strings.ToUpper(src[i:j])})
				i = j
				continue
			}
			out = append(out, sqlToken{kind: 'p', upper: string(src[i])})
			i++
		}
	}
	return out, nil
}

const utf8RuneSelf = 0x80

var forbiddenSQLiteFileTokens = map[string]bool{
	"ATTACH": true, "DETACH": true, "VACUUM": true, "VIRTUAL": true,
	"LOAD_EXTENSION": true, "READFILE": true, "WRITEFILE": true, "EDIT": true,
	"FTS3_TOKENIZER": true, "ZIPFILE": true, "SQLITE_DBPAGE": true, "SQLITE_DBDATA": true,
}

var allowedReadOnlyPragmas = map[string]bool{
	"TABLE_INFO": true, "TABLE_XINFO": true, "TABLE_LIST": true, "INDEX_LIST": true,
	"INDEX_INFO": true, "INDEX_XINFO": true, "FOREIGN_KEY_LIST": true, "FOREIGN_KEY_CHECK": true,
	"INTEGRITY_CHECK": true, "QUICK_CHECK": true, "ENCODING": true, "USER_VERSION": true,
	"SCHEMA_VERSION": true, "PAGE_COUNT": true, "PAGE_SIZE": true, "FREELIST_COUNT": true,
	"COMPILE_OPTIONS": true, "FUNCTION_LIST": true, "MODULE_LIST": true, "PRAGMA_LIST": true,
	"COLLATION_LIST": true,
}

func isLParen(tok sqlToken) bool { return tok.kind == 'p' && tok.upper == "(" }

// validateSQLiteSQLFileIsolation rejects SQL that can access files outside the
// selected project database. It is enforced in addition to SQLite query_only/
// read-only mode and OS confinement so arbitrary read-only or read-write SQL
// cannot ATTACH/VACUUM INTO/load extensions/file virtual tables or write temp dirs.
func validateSQLiteSQLFileIsolation(sqlText string) error {
	if strings.ContainsRune(sqlText, 0) {
		return errors.New("SQL contains a NUL byte")
	}
	tokens, err := lexSQLiteSQL(sqlText)
	if err != nil {
		return fmt.Errorf("SQL rejected: %v", err)
	}
	if len(tokens) == 0 {
		return errors.New("SQL is empty")
	}
	// Exactly one statement (optional trailing semicolons are allowed).
	stmtEnd := len(tokens)
	for i, tok := range tokens {
		if tok.kind == ';' {
			stmtEnd = i
			break
		}
	}
	if stmtEnd == 0 {
		return errors.New("SQL statement is empty")
	}
	for i := stmtEnd + 1; i < len(tokens); i++ {
		if tokens[i].kind != ';' {
			return errors.New("multiple SQL statements are not permitted")
		}
	}
	// SQLite PRAGMA statements: only read-only introspection names without assignment.
	if tokens[0].kind == 'w' && tokens[0].upper == "PRAGMA" {
		if stmtEnd < 2 || tokens[1].kind != 'w' || !allowedReadOnlyPragmas[tokens[1].upper] {
			return errors.New("SQL PRAGMA statement is not permitted")
		}
		for i := 2; i < stmtEnd; i++ {
			if tokens[i].kind == 'p' && tokens[i].upper == "=" {
				return errors.New("SQL PRAGMA assignment is not permitted")
			}
		}
		return nil
	}
	// Statement keywords that access files or load code are forbidden anywhere.
	for i := 0; i < stmtEnd; i++ {
		tok := tokens[i]
		// Function calls: reject forbidden names even when quoted or schema-qualified.
		if i+1 < stmtEnd && isLParen(tokens[i+1]) && tok.kind != 's' && !tok.quoted {
			if forbiddenSQLiteFileTokens[tok.upper] {
				return fmt.Errorf("SQL function %s is not permitted", tok.upper)
			}
		}
		if tok.kind == 'w' {
			if tok.upper == "PRAGMA" {
				return errors.New("SQL PRAGMA is only allowed as a read-only top-level statement")
			}
			if forbiddenSQLiteFileTokens[tok.upper] {
				return fmt.Errorf("SQL keyword %s is not permitted", tok.upper)
			}
			if strings.HasPrefix(tok.upper, "PRAGMA_") {
				return errors.New("SQL pragma table-valued functions are not permitted")
			}
		}
		if tok.kind == 'q' && forbiddenSQLiteFileTokens[tok.upper] && i+1 < stmtEnd && isLParen(tokens[i+1]) {
			return fmt.Errorf("SQL function %s is not permitted", tok.upper)
		}
	}
	return nil
}
