package lokal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"galaxyspar/internal/startuplog"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Ollama und die Modelle liegen im Ordner von Wingvox:
//
//	KI/Ollama   das Programm
//	KI/Modelle  die Modelle
//
// Frueher lagen sie in der gemeinsamen Ablage von Ollama im Benutzerordner. Was
// dort schon geladen ist, wird uebernommen statt neu heruntergeladen. Die alten
// Dateien bleiben liegen, denn auch andere Programme koennen sie benutzen.

var (
	ablageMu sync.RWMutex
	ablage   string // leer: alte Ablage im Benutzerordner
)

// SetzeAblage legt den Ordner von Wingvox als Ablage fest. Der Fehler sagt,
// warum das nicht geht; dann gilt weiter die alte Ablage.
func SetzeAblage(wingvoxOrdner string) error {
	if wolke := inDerWolke(wingvoxOrdner); wolke != "" {
		return fmt.Errorf("der Ordner wird von OneDrive hochgeladen (%s)", wolke)
	}
	ordner := filepath.Join(wingvoxOrdner, "KI")
	if err := os.MkdirAll(ordner, 0o755); err != nil {
		return err
	}
	probe, err := os.CreateTemp(ordner, "schreibtest-*")
	if err != nil {
		return err
	}
	_ = probe.Close()
	_ = os.Remove(probe.Name())
	ablageMu.Lock()
	ablage = ordner
	ablageMu.Unlock()
	return nil
}

func inDerWolke(ordner string) string {
	for _, name := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
		if w := strings.TrimSpace(os.Getenv(name)); w != "" {
			rel, err := filepath.Rel(w, ordner)
			if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return w
			}
		}
	}
	return ""
}

func eigenerOrdner(name string) string {
	ablageMu.RLock()
	defer ablageMu.RUnlock()
	if ablage == "" {
		return ""
	}
	return filepath.Join(ablage, name)
}

func eigeneModelle() string   { return eigenerOrdner("Modelle") }
func eigenesProgramm() string { return eigenerOrdner("Ollama") }

func ollamaDatei(ordner string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(ordner, "ollama.exe")
	}
	return filepath.Join(ordner, "ollama")
}

func istDatei(pfad string) bool {
	st, err := os.Stat(pfad)
	return err == nil && !st.IsDir()
}

// alteModelle ist die gemeinsame Ablage von Ollama.
func alteModelle() string {
	if ordner := strings.TrimSpace(os.Getenv("OLLAMA_MODELS")); ordner != "" {
		return ordner
	}
	zuhause, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(zuhause, ".ollama", "models")
}

// alteProgramme sind die Ordner, in denen Ollama unter Windows sonst liegt.
func alteProgramme() (ordner []string) {
	if la := os.Getenv("LOCALAPPDATA"); la != "" {
		ordner = append(ordner, filepath.Join(la, "Programs", "Ollama"))
	}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		ordner = append(ordner, filepath.Join(pf, "Ollama"))
	}
	return ordner
}

// manifestOrdner sind die Verzeichnisse der Modelle: neuere Fassungen von
// Ollama schreiben in das erste, aeltere in das zweite.
var manifestOrdner = []string{
	filepath.Join("manifests-v2", "ollama.com", "library"),
	filepath.Join("manifests", "registry.ollama.ai", "library"),
}

// findeManifest liefert den Pfad innerhalb der Ablage, leer wenn das Modell fehlt.
func findeManifest(ablage, modell string) string {
	name, variante, ok := strings.Cut(modell, ":")
	if !ok {
		variante = "latest"
	}
	for _, o := range manifestOrdner {
		if rel := filepath.Join(o, name, variante); ablage != "" && istDatei(filepath.Join(ablage, rel)) {
			return rel
		}
	}
	return ""
}

// uebernimmModell holt ein Modell aus der alten Ablage. Das Verzeichnis des
// Modells (Manifest) kommt zuletzt: Erst damit gilt es fuer Ollama als da.
func uebernimmModell(ctx context.Context, alt, neu, modell string, fortschritt func(Fortschritt)) error {
	verzeichnis := findeManifest(alt, modell)
	roh, err := os.ReadFile(filepath.Join(alt, verzeichnis))
	if err != nil {
		return err
	}
	type teil struct {
		Digest string `json:"digest"`
		Size   int64  `json:"size"`
	}
	var manifest struct {
		Config teil   `json:"config"`
		Layers []teil `json:"layers"`
	}
	if err := json.Unmarshal(roh, &manifest); err != nil {
		return err
	}
	teile := append(manifest.Layers, manifest.Config)
	var gesamt, fertig int64
	for _, t := range teile {
		gesamt += t.Size
	}
	melde := func(n int64) {
		fertig += n
		if fortschritt != nil && gesamt > 0 {
			p := min(100, float64(fertig)/float64(gesamt)*100)
			fortschritt(Fortschritt{Phase: "uebernehmen", Modell: modell, Prozent: p,
				Text: fmt.Sprintf("Kopiere das schon geladene Modell in den Wingvox-Ordner: %.0f %%", p)})
		}
	}
	for _, t := range teile {
		name := strings.Replace(t.Digest, ":", "-", 1)
		if name == "" || name != filepath.Base(name) {
			return fmt.Errorf("unbrauchbarer Eintrag im Modell %s", modell)
		}
		ziel := filepath.Join(neu, "blobs", name)
		if st, err := os.Stat(ziel); err == nil && st.Size() == t.Size {
			melde(t.Size)
			continue
		}
		quelle := filepath.Join(alt, "blobs", name)
		if st, err := os.Stat(quelle); err != nil {
			return err
		} else if st.Size() != t.Size {
			return fmt.Errorf("das Modell %s ist unvollständig", modell)
		}
		if err := uebernimmDatei(ctx, quelle, ziel, melde); err != nil {
			return err
		}
	}
	// Ollama raeumt beim Start Dateien ohne Manifest weg. Falls das gerade jetzt
	// passiert ist, lieber noch einmal als ein kaputtes Modell.
	for _, t := range teile {
		if !istDatei(filepath.Join(neu, "blobs", strings.Replace(t.Digest, ":", "-", 1))) {
			return fmt.Errorf("beim Kopieren von %s ist eine Datei verschwunden", modell)
		}
	}
	pfad := filepath.Join(neu, verzeichnis)
	if err := os.MkdirAll(filepath.Dir(pfad), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(pfad+".teil", roh, 0o644); err != nil {
		return err
	}
	return os.Rename(pfad+".teil", pfad)
}

// uebernimmDatei verknuepft die Datei, wenn beide Ordner auf demselben Laufwerk
// liegen. Das geht sofort und braucht keinen Platz. Sonst wird kopiert.
func uebernimmDatei(ctx context.Context, quelle, ziel string, melde func(int64)) error {
	if err := os.MkdirAll(filepath.Dir(ziel), 0o755); err != nil {
		return err
	}
	st, err := os.Stat(quelle)
	if err != nil {
		return err
	}
	_ = os.Remove(ziel)
	if os.Link(quelle, ziel) == nil {
		melde(st.Size())
		return nil
	}
	ein, err := os.Open(quelle)
	if err != nil {
		return err
	}
	defer ein.Close()
	aus, err := os.OpenFile(ziel+".teil", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, st.Mode().Perm()|0o600)
	if err != nil {
		return err
	}
	puffer := make([]byte, 4<<20)
	for err == nil {
		if err = ctx.Err(); err != nil {
			break
		}
		var n int
		n, err = ein.Read(puffer)
		if n > 0 {
			if _, w := aus.Write(puffer[:n]); w != nil {
				err = w
				break
			}
			melde(int64(n))
		}
	}
	if errors.Is(err, io.EOF) {
		err = nil
	}
	if zu := aus.Close(); err == nil {
		err = zu
	}
	if err == nil {
		err = os.Rename(ziel+".teil", ziel)
	}
	if err != nil {
		_ = os.Remove(ziel + ".teil")
	}
	return err
}

// uebernimmProgramm holt ein schon installiertes Ollama in den eigenen Ordner.
func uebernimmProgramm(ctx context.Context, alt, neu string) error {
	teil := neu + ".teil"
	_ = os.RemoveAll(teil)
	err := filepath.WalkDir(alt, func(pfad string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(alt, pfad)
		if err != nil {
			return err
		}
		return uebernimmDatei(ctx, pfad, filepath.Join(teil, rel), func(int64) {})
	})
	if err == nil {
		err = fertigStellen(teil, neu)
	}
	if err != nil {
		_ = os.RemoveAll(teil)
	}
	return err
}

// fertigStellen gibt dem vollstaendigen Ordner seinen Namen. Virenscanner halten
// frische Programme kurz fest, darum mehrere Versuche.
func fertigStellen(teil, ziel string) (err error) {
	for n := 0; n < 10; n++ {
		_ = os.RemoveAll(ziel)
		if err = os.Rename(teil, ziel); err == nil {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return err
}

type umzug struct {
	fertig chan struct{}
	err    error
}

var (
	umzugMu sync.Mutex
	umzuege = map[string]*umzug{}
	eins    sync.Mutex // immer nur ein Umzug auf einmal
)

// Uebernimm sorgt dafuer, dass Ollama und das Modell im Wingvox-Ordner liegen,
// falls beides schon anderswo auf dem PC ist. Der Umzug laeuft auch dann zu
// Ende, wenn der Aufrufer nicht mehr wartet: Sonst finge er jedes Mal neu an.
func Uebernimm(ctx context.Context, modell string, fortschritt func(Fortschritt)) error {
	neu, alt := eigeneModelle(), alteModelle()
	if neu == "" {
		return nil
	}
	if modell = strings.TrimSpace(modell); modell == "" {
		modell = altesModell(neu, alt)
	}
	holeModell := modell != "" && alt != "" && filepath.Clean(alt) != filepath.Clean(neu) &&
		findeManifest(neu, modell) == "" && findeManifest(alt, modell) != ""
	programm := ""
	if !istDatei(ollamaDatei(eigenesProgramm())) {
		for _, o := range alteProgramme() {
			if istDatei(ollamaDatei(o)) {
				programm = o
				break
			}
		}
	}
	if !holeModell && programm == "" {
		return nil
	}
	umzugMu.Lock()
	u := umzuege[modell]
	if u == nil {
		u = &umzug{fertig: make(chan struct{})}
		umzuege[modell] = u
		go func() {
			defer startuplog.Recover("lokal-umzug", false)
			defer func() {
				umzugMu.Lock()
				delete(umzuege, modell)
				umzugMu.Unlock()
				close(u.fertig)
			}()
			eins.Lock()
			defer eins.Unlock()
			if programm != "" && !istDatei(ollamaDatei(eigenesProgramm())) {
				if err := uebernimmProgramm(context.Background(), programm, eigenesProgramm()); err != nil {
					// Kein Beinbruch: Das alte Programm wird weiter gefunden.
					startuplog.Errorf("Ollama nicht in den Wingvox-Ordner uebernommen: %v", err)
				}
			}
			if holeModell {
				u.err = uebernimmModell(context.Background(), alt, neu, modell, fortschritt)
			}
			startuplog.Log("Umzug in den Wingvox-Ordner: Modell %q, Fehler %v", modell, u.err)
		}()
	}
	umzugMu.Unlock()
	select {
	case <-u.fertig:
		return u.err
	case <-gueltigerKontext(ctx).Done():
		return ctx.Err()
	}
}

// altesModell waehlt fuer die Reserve ein Modell aus der alten Ablage, wenn in
// der neuen noch keines liegt.
func altesModell(neu, alt string) string {
	if len(modelleIn(neu)) > 0 || alt == "" {
		return ""
	}
	da := modelleIn(alt)
	if id := StandardModell().ID; ModellVorhanden(da, id) {
		return id
	}
	for _, m := range Katalog {
		if ModellVorhanden(da, m.ID) {
			return m.ID
		}
	}
	return ""
}

// StarteMit startet Ollama so, dass das Modell da ist, wenn es irgendwo auf dem
// PC liegt. Klappt der Umzug nicht, zum Beispiel weil das Laufwerk voll ist,
// laeuft Ollama weiter mit der alten Ablage.
func (i *Instanz) StarteMit(ctx context.Context, modell string, fortschritt func(Fortschritt)) error {
	if err := Uebernimm(ctx, modell, fortschritt); err != nil {
		if ctx.Err() != nil {
			return fehlerf("Das Modell wird gerade in den Wingvox-Ordner kopiert.", "Warte ein paar Minuten und versuche es dann noch einmal.")
		}
		i.mu.Lock()
		if !i.alteAblage {
			i.alteAblage = true
			if i.gestartet && i.eigene {
				beendeMitWarten(i.prozess, i.warteDone, 3*time.Second)
				i.prozess, i.warteDone, i.eigene, i.gestartet = nil, nil, false, false
			}
		}
		i.mu.Unlock()
	}
	_, _, err := i.StartetOderPrueft(ctx)
	return err
}
