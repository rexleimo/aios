package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates/zonerules/generate/resource"
)

func render(model *resource.Model, raw []byte) (map[string][]byte, error) {
	if err := resource.Authenticate(raw, resource.ArchiveSHA256); err != nil {
		return nil, err
	}
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}
	if len(raw) != 409690 || len(archive.File) != 598 {
		return nil, fmt.Errorf("full archive cardinality")
	}
	members := make(map[string]bool)
	for _, file := range archive.File {
		if members[file.Name] || !file.Mode().IsRegular() || file.Method != zip.Store {
			return nil, fmt.Errorf("invalid archive member")
		}
		reader, err := file.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(reader)
		closeErr := reader.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		if _, err = time.LoadLocationFromTZData(file.Name, data); err != nil {
			return nil, err
		}
		members[file.Name] = true
	}
	mapping, epochs, err := model.Project(members)
	if err != nil {
		return nil, err
	}
	redirects, count := 0, 0
	for name, target := range mapping {
		if name != target {
			redirects++
		}
	}
	for _, rows := range epochs {
		count += len(rows)
	}
	if redirects != 257 || len(epochs) != 19 || count != 64 {
		return nil, fmt.Errorf("pinned projection cardinality")
	}
	outputs := make(map[string][]byte)
	for name, value := range map[string]any{"mapping.json": mapping, "raw-epochs.json": epochs} {
		data, err := json.MarshalIndent(value, "", "  ")
		if name == "mapping.json" {
			// This is a machine payload, not source code: keep its sorted map in
			// canonical compact JSON, without spreading 598 records across a file.
			data, err = json.Marshal(value)
		}
		if err != nil {
			return nil, err
		}
		outputs[name] = append(data, '\n')
	}
	return outputs, nil
}
