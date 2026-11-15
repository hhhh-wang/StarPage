package media

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/identity"
)

type StoredArtifact struct {
	Artifact
	StorageKey string
	Hash       string
}

type ArtifactRepository interface {
	LoadUserArtifact(context.Context, string, string) (*StoredArtifact, error)
	LoadAdminArtifact(context.Context, identity.Actor, string) (*StoredArtifact, error)
}
