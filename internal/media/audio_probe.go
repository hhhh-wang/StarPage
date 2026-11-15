package media

import "context"

type AudioProbe interface {
	Duration(context.Context, []byte, string) (float64, error)
}
