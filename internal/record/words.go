package record

import "strings"

// article puts "a" or "an" before a noun.
func article(noun string) string {
	if noun != "" && strings.ContainsRune("aeiou", rune(noun[0])) {
		return "an " + noun
	}
	return "a " + noun
}

// oneOf words a choice of names: "Lee or Claude", "one of Lee, Claude or
// Dalia".
func oneOf(names []string) string {
	if len(names) > 2 {
		return "one of " + OrList(names)
	}
	return OrList(names)
}

// OrList words items as alternatives: "a", "a or b", "a, b or c".
func OrList(items []string) string {
	return joinLast(items, " or ")
}

// andList words items together: "a", "a and b", "a, b and c".
func andList(items []string) string {
	return joinLast(items, " and ")
}

func joinLast(items []string, last string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + last + items[len(items)-1]
}
