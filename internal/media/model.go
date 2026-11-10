package media

import "time"

const (
	KindImage = "image"
	KindAudio = "audio"
	KindVideo = "video"
	KindFile  = "file"
)

type Asset struct {
	ID             string    `json:"id"`
	OwnerID        string    `json:"ownerId"`
	OwnerName      string    `json:"ownerName,omitempty"`
	OrganizationID string    `json:"organizationId,omitempty"`
	Name           string    `json:"name"`
	URL            string    `json:"url"`
	ThumbURL       string    `json:"thumbUrl,omitempty"`
	MimeType       string    `json:"mimeType"`
	Size           int64     `json:"size"`
	Kind           string    `json:"kind"`
	Width          int       `json:"width,omitempty"`
	Height         int       `json:"height,omitempty"`
	Hash           string    `json:"hash,omitempty"`
	Status         string    `json:"status"`
	Favorited      bool      `json:"favorited"`
	StorageKey     string    `json:"-"`
	CreatedAt      time.Time `json:"createdAt"`
}

type UploadTicket struct {
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	AssetID   string            `json:"assetId"`
	MaxBytes  int64             `json:"maxBytes"`
	ExpiresAt time.Time         `json:"expiresAt"`
}

type Artifact struct {
	ID        string    `json:"id"`
	OwnerID   string    `json:"ownerId"`
	JobID     string    `json:"jobId"`
	Name      string    `json:"name"`
	MimeType  string    `json:"mimeType"`
	Size      int64     `json:"size"`
	URL       string    `json:"url"`
	Status    string    `json:"status"`
	ExpiresAt time.Time `json:"expiresAt"`
	CreatedAt time.Time `json:"createdAt"`
}
