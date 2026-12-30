package httpserver

import (
	"net/http"
	"strconv"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *server) listWorks(w http.ResponseWriter, r *http.Request) {
	result, err := s.service.ListWorks(userID(r), workFilter(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) createWork(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[struct {
		content.CreateWorkInput
		RequestKey string `json:"requestKey,omitempty"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	work, err := s.service.CreateWorkContext(r.Context(), actorFrom(r), input.CreateWorkInput, contentRequestKey(r, input.RequestKey))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, work)
}

func (s *server) getWork(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	work, err := s.service.GetWorkContext(r.Context(), userID(r), workID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, work)
}

func (s *server) patchWork(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		app.PatchWorkInput
		RequestKey string `json:"requestKey,omitempty"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	work, err := s.service.PatchWorkContext(r.Context(), actorFrom(r), workID, input.PatchWorkInput, contentRequestKey(r, input.RequestKey))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, work)
}

func (s *server) deleteWork(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	command, err := decodeContentOperation(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	command.Operation, command.WorkID = "delete_work", workID
	if _, err := s.service.RunContentCommandContext(r.Context(), actorFrom(r), command); err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *server) restoreWork(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	command, err := decodeContentOperation(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	command.Operation, command.WorkID = "restore_work", workID
	result, appErr := s.service.RunContentCommandContext(r.Context(), actorFrom(r), command)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, result.Work)
}

func (s *server) purgeWork(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	command, err := decodeContentOperation(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	command.Operation, command.WorkID = "purge_work", workID
	if _, appErr := s.service.RunContentCommandContext(r.Context(), actorFrom(r), command); appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"purged": true})
}

func (s *server) duplicateWork(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	command, err := decodeContentOperation(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	command.Operation, command.WorkID = "duplicate_work", workID
	result, err := s.service.RunContentCommandContext(r.Context(), actorFrom(r), command)
	if err != nil {
		writeError(w, r, err)
		return
	}
	work, err := app.ContentCommandWorkDetail(result)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, work)
}

func (s *server) getBook(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	book, err := s.service.GetBook(userID(r), workID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, book)
}

func (s *server) patchBook(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		content.BookPatch
		RequestKey string `json:"requestKey,omitempty"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	book, err := s.service.PatchBookContext(r.Context(), actorFrom(r), workID, input.BookPatch, contentRequestKey(r, input.RequestKey))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, book)
}

func (s *server) addCharacter(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		content.CreateCharacterInput
		RequestKey string `json:"requestKey,omitempty"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	character, err := s.service.AddCharacterContext(r.Context(), actorFrom(r), workID, input.CreateCharacterInput, contentRequestKey(r, input.RequestKey))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, character)
}

func (s *server) deleteCharacter(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	characterID, err := requirePathParam(r, "characterID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	command, err := decodeContentOperation(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	command.Operation, command.WorkID, command.CharacterID = "delete_character", workID, characterID
	if _, err := s.service.RunContentCommandContext(r.Context(), actorFrom(r), command); err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *server) generateStory(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		Prompt          string `json:"prompt"`
		DeepThink       bool   `json:"deepThink"`
		WebSearch       bool   `json:"webSearch"`
		Personification bool   `json:"personification"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.service.CreateJob(userID(r), ai.CreateJobInput{
		RequestID:  requestID(r),
		WorkID:     workID,
		Capability: ai.CapStory,
		Prompt:     input.Prompt,
		Parameters: map[string]any{
			"deepThink":       input.DeepThink,
			"webSearch":       input.WebSearch,
			"personification": input.Personification,
		},
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, job)
}

func (s *server) generateStoryboard(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		Prompt string `json:"prompt"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if input.Prompt == "" {
		input.Prompt = "根据当前故事生成分镜"
	}
	job, err := s.service.CreateJob(userID(r), ai.CreateJobInput{
		RequestID:  requestID(r),
		WorkID:     workID,
		Capability: ai.CapStoryboard,
		Prompt:     input.Prompt,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, job)
}

func (s *server) generateCharacter(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		CharacterID string `json:"characterId"`
		Prompt      string `json:"prompt"`
		Style       string `json:"style"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.service.CreateJob(userID(r), ai.CreateJobInput{
		RequestID:  requestID(r),
		WorkID:     workID,
		Capability: ai.CapCharacter,
		Prompt:     input.Prompt,
		Parameters: map[string]any{"characterId": input.CharacterID, "style": input.Style},
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, job)
}

func (s *server) estimateBatchPages(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	estimate, appErr := s.service.EstimateBatchPages(userID(r), workID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, estimate)
}

func (s *server) generateAllPages(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	var input app.BatchPageConfirmation
	if r.ContentLength != 0 {
		input, err = decodeStrictJSON[app.BatchPageConfirmation](w, r)
		if err != nil {
			writeError(w, r, err)
			return
		}
	}
	result, appErr := s.service.GeneratePageBatch(userID(r), workID, requestID(r), input)
	if appErr != nil {
		if result != nil {
			writeSuccess(w, r, http.StatusAccepted, result)
			return
		}
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, result)
}

func (s *server) cancelWorkJobs(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	var selected []string
	if r.ContentLength != 0 {
		input, err := decodeStrictJSON[struct {
			JobIDs []string `json:"jobIds"`
		}](w, r)
		if err != nil || len(input.JobIDs) == 0 {
			writeError(w, r, apperr.BadRequest("请指定本次要取消的任务"))
			return
		}
		selected = input.JobIDs
	}
	result, appErr := s.service.CancelWorkJobs(userID(r), workID, selected...)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) generatePageArt(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	pageID, err := requirePathParam(r, "pageID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		Prompt           string `json:"prompt"`
		Style            string `json:"style"`
		Ratio            string `json:"ratio"`
		ExpectedCost     *int64 `json:"expectedCost"`
		ExpectedRevision *int64 `json:"expectedRevision"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.service.CreateJob(userID(r), ai.CreateJobInput{
		RequestID:        requestID(r),
		WorkID:           workID,
		Capability:       ai.CapPageImage,
		ExpectedCost:     input.ExpectedCost,
		ExpectedRevision: input.ExpectedRevision,
		Prompt:           input.Prompt,
		Parameters:       map[string]any{"pageId": pageID, "style": input.Style, "ratio": input.Ratio, "target": "page"},
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, job)
}

func (s *server) generateNarration(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	pageID, err := requirePathParam(r, "pageID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		Text             string  `json:"text"`
		Voice            string  `json:"voice"`
		Speed            float64 `json:"speed"`
		ExpectedCost     *int64  `json:"expectedCost"`
		ExpectedRevision *int64  `json:"expectedRevision"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.service.CreateJob(userID(r), ai.CreateJobInput{
		RequestID:        requestID(r),
		WorkID:           workID,
		Capability:       ai.CapTTS,
		ExpectedCost:     input.ExpectedCost,
		ExpectedRevision: input.ExpectedRevision,
		Prompt:           input.Text,
		Parameters:       map[string]any{"pageId": pageID, "voice": input.Voice, "speed": input.Speed},
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, job)
}

func (s *server) getDocument(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	document, err := s.service.GetDocument(userID(r), workID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, document)
}

func (s *server) saveDocument(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[editor.Document](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, err := s.service.SaveDocumentContext(r.Context(), actorFrom(r), workID, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) listVersions(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	versions, err := s.service.ListVersions(userID(r), workID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, versions)
}

func (s *server) createVersion(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.CreateVersionInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	version, err := s.service.CreateVersionContext(r.Context(), actorFrom(r), workID, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, version)
}

func (s *server) getVersion(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	versionID, err := requirePathParam(r, "versionID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	version, err := s.service.GetVersion(userID(r), workID, versionID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, version)
}

func (s *server) diffVersion(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	versionID, err := requirePathParam(r, "versionID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	diff, appErr := s.service.DiffVersionContext(r.Context(), actorFrom(r), workID, versionID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, diff)
}

func (s *server) restoreVersion(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	versionID, err := requirePathParam(r, "versionID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input := editor.CommandOptions{}
	if r.ContentLength != 0 {
		input, err = decodeJSON[editor.CommandOptions](w, r)
		if err != nil {
			writeError(w, r, err)
			return
		}
	}
	document, err := s.service.RestoreVersionContext(r.Context(), actorFrom(r), workID, versionID, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, document)
}

func (s *server) addPage(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.AddPageInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	page, err := s.service.AddPageContext(r.Context(), actorFrom(r), workID, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, page)
}

func (s *server) deletePage(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	pageID, err := requirePathParam(r, "pageID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input := editor.CommandOptions{RequestKey: r.URL.Query().Get("requestKey")}
	if value := r.URL.Query().Get("expectedRevision"); value != "" {
		revision, parseErr := strconv.ParseInt(value, 10, 64)
		if parseErr != nil || revision < 1 {
			writeError(w, r, apperr.BadRequest("当前文档版本必须是大于零的整数"))
			return
		}
		input.ExpectedRevision = &revision
	}
	if err := s.service.DeletePageContext(r.Context(), actorFrom(r), workID, pageID, input); err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *server) editorCommand(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	key, err := requirePathParam(r, "requestKey")
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, err := s.service.EditorCommandContext(r.Context(), actorFrom(r), workID, key)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) publishWork(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input := community.PublicationOptions{}
	if r.ContentLength != 0 {
		input, err = decodeJSON[community.PublicationOptions](w, r)
		if err != nil {
			writeError(w, r, err)
			return
		}
	}
	result, err := s.service.PublishWorkContext(r.Context(), actorFrom(r), workID, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, result)
}

func (s *server) unpublishWork(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input := community.PublicationOptions{}
	if r.ContentLength != 0 {
		input, err = decodeJSON[community.PublicationOptions](w, r)
		if err != nil {
			writeError(w, r, err)
			return
		}
	}
	if err := s.service.UnpublishWorkContext(r.Context(), actorFrom(r), workID, input); err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"unpublished": true})
}

func (s *server) publicationCommand(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	key, err := requirePathParam(r, "requestKey")
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, err := s.service.PublicationCommandContext(r.Context(), actorFrom(r), workID, key)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) listSeries(w http.ResponseWriter, r *http.Request) {
	series, err := s.service.SeriesList(userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, series)
}

func (s *server) createSeries(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[struct {
		app.CreateSeriesInput
		RequestKey string `json:"requestKey,omitempty"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	series, err := s.service.CreateSeriesContext(r.Context(), actorFrom(r), input.CreateSeriesInput, contentRequestKey(r, input.RequestKey))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, series)
}

func (s *server) getSeries(w http.ResponseWriter, r *http.Request) {
	seriesID, err := requirePathParam(r, "seriesID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	series, err := s.service.GetSeries(userID(r), seriesID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, series)
}

func (s *server) patchSeries(w http.ResponseWriter, r *http.Request) {
	seriesID, err := requirePathParam(r, "seriesID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		app.SeriesPatch
		RequestKey string `json:"requestKey,omitempty"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	series, appErr := s.service.PatchSeriesContext(r.Context(), actorFrom(r), seriesID, input.SeriesPatch, contentRequestKey(r, input.RequestKey))
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, series)
}

func (s *server) reorderSeries(w http.ResponseWriter, r *http.Request) {
	seriesID, err := requirePathParam(r, "seriesID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		WorkIDs           []string   `json:"workIds"`
		RequestKey        string     `json:"requestKey,omitempty"`
		ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, appErr := s.service.RunContentCommandContext(r.Context(), actorFrom(r), content.Command{Operation: "reorder_series", SeriesID: seriesID, RequestKey: contentRequestKey(r, input.RequestKey), WorkOrder: input.WorkIDs, ExpectedUpdatedAt: input.ExpectedUpdatedAt})
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, result.Series)
}

func (s *server) myAssignments(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.StudentAssignmentsContext(r.Context(), userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
}

func (s *server) studentCourses(w http.ResponseWriter, r *http.Request) {
	result, err := s.service.StudentCoursesContext(r.Context(), userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) learningCourse(w http.ResponseWriter, r *http.Request) {
	courseID, err := requirePathParam(r, "courseID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, err := s.service.LearningCourseContext(r.Context(), userID(r), courseID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) submitAssignment(w http.ResponseWriter, r *http.Request) {
	assignmentID, err := requirePathParam(r, "assignmentID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.StudentSubmissionInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	submission, appErr := s.service.SubmitAssignmentContext(r.Context(), actorFrom(r), assignmentID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, submission)
}

func (s *server) courseLearningProgress(w http.ResponseWriter, r *http.Request) {
	courseID, err := requirePathParam(r, "courseID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	progress, appErr := s.service.CourseProgressContext(r.Context(), userID(r), courseID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, progress)
}

func (s *server) completeCourseLesson(w http.ResponseWriter, r *http.Request) {
	courseID, err := requirePathParam(r, "courseID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	lessonID, err := requirePathParam(r, "lessonID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	progress, appErr := s.service.SetLessonCompletionContext(r.Context(), actorFrom(r), courseID, lessonID, true)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, progress)
}

func (s *server) uncompleteCourseLesson(w http.ResponseWriter, r *http.Request) {
	courseID, err := requirePathParam(r, "courseID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	lessonID, err := requirePathParam(r, "lessonID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	progress, appErr := s.service.SetLessonCompletionContext(r.Context(), actorFrom(r), courseID, lessonID, false)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, progress)
}

func (s *server) characterLibrary(w http.ResponseWriter, r *http.Request) {
	characters, err := s.service.CharacterLibrary(userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, characters)
}

func (s *server) createLibraryCharacter(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[struct {
		content.LibraryCharacterInput
		RequestKey string `json:"requestKey,omitempty"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	character, appErr := s.service.CreateLibraryCharacterContext(r.Context(), actorFrom(r), input.LibraryCharacterInput, contentRequestKey(r, input.RequestKey))
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusCreated, character)
}

func (s *server) updateLibraryCharacter(w http.ResponseWriter, r *http.Request) {
	characterID, err := requirePathParam(r, "characterID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		content.LibraryCharacterInput
		RequestKey        string     `json:"requestKey,omitempty"`
		ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	character, appErr := s.service.UpdateLibraryCharacterContext(r.Context(), actorFrom(r), characterID, input.LibraryCharacterInput, contentRequestKey(r, input.RequestKey), input.ExpectedUpdatedAt)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, character)
}

func (s *server) deleteLibraryCharacter(w http.ResponseWriter, r *http.Request) {
	characterID, err := requirePathParam(r, "characterID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	command, err := decodeContentOperation(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if appErr := s.service.DeleteLibraryCharacterContext(r.Context(), actorFrom(r), characterID, command.RequestKey, command.ExpectedUpdatedAt); appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *server) libraryCharacterVersions(w http.ResponseWriter, r *http.Request) {
	characterID, err := requirePathParam(r, "characterID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	versions, appErr := s.service.CharacterVersions(userID(r), characterID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, versions)
}

func (s *server) restoreLibraryCharacterVersion(w http.ResponseWriter, r *http.Request) {
	characterID, err := requirePathParam(r, "characterID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	versionID, err := requirePathParam(r, "versionID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	command, err := decodeContentOperation(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	character, appErr := s.service.RestoreCharacterVersionContext(r.Context(), actorFrom(r), characterID, versionID, command.RequestKey, command.ExpectedUpdatedAt)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, character)
}

func (s *server) duplicateLibraryCharacter(w http.ResponseWriter, r *http.Request) {
	characterID, err := requirePathParam(r, "characterID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	command, err := decodeContentOperation(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	character, appErr := s.service.DuplicateLibraryCharacterContext(r.Context(), actorFrom(r), characterID, command.RequestKey, command.ExpectedUpdatedAt)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusCreated, character)
}

func (s *server) useLibraryCharacter(w http.ResponseWriter, r *http.Request) {
	id, err := requirePathParam(r, "characterID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		WorkID            string     `json:"workId"`
		RequestKey        string     `json:"requestKey,omitempty"`
		ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, err := s.service.RunContentCommandContext(r.Context(), actorFrom(r), content.Command{Operation: "use_library_character", WorkID: input.WorkID, CharacterID: id, RequestKey: contentRequestKey(r, input.RequestKey), ExpectedUpdatedAt: input.ExpectedUpdatedAt})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result.Character)
}

func (s *server) generateLibraryCharacter(w http.ResponseWriter, r *http.Request) {
	characterID, err := requirePathParam(r, "characterID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		Prompt string `json:"prompt"`
		Style  string `json:"style"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, appErr := s.service.CreateJob(userID(r), ai.CreateJobInput{
		RequestID:  requestID(r),
		Capability: ai.CapCharacter,
		Prompt:     input.Prompt,
		Parameters: map[string]any{"characterId": characterID, "style": input.Style, "ratio": "1:1"},
	})
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, job)
}
