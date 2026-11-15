package content

import (
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/video"
)

func PrepareCreatedWork(input CreateWorkInput, user identity.User, workID, coverURL string, now time.Time, newID func(string) string) (*WorkState, error) {
	input, err := PrepareWorkInput(input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	now = now.UTC().Truncate(time.Microsecond)
	title, style, language, age := input.Title, input.Style, input.Language, input.AgeRange
	if title == "" {
		title = DefaultWorkTitle(input.Type)
	}
	if style == "" {
		style = "治愈手绘"
	}
	if language == "" {
		language = "zh-CN"
	}
	if age == "" {
		age = "3-6岁"
	}
	work := Work{ID: workID, OwnerID: user.ID, OwnerName: user.Nickname, Type: input.Type, Title: title, Subtitle: input.Subtitle, CoverURL: coverURL, Style: style, Ratio: input.Ratio, Language: language, AgeRange: age, Tags: append([]string(nil), input.Tags...), Status: StatusDraft, SeriesID: input.SeriesID, PageCount: 1, CreatedAt: now, UpdatedAt: now}
	state := &WorkState{Work: work}
	if input.Type == WorkTypeBook {
		genre := input.Genre
		if genre == "" {
			genre = "童话"
		}
		state.Book = &Book{WorkID: workID, Step: 1, Theme: input.Theme, Genre: genre, AgeRange: age, Language: language, Perspective: "第三人称", WordTarget: 600, Characters: []Character{}, Shots: []Shot{}, UpdatedAt: now}
		state.Document = &editor.Document{SchemaVersion: editor.DocumentSchemaVersion, WorkID: workID, Revision: 1, Meta: editor.Meta{Title: title, Author: user.Nickname, Style: style, Ratio: input.Ratio, Language: language}, Pages: []editor.Page{{ID: newID("pg"), Index: 0, Kind: "cover", Ratio: input.Ratio, Background: coverURL, BackgroundColor: "#F3EBDD", Objects: []editor.CanvasObject{}}}, UpdatedAt: now}
	}
	if input.Type == WorkTypeVideo {
		genre := input.Genre
		if genre == "" {
			genre = "成长故事"
		}
		state.Video = &video.Project{WorkID: workID, OwnerID: user.ID, Step: video.StepStory, Theme: input.Theme, Genre: genre, Style: style, Ratio: input.Ratio, Voice: "star-gentle", SubtitleStyle: "candy", SubtitleFontSize: 42, SubtitlePosition: "bottom", CoverTitle: title, CoverURL: coverURL, Shots: []video.Shot{}, CreatedAt: now, UpdatedAt: now}
	}
	return state, nil
}

func PrepareDuplicatedWork(source WorkState, library map[string]LibraryCharacter, workID string, now time.Time, newID func(string) string) (*WorkState, error) {
	body, err := json.Marshal(source)
	if err != nil {
		return nil, apperr.BadRequest("作品包含不可复制的数据")
	}
	var copy WorkState
	if err := json.Unmarshal(body, &copy); err != nil {
		return nil, err
	}
	now = now.UTC().Truncate(time.Microsecond)
	copy.Work.ID, copy.Work.Title, copy.Work.Status = workID, source.Work.Title+" · 副本", StatusDraft
	copy.Work.PublishedAt, copy.Work.DeletedAt = nil, nil
	copy.Work.LikeCount, copy.Work.FavoriteCount, copy.Work.ViewCount = 0, 0, 0
	copy.Work.CreatedAt, copy.Work.UpdatedAt = now, now
	mapping := map[string]string{}
	if copy.Book != nil {
		copy.Book.WorkID, copy.Book.UpdatedAt = workID, now
		for index := range copy.Book.Characters {
			character := &copy.Book.Characters[index]
			oldID := character.ID
			if character.SourceLibraryID == "" && library[oldID].OwnerID == source.Work.OwnerID {
				character.SourceLibraryID = oldID
			}
			character.ID, character.CreatedAt = newID("chr"), now
			mapping[oldID] = character.ID
		}
		for index := range copy.Book.Shots {
			shot := &copy.Book.Shots[index]
			oldID := shot.ID
			shot.ID = newID("sht")
			mapping[oldID] = shot.ID
		}
	}
	if copy.Document != nil {
		copy.Document.WorkID, copy.Document.Revision, copy.Document.Meta.Title, copy.Document.UpdatedAt = workID, 1, copy.Work.Title, now
		for index := range copy.Document.Pages {
			page := &copy.Document.Pages[index]
			oldID := page.ID
			page.ID = newID("pg")
			mapping[oldID] = page.ID
			for objectIndex := range page.Objects {
				object := &page.Objects[objectIndex]
				oldID = object.ID
				object.ID = newID("obj")
				mapping[oldID] = object.ID
			}
		}
		if copy.Book != nil {
			for index := range copy.Book.Shots {
				copy.Book.Shots[index].PageID = mapping[copy.Book.Shots[index].PageID]
			}
		}
	}
	if copy.Video != nil {
		copy.Video.WorkID, copy.Video.CreatedAt, copy.Video.UpdatedAt = workID, now, now
		for index := range copy.Video.Shots {
			oldID := copy.Video.Shots[index].ID
			copy.Video.Shots[index].ID = newID("vsh")
			mapping[oldID] = copy.Video.Shots[index].ID
		}
	}
	if copy.CardSet != nil {
		copy.CardSet.Set.ID, copy.CardSet.Set.WorkID, copy.CardSet.Set.CreatedAt, copy.CardSet.Set.UpdatedAt = workID, workID, now, now
		for index := range copy.CardSet.Cards {
			card := &copy.CardSet.Cards[index]
			oldID := card.ID
			card.ID, card.SetID, card.OwnerID, card.CreatedAt, card.UpdatedAt = newID("crd"), workID, source.Work.OwnerID, now, now
			mapping[oldID] = card.ID
		}
	}
	body, _ = json.Marshal(copy)
	var structured any
	if err := json.Unmarshal(body, &structured); err != nil {
		return nil, err
	}
	remapContentObjectReferences(structured, mapping)
	body, _ = json.Marshal(structured)
	if err := json.Unmarshal(body, &copy); err != nil {
		return nil, err
	}
	return &copy, nil
}

func remapContentObjectReferences(value any, mapping map[string]string) {
	switch value := value.(type) {
	case []any:
		for _, child := range value {
			remapContentObjectReferences(child, mapping)
		}
	case map[string]any:
		for key, child := range value {
			switch key {
			case "characterId", "characterID", "pageId", "pageID", "objectId", "shotId", "targetId", "linkedObjectId", "parentId":
				if id, ok := child.(string); ok && mapping[id] != "" {
					value[key] = mapping[id]
				}
			case "characterIds", "pageIds", "objectIds", "shotIds":
				if ids, ok := child.([]any); ok {
					for index, id := range ids {
						if text, ok := id.(string); ok && mapping[text] != "" {
							ids[index] = mapping[text]
						}
					}
				}
			default:
				remapContentObjectReferences(child, mapping)
			}
		}
	}
}

func PrepareSeriesOrder(series Series, works []Work, input []string) ([]string, error) {
	eligible := map[string]Work{}
	for _, work := range works {
		if work.OwnerID == series.OwnerID && work.SeriesID == series.ID && work.DeletedAt == nil {
			eligible[work.ID] = work
		}
	}
	order, seen := []string{}, map[string]bool{}
	for _, id := range input {
		if _, exists := eligible[id]; !exists {
			return nil, apperr.BadRequest("系列内作品顺序包含无效作品")
		}
		if !seen[id] {
			order, seen[id] = append(order, id), true
		}
	}
	missing := []Work{}
	for id, work := range eligible {
		if !seen[id] {
			missing = append(missing, work)
		}
	}
	sort.Slice(missing, func(i, j int) bool {
		if missing[i].CreatedAt.Equal(missing[j].CreatedAt) {
			return missing[i].ID < missing[j].ID
		}
		return missing[i].CreatedAt.Before(missing[j].CreatedAt)
	})
	for _, work := range missing {
		order = append(order, work.ID)
	}
	return order, nil
}

func NormalizeSeriesCreatedTags(tags []string) []string {
	result, seen := []string{}, map[string]bool{}
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag != "" && !seen[strings.ToLower(tag)] && len(result) < 8 {
			result, seen[strings.ToLower(tag)] = append(result, tag), true
		}
	}
	return result
}
