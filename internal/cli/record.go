package cli

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/wellhead-dev/wellhead/internal/spec"
	"github.com/wellhead-dev/wellhead/internal/vault"
)

const (
	recordFields     = "seeded-fields"
	recordVersion    = "seeded-version"
	maxMetadataValue = 512
)

func currentRecord(m *vault.Metadata) (map[string]string, bool) {
	if m == nil || !m.Live {
		return nil, false
	}
	list, ok := m.Custom[recordFields]
	if !ok || m.Custom[recordVersion] != strconv.Itoa(m.CurrentVersion) {
		return nil, false
	}
	out := map[string]string{}
	for _, f := range spec.List(list) {
		out[f] = ""
	}
	return out, true
}

func fieldRecord(fields []string, version int) (map[string]string, error) {
	for _, f := range fields {
		if f == "" || strings.ContainsAny(f, " \t\n") {
			return nil, errors.New("a field name holds whitespace, which the space-separated record cannot carry")
		}
	}
	sorted := append([]string(nil), fields...)
	sort.Strings(sorted)
	list := strings.Join(sorted, " ")
	if len(list) > maxMetadataValue {
		return nil, fmt.Errorf("the field list is %d bytes, more than the %d a custom metadata value may hold", len(list), maxMetadataValue)
	}
	return map[string]string{recordFields: list, recordVersion: strconv.Itoa(version)}, nil
}
