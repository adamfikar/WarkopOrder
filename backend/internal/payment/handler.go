package payment

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"warkoporder/internal/auth"
	"warkoporder/internal/platform/httpserver"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type CreateQRISRequest struct {
	Amount float64 `json:"amount" validate:"gte=0"`
}

type SimulateRequest struct {
	Scenario string `json:"scenario" validate:"required,oneof=SUCCESS DUPLICATE AMOUNT_MISMATCH LATE_PAID"`
}

type ResolveReviewRequest struct {
	Decision string `json:"decision" validate:"required,oneof=ACCEPT_FULFILL MARK_FOR_REFUND"`
	Note     string `json:"note" validate:"required,min=3,max=300"`
}

type CreateRefundRequest struct {
	Method string  `json:"method" validate:"required,oneof=CASH QRIS"`
	Amount float64 `json:"amount" validate:"required,gt=0"`
	Reason string  `json:"reason" validate:"required,min=3,max=300"`
}

type ApproveRefundRequest struct {
	Approve bool `json:"approve"`
}

// Public customer endpoints
func (h *Handler) GetPublicOrderPayments(w http.ResponseWriter, r *http.Request) {
	orderToken := chi.URLParam(r, "orderToken")
	sum, err := h.svc.GetOrderPaymentSummaryByToken(r.Context(), orderToken)
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, sum)
}

func (h *Handler) CreatePublicQRIS(w http.ResponseWriter, r *http.Request) {
	orderToken := chi.URLParam(r, "orderToken")
	att, err := h.svc.CreateQRISAttemptByOrderToken(r.Context(), orderToken)
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusCreated, att)
}

// Duitku Webhook endpoint (supports x-www-form-urlencoded from Duitku & JSON)
func (h *Handler) DuitkuWebhook(w http.ResponseWriter, r *http.Request) {
	var cb DuitkuCallbackPayload
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") {
		if err := json.NewDecoder(r.Body).Decode(&cb); err != nil {
			httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_PAYLOAD", "Payload webhook tidak valid.", nil)
			return
		}
	} else {
		if err := r.ParseForm(); err != nil {
			httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_FORM", "Form webhook tidak valid.", nil)
			return
		}
		cb = DuitkuCallbackPayload{
			MerchantCode:    r.FormValue("merchantCode"),
			Amount:          r.FormValue("amount"),
			MerchantOrderID: r.FormValue("merchantOrderId"),
			ProductDetail:   r.FormValue("productDetail"),
			PaymentCode:     r.FormValue("paymentCode"),
			ResultCode:      r.FormValue("resultCode"),
			MerchantUserID:  r.FormValue("merchantUserId"),
			Reference:       r.FormValue("reference"),
			Signature:       r.FormValue("signature"),
		}
	}

	res, err := h.svc.HandleDuitkuCallback(r.Context(), cb, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, res)
}

// Staff endpoints
func (h *Handler) GetOrderPayments(w http.ResponseWriter, r *http.Request) {
	orderID, err := uuid.Parse(chi.URLParam(r, "orderID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_ORDER_ID", "ID pesanan tidak valid.", nil)
		return
	}
	sum, err := h.svc.GetOrderPaymentSummary(r.Context(), orderID, true)
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, sum)
}

func (h *Handler) CreateStaffQRIS(w http.ResponseWriter, r *http.Request) {
	orderID, err := uuid.Parse(chi.URLParam(r, "orderID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_ORDER_ID", "ID pesanan tidak valid.", nil)
		return
	}
	var req CreateQRISRequest
	_ = json.NewDecoder(r.Body).Decode(&req)

	att, err := h.svc.CreateQRISAttempt(r.Context(), orderID, req.Amount, "")
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusCreated, att)
}

func (h *Handler) ReconcileAttempt(w http.ResponseWriter, r *http.Request) {
	attemptID, err := uuid.Parse(chi.URLParam(r, "attemptID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_ATTEMPT_ID", "ID attempt tidak valid.", nil)
		return
	}
	res, err := h.svc.ReconcileAttempt(r.Context(), attemptID, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, res)
}

func (h *Handler) SimulateSandbox(w http.ResponseWriter, r *http.Request) {
	attemptID, err := uuid.Parse(chi.URLParam(r, "attemptID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_ATTEMPT_ID", "ID attempt tidak valid.", nil)
		return
	}
	var req SimulateRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	res, err := h.svc.SimulateSandboxCallback(r.Context(), attemptID, req.Scenario, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, res)
}

func (h *Handler) ListReviewQueue(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListReviewQueue(r.Context())
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, items)
}

func (h *Handler) ResolveReview(w http.ResponseWriter, r *http.Request) {
	attemptID, err := uuid.Parse(chi.URLParam(r, "attemptID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_ATTEMPT_ID", "ID attempt tidak valid.", nil)
		return
	}
	var req ResolveReviewRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	if err := h.svc.ResolveReview(r.Context(), attemptID, req.Decision, req.Note, actor, httpserver.CorrelationID(r.Context())); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, map[string]bool{"resolved": true})
}

func (h *Handler) ListRefunds(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListRefunds(r.Context())
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, items)
}

func (h *Handler) RequestRefund(w http.ResponseWriter, r *http.Request) {
	orderID, err := uuid.Parse(chi.URLParam(r, "orderID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_ORDER_ID", "ID pesanan tidak valid.", nil)
		return
	}
	var req CreateRefundRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	created, err := h.svc.RequestRefund(r.Context(), orderID, req.Method, req.Amount, req.Reason, actor, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusCreated, created)
}

func (h *Handler) ApproveRefund(w http.ResponseWriter, r *http.Request) {
	refundID, err := uuid.Parse(chi.URLParam(r, "refundID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_REFUND_ID", "ID refund tidak valid.", nil)
		return
	}
	var req ApproveRefundRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	if err := h.svc.ApproveRefund(r.Context(), refundID, req.Approve, actor, httpserver.CorrelationID(r.Context())); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, map[string]bool{"updated": true})
}
