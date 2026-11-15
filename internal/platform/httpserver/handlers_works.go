package httpserver

import (
	"net/http"
	"strconv"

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
	input, err := decodeJSON[content.CreateWorkInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	work, err := s.service.CreateWork(userID(r), input)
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
	input, err := decodeJSON[app.PatchWorkInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	work, err := s.service.PatchWork(userID(r), workID, input)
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
	if err := s.service.DeleteWork(userID(r), workID); err != nil {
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
	work, appErr := s.service.RestoreWork(userID(r), workID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, work)
}

func (s *server) purgeWork(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if appErr := s.service.PurgeWork(userID(r), workID); appErr != nil {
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
	work, err := s.service.DuplicateWork(userID(r), workID)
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
	input, err := decodeJSON[content.BookPatch](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	book, err := s.service.PatchBook(userID(r), workID, input)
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
	input, err := decodeJSON[content.CreateCharacterInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	character, err := s.service.AddCharacter(userID(r), workID, input)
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
	if err := s.service.DeleteCharacter(userID(r), workID, characterID); err != nil {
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
	result, appErr := s.service.GenerateAllPages(userID(r), workID, requestID(r))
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
	result, appErr := s.service.CancelWorkJobs(userID(r), workID)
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
		Prompt string `json:"prompt"`
		Style  string `json:"style"`
		Ratio  string `json:"ratio"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.service.CreateJob(userID(r), ai.CreateJobInput{
		RequestID:  requestID(r),
		WorkID:     workID,
		Capability: ai.CapPageImage,
		Prompt:     input.Prompt,
		Parameters: map[string]any{"pageId": pageID, "style": input.Style, "ratio": input.Ratio, "target": "page"},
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
		Text  string  `json:"text"`
		Voice string  `json:"voice"`
		Speed float64 `json:"speed"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.service.CreateJob(userID(r), ai.CreateJobInput{
		RequestID:  requestID(r),
		WorkID:     workID,
		Capability: ai.CapTTS,
		Prompt:     input.Text,
		Parameters: map[string]any{"pageId": pageID, "voice": input.Voice, "speed": input.Speed},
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
	input, err := decodeJSON[app.CreateSeriesInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	series, err := s.service.CreateSeries(userID(r), input)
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
	input, err := decodeJSON[app.SeriesPatch](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	series, appErr := s.service.PatchSeries(userID(r), seriesID, input)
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
		WorkIDs []string `json:"workIds"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	series, appErr := s.service.ReorderSeries(userID(r), seriesID, input.WorkIDs)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, series)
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
	submission, appErr := s.service.SubmitAssignment(userID(r), assignmentID, input)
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
	progress, appErr := s.service.CompleteCourseLesson(userID(r), courseID, lessonID)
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
	progress, appErr := s.service.UncompleteCourseLesson(userID(r), courseID, lessonID)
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
	input, err := decodeJSON[content.LibraryCharacterInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	character, appErr := s.service.CreateLibraryCharacter(userID(r), input)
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
	input, err := decodeJSON[content.LibraryCharacterInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	character, appErr := s.service.UpdateLibraryCharacter(userID(r), characterID, input)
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
	if appErr := s.service.DeleteLibraryCharacter(userID(r), characterID); appErr != nil {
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
	character, appErr := s.service.RestoreCharacterVersion(userID(r), characterID, versionID)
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
	character, appErr := s.service.DuplicateLibraryCharacter(userID(r), characterID)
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
		WorkID string `json:"workId"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	character, err := s.service.UseLibraryCharacter(userID(r), id, input.WorkID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, character)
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
