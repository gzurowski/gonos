package subsonic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// maxCoverArtSize limits the size of a cover image.
const maxCoverArtSize = 8 << 20 // 8 MiB

// CoverArt is a cover image.
type CoverArt struct {
	// ContentType is the MIME type of the image, without any parameters.
	ContentType string
	Data        []byte
}

// CoverArt gets the cover image with the given ID.
// The server scales the image to size pixels.
//
// See: https://opensubsonic.github.io/docs/endpoints/getcoverart/
func (c *Client) CoverArt(ctx context.Context, creds Credentials, coverArtID string, size int) (CoverArt, error) {
	art, err := c.fetchCoverArt(ctx, creds, coverArtID, size)
	if err != nil {
		return CoverArt{}, fmt.Errorf("subsonic getCoverArt: %w", err)
	}
	return art, nil
}

func (c *Client) fetchCoverArt(ctx context.Context, creds Credentials, coverArtID string, size int) (CoverArt, error) {
	// The time limit includes the read of the image.
	ctx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()

	params := url.Values{"id": {coverArtID}, "size": {strconv.Itoa(size)}}
	req, err := c.newRequest(ctx, creds, "getCoverArt", params)
	if err != nil {
		return CoverArt{}, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return CoverArt{}, withoutURL(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return CoverArt{}, fmt.Errorf("HTTP status %s", resp.Status)
	}
	// Servers report an error with status 200 and a JSON document in place of the image.
	if isJSON(resp.Header) {
		if _, err := decodeResponse(resp.Body); err != nil {
			return CoverArt{}, err
		}
		return CoverArt{}, errors.New("JSON document in place of an image")
	}
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if !strings.HasPrefix(mediaType, "image/") {
		return CoverArt{}, fmt.Errorf("content type %q, want an image", mediaType)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCoverArtSize+1))
	if err != nil {
		return CoverArt{}, err
	}
	if len(data) > maxCoverArtSize {
		return CoverArt{}, fmt.Errorf("image exceeds %d bytes", maxCoverArtSize)
	}
	return CoverArt{ContentType: mediaType, Data: data}, nil
}
