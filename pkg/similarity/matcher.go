package similarity

import (
	"strings"
	"unicode"

	"github.com/texttheater/golang-levenshtein/levenshtein"
)

// Calculate computes the similarity ratio between two strings (0.0 to 1.0)
// Uses a combination of Levenshtein distance and longest common subsequence
func Calculate(s1, s2 string) float64 {
	// Normalize strings
	s1 = normalize(s1)
	s2 = normalize(s2)

	if s1 == s2 {
		return 1.0
	}

	if len(s1) == 0 || len(s2) == 0 {
		return 0.0
	}

	// Use Levenshtein distance to calculate similarity
	r1 := []rune(s1)
	r2 := []rune(s2)
	
	distance := levenshtein.DistanceForStrings(r1, r2, levenshtein.DefaultOptions)
	maxLen := max(len(r1), len(r2))
	
	// Convert distance to similarity ratio
	ratio := 1.0 - float64(distance)/float64(maxLen)
	
	return ratio
}

// CalculateSequenceMatcher implements Python's SequenceMatcher algorithm
// This provides better results for comparing song titles
func CalculateSequenceMatcher(s1, s2 string) float64 {
	s1 = normalize(s1)
	s2 = normalize(s2)

	if s1 == s2 {
		return 1.0
	}

	if len(s1) == 0 || len(s2) == 0 {
		return 0.0
	}

	// Find matching blocks
	r1 := []rune(s1)
	r2 := []rune(s2)
	
	matches := findMatchingBlocks(r1, r2)
	totalMatches := 0
	for _, m := range matches {
		totalMatches += m.size
	}

	return 2.0 * float64(totalMatches) / float64(len(r1)+len(r2))
}

type matchBlock struct {
	i, j, size int
}

func findMatchingBlocks(s1, s2 []rune) []matchBlock {
	var blocks []matchBlock
	findMatchingBlocksHelper(s1, s2, 0, len(s1), 0, len(s2), &blocks)
	return blocks
}

func findMatchingBlocksHelper(s1, s2 []rune, lo1, hi1, lo2, hi2 int, blocks *[]matchBlock) {
	// Find longest matching block in range
	best := matchBlock{lo1, lo2, 0}
	
	for i := lo1; i < hi1; i++ {
		for j := lo2; j < hi2; j++ {
			k := 0
			for i+k < hi1 && j+k < hi2 && s1[i+k] == s2[j+k] {
				k++
			}
			if k > best.size {
				best = matchBlock{i, j, k}
			}
		}
	}

	if best.size > 0 {
		*blocks = append(*blocks, best)
		
		// Recurse on left side
		if lo1 < best.i && lo2 < best.j {
			findMatchingBlocksHelper(s1, s2, lo1, best.i, lo2, best.j, blocks)
		}
		
		// Recurse on right side
		if best.i+best.size < hi1 && best.j+best.size < hi2 {
			findMatchingBlocksHelper(s1, s2, best.i+best.size, hi1, best.j+best.size, hi2, blocks)
		}
	}
}

// normalize prepares a string for comparison
func normalize(s string) string {
	// Convert to lowercase
	s = strings.ToLower(s)
	
	// Remove common variations
	replacements := map[string]string{
		" - ":       " ",
		"  ":        " ",
		"'":         "",
		"\u2019":    "", // Right single quotation mark
		"\"":        "",
		"(":         "",
		")":         "",
		"[":         "",
		"]":         "",
		"ft.":       "feat",
		"ft ":       "feat ",
		"feat.":     "feat",
		"featuring": "feat",
		" & ":       " and ",
	}
	
	for old, new := range replacements {
		s = strings.ReplaceAll(s, old, new)
	}
	
	// Remove non-alphanumeric characters except spaces
	var result strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || r == ' ' {
			result.WriteRune(r)
		}
	}
	
	// Trim and normalize whitespace
	return strings.TrimSpace(strings.Join(strings.Fields(result.String()), " "))
}

// BestMatch finds the best matching string from a list of candidates
func BestMatch(query string, candidates []string, threshold float64) (string, float64, bool) {
	var bestMatch string
	var bestScore float64 = 0

	for _, candidate := range candidates {
		score := CalculateSequenceMatcher(query, candidate)
		if score > bestScore {
			bestScore = score
			bestMatch = candidate
		}
	}

	if bestScore >= threshold {
		return bestMatch, bestScore, true
	}

	return "", 0, false
}

// ExtractArtistTitle tries to extract artist and title from a filename
func ExtractArtistTitle(filename string) (artist, title string) {
	// Remove file extension
	if idx := strings.LastIndex(filename, "."); idx != -1 {
		filename = filename[:idx]
	}
	
	// Common separators
	separators := []string{" - ", " – ", " — ", "_-_", " _ "}
	
	for _, sep := range separators {
		if parts := strings.SplitN(filename, sep, 2); len(parts) == 2 {
			artist = strings.TrimSpace(parts[0])
			title = strings.TrimSpace(parts[1])
			return
		}
	}
	
	// If no separator found, use the whole filename as title
	return "", strings.TrimSpace(filename)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

