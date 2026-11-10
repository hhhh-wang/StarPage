package httpserver

import (
	"net/http"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"

	"github.com/hhhh-wang/starpage/internal/app"
)

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.HomePage())
}

func (s *server) publicTopics(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.PublicTopics())
}

func (s *server) publicTopic(w http.ResponseWriter, r *http.Request) {
	topicID, err := requirePathParam(r, "topicID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	topic, cards, appErr := s.service.PublicTopic(topicID)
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
	writeSuccess(w, r, http.StatusOK, s.service.ListPublications(actorFrom(r).UserID, filter))
}

func (s *server) publication(w http.ResponseWriter, r *http.Request) {
	publicationID, err := requirePathParam(r, "publicationID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	detail, err := s.service.GetPublication(actorFrom(r).UserID, publicationID)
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
	s.service.RecordView(publicationID)
	writeSuccess(w, r, http.StatusOK, map[string]bool{"recorded": true})
}

func (s *server) getReadingProgress(w http.ResponseWriter, r *http.Request) {
	publicationID, err := requirePathParam(r, "publicationID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	progress, appErr := s.service.GetReadingProgress(userID(r), publicationID)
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
	detail, appErr := s.service.GetPublication("", publicationID)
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
	result, appErr := s.service.SeriesPage(seriesID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) articles(w http.ResponseWriter, r *http.Request) {
	result := s.service.Articles(queryString(r, "type", ""), queryString(r, "q", ""), queryInt(r, "page", 1), queryInt(r, "pageSize", 9))
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) article(w http.ResponseWriter, r *http.Request) {
	slug, err := requirePathParam(r, "slug")
	if err != nil {
		writeError(w, r, err)
		return
	}
	article, appErr := s.service.Article(slug)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, article)
}

func (s *server) activities(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.Activities())
}

func (s *server) activity(w http.ResponseWriter, r *http.Request) {
	activityID, err := requirePathParam(r, "activityID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	activity, appErr := s.service.Activity(activityID)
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
	view, appErr := s.service.ActivityCompetition(activityID, userID(r))
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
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
	writeSuccess(w, r, http.StatusOK, s.service.MyActivitySignups(userID(r)))
}

func (s *server) faqs(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.FAQs())
}

func (s *server) notices(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.Notices())
}

func (s *server) courses(w http.ResponseWriter, r *http.Request) {
	filter := app.CourseFilter{
		Grade:    queryString(r, "grade", ""),
		Category: queryString(r, "category", ""),
		Query:    queryString(r, "q", ""),
		Sort:     queryString(r, "sort", ""),
	}
	writeSuccess(w, r, http.StatusOK, s.service.Courses(filter))
}

func (s *server) course(w http.ResponseWriter, r *http.Request) {
	courseID, err := requirePathParam(r, "courseID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	course, appErr := s.service.Course(courseID)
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
	writeSuccess(w, r, http.StatusOK, s.service.KidsHome())
}

func (s *server) favoritePublications(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.FavoritePublications(userID(r)))
}

func (s *server) toggleLike(w http.ResponseWriter, r *http.Request) {
	publicationID, err := requirePathParam(r, "publicationID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, appErr := s.service.ToggleLike(userID(r), publicationID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) toggleFavorite(w http.ResponseWriter, r *http.Request) {
	publicationID, err := requirePathParam(r, "publicationID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, appErr := s.service.ToggleFavorite(userID(r), publicationID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) addComment(w http.ResponseWriter, r *http.Request) {
	publicationID, err := requirePathParam(r, "publicationID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.CommentInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	comment, appErr := s.service.AddComment(userID(r), publicationID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusCreated, comment)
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
