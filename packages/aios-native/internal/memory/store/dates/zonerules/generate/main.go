// Command generate regenerates the pinned ICU projection without runtime imports.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates/zonerules/generate/resource"
)

func main() {
	if err := execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func dataDirectory() string {
	for _, name := range []string{"data", "../data", "internal/memory/store/dates/zonerules/data"} {
		if _, err := os.Stat(filepath.Join(name, "zoneinfo.zip")); err == nil {
			return name
		}
	}
	return "data"
}

func execute() error {
	data := dataDirectory()
	source := flag.String("source", filepath.Join(data, "zoneinfo64.txt"), "authenticated pinned ICU text")
	license := flag.String("license", filepath.Join(data, "ICU-LICENSE"), "authenticated ICU data license")
	archive := flag.String("archive", filepath.Join(data, "zoneinfo.zip"), "unchanged full pinned archive")
	out := flag.String("out", data, "projection output directory")
	check := flag.Bool("check", false, "compare all outputs without modifying files")
	download := flag.Bool("download", false, "explicit maintenance: authenticate and replace pinned source/license")
	flag.Parse()
	if flag.NArg() != 0 || *check && *download {
		return fmt.Errorf("invalid generation arguments")
	}
	if *download {
		raw, err := fetch(resource.SourceURL, resource.SourceSHA256)
		if err != nil {
			return err
		}
		lic, err := fetch(resource.LicenseURL, resource.LicenseSHA256)
		if err != nil {
			return err
		}
		// Authenticate both downloads before changing either maintained input.
		if err = os.WriteFile(*source, raw, 0644); err != nil {
			return err
		}
		if err = os.WriteFile(*license, lic, 0644); err != nil {
			return err
		}
	}
	raw, err := os.ReadFile(*source)
	if err != nil {
		return err
	}
	m, err := resource.Parse(raw)
	if err != nil {
		return err
	}
	lic, err := os.ReadFile(*license)
	if err != nil {
		return err
	}
	if err = resource.Authenticate(lic, resource.LicenseSHA256); err != nil {
		return err
	}
	archiveBytes, err := os.ReadFile(*archive)
	if err != nil {
		return err
	}
	outputs, err := render(m, archiveBytes)
	if err != nil {
		return err
	}
	if !*check {
		if err = os.MkdirAll(*out, 0755); err != nil {
			return err
		}
	}
	for _, name := range []string{"mapping.json", "raw-epochs.json"} {
		file := filepath.Join(*out, name)
		if *check {
			actual, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			if !bytes.Equal(actual, outputs[name]) {
				return fmt.Errorf("generated output drift: %s", file)
			}
		} else if err = os.WriteFile(file, outputs[name], 0644); err != nil {
			return err
		}
	}
	fmt.Println("ICU 2026b projection: 598 members, 257 redirects, 19 short identities, 64 raw epochs; check=", *check)
	return nil
}

func fetch(url, want string) ([]byte, error) {
	client := http.Client{Timeout: 30 * time.Second}
	response, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("pinned download: HTTP %d", response.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1024*1024))
	if err != nil {
		return nil, err
	}
	return raw, resource.Authenticate(raw, want)
}
