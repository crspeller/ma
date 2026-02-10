package agent

import "regexp"

var prURLPattern = regexp.MustCompile(`https://github\.com/[^\s/]+/[^\s/]+/pull/\d+`)

// ParsePRURLs extracts GitHub PR URLs from text.
func ParsePRURLs(text string) []string {
	matches := prURLPattern.FindAllString(text, -1)
	seen := make(map[string]bool)
	var result []string
	for _, m := range matches {
		if !seen[m] {
			seen[m] = true
			result = append(result, m)
		}
	}
	return result
}
