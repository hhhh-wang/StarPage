package content

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/video"
)

type WorkState struct {
	Work     Work
	Book     *Book
	Document *editor.Document
	Series   *Series
	Video    *video.Project
	CardSet  *cards.Project
}

type Repository interface {
	LoadOwnedWorks(context.Context, string) ([]Work, []Series, error)
	LoadWork(context.Context, string, string) (*Work, error)
	LoadWorkState(context.Context, string, string) (*WorkState, error)
	LoadBook(context.Context, string, string) (*Book, error)
	LoadSeries(context.Context, string) ([]Series, error)
	LoadLibraryCharacters(context.Context, string) ([]LibraryCharacter, error)
	LoadCharacterVersions(context.Context, string, string) ([]CharacterVersion, error)
}
