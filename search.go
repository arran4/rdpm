package rdpm

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Lower match classes are more relevant. Paths are a fallback, never a
// reason to rank a project above a match in its actual name.
const (
	matchExact = iota
	matchWords
	matchAcronym
	matchPrefix
	matchWord
	matchWordPrefix
	matchSubstring
	matchFuzzy
	matchPath
)

type searchScore struct {
	class, total, distance int
}

type rankedProject struct {
	project Project
	score   searchScore
}

// filterProjects leaves discovery order untouched for an empty query and
// never mutates the caller's list. Status, disk access and Git are irrelevant
// to ranking; results cannot jump as asynchronous status checks finish.
func filterProjects(projects []Project, query string) []Project {
	query = strings.TrimSpace(query)
	if query == "" {
		return slices.Clone(projects)
	}
	var ranked []rankedProject
	for _, p := range projects {
		score, ok := scoreProject(p, query)
		if ok {
			ranked = append(ranked, rankedProject{p, score})
		}
	}
	slices.SortStableFunc(ranked, func(a, b rankedProject) int {
		if n := cmp.Compare(a.score.class, b.score.class); n != 0 {
			return n
		}
		if n := cmp.Compare(a.score.total, b.score.total); n != 0 {
			return n
		}
		if n := cmp.Compare(a.score.distance, b.score.distance); n != 0 {
			return n
		}
		if n := cmp.Compare(utf8.RuneCountInString(a.project.Name), utf8.RuneCountInString(b.project.Name)); n != 0 {
			return n
		}
		if n := strings.Compare(strings.ToLower(a.project.Name), strings.ToLower(b.project.Name)); n != 0 {
			return n
		}
		if n := strings.Compare(a.project.Name, b.project.Name); n != 0 {
			return n
		}
		return strings.Compare(a.project.Path, b.project.Path)
	})
	var result []Project
	for _, p := range ranked {
		result = append(result, p.project)
	}
	return result
}

func scoreProject(p Project, query string) (searchScore, bool) {
	if strings.EqualFold(p.Name, query) {
		return searchScore{class: matchExact}, true
	}
	words := nameWords(p.Name)
	normalizedName := strings.ToLower(strings.Join(words, " "))
	queryWords := nameWords(query)
	normalizedQuery := strings.ToLower(strings.Join(queryWords, " "))
	if len(words) > 0 && normalizedName == normalizedQuery {
		return searchScore{class: matchWords}, true
	}
	if len(words) > 1 && acronymQuery(query) && strings.EqualFold(initials(words), query) {
		return searchScore{class: matchAcronym}, true
	}
	// An ordered, complete word prefix beats the same terms scattered
	// across a name (e.g. "go subcommand" in go-subcommand-helper).
	if len(queryWords) > 1 && strings.HasPrefix(normalizedName, normalizedQuery+" ") {
		return searchScore{class: matchPrefix}, true
	}
	name := strings.ToLower(p.Name)
	for i := range words {
		words[i] = strings.ToLower(words[i])
	}
	var score searchScore
	for _, term := range strings.Fields(strings.ToLower(query)) {
		class, distance, ok := scoreTerm(name, words, term)
		if !ok {
			// A full path already includes the basename. Don't repeat
			// it: duplicated names can manufacture false fuzzy matches.
			return searchScore{class: matchPath}, matches(p.Path, query)
		}
		score.class = max(score.class, class)
		score.total += class
		score.distance += distance
	}
	return score, true
}

// nameWords recognizes ordinary separators and camel-case boundaries,
// including the end of an uppercase run (HTTPServer -> HTTP, Server).
func nameWords(name string) []string {
	runes := []rune(name)
	var words []string
	start := -1
	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			if start >= 0 {
				words = append(words, string(runes[start:i]))
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
			continue
		}
		prev := runes[i-1]
		if unicode.IsUpper(r) && (unicode.IsLower(prev) || unicode.IsDigit(prev) ||
			(unicode.IsUpper(prev) && i+1 < len(runes) && unicode.IsLower(runes[i+1]))) {
			words = append(words, string(runes[start:i]))
			start = i
		}
	}
	if start >= 0 {
		words = append(words, string(runes[start:]))
	}
	return words
}

func initials(words []string) string {
	var b strings.Builder
	for _, word := range words {
		r, _ := utf8.DecodeRuneInString(word)
		b.WriteRune(unicode.ToUpper(r))
	}
	return b.String()
}

// Uppercase letters explicitly request an acronym. Lowercase input keeps
// its ordinary search meaning. Digits can participate in an acronym.
func acronymQuery(query string) bool {
	letters := 0
	for _, r := range query {
		if unicode.IsUpper(r) {
			letters++
		} else if !unicode.IsDigit(r) {
			return false
		}
	}
	return letters >= 2
}

func scoreTerm(name string, words []string, term string) (class, distance int, ok bool) {
	if strings.HasPrefix(name, term) {
		// Prefer a complete leading word to an arbitrary leading fragment.
		if len(words) > 0 && words[0] == term {
			return matchPrefix, 0, true
		}
		return matchPrefix, 1, true
	}
	for i, word := range words {
		if word == term {
			return matchWord, i, true
		}
	}
	for i, word := range words {
		if strings.HasPrefix(word, term) {
			return matchWordPrefix, i, true
		}
	}
	if i := strings.Index(name, term); i >= 0 {
		return matchSubstring, i, true
	}
	if gaps, ok := subsequenceGaps(name, term); ok {
		return matchFuzzy, gaps, true
	}
	return 0, 0, false
}

// Find the tightest matching subsequence, rather than rewarding an arbitrary
// first occurrence. This favors short, contiguous abbreviations over letters
// scattered across a name. Inputs are short project directory names.
func subsequenceGaps(name, term string) (int, bool) {
	haystack, needle := []rune(name), []rune(term)
	if len(needle) == 0 {
		return 0, true
	}
	best := len(haystack) + 1
	for start, r := range haystack {
		if r != needle[0] {
			continue
		}
		j := 1
		end := start + 1
		for ; end < len(haystack) && j < len(needle); end++ {
			if haystack[end] == needle[j] {
				j++
			}
		}
		if j == len(needle) {
			best = min(best, end-start-len(needle))
		}
	}
	return best, best <= len(haystack)
}
