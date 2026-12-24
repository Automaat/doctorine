package supplements

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Words for each mineral and its salts in Polish, English and Latin, matched on a folded name.
// Except names salts taken as a vitamin or a filler, which hold next to none of the mineral.
var mineralNames = []struct {
	mineral       string
	match, except *regexp.Regexp
}{
	{"calcium", regexp.MustCompile(`wapn|calcium|calcii|^ca$`), regexp.MustCompile(`pantot|folin|(metylo|methyl|hydro|levome)fol`)},
	{"iron", regexp.MustCompile(`zelaz|\biron\b|\bferr|^fe$`), nil},
	{"magnesium", regexp.MustCompile(`magne[sz]|^mg$`), regexp.MustCompile(`stear`)},
	{"zinc", regexp.MustCompile(`cynk|zinc|zink|^zn$`), nil},
}

// The substance and every levothyroxine product in the Polish register (ATC H03AA) in December 2026,
// a common misspelling of Euthyrox, and Synthroid from the US.
var levothyroxineName = regexp.MustCompile(
	`tyroksyn|thyroxin|\b(althyxin|eferox|eltroxin|euthyrox|eutyrox|letrox|medithyrox|novothyral|synthroid|tirosint)`)

// fold drops case, accents and punctuation. "ł" has no Unicode decomposition.
func fold(name string) string {
	folded := strings.Map(func(r rune) rune {
		switch {
		case r == 'ł':
			return 'l'
		case unicode.Is(unicode.Mn, r):
			return -1
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			return r
		}
		return ' '
	}, norm.NFD.String(strings.ToLower(name)))
	return strings.Join(strings.Fields(folded), " ")
}

// minerals counts words, because a whole label line can list a real salt next to an excluded one.
func minerals(name string) []string {
	folded := fold(name)
	count := func(words *regexp.Regexp) int {
		if words == nil {
			return 0
		}
		return len(words.FindAllStringIndex(folded, -1))
	}
	found := []string{}
	for _, m := range mineralNames {
		if count(m.match) > count(m.except) {
			found = append(found, m.mineral)
		}
	}
	return found
}

func isLevothyroxine(name string) bool {
	return levothyroxineName.MatchString(fold(name))
}

// sameProduct accepts a shorter spelling of one name, such as "Euthyrox" for "Euthyrox N 50".
func sameProduct(a, b string) bool {
	short, long := strings.Fields(fold(a)), strings.Fields(fold(b))
	if len(short) > len(long) {
		short, long = long, short
	}
	return !slices.ContainsFunc(short, func(word string) bool { return !slices.Contains(long, word) })
}
