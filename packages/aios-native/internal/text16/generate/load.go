package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type sourceFile struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}
type manifest struct {
	UnicodeVersion string       `json:"unicodeVersion"`
	Sources        []sourceFile `json:"sources"`
}

func readManifest() (manifest, error) {
	var value manifest
	decoder := json.NewDecoder(bytes.NewReader(manifestJSON))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&value)
	if err == nil && (value.UnicodeVersion == "" || len(value.Sources) == 0) {
		err = fmt.Errorf("missing Unicode source manifest")
	}
	return value, err
}

func unzip(data []byte) (map[string][]byte, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, file := range archive.File {
		if filepath.Base(file.Name) != file.Name || files[file.Name] != nil {
			return nil, fmt.Errorf("invalid/duplicate UCD archive entry %q", file.Name)
		}
		reader, err := file.Open()
		if err != nil {
			return nil, err
		}
		data, readErr := io.ReadAll(io.LimitReader(reader, 8<<20))
		closeErr := reader.Close()
		if readErr != nil {
			return nil, readErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		files[file.Name] = data
	}
	return files, nil
}

func authenticate(file sourceFile, data []byte) error {
	digest := sha256.Sum256(data)
	if len(data) != file.Bytes || hex.EncodeToString(digest[:]) != file.SHA256 {
		return fmt.Errorf("pinned UCD hash/length mismatch: %s", file.Name)
	}
	return nil
}

func loadSources(manifest manifest, source string, download bool) (map[string][]byte, error) {
	var archived map[string][]byte
	var err error
	directory := false
	if !download {
		data := sourceArchive
		if source != "" {
			info, statErr := os.Stat(source)
			if statErr != nil {
				return nil, statErr
			}
			directory = info.IsDir()
			if !directory {
				data, err = os.ReadFile(source)
				if err != nil {
					return nil, err
				}
			}
		}
		if !directory {
			archived, err = unzip(data)
			if err != nil {
				return nil, err
			}
		}
	}
	out := map[string][]byte{}
	client := &http.Client{Timeout: 30 * time.Second}
	for _, file := range manifest.Sources {
		var data []byte
		switch {
		case download:
			response, err := client.Get(file.URL)
			if err != nil {
				return nil, err
			}
			data, err = io.ReadAll(io.LimitReader(response.Body, int64(file.Bytes)+1))
			response.Body.Close()
			if err != nil {
				return nil, err
			}
			if response.StatusCode != http.StatusOK {
				return nil, fmt.Errorf("UCD download %s: HTTP %d", file.Name, response.StatusCode)
			}
		case directory:
			data, err = os.ReadFile(filepath.Join(source, file.Name))
			if err != nil {
				return nil, err
			}
		default:
			data = archived[file.Name]
		}
		if err := authenticate(file, data); err != nil {
			return nil, err
		}
		out[file.Name] = data
	}
	return out, nil
}
