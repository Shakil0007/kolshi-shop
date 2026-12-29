package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SMS is one gateway company. Add another by writing one more type with Send.
type SMS interface {
	Send(ctx context.Context, phone, text string) error
}

func postForm(ctx context.Context, c *http.Client, to string, v url.Values) (map[string]any, error) {
	ctx, stop := context.WithTimeout(ctx, 15*time.Second)
	defer stop()
	req, err := http.NewRequestWithContext(ctx, "POST", to, strings.NewReader(v.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.Do(req)
	if err != nil {
		return nil, errors.New("sms: the gateway did not answer") // the full error could hold the message
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	if err := json.Unmarshal(b, &out); err != nil || res.StatusCode/100 != 2 {
		return nil, fmt.Errorf("sms: unexpected answer, status %d", res.StatusCode)
	}
	return out, nil
}

type alphaSMS struct {
	url, key string
	client   *http.Client
}

func (s alphaSMS) Send(ctx context.Context, phone, text string) error {
	r, err := postForm(ctx, s.client, s.url, url.Values{"api_key": {s.key}, "msg": {text}, "to": {"88" + phone}})
	if err == nil && r["error"] != 0.0 {
		err = fmt.Errorf("sms: alpha error %v", r["error"])
	}
	return err
}

type bulkSMSBD struct {
	url, key, sender string
	client           *http.Client
}

func (s bulkSMSBD) Send(ctx context.Context, phone, text string) error {
	r, err := postForm(ctx, s.client, s.url, url.Values{"api_key": {s.key}, "type": {"text"}, "senderid": {s.sender}, "number": {"88" + phone}, "message": {text}})
	if err == nil && r["response_code"] != 202.0 {
		err = fmt.Errorf("sms: bulksmsbd code %v", r["response_code"])
	}
	return err
}

func newSMS(env func(string, string) string) SMS {
	key, c := env("SMS_API_KEY", ""), &http.Client{}
	if key == "" {
		return nil
	}
	if env("SMS_PROVIDER", "alpha") == "bulksmsbd" {
		return bulkSMSBD{env("SMS_URL", "https://bulksmsbd.net/api/smsapi"), key, env("SMS_SENDER", ""), c}
	}
	return alphaSMS{env("SMS_URL", "https://api.sms.net.bd/sendsms"), key, c}
}
