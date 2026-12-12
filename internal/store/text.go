package store

import "strings"

func Fold(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
