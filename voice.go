package ekdsend

import (
	"context"
	"errors"
	"net/url"
	"strconv"
)

// VoiceAPI provides access to the Voice API.
// Calls are at /calls; cancelling a queued call is DELETE /voice/{id}.
type VoiceAPI struct {
	client *Client
}

// CreateCallParams are the parameters for placing a call. Set Message or AudioURL.
type CreateCallParams struct {
	To       string `json:"to"`
	From     string `json:"from,omitempty"`
	Message  string `json:"message,omitempty"`  // read out to the person
	AudioURL string `json:"audioUrl,omitempty"` // played instead of Message
}

// ListCallsParams are the parameters for listing calls
type ListCallsParams struct {
	Page      int
	Limit     int
	Status    string
	Direction string
	Start     string
	End       string
}

// Create places a voice call
func (v *VoiceAPI) Create(ctx context.Context, params *CreateCallParams) (*VoiceCall, error) {
	if params.Message == "" && params.AudioURL == "" {
		return nil, errors.New("either Message or AudioURL is required")
	}

	var call VoiceCall
	if err := v.client.Post(ctx, "/calls", params, &call); err != nil {
		return nil, err
	}
	return &call, nil
}

// Get retrieves a call by ID
func (v *VoiceAPI) Get(ctx context.Context, callID string) (*VoiceCall, error) {
	var call VoiceCall
	if err := v.client.Get(ctx, "/calls/"+url.PathEscape(callID), nil, &call); err != nil {
		return nil, err
	}
	return &call, nil
}

// List retrieves one page of calls
func (v *VoiceAPI) List(ctx context.Context, params *ListCallsParams) (*PaginatedResponse[VoiceCall], error) {
	if params == nil {
		params = &ListCallsParams{}
	}

	query := url.Values{}
	if params.Page > 0 {
		query.Set("page", strconv.Itoa(params.Page))
	}
	if params.Limit > 0 {
		query.Set("limit", strconv.Itoa(params.Limit))
	}
	setIf(query, "status", params.Status)
	setIf(query, "direction", params.Direction)
	setIf(query, "start", params.Start)
	setIf(query, "end", params.End)

	var resp struct {
		Data       []VoiceCall `json:"data"`
		Pagination struct {
			Page  int `json:"page"`
			Limit int `json:"limit"`
			Total int `json:"total"`
		} `json:"pagination"`
	}
	if err := v.client.Get(ctx, "/calls", query, &resp); err != nil {
		return nil, err
	}

	paging := resp.Pagination
	return &PaginatedResponse[VoiceCall]{
		Data: resp.Data, Total: paging.Total, Limit: paging.Limit, Page: paging.Page,
		Offset: (paging.Page - 1) * paging.Limit,
	}, nil
}

// Cancel cancels a call that has not been dialled yet
func (v *VoiceAPI) Cancel(ctx context.Context, callID string) error {
	return v.client.Delete(ctx, "/voice/"+url.PathEscape(callID), nil)
}
