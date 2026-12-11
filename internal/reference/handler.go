package reference

import (
	"errors"
	"net/http"

	"github.com/hasanm95/sift/internal/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.List(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "failed to list")
		return
	}

	resp := make([]Response, len(items))
	for i := range items {
		resp[i] = items[i].ToResponse()
	}

	httpx.JSON(w, http.StatusOK, resp)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateRequest
	if !httpx.DecodeAndValidate(w, r, &req) {
		return
	}

	item, err := h.svc.Create(r.Context(), req.Name)
	if err != nil {
		switch {
		case errors.Is(err, ErrNameRequired):
			httpx.Error(w, http.StatusUnprocessableEntity, err.Error())
		case errors.Is(err, ErrDuplicate):
			httpx.Error(w, http.StatusConflict, err.Error())
		default:
			httpx.Error(w, http.StatusInternalServerError, "failed to create")
		}
		return
	}

	httpx.JSON(w, http.StatusCreated, item.ToResponse())
}
