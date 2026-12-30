package store

import (
	"database/sql/driver"
	"strings"
	"unicode"

	"modernc.org/sqlite"
)

func Fold(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func foldText(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case 'A' <= r && r <= 'Z':
			return r + 'a' - 'A'
		case r <= unicode.MaxASCII:
			return r
		}
		return unicode.ToLower(unicode.ToUpper(r))
	}, s)
}

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("campfire_contains", 2,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			return strings.Contains(foldText(args[0].(string)), foldText(args[1].(string))), nil
		})
}
