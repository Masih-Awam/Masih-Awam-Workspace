package projectdb

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Ident quotes a name as a SQL identifier, refusing what cannot be one. Both engines quote with double quotes and
// escape a quote by doubling it.
func Ident(name string, maxBytes int) (string, error) {
	switch {
	case name == "":
		return "", fmt.Errorf("a name is empty")
	case len(name) > maxBytes:
		return "", fmt.Errorf("%q is longer than %d bytes", name, maxBytes)
	case HasControl(name):
		return "", fmt.Errorf("a name contains a control character")
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`, nil
}

var (
	integerRe  = regexp.MustCompile(`^-?\d+$`)
	decimalRe  = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	dateRe     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	timeRe     = regexp.MustCompile(`^\d{2}:\d{2}(:\d{2})?$`)
	dateTimeRe = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2}(:\d{2})?)$`)
)

// Literal turns a column's default value into a SQL literal, checked against the column's type. Nothing from the value
// is ever placed in SQL unchecked: text is escaped, everything else must match a strict pattern. The two words are what
// the engine calls a true and a false boolean.
func Literal(c Column, yes, no string) (string, error) {
	v := c.Default
	if v == "" {
		return "", nil
	}
	bad := func() (string, error) {
		return "", fmt.Errorf("the default value %q of column %q does not fit its type", v, c.Name)
	}
	switch c.Type {
	case "text", "email", "phoneNumber":
		if strings.ContainsRune(v, 0) || (c.Length > 0 && len([]rune(v)) > c.Length) {
			return bad()
		}
		return "'" + strings.ReplaceAll(v, "'", "''") + "'", nil
	case "integer":
		if _, err := strconv.ParseInt(v, 10, 32); err != nil || !integerRe.MatchString(v) {
			return bad()
		}
		return v, nil
	case "longInteger":
		if _, err := strconv.ParseInt(v, 10, 64); err != nil || !integerRe.MatchString(v) {
			return bad()
		}
		return v, nil
	case "decimal", "currency":
		if !decimalRe.MatchString(v) || len(v) > 40 {
			return bad()
		}
		return v, nil
	case "boolean":
		switch v {
		case "True":
			return yes, nil
		case "False":
			return no, nil
		}
		return bad()
	case "date":
		if !dateRe.MatchString(v) {
			return bad()
		}
		return "'" + v + "'", nil
	case "time":
		if !timeRe.MatchString(v) {
			return bad()
		}
		return "'" + v + "'", nil
	case "dateTime":
		m := dateTimeRe.FindStringSubmatch(v)
		if m == nil {
			return bad()
		}
		return "'" + m[1] + " " + m[2] + "'", nil
	}
	// Binary and references cannot have a typed-in default.
	return "", nil
}
