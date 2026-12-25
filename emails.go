package ekdsend

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

// EmailsAPI provides access to the Email API.
// Sending is POST /send; reading is GET /messages.
type EmailsAPI struct {
	client *Client
}

// SendEmailParams are the parameters for sending an email
type SendEmailParams struct {
	From         string                 `json:"from,omitempty"` // plain address on a verified domain
	To           []string               `json:"to"`
	Subject      string                 `json:"subject"`
	HTML         string                 `json:"html,omitempty"`
	Text         string                 `json:"text,omitempty"`
	CC           []string               `json:"cc,omitempty"`
	BCC          []string               `json:"bcc,omitempty"`
	ReplyTo      string                 `json:"replyTo,omitempty"`
	Attachments  []Attachment           `json:"attachments,omitempty"`
	Template     string                 `json:"template,omitempty"` // built-in template name
	TemplateData map[string]interface{} `json:"templateData,omitempty"`
}

// ListEmailsParams are the parameters for listing emails
type ListEmailsParams struct {
	Page   int
	Limit  int
	Status string
	From   string
	To     string
	Search string
}

// Send sends an email. The returned Email has status "queued".
func (e *EmailsAPI) Send(ctx context.Context, params *SendEmailParams) (*Email, error) {
	body := struct {
		Type string `json:"type"`
		*SendEmailParams
		// The server requires html or body; text alone is sent as the body
		Body string `json:"body,omitempty"`
	}{Type: "email", SendEmailParams: params}
	if params.HTML == "" && params.Template == "" {
		body.Body = params.Text
	}

	var resp struct {
		MessageID string    `json:"messageId"`
		QueuedAt  time.Time `json:"queuedAt"`
	}
	if err := e.client.Post(ctx, "/send", body, &resp); err != nil {
		return nil, err
	}

	return &Email{
		ID: resp.MessageID, Status: "queued", CreatedAt: resp.QueuedAt,
		From: params.From, To: params.To, Subject: params.Subject,
	}, nil
}

// Get retrieves an email by ID
func (e *EmailsAPI) Get(ctx context.Context, emailID string) (*Email, error) {
	var resp struct {
		Data apiMessage `json:"data"`
	}
	if err := e.client.Get(ctx, "/messages/"+url.PathEscape(emailID), nil, &resp); err != nil {
		return nil, err
	}
	email := resp.Data.email()
	return &email, nil
}

// List retrieves one page of emails
func (e *EmailsAPI) List(ctx context.Context, params *ListEmailsParams) (*PaginatedResponse[Email], error) {
	if params == nil {
		params = &ListEmailsParams{}
	}

	query := url.Values{"channel": {"email"}}
	if params.Page > 0 {
		query.Set("page", strconv.Itoa(params.Page))
	}
	if params.Limit > 0 {
		query.Set("limit", strconv.Itoa(params.Limit))
	}
	setIf(query, "status", params.Status)
	setIf(query, "from", params.From)
	setIf(query, "to", params.To)
	setIf(query, "search", params.Search)

	var resp struct {
		Data struct {
			Messages   []apiMessage `json:"messages"`
			Pagination struct {
				Page  int `json:"page"`
				Limit int `json:"limit"`
				Total int `json:"total"`
			} `json:"pagination"`
		} `json:"data"`
	}
	if err := e.client.Get(ctx, "/messages", query, &resp); err != nil {
		return nil, err
	}

	paging := resp.Data.Pagination
	out := &PaginatedResponse[Email]{
		Total: paging.Total, Limit: paging.Limit, Page: paging.Page,
		Offset: (paging.Page - 1) * paging.Limit,
	}
	for i := range resp.Data.Messages {
		out.Data = append(out.Data, resp.Data.Messages[i].email())
	}
	return out, nil
}

func setIf(query url.Values, key, value string) {
	if value != "" {
		query.Set(key, value)
	}
}
