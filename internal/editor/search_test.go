package editor

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func TestMatchesInLine(t *testing.T) {
	tests := []struct {
		name          string
		line, query   string
		caseSensitive bool
		want          []int // start columns
	}{
		{"simple", "a-b-a", "a", true, []int{0, 4}},
		{"no overlap", "aaaa", "aa", true, []int{0, 2}},
		{"case-insensitive", "Go go GO", "go", false, []int{0, 3, 6}},
		{"case-sensitive", "Go go GO", "go", true, []int{3}},
		{"columns after Hindi and emoji", "नमस्ते 👋 x", "x", true, []int{9}},
		{"after an invalid byte", "\xffx", "x", false, []int{1}},
		{"empty query finds nothing", "abc", "", true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := NewBuffer([]byte(tt.line))
			var got []int
			for _, m := range b.MatchesInLine(0, tt.query, tt.caseSensitive) {
				got = append(got, m.Start.Col)
				if m.End.Col-m.Start.Col != len([]rune(tt.query)) {
					t.Errorf("match %v is not as long as the query", m)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFindNextAndPrev(t *testing.T) {
	b := NewBuffer([]byte("x a\nb\na x"))
	next := []struct {
		from Pos
		want Pos
	}{
		{Pos{0, 0}, Pos{0, 2}},
		{Pos{0, 2}, Pos{0, 2}}, // a match at the start position counts
		{Pos{0, 3}, Pos{2, 0}},
		{Pos{2, 1}, Pos{0, 2}}, // past the last match: around to the top
	}
	for _, tt := range next {
		if m, ok := b.FindNext("a", tt.from, true); !ok || m.Start != tt.want {
			t.Errorf("FindNext from %v: got %v %v, want %v", tt.from, m.Start, ok, tt.want)
		}
	}
	prev := []struct {
		from Pos
		want Pos
	}{
		{Pos{2, 1}, Pos{2, 0}},
		{Pos{2, 0}, Pos{0, 2}},
		{Pos{0, 2}, Pos{2, 0}}, // before the first match: around to the bottom
	}
	for _, tt := range prev {
		if m, ok := b.FindPrev("a", tt.from, true); !ok || m.Start != tt.want {
			t.Errorf("FindPrev from %v: got %v %v, want %v", tt.from, m.Start, ok, tt.want)
		}
	}
	if _, ok := b.FindNext("zzz", Pos{}, true); ok {
		t.Error("found a text that isn't there")
	}
	// The only match is on the starting line, before the start.
	if m, ok := NewBuffer([]byte("a x")).FindNext("a", Pos{0, 2}, true); !ok || m.Start != (Pos{0, 0}) {
		t.Errorf("going around to the same line: %v %v", m, ok)
	}
}

func TestCountMatchesStopsAtLimit(t *testing.T) {
	b := NewBuffer([]byte("aaaa\naaaa"))
	if n := b.CountMatches("a", true, 100); n != 8 {
		t.Errorf("got %d, want 8", n)
	}
	if n := b.CountMatches("a", true, 5); n != 5 {
		t.Errorf("got %d, want the limit 5", n)
	}
}

func TestMatchBracket(t *testing.T) {
	b := NewBuffer([]byte("f(a[1])\n{\n  x}\n)("))
	tests := []struct {
		name        string
		cursor      Pos
		at, partner Pos
		ok          bool
	}{
		{"on an opening bracket", Pos{0, 1}, Pos{0, 1}, Pos{0, 6}, true},
		{"just after a closing bracket", Pos{0, 7}, Pos{0, 6}, Pos{0, 1}, true},
		{"nested", Pos{0, 3}, Pos{0, 3}, Pos{0, 5}, true},
		{"across lines", Pos{1, 0}, Pos{1, 0}, Pos{2, 3}, true},
		{"backwards across lines", Pos{2, 4}, Pos{2, 3}, Pos{1, 0}, true},
		{"no bracket", Pos{2, 1}, Pos{}, Pos{}, false},
		{"no partner", Pos{3, 0}, Pos{}, Pos{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			at, partner, ok := b.MatchBracket(tt.cursor)
			if at != tt.at || partner != tt.partner || ok != tt.ok {
				t.Errorf("got %v %v %v, want %v %v %v", at, partner, ok, tt.at, tt.partner, tt.ok)
			}
		})
	}
}

func TestWordMoves(t *testing.T) {
	b := NewBuffer([]byte("foo.bar  baz\nनमस्ते x"))
	right := []Pos{{0, 3}, {0, 4}, {0, 7}, {0, 12}, {1, 0}, {1, 6}, {1, 8}, {1, 8}}
	p := Pos{}
	for i, want := range right {
		p = p.WordRight(b)
		if p != want {
			t.Fatalf("WordRight step %d: got %v, want %v", i, p, want)
		}
	}
	left := []Pos{{1, 7}, {1, 0}, {0, 12}, {0, 9}, {0, 4}, {0, 3}, {0, 0}, {0, 0}}
	for i, want := range left {
		p = p.WordLeft(b)
		if p != want {
			t.Fatalf("WordLeft step %d: got %v, want %v", i, p, want)
		}
	}
}

// indexASCIIFold must agree with the slow, obvious way: lower both, then strings.Index.
func TestIndexASCIIFoldAgreesWithLowering(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	letters := "aAbB-"
	random := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = letters[r.IntN(len(letters))]
		}
		return string(b)
	}
	for range 20_000 {
		s, q := random(r.IntN(12)), random(1+r.IntN(3))
		want := strings.Index(strings.ToLower(s), strings.ToLower(q))
		if got := indexASCIIFold(s, q); got != want {
			t.Fatalf("indexASCIIFold(%q, %q) = %d, want %d", s, q, got, want)
		}
	}
}
