package editor

import "time"

const DocumentSchemaVersion = 1

type Document struct {
	SchemaVersion int       `json:"schemaVersion"`
	WorkID        string    `json:"workId"`
	Revision      int64     `json:"revision"`
	Meta          Meta      `json:"meta"`
	Pages         []Page    `json:"pages"`
	MusicID       string    `json:"musicId,omitempty"`
	MusicTitle    string    `json:"musicTitle,omitempty"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type Meta struct {
	Title       string `json:"title"`
	Author      string `json:"author"`
	Institution string `json:"institution,omitempty"`
	Style       string `json:"style"`
	Ratio       string `json:"ratio"`
	Language    string `json:"language"`
	Dedication  string `json:"dedication,omitempty"`
}

type Page struct {
	ID              string         `json:"id"`
	Index           int            `json:"index"`
	Kind            string         `json:"kind"`
	Ratio           string         `json:"ratio"`
	Background      string         `json:"background"`
	BackgroundColor string         `json:"backgroundColor"`
	Narration       string         `json:"narration"`
	AudioURL        string         `json:"audioUrl,omitempty"`
	AudioVoiceID    string         `json:"audioVoiceId,omitempty"`
	AudioStatus     string         `json:"audioStatus,omitempty"`
	MusicID         string         `json:"musicId,omitempty"`
	Objects         []CanvasObject `json:"objects"`
}

type CanvasObject struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	X        float64        `json:"x"`
	Y        float64        `json:"y"`
	Width    float64        `json:"width"`
	Height   float64        `json:"height"`
	Rotation float64        `json:"rotation"`
	ZIndex   int            `json:"zIndex"`
	Visible  bool           `json:"visible"`
	Locked   bool           `json:"locked"`
	Name     string         `json:"name"`
	Props    map[string]any `json:"props"`
}

type Revision struct {
	ID        string    `json:"id"`
	WorkID    string    `json:"workId"`
	Revision  int64     `json:"revision"`
	Label     string    `json:"label"`
	Automatic bool      `json:"automatic"`
	Document  Document  `json:"document,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

type RevisionSummary struct {
	ID        string    `json:"id"`
	Revision  int64     `json:"revision"`
	Label     string    `json:"label"`
	Automatic bool      `json:"automatic"`
	CreatedAt time.Time `json:"createdAt"`
}

type VersionFieldChange struct {
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type VersionPageChange struct {
	PageID         string   `json:"pageId"`
	Index          int      `json:"index"`
	Kind           string   `json:"kind"`
	Changes        []string `json:"changes"`
	ObjectsAdded   int      `json:"objectsAdded"`
	ObjectsRemoved int      `json:"objectsRemoved"`
	ObjectsChanged int      `json:"objectsChanged"`
}

type VersionDiff struct {
	BaseRevision   int64                `json:"baseRevision"`
	TargetRevision int64                `json:"targetRevision"`
	BaseLabel      string               `json:"baseLabel"`
	TargetLabel    string               `json:"targetLabel"`
	MetaChanges    []VersionFieldChange `json:"metaChanges"`
	PagesAdded     []VersionPageChange  `json:"pagesAdded"`
	PagesRemoved   []VersionPageChange  `json:"pagesRemoved"`
	PagesModified  []VersionPageChange  `json:"pagesModified"`
	Truncated      bool                 `json:"truncated"`
}

type Publication struct {
	ID            string     `json:"id"`
	WorkID        string     `json:"workId"`
	Kind          string     `json:"kind"`
	RevisionID    string     `json:"revisionId"`
	Revision      int64      `json:"revision"`
	Title         string     `json:"title"`
	Summary       string     `json:"summary"`
	AuthorID      string     `json:"authorId"`
	AuthorName    string     `json:"authorName"`
	AuthorAvatar  string     `json:"authorAvatar,omitempty"`
	CoverURL      string     `json:"coverUrl"`
	Ratio         string     `json:"ratio"`
	Tags          []string   `json:"tags"`
	SeriesID      string     `json:"seriesId,omitempty"`
	Style         string     `json:"style"`
	AgeRange      string     `json:"ageRange"`
	Duration      float64    `json:"duration,omitempty"`
	Pages         []Page     `json:"pages"`
	LikeCount     int64      `json:"likeCount"`
	FavoriteCount int64      `json:"favoriteCount"`
	ViewCount     int64      `json:"viewCount"`
	Status        string     `json:"status"`
	ReviewNote    string     `json:"reviewNote,omitempty"`
	AIGCLabel     string     `json:"aigcLabel"`
	CreatedAt     time.Time  `json:"createdAt"`
	PublishedAt   *time.Time `json:"publishedAt,omitempty"`
}

type PublicationSummary struct {
	ID            string    `json:"id"`
	WorkID        string    `json:"workId"`
	Type          string    `json:"type"`
	Title         string    `json:"title"`
	Summary       string    `json:"summary"`
	AuthorID      string    `json:"authorId"`
	AuthorName    string    `json:"authorName"`
	CoverURL      string    `json:"coverUrl"`
	Ratio         string    `json:"ratio"`
	Tags          []string  `json:"tags"`
	SeriesID      string    `json:"seriesId,omitempty"`
	Style         string    `json:"style"`
	PageCount     int       `json:"pageCount"`
	LikeCount     int64     `json:"likeCount"`
	FavoriteCount int64     `json:"favoriteCount"`
	ViewCount     int64     `json:"viewCount"`
	AIGCLabel     string    `json:"aigcLabel"`
	PublishedAt   time.Time `json:"publishedAt"`
}

type SaveResult struct {
	Revision  int64     `json:"revision"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type ExportOptions struct {
	WorkID       string `json:"workId"`
	Format       string `json:"format"`
	Resolution   string `json:"resolution"`
	Watermark    bool   `json:"watermark"`
	Bleed        bool   `json:"bleed"`
	IncludeAudio bool   `json:"includeAudio"`
}
