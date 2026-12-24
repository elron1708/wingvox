// Package updatecheck prueft einmalig die neueste GitHub-Veroeffentlichung.
package updatecheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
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
	} else if hc.Timeout <= 0 {
		kopie := *hc
		kopie.Timeout = 5 * time.Second
		hc = &kopie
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
	req.Header.Set("User-Agent", "Wingvox/"+ohneV(strings.TrimSpace(aktuell)))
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
	htmlURL := strings.TrimSpace(a.HTMLURL)
	if !istWebAdresse(htmlURL) {
		htmlURL = ReleaseSeite
	}
	neuer, err := VersionGroesser(version, aktuell)
	if err != nil {
		return Release{}, err
	}
	release := Release{Version: version, HTMLURL: htmlURL, NeuerAls: neuer}
	for _, asset := range a.Assets {
		switch strings.ToLower(strings.TrimSpace(asset.Name)) {
		case "wingvox.exe":
			if u := strings.TrimSpace(asset.BrowserDownloadURL); istWebAdresse(u) {
				release.ExeURL = u
			}
		case "pruefsumme.txt":
			if u := strings.TrimSpace(asset.BrowserDownloadURL); istWebAdresse(u) {
				release.PruefsummeURL = u
			}
		}
	}
	return release, nil
}

func ohneV(tag string) string {
	tag = strings.TrimSpace(tag)
	if strings.HasPrefix(tag, "v") || strings.HasPrefix(tag, "V") {
		return tag[1:]
	}
	return tag
}

func istWebAdresse(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil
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
	// eine Vorabversion (z. B. 1.2.0 > 1.2.0-beta). Zwei Vorabversionen werden
	// nach Semver verglichen (beta > alpha, beta.10 > beta.2).
	if k.pre == a.pre {
		return false, nil
	}
	if k.pre == "" {
		return true, nil
	}
	if a.pre == "" {
		return false, nil
	}
	return vergleicheVorab(k.pre, a.pre) > 0, nil
}

func vergleicheVorab(a, b string) int {
	ta := strings.Split(a, ".")
	tb := strings.Split(b, ".")
	for i := 0; i < len(ta) || i < len(tb); i++ {
		if i >= len(ta) {
			return -1
		}
		if i >= len(tb) {
			return 1
		}
		if ta[i] == tb[i] {
			continue
		}
		na, ea := strconv.Atoi(ta[i])
		nb, eb := strconv.Atoi(tb[i])
		if !nurZiffern(ta[i]) {
			ea = strconv.ErrSyntax
		}
		if !nurZiffern(tb[i]) {
			eb = strconv.ErrSyntax
		}
		switch {
		case ea == nil && eb == nil:
			if na < nb {
				return -1
			}
			return 1
		case ea == nil:
			return -1 // numerische Kennungen haben Vorrang vor Text
		case eb == nil:
			return 1
		default:
			if ta[i] < tb[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

type version struct {
	parts [3]int
	pre   string
}

func nurZiffern(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func zerlege(tag string) (version, error) {
	var out version
	s := ohneV(strings.TrimSpace(tag))
	if s == "" {
		return out, errors.New("leere Versionsangabe")
	}
	if i := strings.IndexByte(s, '+'); i >= 0 {
		if i == len(s)-1 || i == 0 {
			return out, fmt.Errorf("ungueltige Versionsangabe %q", tag)
		}
		s = s[:i]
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
		if teile[1] == "" || strings.HasPrefix(teile[1], "-") {
			return version{}, fmt.Errorf("ungueltige Versionsangabe %q", tag)
		}
		for _, id := range strings.Split(teile[1], ".") {
			if id == "" || strings.HasPrefix(id, "-") {
				return version{}, fmt.Errorf("ungueltige Versionsangabe %q", tag)
			}
			for _, r := range id {
				if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '-') {
					return version{}, fmt.Errorf("ungueltige Versionsangabe %q", tag)
				}
			}
		}
		out.pre = teile[1]
	}
	return out, nil
}
