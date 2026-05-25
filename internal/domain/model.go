package domain

import (
	"time"

	validation "github.com/go-ozzo/ozzo-validation"
	"github.com/labstack/echo/v4"
)

// ─── Configuration ──────────────────────────────────────────────────────────────

type Config struct {
	Server struct {
		Port           string        `mapstructure:"port"`
		ReadTimeout    time.Duration `mapstructure:"read_timeout"`
		WriteTimeout   time.Duration `mapstructure:"write_timeout"`
		IdleTimeout    time.Duration `mapstructure:"idle_timeout"`
		RequestTimeout time.Duration `mapstructure:"request_timeout"`
	} `mapstructure:"server"`
	CyberSource struct {
		AccessKey   string `mapstructure:"access_key"`
		ProfileID   string `mapstructure:"profile_id"`
		SecretKey   string `mapstructure:"secret_key"`
		CheckoutURL string `mapstructure:"checkout_url"`
	} `mapstructure:"cybersource"`
	CORS struct {
		AllowedOrigins []string `mapstructure:"allowed_origins"`
	} `mapstructure:"cors"`
}

// ─── Payment Status ─────────────────────────────────────────────────────────────

type PaymentStatus string

const (
	StatusPending  PaymentStatus = "PENDING"
	StatusAccepted PaymentStatus = "ACCEPT"
	StatusDeclined PaymentStatus = "DECLINE"
	StatusReview   PaymentStatus = "REVIEW"
	StatusError    PaymentStatus = "ERROR"
	StatusCancel   PaymentStatus = "CANCEL"
)

// ─── Signed Fields for Secure Acceptance ────────────────────────────────────────

// CheckoutRequest is the request body from the frontend to initiate a checkout.
type CheckoutRequest struct {
	Amount        string `json:"amount"`
	Currency      string `json:"currency"`
	Locale        string `json:"locale"`
	PaymentMethod string `json:"payment_method"`
	FirstName     string `json:"first_name"`
	LastName      string `json:"last_name"`
	Email         string `json:"email"`
	Address       string `json:"address"`
	City          string `json:"city"`
	State         string `json:"state"`
	Country       string `json:"country"`
}

func (r CheckoutRequest) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Amount, validation.Required.Error("amount is required")),
		validation.Field(&r.Currency,
			validation.Required.Error("currency is required"),
			validation.In("USD", "EUR", "GBP", "ETB", "CAD", "AUD").Error("unsupported currency"),
		),
	)
}

// SignedFieldsResponse is returned to the frontend with all signed fields + signature
// needed to POST the form to CyberSource Hosted Checkout.
type SignedFieldsResponse struct {
	// All the fields that will be posted to CyberSource
	AccessKey          string `json:"access_key"`
	Amount             string `json:"amount"`
	Currency           string `json:"currency"`
	Locale             string `json:"locale"`
	PaymentMethod      string `json:"payment_method"`
	ProfileID          string `json:"profile_id"`
	ReferenceNumber    string `json:"reference_number"`
	SignedDateTime     string `json:"signed_date_time"`
	SignedFieldNames   string `json:"signed_field_names"`
	TransactionType    string `json:"transaction_type"`
	TransactionUUID    string `json:"transaction_uuid"`
	UnsignedFieldNames string `json:"unsigned_field_names"`
	Signature          string `json:"signature"`
	// Billing Fields (Standard Secure Acceptance names)
	BillToForename       string `json:"bill_to_forename"`
	BillToSurname        string `json:"bill_to_surname"`
	BillToEmail          string `json:"bill_to_email"`
	BillToAddressLine1   string `json:"bill_to_address_line1"`
	BillToAddressCity    string `json:"bill_to_address_city"`
	BillToAddressState   string `json:"bill_to_address_state"`
	BillToAddressCountry string `json:"bill_to_address_country"`
	// The CyberSource checkout URL to POST to
	CheckoutURL string `json:"checkout_url"`
}

// CyberSourceWebhookData represents the data received from CyberSource
// via return URL POST or silent-order POST (webhook).
type CyberSourceWebhookData struct {
	Decision         string `form:"decision" json:"decision"`
	ReasonCode       string `form:"reason_code" json:"reason_code"`
	TransactionID    string `form:"transaction_id" json:"transaction_id"`
	ReqReferenceNum  string `form:"req_reference_number" json:"req_reference_number"`
	ReqAmount        string `form:"req_amount" json:"req_amount"`
	ReqCurrency      string `form:"req_currency" json:"req_currency"`
	AuthAmount       string `form:"auth_amount" json:"auth_amount"`
	AuthCode         string `form:"auth_code" json:"auth_code"`
	AuthTime         string `form:"auth_time" json:"auth_time"`
	Message          string `form:"message" json:"message"`
	SignedFieldNames string `form:"signed_field_names" json:"signed_field_names"`
	Signature        string `form:"signature" json:"signature"`
}

// PaymentResult is the response after processing a payment webhook.
type PaymentResult struct {
	ID              string        `json:"id"`
	Status          PaymentStatus `json:"status"`
	Amount          string        `json:"amount"`
	Currency        string        `json:"currency"`
	AuthCode        string        `json:"authCode,omitempty"`
	ReferenceNumber string        `json:"referenceNumber,omitempty"`
	Message         string        `json:"message,omitempty"`
	ProcessedAt     time.Time     `json:"processedAt"`
}

// ─── Service & Handler Interfaces ───────────────────────────────────────────────

type PaymentService interface {
	// GenerateSignedFields creates the signed form fields for the CyberSource hosted checkout POST.
	GenerateSignedFields(req *CheckoutRequest) (*SignedFieldsResponse, error)
	// HandleWebhook processes the response from CyberSource after payment.
	HandleWebhook(data map[string]string) (*PaymentResult, error)
}

type PaymentHandler interface {
	// GenerateSignedFields handles POST /api/checkout - returns signed form data.
	GenerateSignedFields(c echo.Context) error
	// HandleResponse handles POST /api/response - CyberSource return URL.
	HandleResponse(c echo.Context) error
	// HandleWebhook handles POST /api/webhook - CyberSource silent POST notification.
	HandleWebhook(c echo.Context) error
}
