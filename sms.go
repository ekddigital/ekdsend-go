package ekdsend

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

// SMSAPI provides access to the SMS API
type SMSAPI struct {
	client *Client
}

// SendSMSParams are the parameters for sending an SMS
type SendSMSParams struct {
	To             string `json:"to"`
	Message        string `json:"message"`
	From           string `json:"from,omitempty"`
	Kind           string `json:"kind,omitempty"` // "transactional" or "marketing"
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
}

// ListSMSParams are the parameters for listing SMS messages
type ListSMSParams struct {
	Limit     int
	Offset    int
	Status    string
	Direction string // "inbound" or "outbound"
	Search    string
}

// Send sends an SMS message
func (s *SMSAPI) Send(ctx context.Context, params *SendSMSParams) (*SMS, error) {
	var resp struct {
		Data struct {
			MessageID string `json:"messageId"`
			Status    string `json:"status"`
			Segments  int    `json:"segments"`
		} `json:"data"`
	}
	if err := s.client.Post(ctx, "/sms", params, &resp); err != nil {
		return nil, err
	}

	return &SMS{
		ID: resp.Data.MessageID, Status: strings.ToLower(resp.Data.Status), Segments: resp.Data.Segments,
		To: params.To, From: params.From, Message: params.Message,
	}, nil
}

// Get retrieves an SMS by ID
func (s *SMSAPI) Get(ctx context.Context, smsID string) (*SMS, error) {
	var resp struct {
		Data apiMessage `json:"data"`
	}
	if err := s.client.Get(ctx, "/sms/"+url.PathEscape(smsID), nil, &resp); err != nil {
		return nil, err
	}
	sms := resp.Data.sms()
	return &sms, nil
}

// List retrieves a paginated list of SMS messages
func (s *SMSAPI) List(ctx context.Context, params *ListSMSParams) (*PaginatedResponse[SMS], error) {
	if params == nil {
		params = &ListSMSParams{}
	}

	query := url.Values{}
	if params.Limit > 0 {
		query.Set("limit", strconv.Itoa(params.Limit))
	}
	query.Set("offset", strconv.Itoa(params.Offset))
	setIf(query, "status", params.Status)
	setIf(query, "direction", params.Direction)
	setIf(query, "search", params.Search)

	var resp struct {
		Data struct {
			Messages   []apiMessage `json:"messages"`
			Pagination struct {
				Limit  int `json:"limit"`
				Offset int `json:"offset"`
				Total  int `json:"total"`
			} `json:"pagination"`
		} `json:"data"`
	}
	if err := s.client.Get(ctx, "/sms", query, &resp); err != nil {
		return nil, err
	}

	paging := resp.Data.Pagination
	out := &PaginatedResponse[SMS]{Total: paging.Total, Limit: paging.Limit, Offset: paging.Offset}
	for i := range resp.Data.Messages {
		out.Data = append(out.Data, resp.Data.Messages[i].sms())
	}
	return out, nil
}
