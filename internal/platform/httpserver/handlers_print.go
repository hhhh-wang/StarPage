package httpserver

import (
	"net/http"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/print"
)

func (s *server) printProducts(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.PrintProducts())
}

func (s *server) printAddresses(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.Addresses(userID(r)))
}

func (s *server) createPrintAddress(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[print.AddressInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	address, err := s.service.CreateAddress(userID(r), input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, address)
}

func (s *server) updatePrintAddress(w http.ResponseWriter, r *http.Request) {
	addressID, err := requirePathParam(r, "addressID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[print.AddressInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	address, err := s.service.UpdateAddress(userID(r), addressID, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, address)
}

func (s *server) deletePrintAddress(w http.ResponseWriter, r *http.Request) {
	addressID, err := requirePathParam(r, "addressID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.service.DeleteAddress(userID(r), addressID); err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *server) printQuote(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[print.QuoteInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	quote, err := s.service.PrintQuote(userID(r), workID, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, quote)
}

func (s *server) createPrintOrder(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[print.CreateOrderInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	order, err := s.service.CreatePrintOrder(userID(r), input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, order)
}

func (s *server) printOrders(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.PrintOrders(userID(r)))
}

func (s *server) printOrder(w http.ResponseWriter, r *http.Request) {
	orderID, err := requirePathParam(r, "printOrderID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	order, err := s.service.GetPrintOrder(userID(r), orderID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, order)
}

func (s *server) cancelPrintOrder(w http.ResponseWriter, r *http.Request) {
	orderID, err := requirePathParam(r, "printOrderID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	order, err := s.service.CancelPrintOrder(userID(r), orderID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, order)
}

func (s *server) adminPrintOrders(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminPrintOrders(queryString(r, "status", "")))
}

func (s *server) adminStartPrintProduction(w http.ResponseWriter, r *http.Request) {
	orderID, err := requirePathParam(r, "printOrderID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	order, err := s.service.StartPrintProduction(actorFrom(r), orderID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, order)
}

func (s *server) adminShipPrintOrder(w http.ResponseWriter, r *http.Request) {
	orderID, err := requirePathParam(r, "printOrderID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.PrintShipInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	order, err := s.service.ShipPrintOrder(actorFrom(r), orderID, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, order)
}

func (s *server) adminCompletePrintOrder(w http.ResponseWriter, r *http.Request) {
	orderID, err := requirePathParam(r, "printOrderID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	order, err := s.service.CompletePrintOrder(actorFrom(r), orderID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, order)
}
