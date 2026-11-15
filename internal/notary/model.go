package notary

import "time"

type Record struct {
	ID              string    `json:"id"`
	CertificateNo   string    `json:"certificateNo"`
	WorkID          string    `json:"workId"`
	PublicationID   string    `json:"publicationId"`
	OwnerID         string    `json:"ownerId"`
	OwnerName       string    `json:"ownerName"`
	Title           string    `json:"title"`
	Kind            string    `json:"kind"`
	ContentHash     string    `json:"contentHash"`
	HashAlgorithm   string    `json:"hashAlgorithm"`
	Signature       string    `json:"signature"`
	SignatureMethod string    `json:"signatureMethod"`
	Issuer          string    `json:"issuer"`
	Status          string    `json:"status"`
	IssuedAt        time.Time `json:"issuedAt"`
	VerificationURL string    `json:"verificationUrl"`
}

type Verification struct {
	Valid               bool   `json:"valid"`
	ContentHashMatches  bool   `json:"contentHashMatches"`
	SignatureValid      bool   `json:"signatureValid"`
	StatusValid         bool   `json:"statusValid"`
	SnapshotAvailable   bool   `json:"snapshotAvailable"`
	MetadataMatches     bool   `json:"metadataMatches"`
	PublicationReadable bool   `json:"publicationReadable"`
	Message             string `json:"message"`
	Certificate         Record `json:"certificate"`
}
