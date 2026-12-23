package main

import (
	"context"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// maxAlbumListSize is the largest number of albums that gonos shows of one album list.
// It limits the search for the end of a list to 20 calls.
const maxAlbumListSize = 1_000_000

// artistAlbumList returns the albums of the artist with the given Subsonic ID.
func (s *server) artistAlbumList(ctx context.Context, creds subsonic.Credentials, artistID string) (smapi.MediaList, error) {
	albums, err := s.subsonic.ArtistAlbums(ctx, creds, artistID)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return smapi.MediaList{Collections: s.albumItems(creds, albums)}, nil
}

// randomAlbumList returns at most maxPageSize random albums.
// Each call to Subsonic returns other albums, so the result of one call is the whole list.
func (s *server) randomAlbumList(ctx context.Context, creds subsonic.Credentials) (smapi.MediaList, error) {
	albums, err := s.subsonic.Albums(ctx, creds, subsonic.AlbumList{Type: "random"}, 0, maxPageSize)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return smapi.MediaList{Collections: s.albumItems(creds, albums)}, nil
}

// albumListPage returns one page of the given album list.
// Subsonic reports no total, so the page is followed by a search for the end of the list.
func (s *server) albumListPage(ctx context.Context, creds subsonic.Credentials, list subsonic.AlbumList, index, count int) (smapi.MediaList, error) {
	index, count = max(index, 0), min(max(count, 0), maxPageSize)
	// The response repeats the index of the request. Only the offset that Subsonic gets has a limit.
	// Within these limits, sums with the offset cannot overflow.
	offset := min(index, maxAlbumListSize)
	albums, err := s.subsonic.Albums(ctx, creds, list, offset, min(count, maxAlbumListSize-offset))
	if err != nil {
		return smapi.MediaList{}, err
	}

	// The total is in the range lo to hi. A page with albums raises lo to its end.
	// A page that is not full ends the list, so it lowers hi to the same number.
	end := offset + len(albums)
	lo, hi := 0, maxAlbumListSize
	if len(albums) > 0 {
		lo = end
	}
	if len(albums) < count {
		hi = end
	}
	total, err := s.subsonic.AlbumCount(ctx, creds, list, lo, hi)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return smapi.MediaList{Index: index, Count: len(albums), Total: total, Collections: s.albumItems(creds, albums)}, nil
}

// albumTrackList returns the tracks of the album with the given Subsonic ID.
func (s *server) albumTrackList(ctx context.Context, creds subsonic.Credentials, albumID string) (smapi.MediaList, error) {
	songs, err := s.subsonic.AlbumSongs(ctx, creds, albumID)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return smapi.MediaList{Metadata: s.trackItems(creds, songs)}, nil
}
