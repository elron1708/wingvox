//go:build windows

package main

import (
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"galaxyspar/internal/startuplog"
	"galaxyspar/internal/webui"

	"github.com/lxn/walk"
	"github.com/lxn/win"
	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

// Die Oberflaeche ist ein eigenes Fenster von Wingvox.exe. Gezeichnet wird sie
// von WebView2, der Anzeige-Komponente von Windows. Die braucht mit Abstand den
// meisten Arbeitsspeicher und laeuft darum nur, solange das Fenster zu sehen ist.

const (
	webFensterKlasse = "WingvoxFenster"

	// Microsofts eigener Lader fuer die Komponente ("Evergreen Bootstrapper").
	webView2Seite  = "https://go.microsoft.com/fwlink/p/?LinkId=2124703"
	neustartMerker = "WINGVOX_NEUSTART"

	groesseMinimiert = 1    // SIZE_MINIMIZED
	arbeitsflaeche   = 0x30 // SPI_GETWORKAREA

	entladenNach = 20 * time.Second // so lange muss das Fenster verdeckt oder im Hintergrund sein
)

// webFensterOffen ist das eine Fenster; nur im GUI-Thread benutzt.
var webFensterOffen *webFenster

var webKlasseEinmal sync.Once

func webFensterProzedur(hwnd win.HWND, msg uint32, wp, lp uintptr) uintptr {
	if w := webFensterOffen; w != nil && w.hwnd == hwnd {
		switch msg {
		case win.WM_CLOSE:
			w.fensterGeschlossen()
			return 0
		case win.WM_SIZE:
			if w.chrom != nil && wp != groesseMinimiert {
				w.chrom.Resize()
			}
		case win.WM_MOVE:
			if w.chrom != nil {
				weich(w.chrom.NotifyParentWindowPositionChanged())
			}
		case win.WM_ACTIVATE:
			if wp&0xffff != 0 && w.entladen.Load() {
				w.a.ui(w.ladeAnzeige)
			}
		case win.WM_SETFOCUS:
			if w.chrom != nil && w.chrom.GetController() != nil {
				w.chrom.Focus()
			}
			return 0
		case win.WM_GETMINMAXINFO:
			m := *(**win.MINMAXINFO)(unsafe.Pointer(&lp))
			f := bildschirmFaktor()
			m.PtMinTrackSize = win.POINT{X: int32(900 * f), Y: int32(620 * f)}
			return 0
		case win.WM_DPICHANGED:
			r := *(**win.RECT)(unsafe.Pointer(&lp))
			win.SetWindowPos(hwnd, 0, r.Left, r.Top, r.Right-r.Left, r.Bottom-r.Top, win.SWP_NOZORDER|win.SWP_NOACTIVATE)
			return 0
		}
	}
	return win.DefWindowProc(hwnd, msg, wp, lp)
}

func bildschirmFaktor() float64 {
	dc := win.GetDC(0)
	defer win.ReleaseDC(0, dc)
	return float64(win.GetDeviceCaps(dc, win.LOGPIXELSX)) / 96
}

// webAnzeigeVorhanden prueft, ob Windows die Anzeige-Komponente mitbringt.
func webAnzeigeVorhanden() bool {
	v, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	startuplog.Log("GUI: WebView2-Version=%q (Fehler: %v)", v, err)
	return err == nil && v != ""
}

// starteWebOberflaeche oeffnet das Fenster. Nur im GUI-Thread aufrufen.
func (a *app) starteWebOberflaeche() error {
	w := &webFenster{a: a}
	srv, err := webui.Neu(w)
	if err != nil {
		return err
	}
	srv.Rueckruf = w.anmeldungZurueck
	w.srv = srv
	if err := w.erzeuge(); err != nil {
		srv.Stop()
		return err
	}
	a.web = w
	startuplog.SafeGo("Anzeige-Sparen", w.spare)
	startuplog.SafeGo("Gefuehrter-Start", func() { w.fuehre(); w.wacheSpiel() })
	return nil
}

// Symbole haben Nummern statt Namen. lxn/win reicht sie als Zeiger weiter, und
// daran bricht Go ab, wenn es im selben Moment seinen Speicher aufraeumt.
var (
	ladeBild   = windows.NewLazySystemDLL("user32.dll").NewProc("LoadImageW")
	ladeZeiger = windows.NewLazySystemDLL("user32.dll").NewProc("LoadCursorW")
)

func (w *webFenster) erzeuge() error {
	inst := win.GetModuleHandle(nil)
	klasse, err := syscall.UTF16PtrFromString(webFensterKlasse)
	if err != nil {
		return err
	}
	titel, err := syscall.UTF16PtrFromString(fensterTitel())
	if err != nil {
		return err
	}
	symbol := func(px int32) win.HICON {
		h, _, _ := ladeBild.Call(uintptr(inst), 2, win.IMAGE_ICON, uintptr(px), uintptr(px), win.LR_SHARED)
		return win.HICON(h)
	}
	webKlasseEinmal.Do(func() {
		pfeil, _, _ := ladeZeiger.Call(0, win.IDC_ARROW)
		k := win.WNDCLASSEX{
			LpfnWndProc: syscall.NewCallback(webFensterProzedur), HInstance: inst, LpszClassName: klasse,
			HCursor: win.HCURSOR(pfeil),
			HIcon:   symbol(win.GetSystemMetrics(win.SM_CXICON)), HIconSm: symbol(win.GetSystemMetrics(win.SM_CXSMICON)),
			HbrBackground: win.CreateBrushIndirect(&win.LOGBRUSH{LbStyle: win.BS_SOLID, LbColor: win.RGB(0x0B, 0x1A, 0x40)}),
		}
		k.CbSize = uint32(unsafe.Sizeof(k))
		win.RegisterClassEx(&k)
	})
	var platz win.RECT
	win.SystemParametersInfo(arbeitsflaeche, 0, unsafe.Pointer(&platz), 0)
	f := bildschirmFaktor()
	breite := min(int32(1200*f), platz.Right-platz.Left)
	hoehe := min(int32(840*f), platz.Bottom-platz.Top)
	w.hwnd = win.CreateWindowEx(0, klasse, titel, win.WS_OVERLAPPEDWINDOW|win.WS_CLIPCHILDREN,
		platz.Left+(platz.Right-platz.Left-breite)/2, platz.Top+(platz.Bottom-platz.Top-hoehe)/2, breite, hoehe, 0, 0, inst, nil)
	if w.hwnd == 0 {
		return errors.New("Fenster konnte nicht angelegt werden")
	}
	webFensterOffen = w
	dunkleTitelleiste(w.hwnd)
	win.ShowWindow(w.hwnd, win.SW_SHOW)
	win.UpdateWindow(w.hwnd)
	w.sichtbar.Store(true)
	w.ladeAnzeige()
	return nil
}

// ladeAnzeige startet WebView2 im Fenster, falls es nicht schon laeuft. Nur im
// GUI-Thread aufrufen.
func (w *webFenster) ladeAnzeige() {
	if w.chrom != nil || w.laedt || w.a.closing {
		return
	}
	w.laedt = true // Embed laesst nebenher Fensternachrichten zu
	defer func() { w.laedt = false }()
	basis, err := os.UserCacheDir()
	if err != nil {
		basis = os.TempDir()
	}
	c := edge.NewChromium()
	c.DataPath = filepath.Join(basis, "WingVox", "fenster")
	c.AdditionalBrowserArgs = []string{"--disable-gpu"} // der Grafikspeicher gehoert dem Spiel
	c.SetErrorCallback(w.a.anzeigeAusgefallen)
	// Tasten eines Browsers (Neu laden, Suchen, Drucken, Zurueck) gibt es hier nicht.
	c.AcceleratorKeyCallback = func(taste uint) bool {
		strg := win.GetKeyState(win.VK_CONTROL) < 0
		alt := win.GetKeyState(win.VK_MENU) < 0
		switch {
		case taste == win.VK_F5, taste == win.VK_F3, taste == win.VK_F7, taste == win.VK_F12:
			return true
		case alt && (taste == win.VK_LEFT || taste == win.VK_RIGHT):
			return true
		}
		return strg && strings.ContainsRune("FGPRSUOJH", rune(taste))
	}
	c.ProcessFailedCallback = func(*edge.ICoreWebView2, *edge.ICoreWebView2ProcessFailedEventArgs) {
		startuplog.Log("GUI: Anzeige abgestuerzt, lade die Seite neu")
		w.ladeNeu()
	}
	// Embed wartet auf die Komponente. Bleibt sie haengen, hilft nur ein Neustart.
	fertig := time.AfterFunc(40*time.Second, func() { w.a.anzeigeAusgefallen(errors.New("WebView2 antwortet nicht")) })
	c.Embed(uintptr(w.hwnd))
	fertig.Stop()
	w.chrom = c
	w.entladen.Store(false)
	if s, err := c.GetSettings(); err == nil {
		weich(s.PutAreDefaultContextMenusEnabled(false))
		weich(s.PutAreDevToolsEnabled(false))
		weich(s.PutIsStatusBarEnabled(false))
		weich(s.PutIsZoomControlEnabled(false))
	}
	weich(c.PutIsPasswordAutosaveEnabled(false))
	weich(c.PutIsGeneralAutofillEnabled(false))
	c.SetBackgroundColour(0x0B, 0x1A, 0x40, 255)
	c.Resize()
	c.Navigate(w.adresse())
	if win.GetForegroundWindow() == w.hwnd {
		c.Focus()
	}
	startuplog.SafeGo("Oberflaeche-Wache", w.wache)
}

// sparsam bittet WebView2, Speicher abzugeben, solange die Seite nur im
// Hintergrund zu sehen ist. Nur im GUI-Thread aufrufen.
func (w *webFenster) sparsam(an bool) {
	if w.chrom == nil {
		return
	}
	seite, err := w.chrom.GetController().GetCoreWebView2()
	if err != nil {
		return
	}
	defer seite.Release()
	var seite19 unsafe.Pointer // ICoreWebView2_19, fehlt in aelteren Fassungen
	comAufruf(unsafe.Pointer(seite), comQueryInterface,
		uintptr(unsafe.Pointer(edge.NewGUID("{6921f954-79b0-437f-a997-c85811897c68}"))), uintptr(unsafe.Pointer(&seite19)))
	if seite19 == nil {
		return
	}
	defer comAufruf(seite19, comRelease)
	var stufe uintptr // NORMAL
	if an {
		stufe = 1 // LOW
	}
	comAufruf(seite19, comMemoryUsageTargetLevel, stufe)
}

// adresse oeffnet die Seite dort, wo sie zuletzt stand.
func (w *webFenster) adresse() string { return w.srv.Adresse() + "&seite=" + url.QueryEscape(w.seite) }

// entladeAnzeige beendet WebView2 samt allen seinen Prozessen. Das Fenster
// bleibt in seiner Farbe stehen. Nur im GUI-Thread aufrufen.
func (w *webFenster) entladeAnzeige() {
	c := w.chrom
	if c == nil || w.laedt {
		return
	}
	w.chrom = nil
	w.entladen.Store(true)
	w.srv.Geschlossen()
	c.ShuttingDown()
	steuerung := c.GetController()
	seite, err := steuerung.GetCoreWebView2()
	comAufruf(unsafe.Pointer(steuerung), comClose)
	// Erst wenn auch die Verweise weg sind, beendet sich der Grundprozess. Einen
	// auf die Seite hat die Zeile oben geholt, zwei haelt go-webview2.
	if err == nil {
		for range 3 {
			seite.Release()
		}
	}
	steuerung.Release()
	comAufruf(unsafe.Pointer(c.Environment()), comRelease)
	// Windows gibt die Go-Objekte hinter den Ereignissen erst spaeter frei. Sie
	// sind winzig und bleiben darum einfach stehen.
	w.alte = append(w.alte, c)
	startuplog.Log("GUI: Anzeige entladen")
	startuplog.SafeGo("Speicher-Freigabe", debug.FreeOSMemory)
}

// Plaetze in den Methodentabellen, nachgesehen in WebView2.h.
const (
	comQueryInterface         = 0
	comRelease                = 2
	comClose                  = 24  // ICoreWebView2Controller
	comMemoryUsageTargetLevel = 120 // ICoreWebView2_19, schreibend
)

// comAufruf ruft die Methode nr eines COM-Objekts, fuer die es in go-webview2
// keine Funktion gibt.
func comAufruf(objekt unsafe.Pointer, nr uintptr, args ...uintptr) uintptr {
	tabelle := *(*unsafe.Pointer)(objekt)
	methode := *(*uintptr)(unsafe.Add(tabelle, nr*unsafe.Sizeof(nr)))
	r, _, _ := syscall.SyscallN(methode, append([]uintptr{uintptr(objekt)}, args...)...)
	return r
}

// spare entlaedt die Anzeige, wenn das Fenster eine Weile nicht zu sehen ist,
// und laedt sie wieder, sobald es zum Vorschein kommt. Ist es zu sehen, aber
// ein anderes in Benutzung, arbeitet sie sparsam.
func (w *webFenster) spare() {
	var seit time.Time   // seit wann das Fenster nicht zu sehen ist
	hinten := time.Now() // wann es zuletzt vorn war
	gespart := false
	for ; !w.a.beendet.Load(); time.Sleep(500 * time.Millisecond) {
		if w.zuSehen() {
			seit = time.Time{}
			if w.entladen.Load() {
				gespart = false // eine frische Anzeige beginnt im Normalbetrieb
				w.a.ui(w.ladeAnzeige)
				continue
			}
			if win.GetForegroundWindow() == w.hwnd {
				hinten = time.Now()
			}
			if spare := time.Since(hinten) > entladenNach; spare != gespart && w.srv.JeOffen() {
				gespart = spare
				w.a.ui(func() { w.sparsam(spare) })
			}
			continue
		}
		if seit.IsZero() {
			seit = time.Now()
		}
		if time.Since(seit) > entladenNach && !w.entladen.Load() && !w.brauchtSeite(seit) {
			w.a.ui(func() {
				if !w.zuSehen() {
					w.entladeAnzeige()
				}
			})
		}
	}
}

// brauchtSeite: Eine angefangene Eingabe, eine laufende Anmeldung oder ein
// Ergebnis, das noch niemand gesehen hat, darf nicht verloren gehen.
func (w *webFenster) brauchtSeite(verdecktSeit time.Time) bool {
	w.mu.Lock()
	wartet := w.warte != ""
	w.mu.Unlock()
	return wartet || w.ungesichert.Load() || !w.srv.JeOffen() || w.srv.AktionSeit(verdecktSeit)
}

func (w *webFenster) zuSehen() bool {
	return w.sichtbar.Load() && !win.IsIconic(w.hwnd) && !verdeckt(w.hwnd)
}

var dwmAttribut = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmGetWindowAttribute")

// verdeckt meldet, ob ein anderes Fenster, zum Beispiel das Spiel, ganz davor liegt.
func verdeckt(hwnd win.HWND) bool {
	var wir win.RECT
	if !win.GetWindowRect(hwnd, &wir) {
		return false
	}
	if win.IsZoomed(hwnd) { // maximiert ragt der Rand ueber den Bildschirm hinaus
		mi := win.MONITORINFO{CbSize: uint32(unsafe.Sizeof(win.MONITORINFO{}))}
		if win.GetMonitorInfo(win.MonitorFromWindow(hwnd, win.MONITOR_DEFAULTTONEAREST), &mi) {
			wir = mi.RcWork
		}
	}
	for h := win.GetWindow(hwnd, win.GW_HWNDPREV); h != 0; h = win.GetWindow(h, win.GW_HWNDPREV) {
		if !win.IsWindowVisible(h) || win.IsIconic(h) {
			continue
		}
		// Durchsichtige Fenster wie Overlays verdecken nichts.
		if win.GetWindowLong(h, win.GWL_EXSTYLE)&(win.WS_EX_LAYERED|win.WS_EX_TRANSPARENT) != 0 {
			continue
		}
		var r win.RECT
		if !win.GetWindowRect(h, &r) || r.Left > wir.Left || r.Top > wir.Top || r.Right < wir.Right || r.Bottom < wir.Bottom {
			continue
		}
		var getarnt uint32 // DWMWA_CLOAKED: Windows haelt das Fenster selbst versteckt
		_, _, _ = dwmAttribut.Call(uintptr(h), 14, uintptr(unsafe.Pointer(&getarnt)), 4)
		if getarnt == 0 {
			return true
		}
	}
	return false
}

// dunkleTitelleiste faerbt die Titelleiste passend; aeltere Windows ignorieren das.
func dunkleTitelleiste(hwnd win.HWND) {
	p := syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	if p.Find() != nil {
		return
	}
	for _, x := range [][2]uint32{{20, 1}, {35, 0x331408}} { // dunkler Modus, Farbe #081433
		wert := x[1]
		_, _, _ = p.Call(uintptr(hwnd), uintptr(x[0]), uintptr(unsafe.Pointer(&wert)), 4)
	}
}

// zeigeAnzeigeFehlt erklaert, was fehlt, und holt es auf Wunsch bei Microsoft.
func (a *app) zeigeAnzeigeFehlt() {
	startuplog.Errorf("GUI: WebView2 fehlt, Wingvox kann kein Fenster zeigen")
	text := a.t("Wingvox braucht zum Anzeigen die kostenlose Windows-Komponente „WebView2 Runtime“ von Microsoft. Auf diesem PC fehlt sie.\n\nJetzt bei Microsoft herunterladen? Öffne danach die geladene Datei und starte Wingvox neu.")
	if walk.MsgBox(nil, AppName, text, walk.MsgBoxIconWarning|walk.MsgBoxYesNo|walk.MsgBoxSetForeground) == walk.DlgCmdYes {
		oeffneLink(webView2Seite)
	}
}

// anzeigeAusgefallen startet Wingvox einmal neu, wenn WebView2 ausfaellt oder
// haengen bleibt. Hilft das nicht, sagt ein Dialog, was zu tun ist.
func (a *app) anzeigeAusgefallen(err error) {
	startuplog.Errorf("GUI: Oberflaeche ausgefallen: %v", err)
	if exe, e := os.Executable(); e == nil && os.Getenv(neustartMerker) == "" {
		cmd := exec.Command(exe, os.Args[1:]...)
		cmd.Env = append(os.Environ(), neustartMerker+"=1")
		if e := cmd.Start(); e == nil {
			os.Exit(1)
		}
	}
	startuplog.FehlerDialog(a.t("Das Fenster von Wingvox konnte nicht geöffnet werden. Starte den PC neu und versuche es noch einmal."), err)
	os.Exit(1)
}

// wache prueft, ob die Seite nach dem Laden wirklich erscheint, und laedt sie
// sonst einmal neu.
func (w *webFenster) wache() {
	for versuch := 0; versuch < 2; versuch++ {
		for i := 0; i < 50; i++ {
			time.Sleep(500 * time.Millisecond)
			if w.a.beendet.Load() || w.entladen.Load() {
				return
			}
			if w.srv.JeOffen() {
				startuplog.Log("GUI: Oberflaeche verbunden")
				return
			}
		}
		startuplog.Log("GUI: Oberflaeche hat sich nicht gemeldet (Versuch %d)", versuch+1)
		w.ladeNeu()
	}
	w.a.anzeigeAusgefallen(errors.New("die Seite meldet sich nicht"))
}

func (w *webFenster) ladeNeu() {
	w.a.ui(func() {
		if w.chrom != nil {
			w.chrom.Navigate(w.adresse())
		}
	})
}

// fensterGeschlossen: Mit laufender Crew bleibt Wingvox im Infobereich, sonst
// ist mit dem Fenster auch das Programm zu Ende.
func (w *webFenster) fensterGeschlossen() {
	a := w.a
	if a.closing {
		return
	}
	bleibt := a.istAktiv() || a.starting || a.busyLokal || a.cfg.AutostartSpiel || (a.cfg.NichtMehrFragen && a.cfg.MinimierenTray)
	w.verstecke()
	if a.trayIcon == nil || !bleibt {
		a.schliessen()
		return
	}
	if !w.hingewies {
		w.hingewies = true
		weich(a.trayIcon.ShowInfo(AppName, a.t("Wingvox läuft im Infobereich weiter. Klicke auf das Symbol, um es wieder zu öffnen.")))
	}
}

func (w *webFenster) verstecke() {
	w.sichtbar.Store(false)
	win.ShowWindow(w.hwnd, win.SW_HIDE)
	if w.chrom != nil {
		weich(w.chrom.Hide())
	}
}

// zeige holt das Fenster nach vorn.
func (w *webFenster) zeige() {
	w.sichtbar.Store(true)
	if w.chrom != nil {
		weich(w.chrom.Show())
	}
	if win.IsIconic(w.hwnd) {
		win.ShowWindow(w.hwnd, win.SW_RESTORE)
	} else {
		win.ShowWindow(w.hwnd, win.SW_SHOW)
	}
	win.SetForegroundWindow(w.hwnd)
	w.ladeAnzeige()
}

// zerstoere schliesst das Fenster endgueltig. Nur im GUI-Thread aufrufen.
func (w *webFenster) zerstoere() {
	w.entladeAnzeige()
	if webFensterOffen == w {
		webFensterOffen = nil
	}
	win.DestroyWindow(w.hwnd)
}
