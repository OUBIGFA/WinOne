package core

import (
	"bytes"
	"encoding/json"
	"reflect"
)

// CopyEdit freezes a request before the UI keeps editing its maps and slices.
func CopyEdit[T any](value T) T {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	var copied T
	if err := json.Unmarshal(raw, &copied); err != nil {
		panic(err)
	}
	return copied
}

// SavedEdit applies only edits made after submission to the returned document.
// Revisions, normalized fields and unknown fields come from the save response;
// later typing remains visible and becomes the next serialized transaction.
func SavedEdit[T any](submitted, current, saved T) T {
	encode := func(v T) any {
		b, err := json.Marshal(v)
		if err != nil {
			panic(err)
		}
		var value any
		decoder := json.NewDecoder(bytes.NewReader(b))
		decoder.UseNumber()
		if err := decoder.Decode(&value); err != nil {
			panic(err)
		}
		return value
	}
	data, err := json.Marshal(mergeSavedEdit(encode(submitted), encode(current), encode(saved)))
	if err != nil {
		panic(err)
	}
	var result T
	if err := json.Unmarshal(data, &result); err != nil {
		panic(err)
	}
	return result
}

func mergeSavedEdit(before, current, saved any) any {
	if reflect.DeepEqual(before, current) {
		return saved
	}
	old, oldOK := before.(map[string]any)
	next, nextOK := current.(map[string]any)
	result, resultOK := saved.(map[string]any)
	if oldOK && nextOK && resultOK {
		for key, value := range next {
			prior, existed := old[key]
			if !existed {
				result[key] = value
			} else {
				result[key] = mergeSavedEdit(prior, value, result[key])
			}
		}
		for key := range old {
			if _, ok := next[key]; !ok {
				delete(result, key)
			}
		}
		return result
	}
	// Catalogs contain stable IDs: merge retained entries individually so a
	// new name/key edit cannot overwrite returned model discovery metadata.
	oldList, oldOK := before.([]any)
	nextList, nextOK := current.([]any)
	savedList, savedOK := saved.([]any)
	if oldOK && nextOK && savedOK {
		indexed := func(list []any) (map[string]any, bool) {
			items := map[string]any{}
			for _, item := range list {
				object, ok := item.(map[string]any)
				if !ok {
					return nil, false
				}
				id, ok := object["id"].(string)
				if !ok || id == "" || items[id] != nil {
					return nil, false
				}
				items[id] = item
			}
			return items, true
		}
		oldByID, oldValid := indexed(oldList)
		nextByID, nextValid := indexed(nextList)
		savedByID, savedValid := indexed(savedList)
		if oldValid && nextValid && savedValid {
			result := make([]any, 0, len(nextList))
			for _, item := range nextList {
				id := item.(map[string]any)["id"].(string)
				if prior, exists := oldByID[id]; exists && savedByID[id] != nil {
					item = mergeSavedEdit(prior, item, savedByID[id])
				}
				result = append(result, item)
			}
			// Keep entries added by the writer, but never resurrect an entry
			// explicitly removed from the submitted list by later editing.
			for _, item := range savedList {
				id := item.(map[string]any)["id"].(string)
				if oldByID[id] == nil && nextByID[id] == nil {
					result = append(result, item)
				}
			}
			return result
		}
	}
	return current
}
