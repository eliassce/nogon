// SPDX-License-Identifier: AGPL-3.0-or-later

package indexer

import "github.com/asciimoo/nogon/server/document"

// deviceIdentity associates a stable client identifier with its current display
// name. Both values are required so the parallel stored slices remain aligned.
type deviceIdentity struct {
	id   string
	name string
}

func (identity deviceIdentity) valid() bool {
	return identity.id != "" && identity.name != ""
}

func stringSliceField(value any) []string {
	switch values := value.(type) {
	case string:
		if values != "" {
			return []string{values}
		}
	case []string:
		return values
	case []any:
		result := make([]string, 0, len(values))
		for _, value := range values {
			if text, ok := value.(string); ok {
				result = append(result, text)
			}
		}
		return result
	}
	return nil
}

func deviceIdentities(ids, names []string) []deviceIdentity {
	length := min(len(ids), len(names))
	identities := make([]deviceIdentity, 0, length)
	for index := 0; index < length; index++ {
		identity := deviceIdentity{id: ids[index], name: names[index]}
		if identity.valid() {
			identities = append(identities, identity)
		}
	}
	return identities
}

func mergeDeviceIdentities(groups ...[]deviceIdentity) []deviceIdentity {
	merged := make([]deviceIdentity, 0)
	byID := make(map[string]int)
	for _, group := range groups {
		for _, identity := range group {
			if !identity.valid() {
				continue
			}
			if index, exists := byID[identity.id]; exists {
				// Later groups take precedence when an identifier is renamed.
				merged[index].name = identity.name
				continue
			}
			byID[identity.id] = len(merged)
			merged = append(merged, identity)
		}
	}
	return merged
}

func (state *storedDocumentState) mergeStoredDevices(fields map[string]any) {
	identity := deviceIdentity{
		id:   firstStringField(fields["device_id"]),
		name: firstStringField(fields["device"]),
	}
	if state.deviceID == "" && state.device == "" && identity.valid() {
		state.deviceID = identity.id
		state.device = identity.name
	}
	identities := deviceIdentities(
		stringSliceField(fields["device_ids"]),
		stringSliceField(fields["devices"]),
	)
	if len(identities) == 0 && identity.valid() {
		identities = []deviceIdentity{identity}
	}
	state.devices = append(state.devices, identities...)
}

// firstStringField returns the first stored value. Bleve can represent a
// single stored value as a string and multiple values as an array.
func firstStringField(value any) string {
	values := stringSliceField(value)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

// mergeDocumentDevices preserves device history during resubmission and
// reindexing. Public API submissions have their history lists cleared before
// this function runs, so only trusted stored state and the new primary identity
// contribute to the merged result.
func mergeDocumentDevices(d *document.Document, state storedDocumentState) {
	submitted := deviceIdentity{id: d.DeviceID, name: d.Device}
	documentIdentities := deviceIdentities(d.DeviceIDs, d.Devices)
	if len(documentIdentities) == 0 && submitted.valid() {
		documentIdentities = []deviceIdentity{submitted}
	}
	merged := mergeDeviceIdentities(
		state.devices,
		documentIdentities,
		[]deviceIdentity{submitted},
	)

	// An identified submission is already the primary value. Without one,
	// preserve the primary identity from the stored document.
	if !submitted.valid() && state.deviceID != "" && state.device != "" {
		d.DeviceID = state.deviceID
		d.Device = state.device
	}

	d.DeviceIDs = make([]string, 0, len(merged))
	d.Devices = make([]string, 0, len(merged))
	for _, identity := range merged {
		d.DeviceIDs = append(d.DeviceIDs, identity.id)
		d.Devices = append(d.Devices, identity.name)
	}
}
