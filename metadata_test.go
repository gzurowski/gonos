package main

import (
	"encoding/xml"
	"errors"
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/gzurowski/gonos/internal/smapi"
)

func TestGetMetadataRoot(t *testing.T) {
	// Act: the first two entries of the root menu
	resp, err := getMetadata("root", 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>0</index><count>2</count><total>` + strconv.Itoa(len(rootMenu)) + `</total>` +
		`<mediaCollection><id>artists</id><itemType>container</itemType><title>Artists</title></mediaCollection>` +
		`<mediaCollection><id>albums:alphabeticalByName</id><itemType>albumList</itemType><title>Albums</title></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataRejects(t *testing.T) {
	tests := []struct {
		name string
		id   string
	}{
		{"no ID", ""},
		{"unknown ID", "nothing"},
		{"root in another case", "Root"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := getMetadata(tt.id, 0, 100)

			// Assert
			if !errors.Is(err, smapi.ErrItemNotFound) {
				t.Errorf("err = %v, want %v", err, smapi.ErrItemNotFound)
			}
		})
	}
}

func TestRootMenu(t *testing.T) {
	seen := map[string]bool{}
	for _, entry := range rootMenu {
		if entry.ID == "" || entry.ItemType == "" || entry.Title == "" {
			t.Errorf("entry %+v has an empty field", entry)
		}
		if seen[entry.ID] {
			t.Errorf("ID %q is used twice", entry.ID)
		}
		seen[entry.ID] = true
	}
}

func TestPage(t *testing.T) {
	items := []mediaCollection{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "e"}}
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
			got := page(items, tt.index, tt.count)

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

func TestPageEmptyList(t *testing.T) {
	// Act
	got := page(nil, 0, 100)

	// Assert
	if got.Count != 0 || got.Total != 0 || len(got.Collections) != 0 {
		t.Errorf("page = %+v, want no items", got)
	}
}
