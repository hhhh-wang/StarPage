package notary

import "context"

type VerificationSource struct {
	Record              Record
	SnapshotHash        string
	SnapshotAvailable   bool
	MetadataMatches     bool
	PublicationReadable bool
}

type Repository interface {
	LoadNotary(context.Context, string, string) (*Record, error)
	LoadNotaryVerification(context.Context, string) (*VerificationSource, error)
}
