package resources

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// parseJSONObject decodes a JSON object attribute (built with jsonencode()) into
// a generic map. Empty input yields an empty map so callers can treat omitted
// documents uniformly.
func parseJSONObject(attribute, raw string) (map[string]interface{}, error) {
	if strings.TrimSpace(raw) == "" {
		return map[string]interface{}{}, nil
	}
	var out map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, fmt.Errorf("%s must be a JSON object: %w", attribute, err)
	}
	if out == nil {
		out = map[string]interface{}{}
	}
	return out, nil
}

// parseJSONArray decodes a JSON array attribute into a generic slice. Empty input
// yields an empty slice.
func parseJSONArray(attribute, raw string) ([]interface{}, error) {
	if strings.TrimSpace(raw) == "" {
		return []interface{}{}, nil
	}
	var out []interface{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, fmt.Errorf("%s must be a JSON array: %w", attribute, err)
	}
	if out == nil {
		out = []interface{}{}
	}
	return out, nil
}

// reconcileJSONState returns the string that should be stored in state for a
// JSON document attribute: the prior (user-formatted) value when it is
// semantically identical to what the backend holds, otherwise the canonical
// backend encoding. This keeps key order and whitespace differences from
// surfacing as perpetual plan diffs while still detecting real drift.
func reconcileJSONState(prior string, backend interface{}) (string, error) {
	canonical, err := json.Marshal(backend)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(prior) != "" {
		var priorValue interface{}
		if json.Unmarshal([]byte(prior), &priorValue) == nil {
			var backendValue interface{}
			if json.Unmarshal(canonical, &backendValue) == nil && reflect.DeepEqual(priorValue, backendValue) {
				return prior, nil
			}
		}
	}
	return string(canonical), nil
}

// reconcileJSONStateLenient is reconcileJSONState for documents the backend stores in a typed struct and answers
// with every field of that struct: the keys the user never wrote come back as their zero values ("", false, 0,
// null, {} , []). The prior value is kept when everything it says matches the backend and every backend-only key
// is such a zero value; a backend-only key with a real value (set in the UI, filled by a sync) is drift and the
// canonical backend encoding is stored. Without a prior value (import) the zero-valued keys are dropped, so the
// imported state is the document a user would have written.
func reconcileJSONStateLenient(prior string, backend interface{}) (string, error) {
	canonical, err := json.Marshal(backend)
	if err != nil {
		return "", err
	}
	var backendValue interface{}
	if err := json.Unmarshal(canonical, &backendValue); err != nil {
		return "", err
	}
	if strings.TrimSpace(prior) == "" {
		minimal, err := json.Marshal(jsonWithoutZero(backendValue))
		if err != nil {
			return "", err
		}
		return string(minimal), nil
	}
	var priorValue interface{}
	if json.Unmarshal([]byte(prior), &priorValue) == nil && jsonSubsumedBy(priorValue, backendValue) {
		return prior, nil
	}
	return string(canonical), nil
}

// jsonWithoutZero drops the zero-valued members of an object, recursively; other values are returned as they are.
func jsonWithoutZero(value interface{}) interface{} {
	obj, ok := value.(map[string]interface{})
	if !ok {
		return value
	}
	out := map[string]interface{}{}
	for key, member := range obj {
		if !jsonZero(member) {
			out[key] = jsonWithoutZero(member)
		}
	}
	return out
}

// jsonSubsumedBy reports whether backend equals prior once the backend-only keys holding zero values are ignored,
// recursively through objects. Arrays and scalars must be equal.
func jsonSubsumedBy(prior, backend interface{}) bool {
	priorObj, priorIsObj := prior.(map[string]interface{})
	backendObj, backendIsObj := backend.(map[string]interface{})
	if !priorIsObj || !backendIsObj {
		return reflect.DeepEqual(prior, backend)
	}
	for key, priorValue := range priorObj {
		backendValue, present := backendObj[key]
		if !present {
			if !jsonZero(priorValue) {
				return false
			}
			continue
		}
		if !jsonSubsumedBy(priorValue, backendValue) {
			return false
		}
	}
	for key, backendValue := range backendObj {
		if _, present := priorObj[key]; !present && !jsonZero(backendValue) {
			return false
		}
	}
	return true
}

// jsonZero is the Go zero value of a JSON-encoded struct field: null, "", false, 0, an empty array or an object
// whose members are all zero (a nested struct the user never configured).
func jsonZero(value interface{}) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case bool:
		return !v
	case float64:
		return v == 0
	case []interface{}:
		return len(v) == 0
	case map[string]interface{}:
		for _, member := range v {
			if !jsonZero(member) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// droppedJSONKeys lists the dotted paths of the members of planned that backend lacks although they hold a value,
// recursively through objects: the keys a typed struct on the backend does not have and silently dropped. Zero
// values are not listed (the backend omits them as well).
func droppedJSONKeys(planned, backend map[string]interface{}, at string) []string {
	keys := make([]string, 0, len(planned))
	for k := range planned {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	for _, k := range keys {
		p := k
		if at != "" {
			p = at + "." + k
		}
		backendValue, present := backend[k]
		if !present {
			if !jsonZero(planned[k]) {
				out = append(out, p)
			}
			continue
		}
		plannedObj, plannedIsObj := planned[k].(map[string]interface{})
		backendObj, backendIsObj := backendValue.(map[string]interface{})
		if plannedIsObj && backendIsObj {
			out = append(out, droppedJSONKeys(plannedObj, backendObj, p)...)
		}
	}
	return out
}
