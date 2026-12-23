package subsonic

import (
	"context"
	"errors"
	"net/url"
	"strconv"
)

// MusicFolder is one of the folders that the server reads its music from.
//
// See: https://opensubsonic.github.io/docs/responses/musicfolder/
type MusicFolder struct {
	ID   int    `json:"id"` // a number, where every other ID is a string
	Name string `json:"name"`
}

// Directory is a folder below a music folder.
//
// See: https://opensubsonic.github.io/docs/responses/artist/
type Directory struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// AlbumCount is the number of directories in the directory (optional).
	// Gonic sends it in the answer of getIndexes. OpenSubsonic does not define the field.
	AlbumCount *int `json:"albumCount"`
	// CoverArt is the ID of the cover image (optional).
	// Gonic sends it in the answer of getIndexes and for each directory in the answer of getMusicDirectory.
	CoverArt string `json:"coverArt"`
}

// MusicDirectory is one directory with its content: its directories and its songs,
// each list in the order of the server.
type MusicDirectory struct {
	Directory
	Directories []Directory
	Songs       []Song
}

// MusicFolders returns the music folders, in the order of the server.
//
// See: https://opensubsonic.github.io/docs/endpoints/getmusicfolders/
func (c *Client) MusicFolders(ctx context.Context, creds Credentials) ([]MusicFolder, error) {
	resp, err := c.get(ctx, creds, "getMusicFolders", nil)
	if err != nil {
		return nil, err
	}
	return resp.MusicFolders.MusicFolder, nil
}

// MusicFolderDirectories returns the directories at the top level of the music folder
// with the given ID, as one list, in the order of the server.
//
// See: https://opensubsonic.github.io/docs/endpoints/getindexes/
func (c *Client) MusicFolderDirectories(ctx context.Context, creds Credentials, musicFolderID int) ([]Directory, error) {
	params := url.Values{"musicFolderId": {strconv.Itoa(musicFolderID)}}
	resp, err := c.get(ctx, creds, "getIndexes", params)
	if err != nil {
		return nil, err
	}
	var all []Directory
	for _, index := range resp.Indexes.Index {
		all = append(all, index.Artist...)
	}
	return all, nil
}

// DirectoryContent returns the directory with the given ID and its content.
//
// See: https://opensubsonic.github.io/docs/endpoints/getmusicdirectory/
func (c *Client) DirectoryContent(ctx context.Context, creds Credentials, directoryID string) (MusicDirectory, error) {
	resp, err := c.get(ctx, creds, "getMusicDirectory", url.Values{"id": {directoryID}})
	if err != nil {
		return MusicDirectory{}, err
	}

	if resp.Directory.ID == "" {
		return MusicDirectory{}, errors.New("subsonic getMusicDirectory: no directory in the response")
	}
	d := MusicDirectory{Directory: resp.Directory.Directory}
	for _, child := range resp.Directory.Child {
		if child.IsDir {
			d.Directories = append(d.Directories, Directory{ID: child.ID, Name: child.Title, CoverArt: child.CoverArt})
			continue
		}
		d.Songs = append(d.Songs, child.Song)
	}
	return d, nil
}
