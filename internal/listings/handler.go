package listings

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/hasanm95/sift/internal/auth"
	"github.com/hasanm95/sift/internal/httpx"
	"github.com/hasanm95/sift/internal/storage"
)

type Handler struct {
	svc ServiceInterface
}

func NewHandler(svc ServiceInterface) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CreateRequest
	if !httpx.DecodeAndValidate(w, r, &req) {
		return
	}

	l, err := h.svc.Create(r.Context(), sellerID, req)
	if err != nil {
		writeError(w, err)
		return
	}

	httpx.JSON(w, http.StatusCreated, l.ToResponse())
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := listingID(w, r)
	if !ok {
		return
	}

	l, err := h.svc.GetByID(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}

	photos, err := h.svc.ListReadyPhotos(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}

	httpx.JSON(w, http.StatusOK, l.ToDetailResponse(photos))
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id, ok := listingID(w, r)
	if !ok {
		return
	}

	var req UpdateRequest
	if !httpx.DecodeAndValidate(w, r, &req) {
		return
	}

	l, err := h.svc.Update(r.Context(), sellerID, id, req)
	if err != nil {
		writeError(w, err)
		return
	}

	httpx.JSON(w, http.StatusOK, l.ToResponse())
}

func (h *Handler) MarkSold(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id, ok := listingID(w, r)
	if !ok {
		return
	}

	l, err := h.svc.MarkSold(r.Context(), sellerID, id)
	if err != nil {
		writeError(w, err)
		return
	}

	httpx.JSON(w, http.StatusOK, l.ToResponse())
}

func (h *Handler) Remove(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id, ok := listingID(w, r)
	if !ok {
		return
	}

	if err := h.svc.Remove(r.Context(), sellerID, id); err != nil {
		writeError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	filter := SearchFilter{
		Query:     q.Get("q"),
		Type:      q.Get("type"),
		Location:  q.Get("location"),
		RawCursor: q.Get("cursor"),
	}

	if minStr := q.Get("min_price"); minStr != "" {
		val, err := strconv.ParseInt(minStr, 10, 64)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "invalid min_price")
			return
		}
		filter.MinPrice = &val
	}

	if maxStr := q.Get("max_price"); maxStr != "" {
		val, err := strconv.ParseInt(maxStr, 10, 64)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "invalid max_price")
			return
		}
		filter.MaxPrice = &val
	}

	if limitStr := q.Get("limit"); limitStr != "" {
		val, err := strconv.Atoi(limitStr)
		if err != nil || val < 1 || val > 100 {
			httpx.Error(w, http.StatusBadRequest, "limit must be between 1 and 100")
			return
		}
		filter.Limit = val
	}

	result, err := h.svc.Search(r.Context(), filter)
	if err != nil {
		if errors.Is(err, ErrInvalidCursor) {
			httpx.Error(w, http.StatusBadRequest, "invalid cursor")
			return
		}
		httpx.Error(w, http.StatusInternalServerError, "search failed")
		return
	}

	httpx.JSON(w, http.StatusOK, result)
}

func (h *Handler) ReserveUpload(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	listingID, ok := listingID(w, r)
	if !ok {
		return
	}

	var req ReservePhotoRequest
	if !httpx.DecodeAndValidate(w, r, &req) {
		return
	}

	resp, err := h.svc.ReservePhotoUpload(r.Context(), sellerID, listingID, req.ContentType)
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			httpx.Error(w, http.StatusNotFound, err.Error())
		case errors.Is(err, ErrForbidden):
			httpx.Error(w, http.StatusForbidden, err.Error())
		case errors.Is(err, ErrListingNotActive):
			httpx.Error(w, http.StatusConflict, err.Error())
		case errors.Is(err, ErrPhotoLimitReached):
			httpx.Error(w, http.StatusUnprocessableEntity, err.Error())
		default:
			log.Printf("reserve photo upload: %v", err)
			httpx.Error(w, http.StatusInternalServerError, "could not reserve photo upload")
		}
		return
	}

	httpx.JSON(w, http.StatusCreated, resp)
}

func (h *Handler) CompleteUpload(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	listingID, ok := listingID(w, r)
	if !ok {
		return
	}

	photoID, err := strconv.ParseInt(chi.URLParam(r, "photoId"), 10, 64)
	if err != nil || photoID <= 0 {
		httpx.Error(w, http.StatusBadRequest, "invalid photo id")
		return
	}

	err = h.svc.CompletePhotoUpload(r.Context(), sellerID, listingID, photoID)
	if err != nil {
		switch {
		case errors.Is(err, ErrPhotoNotFound), errors.Is(err, ErrListingNotFound), errors.Is(err, ErrNotFound):
			httpx.Error(w, http.StatusNotFound, err.Error())
		case errors.Is(err, ErrForbidden):
			httpx.Error(w, http.StatusForbidden, err.Error())
		case errors.Is(err, ErrPhotoFailed):
			httpx.Error(w, http.StatusConflict, err.Error())
		case errors.Is(err, ErrInvalidUpload), errors.Is(err, storage.ErrObjectNotFound):
			httpx.Error(w, http.StatusUnprocessableEntity, err.Error())
		default:
			log.Printf("complete photo upload: %v", err)
			httpx.Error(w, http.StatusInternalServerError, "could not complete photo upload")
		}
		return
	}

	w.WriteHeader(http.StatusAccepted)
}

func (h *Handler) DeletePhoto(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	listingID, ok := listingID(w, r)
	if !ok {
		return
	}

	photoID, err := strconv.ParseInt(chi.URLParam(r, "photoId"), 10, 64)
	if err != nil || photoID <= 0 {
		httpx.Error(w, http.StatusBadRequest, "invalid photo id")
		return
	}

	if err := h.svc.DeletePhoto(r.Context(), sellerID, listingID, photoID); err != nil {
		switch {
		case errors.Is(err, ErrPhotoNotFound), errors.Is(err, ErrNotFound):
			httpx.Error(w, http.StatusNotFound, err.Error())
		case errors.Is(err, ErrForbidden):
			httpx.Error(w, http.StatusForbidden, err.Error())
		default:
			log.Printf("delete photo: %v", err)
			httpx.Error(w, http.StatusInternalServerError, "could not delete photo")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func listingID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.Error(w, http.StatusBadRequest, "invalid listing id")
		return 0, false
	}

	return id, true
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrForbidden):
		httpx.Error(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrInvalidCategory), errors.Is(err, ErrInvalidLocation):
		httpx.Error(w, http.StatusUnprocessableEntity, err.Error())
	default:
		log.Printf("listings request failed: %v", err)
		httpx.Error(w, http.StatusInternalServerError, "request failed")
	}
}
