package catalog

import (
	"math"
	"slices"
	"testing"

	"github.com/gzurowski/gonos/internal/smapi"
)

func TestPage(t *testing.T) {
	items := []smapi.MediaCollection{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "e"}}
	tests := []struct {
		name      string
		index     int
		count     int
		wantIndex int
		wantIDs   []string
	}{
		{"first page", 0, 2, 0, []string{"a", "b"}},
		{"second page", 2, 2, 2, []string{"c", "d"}},
		{"last page, not full", 4, 2, 4, []string{"e"}},
		{"whole list", 0, 5, 0, []string{"a", "b", "c", "d", "e"}},
		{"count larger than the list", 0, 100, 0, []string{"a", "b", "c", "d", "e"}},
		{"largest count", 1, math.MaxInt, 1, []string{"b", "c", "d", "e"}},
		{"index at the end", 5, 2, 5, nil},
		// The response repeats the index of the request, as the Sonos docs ask.
		{"index past the end", 9, 2, 9, nil},
		{"largest index and count", math.MaxInt, math.MaxInt, math.MaxInt, nil},
		{"negative index", -1, 2, 0, []string{"a", "b"}},
		{"count zero", 0, 0, 0, nil},
		{"negative count", 0, -1, 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := page(smapi.MediaList{Collections: items}, tt.index, tt.count)

			// Assert
			var ids []string
			for _, item := range got.Collections {
				ids = append(ids, item.ID)
			}
			if !slices.Equal(ids, tt.wantIDs) {
				t.Errorf("items = %q, want %q", ids, tt.wantIDs)
			}
			if got.Index != tt.wantIndex {
				t.Errorf("index = %d, want %d", got.Index, tt.wantIndex)
			}
			if got.Count != len(tt.wantIDs) {
				t.Errorf("count = %d, want %d", got.Count, len(tt.wantIDs))
			}
			if got.Total != len(items) {
				t.Errorf("total = %d, want %d", got.Total, len(items))
			}
		})
	}
}

func TestPageTracksBeforeContainers(t *testing.T) {
	l := smapi.MediaList{
		Metadata:    []smapi.MediaMetadata{{ID: "x"}, {ID: "y"}, {ID: "z"}},
		Collections: []smapi.MediaCollection{{ID: "a"}, {ID: "b"}, {ID: "c"}},
	}
	tests := []struct {
		name    string
		index   int
		count   int
		wantIDs []string
	}{
		{"tracks only", 0, 2, []string{"x", "y"}},
		{"last track and first containers", 2, 3, []string{"z", "a", "b"}},
		{"containers only", 4, 5, []string{"b", "c"}},
		{"whole list", 0, 100, []string{"x", "y", "z", "a", "b", "c"}},
		{"index at the end", 6, 2, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := page(l, tt.index, tt.count)

			// Assert
			var ids []string
			for _, item := range got.Metadata {
				ids = append(ids, item.ID)
			}
			for _, item := range got.Collections {
				ids = append(ids, item.ID)
			}
			if !slices.Equal(ids, tt.wantIDs) {
				t.Errorf("items = %q, want %q", ids, tt.wantIDs)
			}
			if got.Index != tt.index || got.Count != len(tt.wantIDs) || got.Total != 6 {
				t.Errorf("index, count, total = %d, %d, %d, want %d, %d, 6", got.Index, got.Count, got.Total, tt.index, len(tt.wantIDs))
			}
		})
	}
}

func TestPageMaxSize(t *testing.T) {
	// Arrange: a list longer than the largest page
	items := make([]smapi.MediaCollection, maxPageSize+1)

	// Act
	got := page(smapi.MediaList{Collections: items}, 0, len(items))

	// Assert
	if got.Count != maxPageSize || len(got.Collections) != maxPageSize {
		t.Errorf("count = %d with %d items, want %d", got.Count, len(got.Collections), maxPageSize)
	}
	if got.Total != len(items) {
		t.Errorf("total = %d, want %d", got.Total, len(items))
	}
}

func TestPageEmptyList(t *testing.T) {
	// Act
	got := page(smapi.MediaList{}, 0, 100)

	// Assert
	if got.Count != 0 || got.Total != 0 || len(got.Collections) != 0 || len(got.Metadata) != 0 {
		t.Errorf("page = %+v, want no items", got)
	}
}
