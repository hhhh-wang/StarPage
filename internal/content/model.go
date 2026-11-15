package content

import "time"

const (
	WorkTypeBook  = "book"
	WorkTypeVideo = "video"
	WorkTypeImage = "image"
	WorkTypeCard  = "card"
	WorkTypeAudio = "audio"

	StatusDraft     = "draft"
	StatusPending   = "pending"
	StatusPublished = "published"
	StatusRejected  = "rejected"
	StatusArchived  = "archived"

	RatioSquare    = "1:1"
	RatioLandscape = "16:9"
	RatioPortrait  = "9:16"
	RatioClassic   = "4:3"
	RatioTall      = "3:4"
)

type Work struct {
	ID            string     `json:"id"`
	OwnerID       string     `json:"ownerId"`
	OwnerName     string     `json:"ownerName"`
	Type          string     `json:"type"`
	Title         string     `json:"title"`
	Subtitle      string     `json:"subtitle,omitempty"`
	CoverURL      string     `json:"coverUrl"`
	Style         string     `json:"style"`
	Ratio         string     `json:"ratio"`
	Language      string     `json:"language"`
	AgeRange      string     `json:"ageRange"`
	Tags          []string   `json:"tags"`
	Status        string     `json:"status"`
	SeriesID      string     `json:"seriesId,omitempty"`
	PageCount     int        `json:"pageCount"`
	LikeCount     int64      `json:"likeCount"`
	FavoriteCount int64      `json:"favoriteCount"`
	ViewCount     int64      `json:"viewCount"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	PublishedAt   *time.Time `json:"publishedAt,omitempty"`
	DeletedAt     *time.Time `json:"deletedAt,omitempty"`
}

type Book struct {
	WorkID          string      `json:"workId"`
	Step            int         `json:"step"`
	Theme           string      `json:"theme"`
	Genre           string      `json:"genre"`
	AgeRange        string      `json:"ageRange"`
	Language        string      `json:"language"`
	Perspective     string      `json:"perspective"`
	WordTarget      int         `json:"wordTarget"`
	DeepThink       bool        `json:"deepThink"`
	WebSearch       bool        `json:"webSearch"`
	Personification bool        `json:"personification"`
	Story           string      `json:"story"`
	Synopsis        string      `json:"synopsis"`
	Moral           string      `json:"moral"`
	StoryVersion    int         `json:"storyVersion"`
	Characters      []Character `json:"characters"`
	Shots           []Shot      `json:"shots"`
	UpdatedAt       time.Time   `json:"updatedAt"`
}

type Character struct {
	ID              string    `json:"id"`
	SourceLibraryID string    `json:"sourceLibraryId,omitempty"`
	Name            string    `json:"name"`
	Category        string    `json:"category"`
	Role            string    `json:"role"`
	Age             string    `json:"age"`
	Gender          string    `json:"gender"`
	Appearance      string    `json:"appearance"`
	Style           string    `json:"style"`
	Prompt          string    `json:"prompt"`
	ImageURL        string    `json:"imageUrl"`
	RefImageURL     string    `json:"refImageUrl,omitempty"`
	Actions         []string  `json:"actions,omitempty"`
	Expressions     []string  `json:"expressions,omitempty"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"createdAt"`
}

type Shot struct {
	ID          string `json:"id"`
	Index       int    `json:"index"`
	Act         string `json:"act"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Narration   string `json:"narration"`
	Visual      string `json:"visual"`
	PageID      string `json:"pageId,omitempty"`
	Status      string `json:"status"`
}

type Series struct {
	ID          string    `json:"id"`
	OwnerID     string    `json:"ownerId"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	CoverURL    string    `json:"coverUrl"`
	Tags        []string  `json:"tags"`
	Status      string    `json:"status"`
	Featured    bool      `json:"featured"`
	Sort        int       `json:"sort,omitempty"`
	WorkCount   int       `json:"workCount"`
	WorkOrder   []string  `json:"workOrder,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type CreateWorkInput struct {
	Type     string   `json:"type"`
	Title    string   `json:"title"`
	Subtitle string   `json:"subtitle"`
	Theme    string   `json:"theme"`
	Genre    string   `json:"genre"`
	AgeRange string   `json:"ageRange"`
	Language string   `json:"language"`
	Ratio    string   `json:"ratio"`
	Style    string   `json:"style"`
	Tags     []string `json:"tags"`
	SeriesID string   `json:"seriesId"`
}

type BookPatch struct {
	ExpectedUpdatedAt *time.Time   `json:"expectedUpdatedAt,omitempty"`
	Step              *int         `json:"step"`
	Theme             *string      `json:"theme"`
	Genre             *string      `json:"genre"`
	AgeRange          *string      `json:"ageRange"`
	Language          *string      `json:"language"`
	Perspective       *string      `json:"perspective"`
	WordTarget        *int         `json:"wordTarget"`
	DeepThink         *bool        `json:"deepThink"`
	WebSearch         *bool        `json:"webSearch"`
	Personification   *bool        `json:"personification"`
	Story             *string      `json:"story"`
	Synopsis          *string      `json:"synopsis"`
	Moral             *string      `json:"moral"`
	Characters        *[]Character `json:"characters"`
	Shots             *[]Shot      `json:"shots"`
}

type CreateCharacterInput struct {
	Name        string   `json:"name"`
	Category    string   `json:"category"`
	Role        string   `json:"role"`
	Age         string   `json:"age"`
	Gender      string   `json:"gender"`
	Appearance  string   `json:"appearance"`
	Style       string   `json:"style"`
	Prompt      string   `json:"prompt"`
	RefImageURL string   `json:"refImageUrl"`
	Actions     []string `json:"actions,omitempty"`
	Expressions []string `json:"expressions,omitempty"`
}

type LibraryCharacter struct {
	ID          string    `json:"id"`
	OwnerID     string    `json:"ownerId"`
	Name        string    `json:"name"`
	Category    string    `json:"category"`
	Role        string    `json:"role"`
	Age         string    `json:"age"`
	Gender      string    `json:"gender"`
	Appearance  string    `json:"appearance"`
	Style       string    `json:"style"`
	Prompt      string    `json:"prompt"`
	ImageURL    string    `json:"imageUrl"`
	RefImageURL string    `json:"refImageUrl,omitempty"`
	Actions     []string  `json:"actions,omitempty"`
	Expressions []string  `json:"expressions,omitempty"`
	UseCount    int       `json:"useCount"`
	Version     int       `json:"version"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type CharacterVersion struct {
	ID          string           `json:"id"`
	CharacterID string           `json:"characterId"`
	Version     int              `json:"version"`
	Label       string           `json:"label"`
	Snapshot    LibraryCharacter `json:"snapshot"`
	CreatedAt   time.Time        `json:"createdAt"`
}

type LibraryCharacterInput struct {
	Name        string   `json:"name"`
	Category    string   `json:"category"`
	Role        string   `json:"role"`
	Age         string   `json:"age"`
	Gender      string   `json:"gender"`
	Appearance  string   `json:"appearance"`
	Style       string   `json:"style"`
	Prompt      string   `json:"prompt"`
	RefImageURL string   `json:"refImageUrl"`
	Actions     []string `json:"actions,omitempty"`
	Expressions []string `json:"expressions,omitempty"`
}
