package document

import (
	"strings"
	"testing"
)

func TestNormalizeDeviceSubmission(t *testing.T) {
	tests := []struct {
		name       string
		id         string
		device     string
		wantID     string
		wantDevice string
		wantError  bool
	}{
		{name: "legacy submission"},
		{name: "trim identity", id: "  device-1  ", device: "  Work laptop  ", wantID: "device-1", wantDevice: "Work laptop"},
		{name: "missing identifier", device: "Work laptop", wantError: true},
		{name: "missing name", id: "device-1", device: "  ", wantError: true},
		{name: "identifier too long", id: strings.Repeat("x", MaxDeviceIDLength+1), device: "Work laptop", wantError: true},
		{name: "name too long", id: "device-1", device: strings.Repeat("é", MaxDeviceNameLength+1), wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			d := &Document{DeviceID: test.id, Device: test.device}
			err := d.NormalizeDeviceSubmission()
			if (err != nil) != test.wantError {
				t.Fatalf("NormalizeDeviceSubmission() error = %v, wantError %v", err, test.wantError)
			}
			if test.wantError {
				return
			}
			if d.DeviceID != test.wantID || d.Device != test.wantDevice {
				t.Fatalf("normalized identity = %q/%q, want %q/%q", d.DeviceID, d.Device, test.wantID, test.wantDevice)
			}
		})
	}
}
