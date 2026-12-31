package ror

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/front-matter/commonmeta/ioutils"
	"github.com/front-matter/commonmeta/jsonutils"
)

// latestReleaseURL is the Zenodo record for the latest ROR data release.
var latestReleaseURL = "https://zenodo.org/api/records/6347574/versions/latest"

// Release is a ROR data release, published on Zenodo.
type Release struct {
	Version string // e.g. v1.71
	Date    string
	URL     string // of the zip file
}

// Name returns the name of the release, which is also used for its files.
func (r Release) Name() string {
	return fmt.Sprintf("%s-%s-ror-data", r.Version, r.Date)
}

// LatestRelease returns the latest ROR data release.
func LatestRelease() (Release, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(latestReleaseURL)
	if err != nil {
		return Release{}, fmt.Errorf("finding latest ror release: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // only read
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("finding latest ror release: %s", resp.Status)
	}
	var content struct {
		Metadata struct {
			Version         string `json:"version"`
			PublicationDate string `json:"publication_date"`
		} `json:"metadata"`
		Files []struct {
			Key   string `json:"key"`
			Links struct {
				Self string `json:"self"`
			} `json:"links"`
		} `json:"files"`
	}
	if err := json.UnmarshalRead(resp.Body, &content, jsonutils.External); err != nil {
		return Release{}, fmt.Errorf("finding latest ror release: %w", err)
	}
	for _, f := range content.Files {
		if strings.HasSuffix(f.Key, ".zip") && content.Metadata.Version != "" {
			return Release{content.Metadata.Version, content.Metadata.PublicationDate, f.Links.Self}, nil
		}
	}
	return Release{}, errors.New("finding latest ror release: no zip file found")
}

// FindRelease returns the ROR data release for a version, or the latest release
// if the version is empty.
func FindRelease(version string) (Release, error) {
	if date := RORVersions[version]; date != "" {
		r := Release{Version: version, Date: date}
		r.URL = fmt.Sprintf("https://zenodo.org/records/%s/files/%s.zip?download=1", RORZenodoIDs[version], r.Name())
		return r, nil
	}
	latest, err := LatestRelease()
	if err != nil {
		return latest, err
	}
	if version != "" && version != latest.Version {
		return Release{}, fmt.Errorf("invalid version: %s", version)
	}
	return latest, nil
}

// Download downloads all organizations in a ROR data release.
func Download(r Release) ([]ROR, error) {
	return download[ROR](r)
}

// DownloadRaw downloads all organizations in a ROR data release, and returns
// them as JSON.
func DownloadRaw(r Release) ([]jsontext.Value, error) {
	return download[jsontext.Value](r)
}

func download[T any](r Release) ([]T, error) {
	b, err := downloadJSON(r)
	if err != nil {
		return nil, err
	}
	var list []T
	if err := json.Unmarshal(b, &list, jsonutils.External); err != nil {
		return nil, fmt.Errorf("parsing ror %s: %w", r.Version, err)
	}
	return list, nil
}

// Save downloads a ROR data release to the current directory, and returns the
// name of the file.
func Save(r Release) (string, error) {
	b, err := downloadJSON(r)
	if err != nil {
		return "", err
	}
	filename := r.Name() + ".json"
	if err := ioutils.WriteFile(filename, b); err != nil {
		return "", fmt.Errorf("writing ror %s: %w", r.Version, err)
	}
	return filename, nil
}

func downloadJSON(r Release) ([]byte, error) {
	info, err := os.Stderr.Stat() // only show progress in a terminal
	b, err := ioutils.DownloadFile(r.URL, err == nil && info.Mode()&os.ModeCharDevice != 0)
	if err != nil {
		return nil, fmt.Errorf("downloading ror %s: %w", r.Version, err)
	}
	archive, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, fmt.Errorf("unzipping ror %s: %w", r.Version, err)
	}
	// releases before v2.0 also have a file in the format of schema version 1
	var file, v2 *zip.File
	for _, f := range archive.File {
		switch {
		case strings.HasSuffix(f.Name, "_schema_v2.json"):
			v2 = f
		case strings.HasSuffix(f.Name, ".json") && !strings.HasPrefix(f.Name, "__MACOSX"):
			file = f
		}
	}
	if file = cmp.Or(v2, file); file == nil {
		return nil, fmt.Errorf("unzipping ror %s: no json file found", r.Version)
	}
	in, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("unzipping ror %s: %w", r.Version, err)
	}
	defer func() { _ = in.Close() }() // only read
	content, err := io.ReadAll(in)
	if err != nil {
		return nil, fmt.Errorf("unzipping ror %s: %w", r.Version, err)
	}
	return content, nil
}
