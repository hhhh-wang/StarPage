package app

import (
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

func (s *Service) recordUserEventLocked(userID, kind, source string) {
	if strings.TrimSpace(userID) == "" {
		return
	}
	event := &admin.UserEvent{
		ID: idgen.New("evt"), UserID: userID, Kind: strings.TrimSpace(kind),
		Source: truncateRunes(strings.TrimSpace(source), 60), OccurredAt: time.Now().UTC(),
	}
	s.userEvents = append(s.userEvents, event)
	if len(s.userEvents) > 100000 {
		s.userEvents = append([]*admin.UserEvent(nil), s.userEvents[len(s.userEvents)-100000:]...)
	}
	s.markDirtyLocked()
}
