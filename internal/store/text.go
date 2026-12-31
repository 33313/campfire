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
	for i := 0; i < len(s); i++ {
		if s[i] > unicode.MaxASCII {
			return strings.Map(func(r rune) rune { return unicode.ToLower(unicode.ToUpper(r)) }, s)
		}
	}
	return strings.ToLower(s)
}

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("campfire_fold", 1,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			return Fold(args[0].(string)), nil
		})
	sqlite.MustRegisterDeterministicScalarFunction("campfire_contains", 2,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			return strings.Contains(foldText(args[0].(string)), foldText(args[1].(string))), nil
		})
}
