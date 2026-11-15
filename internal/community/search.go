package community

import (
	"sort"
	"strings"
	"unicode"
)

func SearchTokens(values ...string) []string {
	result := map[string]bool{}
	for _, value := range values {
		for _, field := range strings.FieldsFunc(strings.ToLower(value), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
			runes := []rune(field)
			for start := 0; start < len(runes); {
				chinese := unicode.Is(unicode.Han, runes[start])
				numeric := unicode.IsNumber(runes[start])
				end := start + 1
				for end < len(runes) && unicode.Is(unicode.Han, runes[end]) == chinese && unicode.IsNumber(runes[end]) == numeric {
					end++
				}
				part := runes[start:end]
				for _, r := range part {
					result[string(r)] = true
				}
				if chinese {
					// 相邻字索引让较长标题中的中文片段也能被查询命中。
					for i := 0; i+1 < len(part); i++ {
						result[string(part[i:i+2])] = true
					}
				} else {
					result[string(part)] = true
				}
				start = end
			}
		}
	}
	values = make([]string, 0, len(result))
	for value := range result {
		values = append(values, value)
	}
	sort.Strings(values)
	return values
}
