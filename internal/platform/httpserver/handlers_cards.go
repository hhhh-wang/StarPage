package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
)

func (s *server) createCardSet(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[struct {
		cards.CreateSetInput
		content.CreativeCommandOptions
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	detail, err := s.service.CreateCardSetContext(r.Context(), actorFrom(r), input.CreateSetInput, contentRequestKey(r, input.RequestKey))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, detail)
}

func (s *server) getCardSet(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	project, err := s.service.GetCardSetContext(r.Context(), userID(r), workID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, project)
}

func (s *server) patchCardSet(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		cards.PatchSetInput
		content.CreativeCommandOptions
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	project, err := s.service.PatchCardSetContext(r.Context(), actorFrom(r), workID, input.PatchSetInput, contentRequestKey(r, input.RequestKey), input.ExpectedUpdatedAt)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, project)
}

func (s *server) patchCard(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	cardID, err := requirePathParam(r, "cardID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		cards.PatchCardInput
		content.CreativeCommandOptions
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	card, err := s.service.PatchCardContext(r.Context(), actorFrom(r), workID, cardID, input.PatchCardInput, contentRequestKey(r, input.RequestKey), input.ExpectedUpdatedAt)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, card)
}

func (s *server) addCard(w http.ResponseWriter, r *http.Request) {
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
	card, err := s.service.AddCardContext(r.Context(), actorFrom(r), workID, command.RequestKey, command.ExpectedUpdatedAt)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, card)
}

func (s *server) deleteCard(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	cardID, err := requirePathParam(r, "cardID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	command, err := decodeContentOperation(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.service.DeleteCardContext(r.Context(), actorFrom(r), workID, cardID, command.RequestKey, command.ExpectedUpdatedAt); err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *server) generateCardArt(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	cardID, err := requirePathParam(r, "cardID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.service.GenerateCardArtJob(userID(r), workID, cardID, requestID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, job)
}

func (s *server) exportCardSet(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	artifact, err := s.service.ExportCardSet(userID(r), workID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, artifact)
}

func (s *server) adminCardThemes(w http.ResponseWriter, r *http.Request) {
	values, err := s.service.AdminCardThemesContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, values)
}

func (s *server) adminUpsertCardTheme(w http.ResponseWriter, r *http.Request) {
	themeID := chi.URLParam(r, "themeID")
	input, err := decodeJSON[struct {
		cards.Theme
		content.CreativeCommandOptions
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	theme, appErr := s.service.UpsertCardThemeContext(r.Context(), actorFrom(r), themeID, input.Theme, contentRequestKey(r, input.RequestKey), input.ExpectedUpdatedAt)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, theme)
}

func (s *server) adminCardThemeVersions(w http.ResponseWriter, r *http.Request) {
	themeID, err := requirePathParam(r, "themeID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	versions, appErr := s.service.CardThemeVersionsContext(r.Context(), actorFrom(r), themeID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, versions)
}

func (s *server) adminDeleteCardTheme(w http.ResponseWriter, r *http.Request) {
	themeID, err := requirePathParam(r, "themeID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	command, err := decodeContentOperation(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if appErr := s.service.DeleteCardThemeContext(r.Context(), actorFrom(r), themeID, command.RequestKey, command.ExpectedUpdatedAt); appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"deleted": true})
}
