package yandexrest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// A device code or a pair of tokens takes a few hundred bytes; the limit keeps
// a broken or hostile server from filling the memory.
const maxOAuthAnswer = 64 << 10

// errBadAnswer wraps no cause: the errors of encoding/json quote the answer,
// which may hold the tokens.
var errBadAnswer = errors.New("yandexrest: the answer of OAuth is not valid")

// The server may echo the request, the client secret included, in the code of
// an error: only a plain word reaches the text of the error.
var plainCode = regexp.MustCompile(`^[a-z_]{1,64}$`)

type oauthError struct {
	status int
	code   string
}

func (e *oauthError) Error() string {
	return fmt.Sprintf("yandexrest: OAuth answered %d %s", e.status, e.code)
}

func oauthCode(err error) string {
	var e *oauthError
	if errors.As(err, &e) {
		return e.code
	}
	return ""
}

// The form goes in the body, never in the URL: an error of net/http quotes the
// URL, and the form holds the client secret and the tokens. A nil v reads the
// body of a 200 within the limit but does not decode it: revoke_token needs
// nothing from it, and the service does not promise JSON there.
func (a *Auth) post(ctx context.Context, path string, form url.Values, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.endpoints.OAuth+path, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("yandexrest: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.http.Do(req)
	if err != nil {
		// After a refused redirect url.Error quotes the Location of the
		// answer, which a server can fill with the form it got.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("yandexrest: POST %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxOAuthAnswer+1))
	if err != nil {
		return fmt.Errorf("yandexrest: %w", err)
	}
	if len(data) > maxOAuthAnswer {
		return errBadAnswer
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Code string `json:"error"`
		}
		if json.Unmarshal(data, &e) != nil || !plainCode.MatchString(e.Code) {
			e.Code = "malformed"
		}
		return &oauthError{status: resp.StatusCode, code: e.Code}
	}
	if v != nil && json.Unmarshal(data, v) != nil {
		return errBadAnswer
	}
	return nil
}
