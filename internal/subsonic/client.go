// Package subsonic provides a client for the Subsonic music server API.
package subsonic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"time"
)

const (
	// RequestTimeout limits API calls except audio streams.
	RequestTimeout = 30 * time.Second

	// maxResponseSize is the maximum size of an API response.
	maxResponseSize = 32 << 20 // 32 MiB
)

// Client calls the Subsonic API of one server.
type Client struct {
	base       *url.URL
	httpClient *http.Client
}

// NewClient returns a client for the Subsonic server at base.
func NewClient(base *url.URL) *Client {
	return &Client{
		base: base,
		httpClient: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error {
				// Do not follow redirects: the URL contains credentials.
				return http.ErrUseLastResponse
			},
		},
	}
}

// Ping checks that the server accepts creds.
//
// See: https://opensubsonic.github.io/docs/endpoints/ping/
func (c *Client) Ping(ctx context.Context, creds Credentials) error {
	_, err := c.get(ctx, creds, "ping", nil)
	return err
}

// get calls an API endpoint as the user in creds.
func (c *Client) get(ctx context.Context, creds Credentials, endpoint string, params url.Values) (*response, error) {
	resp, err := c.do(ctx, creds, endpoint, params)
	if err != nil {
		return nil, fmt.Errorf("subsonic %s: %w", endpoint, err)
	}
	return resp, nil
}

func (c *Client) do(ctx context.Context, creds Credentials, endpoint string, params url.Values) (*response, error) {
	ctx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()

	req, err := c.newRequest(ctx, creds, endpoint, params)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, withoutURL(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP status %s", resp.Status)
	}
	return decodeResponse(resp.Body)
}

// decodeResponse reads the JSON document of an API response from r.
// If the document reports an error, decodeResponse returns it as an *Error.
func decodeResponse(r io.Reader) (*response, error) {
	// Reading up to the end lets the connection be reused.
	data, err := io.ReadAll(io.LimitReader(r, maxResponseSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxResponseSize {
		return nil, fmt.Errorf("response exceeds %d bytes", maxResponseSize)
	}
	var body struct {
		Response response `json:"subsonic-response"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if e := body.Response.Error; e != nil {
		return nil, e
	}
	if s := body.Response.Status; s != "ok" {
		return nil, fmt.Errorf("status %q, want \"ok\"", s)
	}
	return &body.Response, nil
}

// newRequest returns a GET request for an API endpoint, as the user in creds.
func (c *Client) newRequest(ctx context.Context, creds Credentials, endpoint string, params url.Values) (*http.Request, error) {
	// The login is copied last, so that params cannot replace it.
	query := url.Values{}
	maps.Copy(query, params)
	maps.Copy(query, creds.query())

	// JoinPath returns a copy: the base URL is shared by all requests.
	u := c.base.JoinPath("rest", endpoint)
	u.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, withoutURL(err)
	}
	return req, nil
}

// withoutURL removes the request URL from an error of net/http.
// The URL holds the credentials, and errors end up in the log.
func withoutURL(err error) error {
	urlErr, ok := errors.AsType[*url.Error](err)
	if !ok {
		return err
	}
	return urlErr.Err
}

// isJSON reports whether a response with the header h holds a JSON document.
func isJSON(h http.Header) bool {
	mediaType, _, _ := mime.ParseMediaType(h.Get("Content-Type"))
	return mediaType == "application/json"
}
