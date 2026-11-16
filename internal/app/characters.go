package app

import (
	"fmt"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

func (s *Service) useLibraryCharacterMemory(ownerID, characterID, workID string) (*content.Character, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	source := s.characters[characterID]
	if source == nil || source.OwnerID != ownerID {
		return nil, apperr.NotFound("角色不存在")
	}
	work, err := s.currentWorkLocked(ownerID, workID)
	if err != nil {
		return nil, err
	}
	if work.Type != content.WorkTypeBook || s.books[workID] == nil {
		return nil, apperr.BadRequest("请选择星页作品")
	}
	if err := s.checkUserWriteAllowedLocked(ownerID); err != nil {
		return nil, err
	}
	book := s.books[workID]
	for _, character := range book.Characters {
		if character.SourceLibraryID == characterID || character.ID == characterID {
			result := copyValue(character)
			return &result, nil
		}
	}
	now := time.Now().UTC()
	character := content.ReuseLibraryCharacter(*source, idgen.New("chr"), now)
	book.Characters = append(book.Characters, character)
	book.UpdatedAt, work.UpdatedAt = now, now
	source.UseCount = s.characterUseCountLocked(characterID)
	s.markDirtyLocked()
	result := copyValue(character)
	return &result, nil
}

func (s *Service) characterUseCountLocked(characterID string) int {
	count := 0
	source := s.characters[characterID]
	if source == nil {
		return 0
	}
	for workID, book := range s.books {
		if work := s.works[workID]; work == nil || work.OwnerID != source.OwnerID {
			continue
		}
		for _, character := range book.Characters {
			if character.SourceLibraryID == characterID || character.ID == characterID {
				count++
				break
			}
		}
	}
	return count
}

func (s *Service) characterGeneratingLocked(characterID string) bool {
	for _, job := range s.jobsByID {
		if job.Capability != ai.CapCharacter || (job.Status != ai.JobQueued && job.Status != ai.JobRunning) {
			continue
		}
		parameters, _ := job.Input["parameters"].(map[string]any)
		if stringParameter(parameters, "characterId", "") == characterID {
			return true
		}
	}
	return false
}

func (s *Service) validateCharacterJobLocked(ownerID string, input ai.CreateJobInput) error {
	if input.Capability != ai.CapCharacter {
		return nil
	}
	id := stringParameter(input.Parameters, "characterId", "")
	if id == "" {
		return apperr.BadRequest("请选择要生成形象的角色")
	}
	if input.WorkID == "" {
		character := s.characters[id]
		if character == nil || character.OwnerID != ownerID {
			return apperr.NotFound("角色不存在")
		}
		return nil
	}
	if _, err := s.currentWorkLocked(ownerID, input.WorkID); err != nil {
		return err
	}
	if book := s.books[input.WorkID]; book != nil {
		for _, character := range book.Characters {
			if character.ID == id {
				return nil
			}
		}
	}
	return apperr.NotFound("作品中不存在该角色")
}

func (s *Service) applyLibraryPortraitLocked(ownerID, characterID, imageURL string) error {
	character := s.characters[characterID]
	if character == nil || character.OwnerID != ownerID {
		return apperr.NotFound("角色不存在")
	}
	if len(s.characterVersions[characterID]) == 0 {
		s.recordCharacterVersionLocked(character, "生成前版本")
	}
	character.ImageURL = imageURL
	character.Version = max(1, character.Version) + 1
	character.UpdatedAt = time.Now().UTC()
	s.recordCharacterVersionLocked(character, fmt.Sprintf("形象版本 %d", character.Version))
	return nil
}
