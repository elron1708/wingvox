// Package updatecheck prueft einmalig die neueste GitHub-Veroeffentlichung.
package updatecheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	// Repo ist das oeffentliche GitHub-Repository.
	Repo = "elron1708/wingvox"
	// APIURL ist die Releases-API fuer die neueste Veroeffentlichung.
	APIURL = "https://api.github.com/repos/" + Repo + "/releases/latest"
	// ReleaseSeite ist die oeffentliche Seite zum Herunterladen.
	ReleaseSeite = "https://github.com/" + Repo + "/releases/latest"
)

// Release beschreibt das Ergebnis der Pruefung.
type Release struct {
	Version       string
	HTMLURL       string
	NeuerAls      bool
	ExeURL        string
	PruefsummeURL string
}

type releaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type antwort struct {
	TagName    string         `json:"tag_name"`
	HTMLURL    string         `json:"html_url"`
	Draft      bool           `json:"draft"`
	Prerelease bool           `json:"prerelease"`
	Assets     []releaseAsset `json:"assets"`
}

// Pruefe fragt die neueste Release ab und vergleicht sie mit aktuell.
// Fehler werden an den Aufrufer gegeben, damit dieser sie still ignorieren kann.
func Pruefe(ctx context.Context, aktuell string, hc *http.Client) (Release, error) {
	return pruefeMitURL(ctx, aktuell, hc, APIURL)
}

func pruefeMitURL(ctx context.Context, aktuell string, hc *http.Client, apiURL string) (Release, error) {
	if hc == nil {
		hc = &http.Client{Timeout: 5 * time.Second}
	}
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Wingvox/"+strings.TrimPrefix(strings.TrimSpace(aktuell), "v"))
	resp, err := hc.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return Release{}, fmt.Errorf("GitHub antwortet mit Status %d", resp.StatusCode)
	}
	var a antwort
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&a); err != nil {
		return Release{}, err
	}
	version := strings.TrimSpace(a.TagName)
	if version == "" || a.Draft || a.Prerelease || strings.Contains(version, "-") {
		// Entwuerfe und Vorabversionen werden still ignoriert.
		return Release{}, errors.New("keine gueltige stabile Release-Angabe")
	}
	url := strings.TrimSpace(a.HTMLURL)
	if url == "" {
		url = ReleaseSeite
	}
	neuer, err := VersionGroesser(version, aktuell)
	if err != nil {
		return Release{}, err
	}
	release := Release{Version: version, HTMLURL: url, NeuerAls: neuer}
	for _, asset := range a.Assets {
		switch strings.ToLower(strings.TrimSpace(asset.Name)) {
		case "wingvox.exe":
			release.ExeURL = strings.TrimSpace(asset.BrowserDownloadURL)
		case "pruefsumme.txt":
			release.PruefsummeURL = strings.TrimSpace(asset.BrowserDownloadURL)
		}
	}
	return release, nil
}

// VersionGroesser vergleicht zwei Semver-Tags (z. B. "v1.2.0" > "1.1.0").
func VersionGroesser(kandidat, aktuell string) (bool, error) {
	k, err := zerlege(kandidat)
	if err != nil {
		return false, err
	}
	a, err := zerlege(aktuell)
	if err != nil {
		return false, err
	}
	for i := 0; i < 3; i++ {
		if k.parts[i] != a.parts[i] {
			return k.parts[i] > a.parts[i], nil
		}
	}
	// Gleiche Hauptversion: stabile Version ohne Suffix gilt als neuer als
	// eine Vorabversion (z. B. 1.2.0 > 1.2.0-beta).
	if a.pre != "" && k.pre == "" {
		return true, nil
	}
	return false, nil
}

type version struct {
	parts [3]int
	pre   string
}

func zerlege(tag string) (version, error) {
	var out version
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(tag), "v"))
	if s == "" {
		return out, errors.New("leere Versionsangabe")
	}
	teile := strings.SplitN(s, "-", 2)
	zahlen := strings.Split(teile[0], ".")
	if len(zahlen) != 3 {
		return out, fmt.Errorf("ungueltige Versionsangabe %q", tag)
	}
	for i := 0; i < 3; i++ {
		if i >= len(zahlen) {
			out.parts[i] = 0
			continue
		}
		n, err := strconv.Atoi(zahlen[i])
		if err != nil || n < 0 {
			return version{}, fmt.Errorf("ungueltige Versionsangabe %q", tag)
		}
		out.parts[i] = n
	}
	if len(teile) == 2 {
		out.pre = teile[1]
	}
	return out, nil
}
