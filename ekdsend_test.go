package ekdsend

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// roundTrip answers every request in memory: nothing leaves the machine.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type seen struct {
	calls int
	url   string
	body  map[string]interface{}
}

func testClient(t *testing.T, status int, reply string) (*Client, *seen) {
	t.Helper()
	s := &seen{}
	c, err := New("ek_test_abc", WithHTTPClient(&http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		s.calls++
		s.url = r.Method + " " + r.URL.String()
		s.body = nil
		if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
			if err := json.Unmarshal(raw, &s.body); err != nil {
				t.Fatal(err)
			}
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})}))
	if err != nil {
		t.Fatal(err)
	}
	return c, s
}

func TestSendEmail(t *testing.T) {
	c, s := testClient(t, 202, `{"messageId":"m1","queuedAt":"2026-12-25T10:00:00.000Z"}`)
	email, err := c.Emails.Send(context.Background(), &SendEmailParams{
		From: "a@example.com", To: []string{"b@example.com"}, Subject: "Hi",
		HTML: "<p>x</p>", ReplyTo: "c@example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]interface{}{
		"type": "email", "from": "a@example.com", "to": []interface{}{"b@example.com"},
		"subject": "Hi", "html": "<p>x</p>", "replyTo": "c@example.com",
	}
	if s.url != "POST https://es.ekddigital.com/api/v1/send" || !reflect.DeepEqual(s.body, want) {
		t.Fatalf("got %s %v", s.url, s.body)
	}
	if email.ID != "m1" || email.Status != "queued" {
		t.Fatalf("got %+v", email)
	}
}

func TestTextOnlyEmailIsSentAsBody(t *testing.T) {
	c, s := testClient(t, 202, `{"messageId":"m1"}`)
	_, err := c.Emails.Send(context.Background(), &SendEmailParams{To: []string{"b@example.com"}, Subject: "Hi", Text: "x"})
	if err != nil || s.body["body"] != "x" {
		t.Fatalf("got %v %v", s.body, err)
	}
}

func TestReads(t *testing.T) {
	ctx := context.Background()
	c, s := testClient(t, 200, `{"data":{"id":"m1","status":"SENT","to":["b@example.com"],"timestamps":{"created":"2026-12-25T10:00:00Z"}}}`)
	email, err := c.Emails.Get(ctx, "m1")
	if err != nil || email.Status != "sent" || email.CreatedAt.IsZero() || !strings.HasSuffix(s.url, "/api/v1/messages/m1") {
		t.Fatalf("got %+v %v %s", email, err, s.url)
	}

	c, _ = testClient(t, 200, `{"data":{"messages":[{"id":"s1","status":"SENT","to":"+231770000000"}],"pagination":{"total":1,"limit":50,"offset":0}}}`)
	list, err := c.SMS.List(ctx, nil)
	if err != nil || list.Data[0].To != "+231770000000" {
		t.Fatalf("got %+v %v", list, err)
	}
}

func TestSMSAndCallRoutes(t *testing.T) {
	ctx := context.Background()
	c, s := testClient(t, 200, `{"data":{"messageId":"s1","status":"QUEUED","segments":1}}`)
	sms, err := c.SMS.Send(ctx, &SendSMSParams{To: "+231770000000", Message: "hi"})
	if err != nil || sms.ID != "s1" || !strings.HasSuffix(s.url, "/api/v1/sms") {
		t.Fatalf("got %+v %v %s", sms, err, s.url)
	}

	c, s = testClient(t, 201, `{"id":"c1","status":"queued","createdAt":"2026-12-25T10:00:00Z"}`)
	call, err := c.Calls.Create(ctx, &CreateCallParams{To: "+231770000000", Message: "hi"})
	if err != nil || call.ID != "c1" || !strings.HasSuffix(s.url, "/api/v1/calls") {
		t.Fatalf("got %+v %v %s", call, err, s.url)
	}
}

func TestErrorShapes(t *testing.T) {
	for _, body := range []string{`{"error":{"message":"Bad sender"}}`, `{"success":false,"error":"Bad sender"}`} {
		c, _ := testClient(t, 400, body)
		_, err := c.SMS.Send(context.Background(), &SendSMSParams{To: "+1", Message: "hi"})
		var invalid *ValidationError
		if !errors.As(err, &invalid) || invalid.Message != "Bad sender" {
			t.Fatalf("got %v", err)
		}
	}
}

func TestFailedSendIsNotRepeated(t *testing.T) {
	c, s := testClient(t, 503, `{}`)
	_, err := c.Emails.Send(context.Background(), &SendEmailParams{To: []string{"b@example.com"}, Subject: "Hi", Text: "x"})
	if err == nil || s.calls != 1 {
		t.Fatalf("calls=%d err=%v", s.calls, err)
	}
}
