package jsonutil

import (
	"encoding/json"
	"fmt"
	"maps"
)

// MergeRaw merges one or more key-value pairs into a base JSON raw message object.
// If the base JSON is empty or not a valid JSON object, a new object containing the fields will be returned.
func MergeRaw(base json.RawMessage, fields map[string]any) (json.RawMessage, error) {
	if len(fields) == 0 {
		return base, nil
	}

	obj := make(map[string]any)
	if len(base) > 0 && string(base) != "null" {
		if err := json.Unmarshal(base, &obj); err != nil {
			return nil, fmt.Errorf("unmarshal base json: %w", err)
		}
	}

	maps.Copy(obj, fields)
	marshaled, err := json.Marshal(obj)
	if err != nil {
		return nil, fmt.Errorf("marshal merged json: %w", err)
	}

	return json.RawMessage(marshaled), nil
}
