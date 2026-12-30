package httpserver

import (
	"net/http"
	"strings"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	result, err := s.service.HomePageContext(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) publicTopics(w http.ResponseWriter, r *http.Request) {
	result, err := s.service.PublicTopicsContext(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) publicTopic(w http.ResponseWriter, r *http.Request) {
	topicID, err := requirePathParam(r, "topicID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	topic, cards, appErr := s.service.PublicTopicContext(r.Context(), topicID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]any{"topic": topic, "items": cards})
}

func (s *server) publications(w http.ResponseWriter, r *http.Request) {
	filter := app.PublicationFilter{
		Type:     queryString(r, "type", ""),
		SeriesID: queryString(r, "seriesId", ""),
		Query:    queryString(r, "q", ""),
		Topic:    queryString(r, "topic", ""),
		Sort:     queryString(r, "sort", "latest"),
		Page:     queryInt(r, "page", 1),
		PageSize: queryInt(r, "pageSize", 12),
	}
	result, err := s.service.ListPublicationsContext(r.Context(), actorFrom(r).UserID, filter)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) publication(w http.ResponseWriter, r *http.Request) {
	publicationID, err := requirePathParam(r, "publicationID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	detail, err := s.service.GetPublicationContext(r.Context(), actorFrom(r).UserID, publicationID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, detail)
}

func (s *server) recordView(w http.ResponseWriter, r *http.Request) {
	publicationID, err := requirePathParam(r, "publicationID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.service.RecordView(publicationID); err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"recorded": true})
}

func (s *server) getReadingProgress(w http.ResponseWriter, r *http.Request) {
	publicationID, err := requirePathParam(r, "publicationID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	progress, appErr := s.service.ReadingProgressContext(r.Context(), userID(r), publicationID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, progress)
}

func (s *server) saveReadingProgress(w http.ResponseWriter, r *http.Request) {
	publicationID, err := requirePathParam(r, "publicationID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		PageID    string `json:"pageId"`
		PageIndex int    `json:"pageIndex"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	progress, appErr := s.service.SaveReadingProgress(userID(r), publicationID, input.PageID, input.PageIndex)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, progress)
}

func (s *server) publicComments(w http.ResponseWriter, r *http.Request) {
	publicationID, err := requirePathParam(r, "publicationID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	detail, appErr := s.service.GetPublicationContext(r.Context(), "", publicationID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, detail.Comments)
}

func (s *server) publicSeries(w http.ResponseWriter, r *http.Request) {
	seriesID, err := requirePathParam(r, "seriesID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, appErr := s.service.SeriesPageContext(r.Context(), seriesID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) articles(w http.ResponseWriter, r *http.Request) {
	result, err := s.service.ArticlesContext(r.Context(), queryString(r, "type", ""), queryString(r, "q", ""), queryInt(r, "page", 1), queryInt(r, "pageSize", 9))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) article(w http.ResponseWriter, r *http.Request) {
	slug, err := requirePathParam(r, "slug")
	if err != nil {
		writeError(w, r, err)
		return
	}
	article, appErr := s.service.ArticleContext(r.Context(), slug)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, article)
}

func (s *server) activities(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.ActivitiesContext(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
}

func (s *server) activity(w http.ResponseWriter, r *http.Request) {
	activityID, err := requirePathParam(r, "activityID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	activity, appErr := s.service.ActivityContext(r.Context(), activityID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, activity)
}

func (s *server) activityCompetition(w http.ResponseWriter, r *http.Request) {
	activityID, err := requirePathParam(r, "activityID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	view, appErr := s.service.ActivityCompetitionContext(r.Context(), actorFrom(r), activityID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, view)
}

func (s *server) submitActivityWork(w http.ResponseWriter, r *http.Request) {
	activityID, err := requirePathParam(r, "activityID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.ActivitySubmissionInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	submission, appErr := s.service.SubmitActivityWork(userID(r), activityID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusCreated, submission)
}

func (s *server) signupActivity(w http.ResponseWriter, r *http.Request) {
	activityID, err := requirePathParam(r, "activityID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.ActivitySignupInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	signup, err := s.service.SignupActivity(userID(r), activityID, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, signup)
}

func (s *server) myActivitySignups(w http.ResponseWriter, r *http.Request) {
	rows, err := s.service.MyActivitySignupsContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, rows)
}

func (s *server) faqs(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.FAQsContext(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
}

func (s *server) notices(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.NoticesContext(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
}

func (s *server) courses(w http.ResponseWriter, r *http.Request) {
	filter := app.CourseFilter{
		Grade:    queryString(r, "grade", ""),
		Category: queryString(r, "category", ""),
		Query:    queryString(r, "q", ""),
		Sort:     queryString(r, "sort", ""),
	}
	items, err := s.service.CoursesContext(r.Context(), filter)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
}

func (s *server) course(w http.ResponseWriter, r *http.Request) {
	courseID, err := requirePathParam(r, "courseID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	course, appErr := s.service.CourseContext(r.Context(), courseID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, course)
}

func (s *server) createConsultation(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.ConsultationInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	consultation, appErr := s.service.CreateConsultation(input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusCreated, consultation)
}

func (s *server) kidsHome(w http.ResponseWriter, r *http.Request) {
	if !s.service.FeatureEnabled("kids.mode", actorFrom(r).UserID) {
		writeError(w, r, apperr.Forbidden("儿童创意乐园当前未开放"))
		return
	}
	result, err := s.service.KidsHomeContext(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) favoritePublications(w http.ResponseWriter, r *http.Request) {
	result, err := s.service.FavoritePublicationsContext(r.Context(), userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) myReports(w http.ResponseWriter, r *http.Request) {
	publicationID := strings.TrimSpace(queryString(r, "publicationId", ""))
	if publicationID == "" {
		writeError(w, r, apperr.BadRequest("请选择要查询的作品"))
		return
	}
	result, err := s.service.MyReportsContext(r.Context(), userID(r), publicationID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) toggleLike(w http.ResponseWriter, r *http.Request) {
	s.writeInteraction(w, r, "like")
}

func (s *server) toggleFavorite(w http.ResponseWriter, r *http.Request) {
	s.writeInteraction(w, r, "favorite")
}

func (s *server) addComment(w http.ResponseWriter, r *http.Request) {
	s.writeInteraction(w, r, "comment")
}

func (s *server) writeInteraction(w http.ResponseWriter, r *http.Request, kind string) {
	publicationID, err := requirePathParam(r, "publicationID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	command := community.Interaction{PublicationID: publicationID, Kind: kind, RequestKey: r.Header.Get("Idempotency-Key")}
	if keys := r.Header.Values("Idempotency-Key"); len(keys) > 1 || len(keys) == 1 && strings.TrimSpace(keys[0]) == "" {
		writeError(w, r, apperr.BadRequest("请提供一个有效的请求标识"))
		return
	}
	if kind == "comment" {
		input, err := decodeJSON[app.CommentInput](w, r)
		if err != nil {
			writeError(w, r, err)
			return
		}
		command.Content = input.Content
	}
	result, appErr := s.service.InteractContext(r.Context(), actorFrom(r), command)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	if result.Comment != nil {
		writeSuccess(w, r, http.StatusCreated, result.Comment)
		return
	}
	writeSuccess(w, r, http.StatusOK, result.Toggle)
}

func (s *server) submitReport(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.ReportInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	report, appErr := s.service.SubmitReport(userID(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusCreated, report)
}
