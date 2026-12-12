package store

import (
	"errors"
	"strings"
)

const rankAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

const rankBase = len(rankAlphabet)

var ErrRankOrder = errors.New("rank bounds out of order")

var ErrRankAlphabet = errors.New("rank contains a character outside 0-9A-Za-z")

func rankDigit(c byte) int { return strings.IndexByte(rankAlphabet, c) }

func ValidRank(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if rankDigit(s[i]) < 0 {
			return false
		}
	}
	return true
}

func RankBetween(lo, hi string) (string, error) {
	if lo != "" && !ValidRank(lo) {
		return "", ErrRankAlphabet
	}
	if hi != "" && !ValidRank(hi) {
		return "", ErrRankAlphabet
	}
	if lo != "" && hi != "" && lo >= hi {
		return "", ErrRankOrder
	}

	var out []byte
	for i := 0; ; i++ {
		low := 0
		if i < len(lo) {
			low = rankDigit(lo[i])
		}
		high := rankBase
		if hi != "" && i < len(hi) {
			high = rankDigit(hi[i])
		}
		if high-low > 1 {
			return string(append(out, rankAlphabet[low+(high-low)/2])), nil
		}
		if i < len(lo) {
			out = append(out, lo[i])
		} else {
			out = append(out, rankAlphabet[0])
		}
	}
}
