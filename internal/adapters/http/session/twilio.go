package session

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// TwilioVerify is a phone verifier on Twilio Verify: Twilio makes the
// code, sends it by text, checks it and limits the attempts and fraud.
type TwilioVerify struct {
	Account, Token string // the account SID and its auth token
	Service        string // the Verify service SID (VA…)
	URL            string // "" — https://verify.twilio.com
	Client         *http.Client
}

var _ PhoneVerifier = (*TwilioVerify)(nil)

func (t *TwilioVerify) post(ctx context.Context, path string, form url.Values) (int, []byte, error) {
	base := t.URL
	if base == "" {
		base = "https://verify.twilio.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(base, "/")+"/v2/Services/"+url.PathEscape(t.Service)+path,
		strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, err
	}
	req.SetBasicAuth(t.Account, t.Token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c := t.Client
	if c == nil {
		c = http.DefaultClient
	}
	resp, err := c.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("twilio verify: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	return resp.StatusCode, body, nil
}

// Send asks Twilio to text a code to the phone.
func (t *TwilioVerify) Send(ctx context.Context, phone string) error {
	code, body, err := t.post(ctx, "/Verifications", url.Values{"To": {phone}, "Channel": {"sms"}})
	if err != nil {
		return err
	}
	if code/100 != 2 {
		return fmt.Errorf("twilio verify: HTTP %d %s", code, body)
	}
	return nil
}

// Check asks Twilio whether the code is the phone's: approved.
func (t *TwilioVerify) Check(ctx context.Context, phone, code string) (bool, error) {
	status, body, err := t.post(ctx, "/VerificationCheck", url.Values{"To": {phone}, "Code": {code}})
	if err != nil {
		return false, err
	}
	if status == http.StatusNotFound { // expired, used or never sent
		return false, nil
	}
	if status/100 != 2 {
		return false, fmt.Errorf("twilio verify: HTTP %d %s", status, body)
	}
	var r struct{ Status string }
	if err := json.Unmarshal(body, &r); err != nil {
		return false, err
	}
	return r.Status == "approved", nil
}
