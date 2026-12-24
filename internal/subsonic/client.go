// Package subsonic provides a client for the Subsonic music server API.
package subsonic

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"time"
)

// RequestTimeout limits API calls. For streams it limits only the wait for response headers.
const RequestTimeout = 30 * time.Second

// Client calls the Subsonic API of one server.
type Client struct {
	base       *url.URL
	httpClient *http.Client
}

// NewClient returns a client for the Subsonic server at base.
func NewClient(base *url.URL) *Client {
	return NewClientWithTransport(base, http.DefaultTransport.(*http.Transport))
}

// NewClientWithTransport clones transport so the client's timeout stays local.
func NewClientWithTransport(base *url.URL, transport *http.Transport) *Client {
	transport = transport.Clone()
	transport.ResponseHeaderTimeout = RequestTimeout

	return &Client{
		base: base,
		httpClient: &http.Client{
			Transport: transport,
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
