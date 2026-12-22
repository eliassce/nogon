// SPDX-License-Identifier: AGPL-3.0-or-later

package indexer

import (
	"slices"
	"testing"

	"github.com/asciimoo/nogon/server/document"
	"github.com/asciimoo/nogon/server/testutil"
)

func addDeviceDocument(t *testing.T, idx *Indexer, url, id, name string) {
	t.Helper()
	if err := idx.Add(&document.Document{
		URL: url, Title: "Device test", Text: "device test document", DeviceID: id, Device: name,
	}); err != nil {
		t.Fatalf("Add(%q, %q, %q): %v", url, id, name, err)
	}
}

func requireDeviceState(t *testing.T, d *document.Document, id, name string, ids, names []string) {
	t.Helper()
	if d == nil {
		t.Fatal("document is missing")
	}
	if d.DeviceID != id || d.Device != name {
		t.Errorf("primary device = %q/%q, want %q/%q", d.DeviceID, d.Device, id, name)
	}
	if !slices.Equal(d.DeviceIDs, ids) || !slices.Equal(d.Devices, names) {
		t.Errorf("device history = %v/%v, want %v/%v", d.DeviceIDs, d.Devices, ids, names)
	}
}

func TestDeviceHistorySurvivesResubmissionAndRename(t *testing.T) {
	idx := newTestIndexer(t, testutil.Config(t))
	defer idx.Close()
	const url = "https://example.com/shared"

	addDeviceDocument(t, idx, url, "device-a", "Alpha")
	addDeviceDocument(t, idx, url, "device-b", "Beta")
	if idx.Total() != 1 {
		t.Fatalf("document count = %d, want 1", idx.Total())
	}
	requireDeviceState(t, idx.GetByURLAndUser(url, 0), "device-b", "Beta",
		[]string{"device-a", "device-b"}, []string{"Alpha", "Beta"})
	assertFilterURLs(t, idx, &Query{Text: "device:Alpha"}, []string{url})
	assertFilterURLs(t, idx, &Query{Text: "device:Beta"}, []string{url})

	addDeviceDocument(t, idx, url, "device-b", "Beta renamed")
	requireDeviceState(t, idx.GetByURLAndUser(url, 0), "device-b", "Beta renamed",
		[]string{"device-a", "device-b"}, []string{"Alpha", "Beta renamed"})

	// Older clients do not send device fields and must not erase saved state.
	addDeviceDocument(t, idx, url, "", "")
	requireDeviceState(t, idx.GetByURLAndUser(url, 0), "device-b", "Beta renamed",
		[]string{"device-a", "device-b"}, []string{"Alpha", "Beta renamed"})
}

func TestDeviceFilterFacetAndSort(t *testing.T) {
	idx := newTestIndexer(t, testutil.Config(t))
	defer idx.Close()
	const sharedURL = "https://example.com/shared"
	const alphaURL = "https://example.com/alpha"
	const unnamedURL = "https://example.com/unnamed"

	addDeviceDocument(t, idx, sharedURL, "device-a", "Alpha")
	addDeviceDocument(t, idx, sharedURL, "device-b", "Beta")
	addDeviceDocument(t, idx, alphaURL, "device-c", "Alpha")
	addDeviceDocument(t, idx, unnamedURL, "", "")

	// Alpha is historical on sharedURL and primary on alphaURL.
	assertFilterURLs(t, idx, &Query{Text: "device:Alpha"}, []string{sharedURL, alphaURL})
	assertFilterURLs(t, idx, &Query{Text: "device:Beta"}, []string{sharedURL})

	for _, test := range []struct {
		sort string
		want []string
	}{
		{sort: "device", want: []string{alphaURL, sharedURL, unnamedURL}},
		{sort: "-device", want: []string{sharedURL, alphaURL, unnamedURL}},
	} {
		result, err := idx.Search(&Query{Text: "*", Sort: test.sort})
		if err != nil {
			t.Fatalf("Search(sort %q): %v", test.sort, err)
		}
		got := make([]string, 0, len(result.Documents))
		for _, d := range result.Documents {
			got = append(got, d.URL)
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("sort %q URLs = %v, want %v", test.sort, got, test.want)
		}
	}

	result, err := idx.Search(&Query{Text: "*", Facets: true, FacetsOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if result.Facets == nil {
		t.Fatal("facets are missing")
	}
	facet, ok := result.Facets.Terms["device"]
	if !ok {
		t.Fatal("device facet is missing")
	}
	counts := make(map[string]int)
	for _, bucket := range facet.Terms {
		counts[bucket.Term] = bucket.Count
	}
	if counts["Alpha"] != 2 || counts["Beta"] != 1 {
		t.Errorf("device facet counts = %v, want Alpha:2 and Beta:1", counts)
	}
}

func TestMergeDocumentDevicesPreservesReindexInput(t *testing.T) {
	d := &document.Document{
		DeviceID: "device-b", Device: "Beta",
		DeviceIDs: []string{"device-a", "device-b"}, Devices: []string{"Alpha", "Beta"},
	}
	mergeDocumentDevices(d, storedDocumentState{})
	requireDeviceState(t, d, "device-b", "Beta",
		[]string{"device-a", "device-b"}, []string{"Alpha", "Beta"})
}

func TestDeviceFilterAndFacetPreserveQuotedNames(t *testing.T) {
	idx := newTestIndexer(t, testutil.Config(t))
	defer idx.Close()
	const url = "https://example.com/work"
	addDeviceDocument(t, idx, url, "device-a", "Work laptop")

	assertFilterURLs(t, idx, &Query{Text: `device:"Work laptop"`}, []string{url})
	result, err := idx.Search(&Query{Text: "*", Facets: true, FacetsOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if result.Facets == nil {
		t.Fatal("facets are missing")
	}
	facet := result.Facets.Terms["device"]
	if len(facet.Terms) != 1 || facet.Terms[0].Term != "Work laptop" || facet.Terms[0].Count != 1 {
		t.Errorf("device facet = %+v, want one Work laptop bucket", facet.Terms)
	}
}

func TestExtraDocumentsInheritDeviceSubmission(t *testing.T) {
	idx := newTestIndexer(t, testutil.Config(t))
	defer idx.Close()
	const parentURL = "https://example.com/parent"
	const childURL = "https://example.com/child"
	submit := func(id, name string) {
		t.Helper()
		d := &document.Document{
			URL: parentURL, Title: "Parent", Text: "parent", DeviceID: id, Device: name,
			ExtraDocuments: []*document.Document{{
				URL: childURL, Title: "Child", Text: "child",
				DeviceID: "forged-id", Device: "Forged device",
				DeviceIDs: []string{"forged-id"}, Devices: []string{"Forged device"},
			}},
		}
		if err := idx.Add(d); err != nil {
			t.Fatalf("Add(%q): %v", name, err)
		}
	}

	submit("device-a", "Alpha")
	requireDeviceState(t, idx.GetByURLAndUser(childURL, 0), "device-a", "Alpha",
		[]string{"device-a"}, []string{"Alpha"})
	submit("device-b", "Beta")
	requireDeviceState(t, idx.GetByURLAndUser(childURL, 0), "device-b", "Beta",
		[]string{"device-a", "device-b"}, []string{"Alpha", "Beta"})
}
