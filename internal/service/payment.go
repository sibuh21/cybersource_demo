package service

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"cybersource-demo/internal/cybersource"
	"cybersource-demo/internal/domain"
)

type paymentService struct {
	csClient *cybersource.Client
}

// NewPaymentService creates a new PaymentService backed by the CyberSource client.
func NewPaymentService(csClient *cybersource.Client) domain.PaymentService {
	return &paymentService{
		csClient: csClient,
	}
}

// GenerateSignedFields creates the signed form fields for the CyberSource hosted checkout POST.
func (s *paymentService) GenerateSignedFields(req *domain.CheckoutRequest) (*domain.SignedFieldsResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, &AppError{
			Code:    http.StatusBadRequest,
			Message: "validation failed",
			Detail:  err.Error(),
		}
	}

	locale := req.Locale
	if locale == "" {
		locale = "en"
	}
	paymentMethod := req.PaymentMethod
	if paymentMethod == "" {
		paymentMethod = "card"
	}

	extra := map[string]string{
		"first_name": req.FirstName,
		"last_name":  req.LastName,
		"email":      req.Email,
		"address":    req.Address,
		"city":       req.City,
		"state":      req.State,
		"country":    req.Country,
	}

	fields := s.csClient.GenerateSignedFields(req.Amount, req.Currency, locale, paymentMethod, extra)

	return &domain.SignedFieldsResponse{
		AccessKey:            fields.AccessKey,
		Amount:               fields.Amount,
		Currency:             fields.Currency,
		Locale:               fields.Locale,
		PaymentMethod:        fields.PaymentMethod,
		ProfileID:            fields.ProfileID,
		ReferenceNumber:      fields.ReferenceNumber,
		SignedDateTime:       fields.SignedDateTime,
		SignedFieldNames:     fields.SignedFieldNames,
		TransactionType:      fields.TransactionType,
		TransactionUUID:      fields.TransactionUUID,
		UnsignedFieldNames:   fields.UnsignedFieldNames,
		Signature:            fields.Signature,
		BillToForename:       fields.BillToForename,
		BillToSurname:        fields.BillToSurname,
		BillToEmail:          fields.BillToEmail,
		BillToAddressLine1:   fields.BillToAddressLine1,
		BillToAddressCity:    fields.BillToAddressCity,
		BillToAddressCountry: fields.BillToAddressCountry,
		CheckoutURL:          s.csClient.CheckoutURL(),
	}, nil
}

// HandleWebhook processes the response/webhook from CyberSource after payment.
func (s *paymentService) HandleWebhook(data map[string]string) (*domain.PaymentResult, error) {
	// Verify the signature to ensure the data is from CyberSource
	if !s.csClient.VerifySignature(data) {
		log.Printf("WARNING: Invalid signature received from CyberSource webhook")
		return nil, &AppError{
			Code:    http.StatusForbidden,
			Message: "invalid signature",
			Detail:  "the webhook signature verification failed",
		}
	}

	decision := data["decision"]
	reasonCode := data["reason_code"]
	transactionID := data["transaction_id"]
	referenceNumber := data["req_reference_number"]
	amount := data["req_amount"]
	currency := data["req_currency"]
	authCode := data["auth_code"]
	message := data["message"]

	result := &domain.PaymentResult{
		ID:              transactionID,
		Amount:          amount,
		Currency:        currency,
		AuthCode:        authCode,
		ReferenceNumber: referenceNumber,
		ProcessedAt:     time.Now().UTC(),
	}

	switch decision {
	case "ACCEPT":
		result.Status = domain.StatusAccepted
		result.Message = "Payment accepted successfully"
		log.Printf("INFO: Payment ACCEPTED - TxnID: %s, Ref: %s, Amount: %s %s",
			transactionID, referenceNumber, amount, currency)
	case "DECLINE":
		result.Status = domain.StatusDeclined
		result.Message = fmt.Sprintf("Payment declined: %s (reason: %s)", message, reasonCode)
		log.Printf("WARNING: Payment DECLINED - TxnID: %s, Reason: %s, Message: %s",
			transactionID, reasonCode, message)
	case "REVIEW":
		result.Status = domain.StatusReview
		result.Message = fmt.Sprintf("Payment under review: %s", message)
		log.Printf("INFO: Payment REVIEW - TxnID: %s, Reason: %s", transactionID, reasonCode)
	case "CANCEL":
		result.Status = domain.StatusCancel
		result.Message = "Payment was cancelled"
		log.Printf("INFO: Payment CANCELLED - Ref: %s", referenceNumber)
	case "ERROR":
		result.Status = domain.StatusError
		result.Message = fmt.Sprintf("CyberSource Error: %s (Reason Code: %s)", message, reasonCode)
		log.Printf("ERROR: CyberSource returned ERROR - Reason: %s, Message: %s, TxnID: %s",
			reasonCode, message, transactionID)
	default:
		result.Status = domain.StatusError
		result.Message = fmt.Sprintf("Unexpected decision: %s", decision)
		log.Printf("ERROR: Unknown payment decision '%s' - TxnID: %s, Code: %s, Msg: %s",
			decision, transactionID, reasonCode, message)
	}

	return result, nil
}

// ─── Error Type ─────────────────────────────────────────────────────────────────

// AppError is a structured application error compatible with Echo's error handler.
type AppError struct {
	Code    int    `json:"-"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}

func (e *AppError) Error() string {
	return fmt.Sprintf("%s: %s", e.Message, e.Detail)
}
