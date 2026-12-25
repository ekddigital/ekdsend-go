package ekdsend

import (
	"encoding/json"
	"strings"
	"time"
)

// Email represents an email
type Email struct {
	ID          string
	Status      string
	From        string
	To          []string
	Subject     string
	HTML        string
	Text        string
	Error       string
	CreatedAt   time.Time
	SentAt      *time.Time
	DeliveredAt *time.Time
	BouncedAt   *time.Time
}

// SMS represents a text message
type SMS struct {
	ID          string
	Status      string
	To          string
	From        string
	Message     string
	Segments    int
	Error       string
	CreatedAt   time.Time
	SentAt      *time.Time
	DeliveredAt *time.Time
}

// VoiceCall represents a voice call
type VoiceCall struct {
	ID        string     `json:"id"`
	Status    string     `json:"status"`
	To        string     `json:"to"`
	From      string     `json:"from"`
	Direction string     `json:"direction"`
	Duration  *float64   `json:"duration"`
	CreatedAt time.Time  `json:"createdAt"`
	StartedAt *time.Time `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt"`
}

// Attachment represents an email attachment
type Attachment struct {
	Filename    string `json:"filename"`
	Content     string `json:"content"` // base64
	ContentType string `json:"contentType,omitempty"`
}

// PaginatedResponse is a generic paginated response
type PaginatedResponse[T any] struct {
	Data   []T
	Total  int
	Limit  int
	Offset int
	Page   int // set for emails and calls
}

// HasMore returns true if there are more pages
func (p *PaginatedResponse[T]) HasMore() bool {
	return (p.Offset + p.Limit) < p.Total
}

// NextOffset returns the offset for the next page
func (p *PaginatedResponse[T]) NextOffset() int {
	return p.Offset + p.Limit
}

// apiTimes holds the message times, nested under "timestamps" on single reads
type apiTimes struct {
	Created   *time.Time `json:"created"`
	Sent      *time.Time `json:"sent"`
	Delivered *time.Time `json:"delivered"`
	Bounced   *time.Time `json:"bounced"`
}

// apiMessage is an email or text as GET /messages and GET /sms return it
type apiMessage struct {
	ID          string          `json:"id"`
	Status      string          `json:"status"`
	From        string          `json:"from"`
	To          json.RawMessage `json:"to"` // a list, or one number in the SMS list
	Subject     string          `json:"subject"`
	HTMLBody    string          `json:"htmlBody"`
	TextBody    string          `json:"textBody"`
	Message     string          `json:"message"`
	Segments    int             `json:"segments"`
	Error       string          `json:"error"`
	Timestamps  *apiTimes       `json:"timestamps"`
	CreatedAt   *time.Time      `json:"createdAt"`
	SentAt      *time.Time      `json:"sentAt"`
	DeliveredAt *time.Time      `json:"deliveredAt"`
	BouncedAt   *time.Time      `json:"bouncedAt"`
}

func (m *apiMessage) times() apiTimes {
	if m.Timestamps != nil {
		return *m.Timestamps
	}
	return apiTimes{m.CreatedAt, m.SentAt, m.DeliveredAt, m.BouncedAt}
}

func (m *apiMessage) recipients() []string {
	var list []string
	if json.Unmarshal(m.To, &list) != nil {
		var one string
		if json.Unmarshal(m.To, &one) == nil && one != "" {
			list = []string{one}
		}
	}
	return list
}

func deref(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func (m *apiMessage) email() Email {
	t := m.times()
	return Email{
		ID: m.ID, Status: strings.ToLower(m.Status), From: m.From, To: m.recipients(),
		Subject: m.Subject, HTML: m.HTMLBody, Text: m.TextBody, Error: m.Error,
		CreatedAt: deref(t.Created), SentAt: t.Sent, DeliveredAt: t.Delivered, BouncedAt: t.Bounced,
	}
}

func (m *apiMessage) sms() SMS {
	t := m.times()
	s := SMS{
		ID: m.ID, Status: strings.ToLower(m.Status), From: m.From, Message: m.Message,
		Segments: m.Segments, Error: m.Error,
		CreatedAt: deref(t.Created), SentAt: t.Sent, DeliveredAt: t.Delivered,
	}
	if to := m.recipients(); len(to) > 0 {
		s.To = to[0]
	}
	return s
}
