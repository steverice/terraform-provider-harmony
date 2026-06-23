package harmony

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// Login performs the current MyHarmony web/JSON sign-in flow (recovered from congruity's
// mhmanager.py, GPL — protocol mined, not copied): a martiniweb LIP login with the owner's
// own credentials yields id_token + access_token, which are exchanged at
// Security.svc/json2/signin for session cookies. Those cookies (in c.http's jar) authenticate
// subsequent SOAP calls. This is the same login the official client performs — no interception,
// no token forging. Gated: refuses unless AllowLive.
func (c *Client) Login() error {
	if !c.cfg.AllowLive {
		return ErrLiveGated
	}
	if c.cfg.Email == "" || c.cfg.Password == "" {
		return fmt.Errorf("harmony: email and password are required to log in")
	}

	creds, _ := json.Marshal(map[string]string{"email": c.cfg.Email, "password": c.cfg.Password})

	// Step 1 — LIP login (provider=hp / Logitech ID). The LIP response is double-JSON-encoded.
	tok, err := c.postJSON(URLMartiniLIPLogin, creds)
	if err != nil {
		return fmt.Errorf("LIP login: %w", err)
	}
	idToken, _ := tok["id_token"].(string)
	accessToken, _ := tok["access_token"].(string)
	if idToken == "" || accessToken == "" {
		// TODO(PoC): handle the 401 → URLMartiniTestLogin fallback for legacy
		// members.harmonyremote.com accounts (congruity mhmanager.py:183).
		return fmt.Errorf("harmony: LIP login returned no tokens (legacy account or changed flow?)")
	}

	// Step 2 — exchange tokens for session cookies (captured into c.http's jar).
	exchange, _ := json.Marshal(map[string]string{"id_token": idToken, "access_token": accessToken})
	if _, err := c.postJSON(URLSignIn, exchange); err != nil {
		return fmt.Errorf("signin token exchange: %w", err)
	}
	c.loggedIn = true
	return nil
}

// postJSON POSTs a JSON body and decodes the response object, unwrapping the LIP endpoint's
// occasional double-JSON-encoding (a JSON string that itself contains JSON).
func (c *Client) postJSON(url string, body []byte) (map[string]any, error) {
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	var first any
	if err := json.Unmarshal(raw, &first); err != nil {
		return nil, fmt.Errorf("decode %s: %w", url, err)
	}
	if s, ok := first.(string); ok { // double-encoded: unwrap once
		var inner map[string]any
		if err := json.Unmarshal([]byte(s), &inner); err != nil {
			return nil, fmt.Errorf("decode inner %s: %w", url, err)
		}
		return inner, nil
	}
	m, _ := first.(map[string]any)
	return m, nil
}
