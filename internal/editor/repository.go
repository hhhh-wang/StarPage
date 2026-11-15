package editor

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/identity"
)

type DocumentCommandRepository interface {
	SaveDocumentCommand(context.Context, identity.Actor, string, Document) (*SaveResult, error)
}

type MutationRepository interface {
	CreateVersionCommand(context.Context, identity.Actor, string, CreateVersionInput) (*CommandResult, error)
	RestoreVersionCommand(context.Context, identity.Actor, string, string, CommandOptions) (*CommandResult, error)
	AddPageCommand(context.Context, identity.Actor, string, AddPageInput) (*CommandResult, error)
	DeletePageCommand(context.Context, identity.Actor, string, string, CommandOptions) (*CommandResult, error)
	LoadEditorCommand(context.Context, identity.Actor, string, string) (*CommandResult, error)
}

type VersionDiffRepository interface {
	LoadVersionDiff(context.Context, identity.Actor, string, string) (*VersionDiff, error)
}

type SaveReceipt struct {
	WorkID     string
	OwnerID    string
	RequestKey string
	Result     SaveResult
}

// Repository reads only committed documents; SaveState commits the document projection with its compatibility snapshot.
type Repository interface {
	LoadDocument(context.Context, string, string) (*Document, error)
	LoadRevisions(context.Context, string, string) ([]Revision, error)
	LoadSaveReceipt(context.Context, string, string, string) (*SaveResult, error)
	SaveEditorState(context.Context, int, []byte, SaveReceipt) error
}
