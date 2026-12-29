package store

import (
	"errors"
	"strings"
)

const rankAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

const rankBase = len(rankAlphabet)

const (
	rankWidth  = 5
	rankSlots  = rankBase * rankBase * rankBase * rankBase * rankBase
	rankMiddle = rankSlots / 2
	MaxRank    = 24
)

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

func rankSlot(rank string) int {
	slot := 0
	for i := range rankWidth {
		slot *= rankBase
		if i < len(rank) {
			slot += rankDigit(rank[i])
		}
	}
	return slot
}

func rankAt(slot int) string {
	var digits [rankWidth]byte
	for i := rankWidth - 1; i >= 0; i-- {
		digits[i] = rankAlphabet[slot%rankBase]
		slot /= rankBase
	}
	return strings.TrimRight(string(digits[:]), rankAlphabet[:1])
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
	switch {
	case lo == "" && hi == "":
		return rankAt(rankMiddle), nil
	case hi == "" && rankSlot(lo) < rankSlots-1:
		return rankAt(rankSlot(lo) + 1), nil
	case lo == "" && rankSlot(hi) > 1:
		return rankAt(rankSlot(hi) - 1), nil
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
