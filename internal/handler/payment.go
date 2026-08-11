package handler

import (
	"fmt"
	"log"
	"net/http"

	"cybersource-demo/internal/domain"
	"cybersource-demo/internal/service"

	"github.com/labstack/echo/v4"
)

type paymentHandler struct {
	svc domain.PaymentService
}

// NewPaymentHandler creates a new PaymentHandler.
func NewPaymentHandler(svc domain.PaymentService) domain.PaymentHandler {
	return &paymentHandler{svc: svc}
}

// GenerateSignedFields handles POST /api/checkout
// The frontend calls this to get signed form fields, then POSTs them to CyberSource.
func (h *paymentHandler) GenerateSignedFields(c echo.Context) error {
	var req domain.CheckoutRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{
			"message": "invalid request body",
			"detail":  err.Error(),
		})
	}

	resp, err := h.svc.GenerateSignedFields(&req)
	if err != nil {
		if appErr, ok := err.(*service.AppError); ok {
			return c.JSON(appErr.Code, appErr)
		}
		return c.JSON(http.StatusInternalServerError, map[string]string{
			"message": "internal server error",
		})
	}

	return c.JSON(http.StatusOK, resp)
}

// HandleResponse handles POST /api/response
// CyberSource redirects the customer here after payment.
// This endpoint processes the response and redirects to the frontend.
func (h *paymentHandler) HandleResponse(c echo.Context) error {
	// Parse all form values from CyberSource POST
	data := parseFormValues(c)
	fmt.Println("request came:====>")
	result, err := h.svc.HandleWebhook(data)
	if err != nil {
		log.Printf("ERROR: Failed to process CyberSource response: %v", err)
		// Redirect to frontend error page
		return c.Redirect(http.StatusFound, "/checkout/error")
	}

	if result.Status == domain.StatusAccepted {
		transferReq := &domain.BoATransferRequest{
			Amount:          result.Amount,
			MerchantName:    "Default Merchant",
			MerchantAccount: "20654376",
			Reference:       result.ReferenceNumber,
		}
		if _, transferErr := h.svc.Transfer(transferReq); transferErr != nil {
			log.Printf("ERROR: Failed to transfer funds: %v", transferErr)
		} else {
			log.Printf("INFO: Successfully transferred funds for Ref: %s", result.ReferenceNumber)
		}
	}

	// Redirect to frontend based on payment result
	switch result.Status {
	case domain.StatusAccepted:
		return c.Redirect(http.StatusFound, "/checkout/success?ref="+result.ReferenceNumber)
	case domain.StatusDeclined:
		return c.Redirect(http.StatusFound, "/checkout/declined?ref="+result.ReferenceNumber)
	case domain.StatusReview:
		return c.Redirect(http.StatusFound, "/checkout/review?ref="+result.ReferenceNumber)
	case domain.StatusCancel:
		return c.Redirect(http.StatusFound, "/checkout/cancelled")
	default:
		return c.Redirect(http.StatusFound, "/checkout/error")
	}
}

// HandleWebhook handles POST /api/webhook
// CyberSource sends a silent POST notification with the payment result.
// This is a server-to-server callback (not customer-facing).
func (h *paymentHandler) HandleWebhook(c echo.Context) error {
	data := parseFormValues(c)
	fmt.Println("request came:===>")
	result, err := h.svc.HandleWebhook(data)
	if err != nil {
		log.Printf("ERROR: Webhook processing failed: %v", err)
		if appErr, ok := err.(*service.AppError); ok {
			return c.JSON(appErr.Code, appErr)
		}
		return c.JSON(http.StatusInternalServerError, map[string]string{
			"message": "webhook processing failed",
		})
	}

	log.Printf("INFO: Webhook processed - Status: %s, TxnID: %s, Ref: %s",
		result.Status, result.ID, result.ReferenceNumber)

	if result.Status == domain.StatusAccepted {
		transferReq := &domain.BoATransferRequest{
			Amount:          result.Amount,
			MerchantName:    "Default Merchant",
			MerchantAccount: "20654376",
			Reference:       result.ReferenceNumber,
		}
		if _, transferErr := h.svc.Transfer(transferReq); transferErr != nil {
			log.Printf("ERROR: Failed to transfer funds via webhook: %v", transferErr)
		} else {
			log.Printf("INFO: Successfully transferred funds for Ref via webhook: %s", result.ReferenceNumber)
		}
	}

	// TODO: Update your order/database here based on result.Status
	// e.g., mark order as paid, send confirmation email, etc.

	return c.JSON(http.StatusOK, result)
}

// parseFormValues extracts all form values from the request into a map.
func parseFormValues(c echo.Context) map[string]string {
	data := make(map[string]string)

	// Parse form data
	if err := c.Request().ParseForm(); err != nil {
		log.Printf("WARNING: Failed to parse form data: %v", err)
		return data
	}

	for key, values := range c.Request().PostForm {
		if len(values) > 0 {
			data[key] = values[0]
		}
	}

	return data
}
func (h *paymentHandler) Transfer(c echo.Context) error {
	var req domain.BoATransferRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{
			"message": "invalid request body",
			"detail":  err.Error(),
		})
	}

	resp, err := h.svc.Transfer(&req)
	if err != nil {
		if appErr, ok := err.(*service.AppError); ok {
			return c.JSON(appErr.Code, appErr)
		}
		return c.JSON(http.StatusInternalServerError, map[string]string{
			"message": "internal server error",
		})
	}

	return c.JSON(http.StatusOK, resp)
}
