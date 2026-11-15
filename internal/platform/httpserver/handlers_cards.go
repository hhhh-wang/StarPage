package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/hhhh-wang/starpage/internal/cards"
)

func (s *server) createCardSet(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[cards.CreateSetInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	detail, err := s.service.CreateCardSet(userID(r), input)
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
	input, err := decodeJSON[cards.PatchSetInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	project, err := s.service.PatchCardSet(userID(r), workID, input)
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
	input, err := decodeJSON[cards.PatchCardInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	card, err := s.service.PatchCard(userID(r), workID, cardID, input)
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
	card, err := s.service.AddCard(userID(r), workID)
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
	if err := s.service.DeleteCard(userID(r), workID, cardID); err != nil {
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
	input, err := decodeJSON[cards.Theme](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	theme, appErr := s.service.UpsertCardTheme(actorFrom(r), themeID, input)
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
	if appErr := s.service.DeleteCardTheme(actorFrom(r), themeID); appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"deleted": true})
}
