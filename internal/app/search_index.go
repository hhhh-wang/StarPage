package app

import (
	"strings"
	"sync"
	"unicode"
)

type searchTokenSet map[string]bool

type searchIndexCache struct {
	mu           sync.Mutex
	revision     uint64
	works        map[string]searchTokenSet
	publications map[string]searchTokenSet
}

func (s *Service) workSearchIndexLocked() map[string]searchTokenSet {
	s.search.mu.Lock()
	defer s.search.mu.Unlock()
	if s.search.revision == s.stateRev && s.search.works != nil {
		return s.search.works
	}
	works := make(map[string]searchTokenSet, len(s.works))
	for id, work := range s.works {
		works[id] = tokenizeSearchText(work.Title, work.Subtitle, strings.Join(work.Tags, " "), work.Style, work.AgeRange)
	}
	publications := make(map[string]searchTokenSet, len(s.publications))
	for id, publication := range s.publications {
		publications[id] = tokenizeSearchText(publication.Title, publication.Summary, publication.AuthorName,
			strings.Join(publication.Tags, " "), pageText(publication.Pages))
	}
	s.search.works = works
	s.search.publications = publications
	s.search.revision = s.stateRev
	return works
}

func (s *Service) publicationSearchIndexLocked() map[string]searchTokenSet {
	s.workSearchIndexLocked()
	s.search.mu.Lock()
	defer s.search.mu.Unlock()
	return s.search.publications
}

func tokenizeSearchText(values ...string) searchTokenSet {
	tokens := searchTokenSet{}
	for _, value := range values {
		for _, field := range strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsNumber(r)
		}) {
			runes := []rune(field)
			cjkRun := make([]rune, 0, len(runes))
			flushCJK := func() {
				if len(cjkRun) == 0 {
					return
				}
				if len(cjkRun) == 1 {
					tokens[string(cjkRun)] = true
				} else {
					for _, r := range cjkRun {
						tokens[string(r)] = true
					}
					for index := 0; index < len(cjkRun)-1; index++ {
						tokens[string(cjkRun[index:index+2])] = true
					}
				}
				if len(cjkRun) <= 4 {
					tokens[string(cjkRun)] = true
				}
				cjkRun = cjkRun[:0]
			}
			for _, r := range runes {
				if unicode.Is(unicode.Han, r) {
					cjkRun = append(cjkRun, r)
					continue
				}
				flushCJK()
				tokens[string(r)] = true
			}
			flushCJK()
			if len(runes) > 0 {
				tokens[field] = true
			}
		}
	}
	return tokens
}

func searchQueryTokens(query string) []string {
	index := tokenizeSearchText(query)
	tokens := make([]string, 0, len(index))
	for token := range index {
		if len([]rune(token)) >= 2 || unicode.IsLetter([]rune(token)[0]) || unicode.IsNumber([]rune(token)[0]) {
			tokens = append(tokens, token)
		}
	}
	return tokens
}

func matchesSearchIndex(index map[string]searchTokenSet, id, query string) bool {
	query = strings.TrimSpace(query)
	if query == "" {
		return true
	}
	tokens := searchQueryTokens(query)
	if len(tokens) == 0 {
		return true
	}
	document := index[id]
	for _, token := range tokens {
		if !document[token] {
			return false
		}
	}
	return true
}
