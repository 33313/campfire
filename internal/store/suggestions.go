package store

import (
	"context"
	"database/sql/driver"
	"strings"
	"unicode"

	"modernc.org/sqlite"
)

func matchScore(identifier, title, description, query string) int64 {
	identifier = foldText(identifier)
	if identifier == query {
		return 5
	}
	title = foldText(title)
	if strings.HasPrefix(title, query) {
		return 4
	}
	if strings.Contains(title, query) {
		previousWord := true
		for i, r := range title {
			if !previousWord && strings.HasPrefix(title[i:], query) {
				return 3
			}
			previousWord = unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)
		}
		return 2
	}
	if strings.Contains(identifier, query) || strings.Contains(foldText(description), query) {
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

const suggestionScore = `campfire_suggestion_score(ot.short_code || '-' || i.number, i.title, i.description, ?)`
const matchedRank = `max(1, campfire_suggestion_score(ot.short_code || '-' || i.number, i.title, '', ?))`

func SuggestItems(ctx context.Context, q Q, f ItemFilter, query string, limit int) ([]Item, error) {
	f.Text = query
	clause, args := f.where()
	args = append([]any{foldText(query)}, args...)
	return queryList(ctx, q, scanItem, `WITH matches AS (
		SELECT i.id, `+matchedRank+` AS score`+filterJoins+clause+`
		ORDER BY score DESC, i.id DESC LIMIT ?
	)
	SELECT `+f.columns()+itemJoins+`
	JOIN matches ON matches.id = i.id
	ORDER BY matches.score DESC, i.id DESC`, append(args, limit)...)
}
