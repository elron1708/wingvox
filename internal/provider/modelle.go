package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Dienste nehmen Modelle ohne Vorwarnung aus dem Programm. Wingvox fragt darum,
// was es gerade gibt, und laesst Abgeschaltetes aus Liste und Automatik weg.
// Nur Dienste, deren Liste dieselben Namen benutzt wie die Anfragen.
var mitModellListe = []string{OpenRouterBezahlt, "cerebras", "huggingface", literouter, ChatGPT}

const modelleFrisch = time.Hour

type modellListe struct {
	namen []string
	am    time.Time
}

var (
	listenMu    sync.RWMutex
	listen      = map[string]modellListe{}
	listenStand int
)

// ModellStand aendert sich, sobald sich eine Modellliste aendert.
func ModellStand() int {
	listenMu.RLock()
	defer listenMu.RUnlock()
	return listenStand
}

func modelleVon(id string) []string {
	listenMu.RLock()
	defer listenMu.RUnlock()
	return listen[strings.ToLower(id)].namen
}

// AktualisiereModelle holt hoechstens stuendlich die Modelle eines Dienstes.
// Klappt das nicht, bleibt es bei der bekannten Liste.
func AktualisiereModelle(ctx context.Context, hc *http.Client, id, key string) {
	p, ok := presetRoh(id)
	if !ok || !slices.Contains(mitModellListe, p.ID) {
		return
	}
	listenMu.RLock()
	frisch := time.Since(listen[p.ID].am) < modelleFrisch
	listenMu.RUnlock()
	if frisch {
		return
	}
	var namen []string
	if p.ID == ChatGPT { // welche es gibt, haengt am Abo
		namen, _ = chatGPT.modelle(ctx, hc)
		namen = sparsamZuerst(namen)
	} else {
		namen = holeModelle(ctx, hc, p.BasisURL, key)
	}
	// Kommt keines unserer Modelle vor, stimmt eher die Antwort nicht.
	if len(namen) == 0 || p.ID != ChatGPT && !slices.ContainsFunc(p.modelle(), func(m string) bool { return enthaelt(namen, m) }) {
		return
	}
	listenMu.Lock()
	defer listenMu.Unlock()
	if !slices.Equal(listen[p.ID].namen, namen) {
		listenStand++
	}
	listen[p.ID] = modellListe{namen, time.Now()}
}

func holeModelle(ctx context.Context, hc *http.Client, basis, key string) []string {
	ctx, ab := context.WithTimeout(ctx, 6*time.Second)
	defer ab()
	kopf := map[string]string{"Accept": "application/json"}
	if key = strings.TrimSpace(key); key != "" {
		kopf["Authorization"] = "Bearer " + key
	}
	status, _, body, err := doJSON(ctx, hc, http.MethodGet, strings.TrimRight(basis, "/")+"/models", kopf, nil, "")
	if err != nil || status != http.StatusOK {
		return nil
	}
	var liste struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &liste) != nil {
		return nil
	}
	var namen []string
	for _, m := range liste.Data {
		if m.ID != "" {
			namen = append(namen, m.ID)
		}
	}
	slices.Sort(namen)
	return namen
}

func enthaelt(namen []string, modell string) bool {
	return slices.ContainsFunc(namen, func(n string) bool { return strings.EqualFold(n, modell) })
}

func (p Profil) modelle() []string {
	var out []string
	for _, m := range append([]string{p.StandardModell}, p.Alternativen...) {
		if m != "" {
			out = append(out, m)
		}
	}
	return out
}

// nurAktuelle laesst abgeschaltete Modelle weg. Faellt das Standardmodell weg,
// rueckt das naechste nach.
func (p Profil) nurAktuelle(namen []string) Profil {
	if len(namen) == 0 {
		return p
	}
	if p.ID == ChatGPT {
		p.StandardModell, p.Alternativen = namen[0], slices.Clone(namen[1:])
		return p
	}
	da := slices.DeleteFunc(p.modelle(), func(m string) bool { return !enthaelt(namen, m) })
	if len(da) > 0 {
		p.StandardModell, p.Alternativen = da[0], da[1:]
	}
	return p
}

// ModellAbgeschaltet meldet, ob der Dienst ein gewaehltes Modell sicher nicht mehr
// anbietet. Ohne bekannte Liste ist die Antwort nein.
func ModellAbgeschaltet(id, modell string) bool {
	namen := modelleVon(id)
	if id == literouter { // ohne ":free" ist es dort ein anderes, bezahltes Modell
		return modell != "" && len(namen) > 0 && !enthaelt(namen, modell)
	}
	modell, _, _ = strings.Cut(strings.TrimSpace(modell), ":") // Zusaetze wie ":nitro"
	if modell == "" || len(namen) == 0 {
		return false
	}
	return !slices.ContainsFunc(namen, func(n string) bool {
		n, _, _ = strings.Cut(n, ":")
		return strings.EqualFold(n, modell)
	})
}
