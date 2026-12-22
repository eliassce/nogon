package server

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/asciimoo/nogon/server/document"
	"github.com/asciimoo/nogon/server/testutil"
)

func TestDocumentSubmissionDeviceValidation(t *testing.T) {
	tests := []struct {
		name   string
		id     string
		device string
	}{
		{name: "missing identifier", device: "Work laptop"},
		{name: "missing name", id: "device-1"},
		{name: "identifier too long", id: strings.Repeat("x", document.MaxDeviceIDLength+1), device: "Work laptop"},
		{name: "name too long", id: "device-1", device: strings.Repeat("x", document.MaxDeviceNameLength+1)},
	}
	for _, endpoint := range []string{"/api/add", "/api/batch"} {
		t.Run(endpoint, func(t *testing.T) {
			cfg := testutil.Config(t)
			idx := newServerTestIndexer(t, cfg)
			for _, test := range tests {
				t.Run(test.name, func(t *testing.T) {
					d := document.Document{
						URL: "remote-file://client/tmp/note.txt", Text: "note", Type: document.RemoteFile,
						Processed: true, DeviceID: test.id, Device: test.device,
					}
					result := submitTestDocuments(t, webContext{Config: cfg, Indexer: idx}, endpoint, nil, d)[0]
					if result.Status != http.StatusBadRequest {
						t.Fatalf("result = %+v, want status 400", result)
					}
				})
			}
			if idx.Total() != 0 {
				t.Fatalf("stored %d invalid device submissions", idx.Total())
			}
		})
	}
}

func TestDocumentSubmissionDerivesDeviceHistory(t *testing.T) {
	for _, endpoint := range []string{"/api/add", "/api/batch"} {
		t.Run(endpoint, func(t *testing.T) {
			cfg := testutil.Config(t)
			idx := newServerTestIndexer(t, cfg)
			d := document.Document{
				URL: "remote-file://client/tmp/note.txt", Text: "note", Type: document.RemoteFile,
				Processed: true, DeviceID: "  device-1  ", Device: "  Work laptop  ",
				DeviceIDs: []string{"forged-id"}, Devices: []string{"Forged device"},
			}
			result := submitTestDocuments(t, webContext{Config: cfg, Indexer: idx}, endpoint, nil, d)[0]
			if result.Status != http.StatusCreated {
				t.Fatalf("result = %+v, want status 201", result)
			}
			got := idx.GetByURLAndUser(d.URL, 0)
			if got == nil {
				t.Fatal("document was not indexed")
			}
			if got.DeviceID != "device-1" || got.Device != "Work laptop" {
				t.Errorf("primary device = %q/%q, want trimmed identity", got.DeviceID, got.Device)
			}
			if !slices.Equal(got.DeviceIDs, []string{"device-1"}) || !slices.Equal(got.Devices, []string{"Work laptop"}) {
				t.Errorf("device history = %v/%v, want only the server-derived identity", got.DeviceIDs, got.Devices)
			}
		})
	}
}

func TestPDFSubmissionValidatesDevice(t *testing.T) {
	cfg := testutil.Config(t)
	idx := newServerTestIndexer(t, cfg)
	c := webContext{Config: cfg, Indexer: idx}
	body := `{"document":{"url":"https://example.com/file.pdf","title":"PDF","device_id":"device-1"},"pdf":"JVBERi0="}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/add_pdf", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	c.Response = recorder
	serveAddPDF(&c)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body = %s", recorder.Code, recorder.Body.String())
	}
	if idx.Total() != 0 {
		t.Fatal("PDF with an incomplete device identity was indexed")
	}
}
