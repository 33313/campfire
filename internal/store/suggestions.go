package store

import (
	"context"
	"database/sql/driver"
	"strings"
	"unicode"

	"modernc.org/sqlite"
)

func matchScore(foldedID, title, description, foldedQuery string) int64 {
	if foldedID == foldedQuery {
		return 5
	}
	title = foldText(title)
	if strings.HasPrefix(title, foldedQuery) {
		return 4
	}
	if strings.Contains(title, foldedQuery) {
		previousWord := true
		for i, r := range title {
			if !previousWord && strings.HasPrefix(title[i:], foldedQuery) {
				return 3
			}
			previousWord = unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)
		}
		return 2
	}
	if strings.Contains(foldedID, foldedQuery) || strings.Contains(foldText(description), foldedQuery) {
		return 1
	}
	return 0
}

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("campfire_suggestion_score", 4,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			return matchScore(args[0].(string), args[1].(string), args[2].(string), args[3].(string)), nil
		})
}

const suggestionScore = `campfire_suggestion_score(ot.short_code_folded || '-' || i.number, i.title, i.description, ?)`

func SuggestItems(ctx context.Context, q Q, f ItemFilter, query string, limit int) ([]Item, error) {
	clause, args := f.where()
	args = append([]any{foldText(query)}, args...)
	// ast-grep-ignore: no-comment-go
	// LIMIT -1 keeps SQLite from flattening scored and evaluating each matching item twice.
	return queryList(ctx, q, scanItem, `WITH scored AS (
		SELECT i.id, `+suggestionScore+` AS score`+filterJoins+clause+` LIMIT -1
	), ranked AS (
		SELECT id, score FROM scored WHERE score > 0
		ORDER BY score DESC, id DESC LIMIT ?
	)
	SELECT `+f.columns()+itemJoins+`
	JOIN ranked ON ranked.id = i.id
	ORDER BY ranked.score DESC, i.id DESC`, append(args, limit)...)
}
