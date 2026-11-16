package video

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type ProjectCreationPolicy struct {
	WorkID, OwnerID, Title, Style, Ratio, CoverURL, AgreementVersion string
	Now                                                              time.Time
}

func NormalizeCreateProjectInput(input CreateProjectInput) (CreateProjectInput, error) {
	if !input.AgreementAccepted {
		return input, fmt.Errorf("首次使用视频创作前，请阅读并同意视频服务协议")
	}
	input.Title, input.Theme, input.Genre, input.Style = strings.TrimSpace(input.Title), strings.TrimSpace(input.Theme), strings.TrimSpace(input.Genre), strings.TrimSpace(input.Style)
	if input.Theme == "" {
		return input, fmt.Errorf("请先写下视频想讲的故事")
	}
	input.Ratio = NormalizeProjectRatio(input.Ratio)
	input.AgreementVersion = strings.TrimSpace(input.AgreementVersion)
	return input, nil
}

func PrepareCreatedProject(input CreateProjectInput, policy ProjectCreationPolicy) (Project, error) {
	input, err := NormalizeCreateProjectInput(input)
	if err != nil {
		return Project{}, err
	}
	genre := input.Genre
	if genre == "" {
		genre = "成长故事"
	}
	version := input.AgreementVersion
	if version == "" {
		version = policy.AgreementVersion
	}
	now := policy.Now.UTC()
	return Project{WorkID: policy.WorkID, OwnerID: policy.OwnerID, Step: StepStory, Theme: input.Theme, Genre: genre, Style: policy.Style, Ratio: policy.Ratio, Voice: "star-gentle", SubtitleStyle: "candy", SubtitleFontSize: 42, SubtitlePosition: "bottom", CoverTitle: policy.Title, CoverURL: policy.CoverURL, AgreementVersion: version, AgreementAcceptedAt: &now, Shots: []Shot{}, CreatedAt: now, UpdatedAt: now}, nil
}

func PrepareProjectPatch(current Project, input PatchProjectInput, now time.Time, agreementVersion string, newID func(string) string) (Project, error) {
	if err := ValidatePatch(input); err != nil {
		return current, err
	}
	body, err := json.Marshal(current)
	if err != nil {
		return current, fmt.Errorf("视频项目包含不可保存的数据")
	}
	var next Project
	if err := json.Unmarshal(body, &next); err != nil {
		return current, err
	}
	if input.Step != nil {
		next.Step = *input.Step
	}
	for _, field := range []struct {
		input *string
		value *string
	}{{input.Theme, &next.Theme}, {input.Genre, &next.Genre}, {input.Script, &next.Script}, {input.Summary, &next.Summary}, {input.Moral, &next.Moral}, {input.Voice, &next.Voice}, {input.MusicID, &next.MusicID}, {input.MusicTitle, &next.MusicTitle}, {input.CoverTitle, &next.CoverTitle}, {input.CoverSubtitle, &next.CoverSubtitle}, {input.CoverURL, &next.CoverURL}} {
		if field.input != nil {
			*field.value = strings.TrimSpace(*field.input)
		}
	}
	if input.Style != nil && strings.TrimSpace(*input.Style) != "" {
		next.Style = strings.TrimSpace(*input.Style)
	}
	if input.Ratio != nil {
		next.Ratio = NormalizeProjectRatio(*input.Ratio)
	}
	if input.SubtitleStyle != nil {
		next.SubtitleStyle = NormalizeProjectSubtitleStyle(*input.SubtitleStyle)
	}
	if input.SubtitleFontSize != nil {
		next.SubtitleFontSize = max(28, min(64, *input.SubtitleFontSize))
	}
	if input.SubtitlePosition != nil {
		next.SubtitlePosition = NormalizeProjectSubtitlePosition(*input.SubtitlePosition)
	}
	if input.AgreementAccepted != nil {
		version := agreementVersion
		if input.AgreementVersion != nil {
			version = strings.TrimSpace(*input.AgreementVersion)
		}
		at := now.UTC()
		next.AgreementVersion, next.AgreementAcceptedAt = version, &at
	}
	if input.Shots != nil {
		next.Shots = PrepareProjectShots(*input.Shots, newID)
	}
	next.Duration = 0
	for _, shot := range next.Shots {
		next.Duration += shot.Duration
	}
	if input.Duration != nil && len(next.Shots) == 0 {
		next.Duration = max(1, min(300, *input.Duration))
	}
	next.UpdatedAt = timestamp.Next(current.UpdatedAt, now)
	return next, nil
}

func PrepareProjectShots(input []Shot, newID func(string) string) []Shot {
	result := make([]Shot, 0, len(input))
	for index, shot := range input {
		shot.ID = strings.TrimSpace(shot.ID)
		if shot.ID == "" {
			shot.ID = newID("vsh")
		}
		shot.Index = index + 1
		shot.Title = strings.TrimSpace(shot.Title)
		if shot.Title == "" {
			shot.Title = fmt.Sprintf("镜头 %02d", index+1)
		}
		shot.Narration, shot.Visual, shot.Prompt, shot.Subtitle = strings.TrimSpace(shot.Narration), strings.TrimSpace(shot.Visual), strings.TrimSpace(shot.Prompt), strings.TrimSpace(shot.Subtitle)
		if shot.Subtitle == "" {
			shot.Subtitle = shot.Narration
		}
		if shot.Duration <= 0 {
			shot.Duration = 4
		} else {
			shot.Duration = max(1, min(30, shot.Duration))
		}
		shot.Transition = NormalizeProjectTransition(shot.Transition)
		if shot.TransitionDuration <= 0 {
			shot.TransitionDuration = DefaultTransitionDuration
		} else {
			shot.TransitionDuration = max(MinTransitionDuration, min(MaxTransitionDuration, shot.TransitionDuration))
		}
		if shot.Status == "" {
			shot.Status = ShotDraft
		}
		if strings.TrimSpace(shot.ImageURL) != "" {
			shot.Status = ShotReady
		}
		result = append(result, shot)
	}
	return result
}

func NormalizeProjectRatio(value string) string {
	if value == "9:16" || value == "1:1" {
		return value
	}
	return "16:9"
}

func NormalizeProjectTransition(value string) string {
	switch value = strings.ToLower(strings.TrimSpace(value)); value {
	case "slide", "zoom", "none", TransitionFade:
		return value
	}
	return TransitionFade
}

func NormalizeProjectSubtitleStyle(value string) string {
	switch value = strings.TrimSpace(value); value {
	case "minimal", "storybook", "candy":
		return value
	}
	return "candy"
}

func NormalizeProjectSubtitlePosition(value string) string {
	switch value = strings.TrimSpace(value); value {
	case "top", "middle", "bottom":
		return value
	}
	return "bottom"
}
