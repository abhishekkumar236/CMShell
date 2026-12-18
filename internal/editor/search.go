package editor

import (
	"strings"
	"unicode/utf8"
)

// Match is one place where the search text was found. A query never contains a line
// break, so a match is always inside one line: Start.Row == End.Row.
type Match struct {
	Start, End Pos
}

// MatchesInLine returns every match of query in line row, left to right.
//
//	line "a-b-a", query "a" → cols 0–1 and 4–5
func (b *Buffer) MatchesInLine(row int, query string, caseSensitive bool) []Match {
	if query == "" {
		return nil
	}
	line, q := b.lines[row], query
	asciiFold := !caseSensitive && isASCII(q)
	if !caseSensitive && !asciiFold {
		// ToLower changes each character into exactly one character, so columns found in
		// the lowered line are the columns in the real line (byte offsets may differ).
		line, q = strings.ToLower(line), strings.ToLower(q)
	}
	qLen := utf8.RuneCountInString(q)
	var matches []Match
	col, rest := 0, line
	for {
		var i int
		if asciiFold {
			i = indexASCIIFold(rest, q)
		} else {
			i = strings.Index(rest, q)
		}
		if i < 0 {
			return matches
		}
		col += utf8.RuneCountInString(rest[:i])
		matches = append(matches, Match{Pos{row, col}, Pos{row, col + qLen}})
		col += qLen
		rest = rest[i+len(q):]
	}
}

// indexASCIIFold is strings.Index ignoring upper/lower case, for an ASCII query. It
// needs no lowered copy of the line, which makes Find in a huge file several times
// faster. (Non-ASCII letters never equal an ASCII one here.)
func indexASCIIFold(s, q string) int {
	lo, up := lower(q[0]), upper(q[0])
	nextLo, nextUp := -2, -2 // where lo and up next appear from i; -2 = not looked yet
	for i := 0; i+len(q) <= len(s); {
		// strings.IndexByte is very fast (it checks many bytes at once), so jump to the
		// next place the first letter appears, in either case.
		if nextLo != -1 && nextLo < i {
			nextLo = indexFrom(s, lo, i)
		}
		if nextUp != -1 && nextUp < i {
			nextUp = indexFrom(s, up, i)
		}
		switch {
		case nextLo < 0 && nextUp < 0:
			return -1
		case nextLo < 0:
			i = nextUp
		case nextUp < 0:
			i = nextLo
		default:
			i = min(nextLo, nextUp)
		}
		if i+len(q) > len(s) {
			return -1
		}
		j := 1
		for j < len(q) && lower(s[i+j]) == lower(q[j]) {
			j++
		}
		if j == len(q) {
			return i
		}
		i++
	}
	return -1
}

// indexFrom is the position of byte c in s at or after `from`, or -1.
func indexFrom(s string, c byte, from int) int {
	if i := strings.IndexByte(s[from:], c); i >= 0 {
		return from + i
	}
	return -1
}

func upper(c byte) byte {
	if 'a' <= c && c <= 'z' {
		return c - ('a' - 'A')
	}
	return c
}

func lower(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// FindNext returns the first match that starts at or after `from`, going around to the
// top of the file at the end. ok is false if there is no match anywhere.
func (b *Buffer) FindNext(query string, from Pos, caseSensitive bool) (m Match, ok bool) {
	n := len(b.lines)
	for i := range n + 1 { // n+1: the starting line again, for matches before `from`
		row := (from.Row + i) % n
		for _, m := range b.MatchesInLine(row, query, caseSensitive) {
			if i == 0 && m.Start.Col < from.Col {
				continue // before the cursor on its own line: found last, after going around
			}
			return m, true
		}
	}
	return Match{}, false
}

// FindPrev returns the last match that starts before `from`, going around to the end of
// the file at the top.
func (b *Buffer) FindPrev(query string, from Pos, caseSensitive bool) (m Match, ok bool) {
	n := len(b.lines)
	for i := range n + 1 {
		row := ((from.Row-i)%n + n) % n // Go's % keeps the sign, so add n to stay positive
		matches := b.MatchesInLine(row, query, caseSensitive)
		for j := len(matches) - 1; j >= 0; j-- {
			if i == 0 && matches[j].Start.Col >= from.Col {
				continue
			}
			return matches[j], true
		}
	}
	return Match{}, false
}

// CountMatches counts matches in the whole file, stopping at limit so a huge file
// stays fast. The status bar then shows "limit+".
func (b *Buffer) CountMatches(query string, caseSensitive bool, limit int) int {
	count := 0
	for row := range b.lines {
		count += len(b.MatchesInLine(row, query, caseSensitive))
		if count >= limit {
			return limit
		}
	}
	return count
}

// bracketPairs maps each bracket to its partner and whether it opens.
var bracketPairs = map[rune]struct {
	partner rune
	opens   bool
}{
	'(': {')', true}, '[': {']', true}, '{': {'}', true},
	')': {'(', false}, ']': {'[', false}, '}': {'{', false},
}

// maxBracketLines is how far MatchBracket looks, so a missing partner in a huge file
// costs little.
const maxBracketLines = 5000

// MatchBracket finds the bracket at the cursor (or just before it, as VS Code does) and
// its partner. Brackets inside strings and comments are counted too: there is no
// language knowledge here.
//
//	"f(a[1])", cursor 1 → (0,1) and (0,6)
func (b *Buffer) MatchBracket(p Pos) (at, partner Pos, ok bool) {
	line := []rune(b.lines[p.Row])
	for _, col := range []int{p.Col, p.Col - 1} {
		if col < 0 || col >= len(line) {
			continue
		}
		pair, isBracket := bracketPairs[line[col]]
		if !isBracket {
			continue
		}
		if q, found := b.scanBracket(Pos{p.Row, col}, line[col], pair.partner, pair.opens); found {
			return Pos{p.Row, col}, q, true
		}
		return Pos{}, Pos{}, false
	}
	return Pos{}, Pos{}, false
}

// scanBracket walks from the bracket at `from` forwards (opens) or backwards, counting
// nesting, until the partner that closes the same level.
func (b *Buffer) scanBracket(from Pos, self, partner rune, forward bool) (Pos, bool) {
	depth := 0
	step := 1
	if !forward {
		step = -1
	}
	for row := from.Row; row >= 0 && row < len(b.lines) && abs(row-from.Row) <= maxBracketLines; row += step {
		line := []rune(b.lines[row])
		col := len(line) - 1
		if forward {
			col = 0
		}
		if row == from.Row {
			col = from.Col
		}
		for ; col >= 0 && col < len(line); col += step {
			switch line[col] {
			case self:
				depth++
			case partner:
				depth--
				if depth == 0 {
					return Pos{row, col}, true
				}
			}
		}
	}
	return Pos{}, false
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
