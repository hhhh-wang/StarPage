package app

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type savedInteraction struct {
	receipt community.InteractionReceipt
	digest  string
	expires time.Time
}

func (s *Service) ToggleLike(userID, publicationID string) (*community.ToggleResult, error) {
	return s.toggleInteractionMemory(userID, publicationID, "like")
}

func (s *Service) ToggleFavorite(userID, publicationID string) (*community.ToggleResult, error) {
	return s.toggleInteractionMemory(userID, publicationID, "favorite")
}

func (s *Service) toggleInteractionMemory(userID, publicationID, kind string) (*community.ToggleResult, error) {
	result, err := s.interactMemory(userID, community.Interaction{PublicationID: publicationID, Kind: kind})
	if err != nil {
		return nil, err
	}
	return result.Toggle, nil
}

func (s *Service) AddComment(userID, publicationID string, input CommentInput) (*community.Comment, error) {
	cmd, err := (community.Interaction{PublicationID: publicationID, Kind: "comment", Content: input.Content}).Normalize()
	if err != nil {
		return nil, err
	}
	result, err := s.interactMemory(userID, cmd)
	if err != nil {
		return nil, err
	}
	return result.Comment, nil
}

func (s *Service) InteractContext(ctx context.Context, actor identity.Actor, input community.Interaction) (*community.InteractionResult, error) {
	cmd, err := input.Normalize()
	if err != nil {
		return nil, err
	}
	if repo, ok := s.communityStore.(community.InteractionRepository); ok {
		return runDomainCommand(s, ctx, "互动未能保存，请稍后重试", func() (*community.InteractionResult, error) {
			return repo.ApplyInteraction(ctx, actor, cmd, prepareCommunityComment)
		})
	}
	return s.interactMemory(actor.UserID, cmd)
}

func prepareCommunityComment(user *identity.User, input community.Interaction, now time.Time) community.Comment {
	risk, _ := assessRiskForUser(user, input.Content)
	status := "visible"
	if risk == "high" {
		status = "pending"
	}
	return community.Comment{
		ID: idgen.New("cmt"), PublicationID: input.PublicationID, UserID: user.ID,
		UserName: user.Nickname, UserAvatar: user.AvatarURL, Content: input.Content, Status: status, CreatedAt: now,
	}
}

func (s *Service) interactMemory(userID string, cmd community.Interaction) (*community.InteractionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, err := s.currentUserLocked(userID)
	if err != nil {
		return nil, err
	}
	publication, err := s.publishedLocked(cmd.PublicationID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	key := cmd.ReceiptKey(userID)
	if saved, ok := s.interactions[key]; ok && now.Before(saved.expires) {
		if err := cmd.CheckReplay(saved.digest, saved.receipt); err != nil {
			return nil, err
		}
		if saved.receipt.Toggle != nil {
			toggle := *saved.receipt.Toggle
			return &community.InteractionResult{Toggle: &toggle}, nil
		}
		for _, item := range s.comments[cmd.PublicationID] {
			if item.ID == saved.receipt.CommentID && item.UserID == userID && (item.Status == "visible" || item.Status == "pending") {
				comment := *item
				return &community.InteractionResult{Comment: &comment}, nil
			}
		}
		return nil, apperr.NotFound("原留言已不可用")
	}
	result := &community.InteractionResult{}
	if cmd.Kind == "comment" {
		comment := prepareCommunityComment(user, cmd, now)
		s.comments[cmd.PublicationID] = append(s.comments[cmd.PublicationID], &comment)
		value := comment
		result.Comment = &value
	} else {
		values, count := s.likes, &publication.LikeCount
		if cmd.Kind == "favorite" {
			values, count = s.favorites, &publication.FavoriteCount
		}
		if values[cmd.PublicationID] == nil {
			values[cmd.PublicationID] = map[string]time.Time{}
		}
		_, exists := values[cmd.PublicationID][userID]
		if exists {
			delete(values[cmd.PublicationID], userID)
			*count = max(0, *count-1)
		} else {
			values[cmd.PublicationID][userID] = now
			*count++
		}
		if work := s.works[publication.WorkID]; work != nil {
			if cmd.Kind == "favorite" {
				work.FavoriteCount = *count
			} else {
				work.LikeCount = *count
			}
		}
		s.recordUserEventLocked(userID, cmd.Kind, cmd.PublicationID)
		result.Toggle = &community.ToggleResult{Active: !exists, Count: *count}
	}
	if key != "" {
		if len(s.interactions)%256 == 0 {
			for id, saved := range s.interactions {
				if !now.Before(saved.expires) {
					delete(s.interactions, id)
				}
			}
		}
		s.interactions[key] = savedInteraction{receipt: copyValue(result.Receipt()), digest: cmd.Digest(), expires: now.Add(community.InteractionRetention)}
	}
	s.markDirtyLocked()
	return result, nil
}
