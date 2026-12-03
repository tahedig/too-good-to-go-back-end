package sms

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
)

const ferzzSendURL = "https://gateway.ferzz.ir/send"

type FerzzSender struct {
	token    string
	endpoint string
	client   *http.Client
}

type ferzzSMSPayload struct {
	Code string `json:"code"`
}

type ferzzSendRequest struct {
	Token       string          `json:"token"`
	Destination string          `json:"destination"`
	Action      string          `json:"action"`
	Payload     ferzzSMSPayload `json:"payload"`
}

func NewFerzzSender(token string) *FerzzSender {
	return &FerzzSender{
		token:    token,
		endpoint: ferzzSendURL,
		client: &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

var _ serviceinterface.SMSSender = (*FerzzSender)(nil)

func (s *FerzzSender) SendOTP(ctx context.Context, phone, code string, _ time.Duration) error {
	body, err := json.Marshal(ferzzSendRequest{
		Token:       s.token,
		Destination: strings.TrimPrefix(phone, "+"),
		Action:      "sms",
		Payload:     ferzzSMSPayload{Code: code},
	})
	if err != nil {
		return fmt.Errorf("encode Ferzz request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create Ferzz request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("send Ferzz request: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("Ferzz returned HTTP %d", res.StatusCode)
	}

	var result struct {
		Status int `json:"status"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 8192)).Decode(&result); err != nil {
		return fmt.Errorf("invalid Ferzz response")
	}
	if result.Status != http.StatusOK {
		return fmt.Errorf("Ferzz reported status %d", result.Status)
	}
	return nil
}
