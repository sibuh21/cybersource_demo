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
	Redis struct {
		Addr string `mapstructure:"addr"`
	} `mapstructure:"redis"`
	BoA struct {
		BaseURL      string `mapstructure:"base_url"`
		APIKey       string `mapstructure:"api_key"`
		ClientID     string `mapstructure:"client_id"`
		ClientSecret string `mapstructure:"client_secret"`
		RefreshToken string `mapstructure:"refresh_token"`
		TokenURL     string `mapstructure:"token_url"`
	} `mapstructure:"boa"`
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

// ─── Bank of Abyssinia (BoA) ────────────────────────────────────────────────────

type BoATransferRequest struct {
	Amount          string `json:"amount"`
	MerchantName    string `json:"merchantName"`
	MerchantAccount string `json:"merchantAccount"`
	Reference       string `json:"reference"`
}

type BoATransferResponse struct {
	Status string `json:"status"`
	Detail struct {
		TransactionType   string `json:"transactionType"`
		DebitCurrency     string `json:"debitCurrency"`
		DebitAccountId    string `json:"debitAccountId"`
		DebitAmount       string `json:"debitAmount"`
		CreditAccountId   string `json:"creditAccountId"`
		TransactionDate   string `json:"transactionDate"`
		MerchantReference string `json:"merchantReference"`
	} `json:"detail,omitempty"`
	Message          string `json:"message,omitempty"`
	Error            string `json:"error,omitempty"`
	ErrorDescription string `json:"errorDescription,omitempty"`
	ErrorDesc2       string `json:"error_description,omitempty"` // For "invalid_token" response
}

type BoATransferStatusResponse struct {
	Status string `json:"status"`
	Detail []struct {
		TransactionType      string `json:"transactionType"`
		DebitAccountHolder   string `json:"debitAccountHolder"`
		Date                 string `json:"date"`
		LastLogin            string `json:"lastLogin"`
		DebitAccount         string `json:"debitAccount"`
		CreditAccount        string `json:"creditAccount"`
		TransactionReference string `json:"transactionReference"`
		TransactionAmount    string `json:"transactionAmount"`
		LastModified         string `json:"lastModified"`
		UserId               string `json:"userId"`
		CreditAccountHolder  string `json:"creditAccountHolder"`
	} `json:"detail,omitempty"`
	Message   string `json:"message,omitempty"`
	Reference string `json:"reference,omitempty"`
}

type BoAAccountValidationResponse struct {
	Status       string `json:"status"`
	CustomerName string `json:"customerName,omitempty"`
	Message      string `json:"message,omitempty"`
}

type BoATokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
}

// ─── Service & Handler Interfaces ───────────────────────────────────────────────

type PaymentService interface {
	// GenerateSignedFields creates the signed form fields for the CyberSource hosted checkout POST.
	GenerateSignedFields(req *CheckoutRequest) (*SignedFieldsResponse, error)
	// HandleWebhook processes the response from CyberSource after payment.
	HandleWebhook(data map[string]string) (*PaymentResult, error)
	Transfer(req *BoATransferRequest) (*BoATransferResponse, error)
}

type PaymentHandler interface {
	// GenerateSignedFields handles POST /api/checkout - returns signed form data.
	GenerateSignedFields(c echo.Context) error
	// HandleResponse handles POST /api/response - CyberSource return URL.
	HandleResponse(c echo.Context) error
	// HandleWebhook handles POST /api/webhook - CyberSource silent POST notification.
	HandleWebhook(c echo.Context) error
	Transfer(c echo.Context) error
}

type BoAService interface {
	Transfer(req *BoATransferRequest) (*BoATransferResponse, error)
	GetStatus(reference string) (*BoATransferStatusResponse, error)
	ValidateAccount(account string) (*BoAAccountValidationResponse, error)
}
