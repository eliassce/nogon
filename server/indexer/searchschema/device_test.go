// SPDX-License-Identifier: AGPL-3.0-or-later

package searchschema

import (
	"slices"
	"testing"
)

func TestDeviceSearchDefinitions(t *testing.T) {
	field, ok := Field("device")
	if !ok {
		t.Fatal("device field is missing")
	}
	if field.IndexField != "devices" || field.Kind != FieldKindKeyword || !field.Visible {
		t.Fatalf("device field = %+v, want a visible keyword filter on devices", field)
	}
	facet, ok := Facet("device")
	if !ok || facet.QueryField != "device" || facet.Kind != FacetKindTerms {
		t.Fatalf("device facet = %+v, %v; want a terms facet using the device filter", facet, ok)
	}
	for _, test := range []struct {
		value  string
		fields []string
	}{
		{value: "device", fields: []string{"device", "_id"}},
		{value: "-device", fields: []string{"-device", "_id"}},
	} {
		sort, ok := LookupSort(test.value)
		if !ok || !sort.Visible || !slices.Equal(sort.Fields, test.fields) {
			t.Errorf("sort %q = %+v, %v; want visible fields %v", test.value, sort, ok, test.fields)
		}
	}
	capabilities := CapabilitiesDefinition()
	for _, publicField := range capabilities.Fields {
		if publicField.Name == "device" && publicField.Facet != "device" {
			t.Errorf("public device field facet = %q, want device", publicField.Facet)
		}
	}
}
