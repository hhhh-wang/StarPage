package video

import "context"

type Repository interface {
	LoadVideoProject(context.Context, string, string) (*Project, error)
}
