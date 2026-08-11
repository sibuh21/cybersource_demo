package service

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"cybersource-demo/internal/domain"

	"github.com/redis/go-redis/v9"
)

type boaService struct {
	config *domain.Config
	client *http.Client
	rdb    *redis.Client

	// Token management with thread-safe refresh
	mu           sync.RWMutex
	accessToken  string
	refreshToken string
	tokenExpiry  time.Time
}

func NewBoAService(cfg *domain.Config) domain.BoAService {
	rdb := redis.NewClient(&redis.Options{
		Addr: cfg.Redis.Addr,
	})
	log.Printf("INFO: BoA service Redis client connected to %s", cfg.Redis.Addr)

	return &boaService{
		config: cfg,
		client: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
		},
		rdb:          rdb,
		refreshToken: cfg.BoA.RefreshToken,
	}
}

// Authenticate obtains or refreshes the OAuth 2.0 access token.
func (s *boaService) Authenticate() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Check if the current token is still valid (with 60 second buffer)
	if s.accessToken != "" && time.Now().Before(s.tokenExpiry.Add(-60*time.Second)) {
		return nil
	}

	log.Printf("INFO: Requesting new BoA access token...")

	// Read refresh token from Redis
	if val, err := s.rdb.Get(context.Background(), "boa_refresh_token").Result(); err == nil && val != "" {
		s.refreshToken = val
		log.Printf("INFO: Retrieved refresh token from Redis %v", s.refreshToken)
	} else if err != redis.Nil {
		log.Printf("WARNING: Failed to read refresh token from Redis: %v", err)
	}

	authReq := map[string]string{
		"client_id":     s.config.BoA.ClientID,
		"client_secret": s.config.BoA.ClientSecret,
		"refresh_token": s.refreshToken,
		"grant_type":    "refresh_token",
	}

	jsonData, err := json.Marshal(authReq)
	if err != nil {
		return fmt.Errorf("boa auth: failed to marshal request: %w", err)
	}
	fmt.Printf("DEBUG: Request: %v\n", string(jsonData))

	tokenURL := s.config.BoA.TokenURL + "/api/ussd/push/oauth2/token"

	req, err := http.NewRequest(http.MethodPost, tokenURL, bytes.NewReader(jsonData))
	if err != nil {
		return fmt.Errorf("boa auth: failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-api-key", s.config.BoA.APIKey)

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("boa auth: request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode >= 400 && resp.StatusCode < 500 {
			// Clear token from Redis on 4xx errors to force fallback to config on next try
			s.rdb.Del(context.Background(), "boa_refresh_token")
			log.Printf("WARNING: Cleared invalid refresh token from Redis due to auth failure")
		}
		return fmt.Errorf("boa auth: unexpected status %d: %s", resp.StatusCode, string(body))
	}

	var tokenResp domain.BoATokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return fmt.Errorf("boa auth: failed to parse response: %w", err)
	}
	fmt.Printf("DEBUG: Token response: %+v\n", tokenResp)
	s.accessToken = tokenResp.AccessToken

	if tokenResp.RefreshToken != "" {
		s.refreshToken = tokenResp.RefreshToken
	}

	// Save to Redis
	err = s.rdb.Set(context.Background(), "boa_refresh_token", s.refreshToken, 0).Err()
	if err != nil {
		log.Printf("WARNING: Failed to save refresh token to Redis: %v", err)
	} else {
		log.Printf("INFO: Saved new refresh token to Redis: %v", s.refreshToken)
	}
	s.tokenExpiry = time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second)

	log.Printf("INFO: BoA access token obtained (expires in %ds)", tokenResp.ExpiresIn)
	return nil
}

// getAccessToken returns the current access token, refreshing if needed.
func (s *boaService) getAccessToken() (string, error) {
	s.mu.RLock()
	if s.accessToken != "" && time.Now().Before(s.tokenExpiry.Add(-60*time.Second)) {
		token := s.accessToken
		s.mu.RUnlock()
		return token, nil
	}
	s.mu.RUnlock()

	if err := s.Authenticate(); err != nil {
		return "", err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.accessToken, nil
}

func (s *boaService) setHeaders(req *http.Request) error {
	token, err := s.getAccessToken()
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", s.config.BoA.APIKey)
	req.Header.Set("Authorization", token)
	return nil
}

func (s *boaService) Transfer(req *domain.BoATransferRequest) (*domain.BoATransferResponse, error) {
	accountResp, err := s.ValidateAccount(req.MerchantAccount)
	if err != nil {
		return nil, fmt.Errorf("account validation failed: %s", err)
	}
	fmt.Println("DEBUG: Account response:", accountResp)
	req.MerchantName = accountResp.CustomerName
	url := fmt.Sprintf("%s/payout/inverse/transfer", s.config.BoA.BaseURL)

	bodyBytes, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("Transfer: failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequest(http.MethodPost, url, bytes.NewBuffer(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("Transfer: failed to create request: %w", err)
	}
	if err := s.setHeaders(httpReq); err != nil {
		return nil, fmt.Errorf("Transfer: failed to set headers: %w", err)
	}

	fmt.Printf("DEBUG: Request: %v\n", *httpReq)
	resp, err := s.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	fmt.Println("DEBUG: Transfer response:", string(respBody))
	var result domain.BoATransferResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if resp.StatusCode >= 400 {
		return &result, fmt.Errorf("transfer failed with status %d: %s", resp.StatusCode, string(respBody))
	}

	return &result, nil
}

func (s *boaService) GetStatus(reference string) (*domain.BoATransferStatusResponse, error) {
	url := fmt.Sprintf("%s/payout/inverse/getStatus?reference=%s", s.config.BoA.BaseURL, reference)

	httpReq, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("getStatus: failed to create request: %w", err)
	}
	if err := s.setHeaders(httpReq); err != nil {
		return nil, fmt.Errorf("getStatus: failed to set headers: %w", err)
	}

	resp, err := s.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("getStatus: request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("getStatus: failed to read response body: %w", err)
	}

	var result domain.BoATransferStatusResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("getStatus: failed to unmarshal response: %w", err)
	}

	if resp.StatusCode >= 400 {
		return &result, fmt.Errorf("getStatus failed with status %d: %s", resp.StatusCode, string(respBody))
	}

	return &result, nil
}

func (s *boaService) ValidateAccount(account string) (*domain.BoAAccountValidationResponse, error) {
	url := fmt.Sprintf("%s/payout/inverse/account/%s", s.config.BoA.BaseURL, account)

	httpReq, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("ValidateAccount: failed to create request: %w", err)
	}
	if err := s.setHeaders(httpReq); err != nil {
		return nil, fmt.Errorf("ValidateAccount: failed to set headers: %w", err)
	}

	resp, err := s.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ValidateAccount: request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("ValidateAccount: failed to read response body: %w", err)
	}

	var result domain.BoAAccountValidationResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("ValidateAccount: failed to unmarshal response: %w", err)
	}

	if resp.StatusCode >= 400 {
		return &result, fmt.Errorf("validateAccount failed with status %d: %s", resp.StatusCode, string(respBody))
	}

	return &result, nil
}
