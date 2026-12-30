package ai

import "sort"

type VoiceOption struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	Gender           string `json:"gender"`
	Age              string `json:"age"`
	Style            string `json:"style"`
	PreviewText      string `json:"previewText"`
	CopyrightFileURL string `json:"copyrightFileUrl"`
	ProviderVoiceID  string `json:"providerVoiceId"`
	Premium          bool   `json:"premium"`
	Enabled          bool   `json:"enabled"`
	Personal         bool   `json:"personal,omitempty"`
}

type MusicOption struct {
	ID               string   `json:"id"`
	Title            string   `json:"title"`
	Mood             string   `json:"mood"`
	Duration         int      `json:"durationSeconds"`
	Tags             []string `json:"tags"`
	Copyright        string   `json:"copyrightStatus"`
	CopyrightFileURL string   `json:"copyrightFileUrl"`
	ProviderTrackID  string   `json:"providerTrackId"`
	PreviewURL       string   `json:"previewUrl,omitempty"`
	Premium          bool     `json:"premium"`
	Enabled          bool     `json:"enabled"`
}

type StyleOption struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Category   string   `json:"category"`
	Prompt     string   `json:"prompt"`
	PreviewURL string   `json:"previewUrl"`
	Tags       []string `json:"tags"`
	Version    int      `json:"version"`
	Enabled    bool     `json:"enabled"`
}

type CreativeCatalog struct {
	Voices []VoiceOption `json:"voices"`
	Music  []MusicOption `json:"music"`
	Styles []StyleOption `json:"styles"`
}

func SortCreativeCatalog(catalog *CreativeCatalog) {
	sort.Slice(catalog.Voices, func(i, j int) bool { return catalog.Voices[i].ID < catalog.Voices[j].ID })
	sort.Slice(catalog.Music, func(i, j int) bool { return catalog.Music[i].ID < catalog.Music[j].ID })
	sort.Slice(catalog.Styles, func(i, j int) bool {
		a, b := catalog.Styles[i], catalog.Styles[j]
		return a.Name < b.Name || a.Name == b.Name && a.ID < b.ID
	})
}

func SortPresets(rows []Preset, recentFirst bool) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if recentFirst {
			if (a.LastUsedAt != nil) != (b.LastUsedAt != nil) {
				return a.LastUsedAt != nil
			}
			if a.LastUsedAt != nil && b.LastUsedAt != nil && !a.LastUsedAt.Equal(*b.LastUsedAt) {
				return a.LastUsedAt.After(*b.LastUsedAt)
			}
			if a.Official != b.Official {
				return a.Official
			}
		}
		return a.CreatedAt.After(b.CreatedAt) || a.CreatedAt.Equal(b.CreatedAt) && a.ID < b.ID
	})
}
