"use strict";
const T = new URLSearchParams(location.search).get("t") || "";
const $ = id => document.getElementById(id);
let alleDienste = false, erzMehr = false, offenerTeil = "", erzNetz = false, orModelle = null;
let S = null, ansicht = "bruecke", pilotFilter = "", erstesMal = true, formStand = {}, meldung = null, testAntwort = null;
const L = (de, en) => S && S.einstellungen.sprache === "en" ? en : de;

function el(tag, attr = {}, ...kinder) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attr)) {
    if (k === "class") e.className = v;
    else if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else if (typeof v === "boolean") { if (k in e) e[k] = v; else if (v) e.setAttribute(k, ""); }
    else if (v != null) e.setAttribute(k, v);
  }
  e.append(...kinder.filter(k => k != null));
  return e;
}
// Auswahl mit genau einem Treffer: Pfeiltasten wechseln, Tab geht weiter.
function auswahl(box, name, liste, wahl, waehle) {
  const key = JSON.stringify([name, liste]);
  if (box.dataset.key !== key) {
    box.dataset.key = key;
    box.setAttribute("role", "radiogroup");
    box.setAttribute("aria-label", name);
    box.replaceChildren(...liste.map(([id, text, voll]) => el("button", { type: "button", role: "radio", "data-id": id, "aria-label": voll, title: voll, onclick: () => box.waehle(id) }, text)));
    box.onkeydown = ev => {
      const schritt = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[ev.key], k = [...box.children], i = k.indexOf(document.activeElement);
      if (!schritt || i < 0) return;
      ev.preventDefault();
      const neu = k[(i + schritt + k.length) % k.length];
      neu.focus(); neu.click();
    };
  }
  box.waehle = waehle;
  for (const k of box.children) {
    const an = k.dataset.id === String(wahl);
    k.setAttribute("aria-checked", String(an));
    k.tabIndex = an ? 0 : -1;
  }
}
const setze = (id, text) => { if ($(id).textContent !== text) $(id).textContent = text; };

async function aktion(name, daten = {}) {
  try {
    const r = await fetch("/aktion/" + name, { method: "POST", headers: { "X-Wingvox": T }, body: JSON.stringify(daten) });
    const j = await r.json();
    if (!j.ok) melde(j.fehler || L("Das hat nicht geklappt.", "That did not work."));
    return j.ok ? (j.ergebnis ?? true) : null;
  } catch { melde(L("Wingvox antwortet nicht. Starte das Programm neu.", "Wingvox is not responding. Restart the program.")); return null; }
}
const speichere = patch => aktion("speichern", patch);

function melde(text, info) { meldung = text ? { text, info } : null; zeigeMeldung(); }
function zeigeMeldung() {
  const h = $("hinweis"), m = meldung || (S.erfolg && ansicht !== "ki" ? { text: S.erfolg, info: true } : null) || (S.fehler ? { text: S.fehler } : S.update ? { text: S.update, info: true, update: true } : null);
  const key = JSON.stringify([m, S.einstellungen.sprache]);
  if (h.dataset.key === key) return;
  h.dataset.key = key;
  h.hidden = !m;
  if (!m) return;
  h.className = "hinweis" + (m.info ? " info" : "");
  h.replaceChildren(el("span", {}, m.text),
    m.update ? el("button", { class: "neben", onclick: () => aktion("updateSeite") }, L("Release ansehen", "View release"))
      : meldung ? el("button", { class: "neben", onclick: () => melde(null) }, L("Verstanden", "Got it")) : null);
}

/* ---------- Kopf ---------- */
const seiten = () => [["bruecke", L("Brücke", "Bridge")], ["crew", L("Crew", "Crew")], ["ki", L("KI", "AI")], ["optionen", L("Einstellungen", "Settings")]];
function wechsle(z) {
  ansicht = z; formStand = {};
  for (const [id] of seiten()) $("s-" + id).hidden = id !== z;
  zeichne();
  $("main").scrollTop = 0;
}
const schriften = ["", "gross", "riesig"];
const setzeSchrift = n => speichere({ schriftstufe: n });
function kopf() {
  const nav = $("nav"), sprache = S.einstellungen.sprache;
  if (nav.dataset.key !== sprache) {
    nav.dataset.key = sprache;
    nav.setAttribute("aria-label", L("Bereiche", "Sections"));
    nav.replaceChildren(...seiten().map(([id, name]) => el("button", { "data-id": id, onclick: () => wechsle(id) }, name)));
  }
  for (const k of nav.children) k.dataset.id === ansicht ? k.setAttribute("aria-current", "page") : k.removeAttribute("aria-current");
  document.title = seiten().find(([id]) => id === ansicht)[1] + " – Wingvox";
  const stufe = S.einstellungen.schriftstufe;
  auswahl($("schrift"), L("Schriftgröße", "Text size"), [[0, "A", L("Schrift normal", "Normal text")], [1, "A", L("Schrift groß", "Large text")], [2, "A", L("Schrift sehr groß", "Very large text")]], stufe, setzeSchrift);
  setze("schriftwort", L("Schrift", "Text"));
  document.documentElement.className = schriften[stufe] || "";
}
const verbinde = () => { melde(null); aktion("start"); };
const trenne = () => { melde(null); aktion("stopp"); };
// trenneDann wartet, bis die Crew getrennt ist, und macht dann weiter.
async function trenneDann(weiter) {
  await aktion("stopp");
  for (let i = 0; i < 60 && gesperrt(); i++) await new Promise(f => setTimeout(f, 500));
  if (!gesperrt()) weiter();
}
function hauptknopf() {
  const b = $("haupt"), an = S.laeuft || S.startet;
  b.className = "haupt" + (an ? " stopp" : "");
  setze("haupt", S.stoppt ? L("Stoppt …", "Stopping …") : S.startet ? L("Abbrechen", "Cancel") : S.laeuft ? L("Crew trennen", "Disconnect crew") : L("Crew verbinden", "Connect crew"));
  b.disabled = !!(S.stoppt || S.lokalLaeuft);
  b.onclick = an ? trenne : verbinde;
}

/* ---------- Bruecke ---------- */
// Jeder Begleiter hat eine feste Farbe, im Orbit und im Funk.
const FARBEN = ["#FFB45E", "#7CC7FF", "#7FE0B4", "#FF9EC4", "#C9B8FF", "#D3E673", "#FFA994", "#72E0E6"];
const farbe = name => { const i = S.einstellungen.crew.filter(Boolean).indexOf(name); return i < 0 ? null : FARBEN[i % 8]; };
// BAHN teilt die Ringbahn in gleich lange Stuecke. Gleiche Winkel wuerden die
// Begleiter an den schmalen Enden der Ellipse zusammendraengen.
const BAHN = (() => {
  const t = [0]; let vor = null;
  for (let i = 0; i <= 720; i++) {
    const w = Math.PI * (0.78 - i / 360), p = [262 * Math.cos(w), 92 * Math.sin(w)];
    if (vor) t.push(t[t.length - 1] + Math.hypot(p[0] - vor[0], p[1] - vor[1]));
    vor = p;
  }
  return t;
})();
function ort(i, n) { // Platz auf der gekippten Ringbahn, in Prozent
  const w = Math.PI * (0.78 - BAHN.findIndex(l => l >= BAHN[720] * i / n) / 360), k = -14 * Math.PI / 180, x = 262 * Math.cos(w), y = 92 * Math.sin(w);
  return [(320 + x * Math.cos(k) - y * Math.sin(k)) / 6.4, (190 + x * Math.sin(k) + y * Math.cos(k)) / 3.8];
}
function monde() {
  const crew = S.einstellungen.crew.filter(Boolean);
  if (S.einstellungen.storyteller) crew.push("Storyteller");
  const n = Math.max(crew.length + (crew.length < 8 ? 1 : 0), 3), jetzt = Date.now();
  const lage = { wartet: L("hört zu", "listening"), arbeitet: L("denkt nach", "thinking"), verbinde: L("kommt an Bord", "coming aboard"), fehler: L("Problem", "problem"), spricht: L("spricht", "speaking") };
  const liste = crew.map(name => {
    const p = S.piloten.find(p => p.name === name) || { status: "getrennt" }, spricht = p.status !== "getrennt" && !!p.spruchAm && jetzt - p.spruchAm < 6000;
    const kl = p.fehler ? "fehler" : p.status;
    return { name, kl, spricht, lage: lage[spricht ? "spricht" : kl] || L("nicht an Bord", "not aboard"), titel: p.fehler || p.spruch || "", farbe: farbe(name) };
  });
  // Mit vielen Begleitern steht nur noch dabei, was vom Zuhoeren abweicht.
  if (n > 6) for (const m of liste) if (!m.spricht && m.kl === "wartet") m.lage = "";
  $("orbit").classList.toggle("eng", n > 6);
  if (crew.length < 8) liste.push({ name: L("Platz frei", "Free slot"), kl: "leer", leer: true, titel: "" });
  const key = JSON.stringify([liste, pilotFilter]), box = $("monde");
  if (box.dataset.key === key) return;
  box.dataset.key = key;
  const fokus = [...box.children].indexOf(document.activeElement);
  box.replaceChildren(...liste.map((m, i) => {
    const [x, y] = ort(i, n);
    return el("button", {
      class: ["mond", m.kl, m.spricht ? "spricht" : "", pilotFilter === m.name ? "gewaehlt" : "", y < 50 ? "oben" : ""].join(" "), style: `left:${x}%;top:${y}%` + (m.farbe ? `;--f:${m.farbe}` : ""), title: m.titel,
      "aria-pressed": m.leer ? null : String(pilotFilter === m.name),
      onclick: () => { if (m.leer) return wechsle("crew"); pilotFilter = pilotFilter === m.name ? "" : m.name; zeichne(); }
    }, el("i"), el("span", {}, m.name), m.lage ? el("small", {}, m.lage) : null);
  }));
  if (fokus >= 0 && box.children[fokus]) box.children[fokus].focus();
}
// ampel beantwortet auf einen Blick, ob Spiel, KI und Crew bereit sind.
function ampel(da) {
  const e = S.einstellungen, alle = e.crew.filter(Boolean).length, ki = kiFertig(), lokal = e.anbieter === "ollama";
  const spiel = S.laeuft ? ["gut", L("verbunden", "connected")] : { aus: ["warnt", L("nicht gestartet", "not started")], offen: ["warnt", L("Spielstand noch nicht geladen", "save not loaded yet")], bereit: ["gut", L("bereit", "ready")] }[S.spiel] || ["", L("wird beim Verbinden geprüft", "checked when connecting")];
  const denkt = !ki ? ["warnt", L("noch nicht eingerichtet", "not set up yet")] : ["gut", S.grenze ? L(`${S.heute} von ${S.grenze} Anfragen`, `${S.heute} of ${S.grenze} requests`) : lokal ? L("auf deinem PC", "on your PC") : dienst().name];
  if (ki && S.grenze && S.heute >= S.grenze) denkt[0] = "warnt";
  const crew = S.laeuft ? [da ? "gut" : "", L(`${da} von ${alle} an Bord`, `${da} of ${alle} aboard`)] : ["", L(`${alle} eingeladen`, `${alle} invited`)];
  const punkte = [[L("Spiel", "Game"), ...spiel], [L("KI", "AI"), ...denkt], [L("Crew", "Crew"), ...crew]], key = JSON.stringify(punkte);
  if ($("ampel").dataset.key === key) return;
  $("ampel").dataset.key = key;
  $("ampel").replaceChildren(...punkte.map(([name, art, text]) => el("li", { class: art }, el("i", { "aria-hidden": "true" }, { gut: "✓", warnt: "!" }[art] || "–"), el("b", {}, name), el("span", {}, text))));
}
function bruecke() {
  start3();
  grakaKarte();
  entferntKarte(); chatgptKarte();
  monde();
  const da = S.piloten.filter(p => p.status === "wartet" || p.status === "arbeitet").length;
  let titel = L("Crew ist nicht verbunden", "Crew is not connected"), text = S.statusText;
  if (!S.laeuft && !S.startet && !S.wartetSpiel) text = gefuehrt ? L("Folge einfach den Schritten.", "Just follow the steps.") : S.einstellungen.autostart ? (S.spiel === "aus" ? L("Starte das Spiel und lade deinen Spielstand. Die Crew kommt dann von selbst.", "Start the game and load your save. The crew then comes by itself.") : L("Lade deinen Spielstand. Kommt die Crew nicht von selbst, klicke auf „Crew verbinden“.", "Load your save. If the crew does not come by itself, click “Connect crew”."))
    : S.spiel === "aus" ? L("Starte zuerst das Spiel und lade deinen Spielstand.", "First start the game and load your save.") : L("Lade deinen Spielstand und verbinde dann die Crew.", "Load your save, then connect the crew.");
  if (S.startet || S.status === "verbinde") titel = L("Crew kommt an Bord", "Crew is coming aboard");
  else if (S.wartetSpiel) titel = L("Wartet auf das Spiel", "Waiting for the game");
  else if (S.status === "arbeitet") titel = L("Crew denkt nach", "Crew is thinking");
  else if (S.laeuft && da) titel = da === 1 ? L("Ein Begleiter hört zu", "One companion is listening") : L(`${da} Begleiter hören zu`, `${da} companions are listening`);
  if (S.laeuft && da && S.status !== "arbeitet") text = L("Sprich sie im Spiel über Funk an, am besten mit Namen.", "Talk to them over the in-game radio, ideally by name.");
  setze("lageTitel", titel); setze("lageText", text || "");
  hauptknopf();
  // Ohne laufendes Spiel ist „Spiel starten“ der naechste Schritt.
  const zuerstSpiel = S.spiel === "aus" && !S.laeuft && !S.startet;
  $("spielStart").hidden = !zuerstSpiel;
  if (zuerstSpiel) $("haupt").className = "neben";
  setze("spielStart", L("Spiel starten", "Start game"));
  ampel(da);
  stimme(S.laeuft && da > 0);
  const b = [];
  if (S.geschwiegen) b.push(L(`${S.geschwiegen} Ereignisse ohne KI-Anfrage erledigt.`, `${S.geschwiegen} events handled without an AI request.`));
  if (S.token) b.push(L(`${S.token.toLocaleString("de")} Token in dieser Sitzung.`, `${S.token.toLocaleString("en")} tokens this session.`));
  setze("bilanz", b.join(" "));
  $("bilanz").hidden = !b.length || !$("alles").checked;
  setze("mitschnitt", (S.testname ? S.testname + ": " : "") + L("Mitschnitt zeigen", "Show recording"));
  $("mitschnitt").hidden = !S.mitschnitt;
  setze("hilfeKnopf", L("Etwas klappt nicht?", "Something not working?"));
  funk();
}
// Passen Spiel und lokale KI nicht zusammen auf die Grafikkarte, entscheidet der Spieler.
const freierDienst = () => S.einstellungen.verbunden.find(id => S.anbieter.some(a => a.id === id && a.kostenlos && id !== "ollama"));
function grakaKarte() {
  const o = $("graka"), g = S.graka, frei = freierDienst(), key = JSON.stringify([g, frei, S.einstellungen.sprache]);
  o.hidden = !g;
  if (!g || o.dataset.key === key) return;
  o.dataset.key = key;
  const zahl = g.bedarf.toLocaleString(S.einstellungen.sprache);
  const wechseln = async () => { if (frei) { if (await speichere({ anbieter: frei })) verbinde(); } else zurKI("crew"); };
  o.replaceChildren(el("h2", {}, L("Deine Grafikkarte ist voll", "Your graphics card is full")),
    el("p", {}, g.laeuft ? L(`${g.belegt} von ${g.gesamt} GB sind belegt. Spiel und lokale KI passen nicht zusammen hinein, darum kann das Spiel stark ruckeln.`, `${g.belegt} of ${g.gesamt} GB are used. The game and the local AI do not fit together, so the game may stutter badly.`)
      : L(`${g.belegt} von ${g.gesamt} GB sind schon belegt, die lokale KI braucht etwa ${zahl} GB. Wingvox hat sie noch nicht geladen, weil das Spiel sonst stark ruckelt.`, `${g.belegt} of ${g.gesamt} GB are already used, the local AI needs about ${zahl} GB. Wingvox has not loaded it yet because the game would stutter badly.`)),
    el("p", {}, L("Eine KI im Internet braucht keinen Grafikspeicher. Es gibt auch Dienste mit kostenlosem Kontingent. Oder stelle im Spiel die Texturen niedriger.", "An AI on the internet needs no video memory. There are also services with a free allowance. Or lower the texture quality in the game.")),
    el("div", { class: "reihe" }, el("button", { class: "haupt", onclick: () => { melde(null); gesperrt() ? trenneDann(wechseln) : wechseln(); } }, L("Kostenlos übers Internet", "Free over the internet")),
      el("button", { class: "neben", onclick: async () => { if (await speichere({ lokalTrotzdem: true }) && !g.laeuft) verbinde(); } }, L("Trotzdem auf meinem PC", "On my PC anyway"))));
}
// Ein eingerichteter Dienst wurde herausgenommen, der Zugang muss neu her.
function entferntKarte() {
  const o = $("entfernt"), e = S.einstellungen, key = JSON.stringify([e.entfernt, e.sprache]);
  o.hidden = !e.entfernt.length;
  if (o.hidden || o.dataset.key === key) return;
  o.dataset.key = key;
  const namen = e.entfernt.join(", ");
  o.replaceChildren(el("h2", {}, L("Bitte richte deine KI neu ein", "Please set up your AI again")),
    el("p", {}, L(`Nicht mehr in Wingvox: ${namen}. Die Bedingungen erlauben private Nutzung im Spiel nicht oder nicht klar, darum ist der gespeicherte Zugang gelöscht.`, `No longer in Wingvox: ${namen}. The terms do not, or not clearly, allow private use in a game, so the saved access has been deleted.`)),
    el("p", {}, L("Wähle unter KI einen anderen Weg. Oder trage deinen bisherigen Dienst bei „Eigene KI einbinden“ mit Adresse, Modell und Schlüssel selbst ein, auf eigenes Risiko.", "Choose another way under AI. Or enter your previous service yourself under “Add your own AI” with address, model and key, at your own risk.")),
    el("div", { class: "reihe" }, el("button", { class: "haupt", onclick: () => wechsle("ki") }, L("KI auswählen", "Choose an AI")), el("button", { class: "neben", onclick: eigeneKi }, L("Eigene KI einbinden", "Add your own AI")), el("button", { class: "neben", onclick: () => speichere({ entferntGelesen: true }) }, L("Hinweis schließen", "Close this note"))));
}
// Das Abo-Limit ist erreicht: Zuerst nachsehen, wann es weitergeht.
function chatgptKarte() {
  const o = $("chatgpt"), e = S.einstellungen;
  o.hidden = !e.chatgptLimit;
  if (o.hidden || o.dataset.key === e.sprache) return;
  o.dataset.key = e.sprache;
  o.replaceChildren(el("h2", {}, L("ChatGPT: Limit erreicht", "ChatGPT: usage limit reached")),
    el("p", {}, L("Das Limit deines Abos oder dein eigenes Limit für Wingvox ist aufgebraucht. In den ChatGPT-Einstellungen siehst du unter Nutzung, wann es weitergeht.", "The limit of your plan or your own limit for Wingvox is used up. In your ChatGPT settings under Usage you can see when it continues.")),
    el("div", { class: "reihe" }, el("button", { class: "haupt", onclick: () => aktion("chatgptNutzung") }, L("Nutzung verwalten", "Manage usage")), el("button", { class: "neben", onclick: () => zurKI("crew") }, L("Anderen Weg wählen", "Choose another way"))));
}
// Das Spiel kann die Funksprueche selbst vorlesen, ab Werk ist das aus.
function stimme(verbunden) {
  const o = $("stimme"), an = verbunden && !S.einstellungen.stimmeTippZu;
  o.hidden = !an;
  if (!an || o.dataset.key === S.einstellungen.sprache) return;
  o.dataset.key = S.einstellungen.sprache;
  o.replaceChildren(el("h2", {}, L("Deine Crew kann laut sprechen", "Your crew can speak aloud")),
    el("p", {}, L("Öffne im Spiel die Seite „KI-Begleiter“ und schalte unten links „Sie sprechen, was sie schreiben“ ein. Die Stimme entsteht auf deinem PC und braucht keine zusätzlichen KI-Anfragen.", "Open the “AI companions” page in the game and turn on their voices at the bottom left (they speak what they write). The voice is made on your PC and needs no extra AI requests.")),
    el("button", { class: "neben", onclick: () => speichere({ stimmeTippZu: true }) }, L("Alles klar", "Got it")));
}
let gezeigt = [], funkFuer = "";
function funkzeile(p) {
  const zeit = el("time", {}, p.zeit.slice(0, 5)), f = p.pilot && farbe(p.pilot);
  if (p.art !== "antwort" && p.art !== "probe") return el("div", { class: "spruch " + p.art }, zeit, p.pilot ? el("b", {}, p.pilot + ": ") : null, p.text);
  return el("div", { class: "spruch antwort", style: f ? "--f:" + f : null }, el("div", {}, el("b", {}, p.pilot || L("Crew", "Crew")), zeit), p.text);
}
const nachUnten = () => { const o = $("funk"); o.scrollTop = o.scrollHeight; $("funkNeu").hidden = true; };
function funk() {
  setze("funkTitel", pilotFilter ? L("Funk von ", "Radio from ") + pilotFilter : L("Funk", "Radio"));
  setze("allesText", L("Technik zeigen", "Show details"));
  setze("funkNeu", L("Neue Funksprüche ↓", "New messages ↓"));
  setze("funkLeer", L("Hier steht, was deine Crew sagt. Noch ist es still.", "What your crew says appears here. It is quiet so far."));
  const platz = L("Probefunk ohne Spiel, z. B. Wer bist du?", "Test call without the game, e.g. Who are you?"), o = $("funk"), liste = $("funkListe");
  $("probe").hidden = gesperrt();
  $("probeText").placeholder = platz;
  $("probeText").setAttribute("aria-label", platz);
  o.setAttribute("aria-label", L("Funksprüche", "Radio messages"));
  $("probe").querySelector("button").textContent = testAntwort === "…" ? "…" : L("Funken", "Send");
  const alles = $("alles").checked;
  const z = S.protokoll.filter(p => (alles || p.art === "antwort" || p.art === "fehler" || p.art === "probe") && (!pilotFilter || p.pilot === pilotFilter)).slice(-200);
  const keys = z.map(p => p.zeit + p.art + p.pilot + p.text), fuer = JSON.stringify([pilotFilter, alles, S.einstellungen.sprache, S.einstellungen.crew]);
  // Nur Neues anhaengen: Das spart Rechenzeit, und Vorleseprogramme lesen nicht alles noch einmal.
  const ab = fuer === funkFuer && gezeigt.length ? keys.lastIndexOf(gezeigt[gezeigt.length - 1]) + 1 : 0;
  if (ab && ab === keys.length) return;
  const unten = !ab || o.scrollHeight - o.scrollTop - o.clientHeight < 60;
  if (!ab) liste.replaceChildren();
  liste.append(...z.slice(ab).map(funkzeile));
  while (liste.childElementCount > z.length) liste.firstElementChild.remove();
  gezeigt = keys; funkFuer = fuer;
  $("funkLeer").hidden = z.length > 0;
  if (unten) nachUnten(); else $("funkNeu").hidden = false;
}
const dienst = () => S.anbieter.find(a => a.id === S.einstellungen.anbieter) || S.anbieter[0];
function kiFertig() {
  const e = S.einstellungen;
  if (e.anbieter === "ollama") return dienst().modelle.some(m => m.installiert && (m.id === e.modell || !e.modell));
  if (e.anbieter === "custom") return !!(e.basisUrl && e.modell);
  return e.schluesselGesetzt;
}
/* ---------- Gefuehrter Start: immer genau ein Schritt, der sich selbst abhakt ---------- */
let gefuehrt = false;
// Ehrlich vor der Anmeldung: Gratis reicht OpenRouter nicht fuer einen ganzen
// Abend. Die Minuten sind geschaetzt (50 Anfragen, ein Begleiter).
const orReicht = () => L("Kostenlos sind meist 50 KI-Anfragen am Tag. Das reicht geschätzt für 15 bis 30 Minuten Spiel. Für mehr brauchst du gekauftes Guthaben bei OpenRouter.", "Usually 50 AI requests a day are free. That is an estimated 15 to 30 minutes of play. For more you need purchased credits at OpenRouter.");
function lokalStand() {
  const modelle = S.anbieter.find(a => a.id === "ollama").modelle;
  return { modell: modelle.find(x => x.empfohlen) || modelle[0], da: modelle.some(x => x.installiert) };
}
async function lokalNehmen() {
  const { da, modell } = lokalStand();
  melde(null);
  const nimm = () => speichere({ anbieter: "ollama", fallbackLokal: true });
  return da ? nimm() : ladeLokal(modell.id, nimm);
}
// Nichts wird geladen, bevor der Spieler gesehen hat, was es ist und woher es kommt.
async function ladeLokal(modell, vorher = () => true) {
  const d = $("hilfe"), r = await aktion("lokal", { modell });
  if (!r?.laden || d.open) return;
  const laden = async () => { d.close(); if (await vorher()) aktion("lokal", { modell, bestaetigt: true }); };
  if (!r.laden.length) return laden();
  d.replaceChildren(el("h2", { id: "hilfeTitel" }, L("Jetzt herunterladen?", "Download now?")),
    el("p", {}, L("Wingvox lädt aus dem Internet:", "Wingvox downloads from the internet:")),
    el("ul", { class: "erste" }, ...r.laden.map(t => el("li", {}, el("strong", {}, t.was), el("p", {}, L(`von ${t.quelle}, etwa ${t.groesse}`, `from ${t.quelle}, about ${t.groesse}`))))),
    el("div", { class: "reihe" }, el("button", { class: "haupt", onclick: laden }, L("Herunterladen", "Download")), el("button", { class: "neben", onclick: () => d.close() }, L("Abbrechen", "Cancel"))));
  d.showModal();
  d.querySelector(".neben").focus();
}
const spielStarten = async ev => { const k = ev.currentTarget; k.disabled = true; melde(null); await aktion("spielStarten"); setTimeout(() => { k.disabled = false; }, 15000); };
const spielKnopf = () => el("button", { class: "haupt", onclick: spielStarten }, L("Spiel starten", "Start game"));
// Dan am 2.1.2027: Am Anfang eine Empfehlung mit Grund, und dass man es aendern kann.
// Einen einzelnen Dienst im Internet empfiehlt Wingvox nicht.
function rat() {
  const lokal = S.passtLokal || S.grakaUnbekannt, name = lokalStand().modell.name.replace(/[,(].*$/, "").trim();
  return el("div", { class: "empfehlung" },
    el("h3", {}, S.grakaUnbekannt ? L("Empfehlung ab 8 GB Grafikspeicher: KI auf diesem PC", "Recommended from 8 GB of graphics memory: AI on this PC") : lokal ? L("Empfehlung für dich: KI auf diesem PC", "Recommended for you: AI on this PC") : L("Empfehlung für dich: Dienst im Internet", "Recommended for you: service on the internet")),
    el("p", {}, el("strong", {}, L("Warum? ", "Why? ")), S.empfehlung + " " + (lokal ? L("Die KI auf deinem PC kostet nur Strom, braucht kein Konto und hat kein Tageslimit.", "The AI on your PC only costs electricity, needs no account and has no daily limit.") : L("Du brauchst dort ein eigenes Konto. Welchen Dienst du nimmst, entscheidest du.", "You need your own account there. Which service you use is up to you."))),
    lokal ? el("p", {}, el("strong", {}, L("Modell: ", "Model: ")), name + L(", für Crew und Storyteller zusammen.", ", for crew and storyteller together.") + (S.einstellungen.erzaehlerPCPasst ? L(" Auf deine Karte passt auch ein größeres für lange Geschichten, siehe KI, Karte „Storyteller“.", " Your card also fits a larger one for long stories, see AI, card “Storyteller”.") : "")) : null,
    el("p", {}, L("Du kannst das jederzeit oben unter „KI“ ändern.", "You can change this at any time at the top under “AI”.")));
}
function start3() {
  const ki = kiFertig(), crew = !!S.einstellungen.crew[0];
  if (S.laeuft) gefuehrt = false; else if (!ki || !crew) gefuehrt = true;
  $("s-bruecke").classList.toggle("gefuehrt", gefuehrt);
  $("start3").hidden = !gefuehrt;
  if (!gefuehrt) return;
  const nr = !ki ? 1 : crew && (S.startet || S.gleich || S.spiel === "" || S.spiel === "bereit") ? 4 : S.spiel === "bereit" ? 3 : 2;
  const key = JSON.stringify([nr, S.warte, S.startet, S.statusText, S.gleich, S.pcGeprueft, S.empfehlung, S.passtLokal, S.grakaUnbekannt, S.einstellungen.erzaehlerPCPasst, S.lokalLaeuft && [S.lokalProzent, S.lokalText], S.einstellungen.crew, S.einstellungen.sprache]);
  if ($("start3").dataset.key === key) return;
  $("start3").dataset.key = key;
  const p = text => el("p", {}, text), gross = (text, f) => el("button", { class: "haupt", onclick: f }, text), klein = (text, f) => el("button", { class: "neben", onclick: f }, text);
  const warten = text => el("p", { class: "warten" }, el("i"), text);
  const selbst = klein(L("Das habe ich schon gemacht", "I have already done that"), () => { melde(null); aktion("start"); });
  let titel, teile;
  if (nr === 1) {
    titel = L("Gib deiner Crew ein Gehirn", "Give your crew a brain");
    if (S.lokalLaeuft) teile = [p(S.lokalText), balken(), p(L("Das dauert ein paar Minuten. Du musst nichts tun.", "This takes a few minutes. You do not need to do anything."))];
    else if (S.warte) teile = [p(L("Melde dich auf der Webseite an, die sich gerade geöffnet hat. Danach geht es hier von selbst weiter.", "Sign in on the web page that has just opened. Afterwards this continues by itself.")), warten(L("Wartet auf deine Anmeldung", "Waiting for you to sign in")), klein(L("Abbrechen", "Cancel"), () => aktion("abbrechen"))];
    else if (!S.pcGeprueft) teile = [warten(L("Wingvox schaut nach, was zu deinem PC passt", "Wingvox is checking what suits your PC")), klein(L("Selbst aussuchen", "Choose myself"), () => wechsle("ki"))];
    else { const { da, modell } = lokalStand(), laden = !da && S.passtLokal; 
      const pc = [(S.passtLokal ? gross : klein)(L("KI auf diesem PC", "AI on this PC"), da || laden ? lokalNehmen : () => zurKI("crew")), laden ? p(L(`Ein Klick lädt ${modell.groesse} und richtet alles ein. Das Spiel muss dabei aus sein.`, `One click downloads ${modell.groesse} and sets everything up. The game must be closed for this.`)) : null];
      const netz = [(S.passtLokal || S.grakaUnbekannt ? klein : gross)(L("Dienst im Internet", "Service on the internet"), () => zurKI("crew")), p(L("Alle Dienste stehen mit Limit und Regeln nebeneinander. Du kannst dort auch eine eigene KI eintragen, auf eigene Gefahr.", "All services are listed side by side with their limits and rules. You can also enter your own AI there, at your own risk."))];
      teile = [p(L("Deine Begleiter brauchen eine KI.", "Your companions need an AI.")), rat(), ...(S.passtLokal || S.grakaUnbekannt ? [...pc, ...netz] : [...netz, ...pc])]; }
  } else if (nr === 2) {
    titel = L("Starte Galaxy Unwritten", "Start Galaxy Unwritten");
    teile = S.spiel === "offen" ? [p(L("Das Spiel läuft. Lade jetzt deinen Spielstand.", "The game is running. Now load your save.")), warten(L("Wartet auf deinen Spielstand", "Waiting for your save")), selbst]
      : [p(L("Starte das Spiel wie immer und lade deinen Spielstand. Lass Wingvox dabei offen.", "Start the game as usual and load your save. Leave Wingvox open.")), spielKnopf(), warten(L("Wartet auf das Spiel", "Waiting for the game")), selbst];
  } else if (nr === 3) {
    titel = L("Lade einen Begleiter ein", "Invite a companion");
    teile = [p(L("Öffne im Spiel das Menü und wähle „AI companions“. Lade dort einen oder mehrere Begleiter ein. Den Einladungstext brauchst du nicht zu kopieren.", "Open the menu in the game and choose “AI companions”. Invite one or more companions there. You do not need to copy the invitation text.")), warten(L("Wartet auf deine Einladung", "Waiting for your invitation")), selbst];
  } else {
    const namen = S.einstellungen.crew.filter(Boolean).join(", ");
    titel = S.startet ? L("Deine Crew kommt an Bord", "Your crew is coming aboard") : L("Deine Crew ist da", "Your crew is here");
    teile = S.startet ? [p(namen), warten(S.statusText || L("Einen Moment", "One moment"))]
      : [p(L("Gefunden: ", "Found: ") + namen + "."), S.gleich ? p(L(`Wingvox verbindet in ${S.gleich} Sekunden von selbst. Lädst du noch jemanden ein, wartet es wieder.`, `Wingvox connects by itself in ${S.gleich} seconds. If you invite someone else, it waits again.`)) : null,
        gross(L("Losfliegen", "Take off"), () => { melde(null); aktion("losfliegen"); }), p(L("Beim nächsten Mal geht das alles von selbst.", "Next time all of this happens by itself."))];
  }
  const namen = [L("KI", "AI"), L("Spiel", "Game"), L("Begleiter", "Companions"), L("Losfliegen", "Take off")];
  $("start3").replaceChildren(
    el("ol", { class: "weganzeige" }, ...namen.map((n, i) => el("li", { class: i + 1 < nr ? "fertig" : i + 1 === nr ? "jetzt" : "", "aria-current": i + 1 === nr ? "step" : null }, el("em", {}, i + 1 < nr ? "✓" : String(i + 1)), n))),
    el("div", { "aria-live": "polite" }, el("h2", {}, titel), ...teile.filter(Boolean)));
}
// Beantwortet ohne Spiel: Tut die gewaehlte KI alles, was die Crew braucht?
async function kiPruefen() {
  const d = $("hilfe"), inhalt = el("div", { role: "status" }, el("p", { class: "ergebnis" }, S.einstellungen.anbieter === "ollama" ? L("Wingvox prüft deine KI. Beim ersten Mal dauert das bis zu einer Minute …", "Wingvox is checking your AI. The first time this takes up to a minute …") : L("Wingvox gibt deiner KI einen Testbefehl …", "Wingvox is giving your AI a test order …")));
  const zeige = r => inhalt.replaceChildren(el("p", { class: "ergebnis" + (r.gut ? " gut" : "") }, r.titel), el("ul", { class: "befund" }, ...r.zeilen.map(z => el("li", { class: z.gut ? "" : "warnt" }, el("i", { "aria-hidden": "true" }, z.gut ? "✓" : "!"), el("span", {}, z.text)))));
  d.replaceChildren(el("h2", { id: "hilfeTitel" }, L("Funktioniert meine KI?", "Is my AI working?")), inhalt, el("div", { class: "reihe" }, el("button", { class: "haupt", onclick: () => d.close() }, L("Schließen", "Close"))));
  d.showModal();
  melde(null);
  const r = await aktion("kiPruefung");
  zeige(r || { gut: false, titel: L("Die Prüfung ging nicht", "The check did not work"), zeilen: [{ gut: false, text: meldung ? meldung.text : L("Versuche es gleich noch einmal.", "Try again in a moment.") }] });
  melde(null);
}
// Die bezahlten Modelle von OpenRouter, einmal je Programmstart geholt.
async function holeOrModelle() {
  if (orModelle) return;
  orModelle = [];
  const liste = await aktion("modelle");
  if (Array.isArray(liste)) { orModelle = liste; zeichne(); } else setTimeout(() => { orModelle = null; }, 30000);
}
async function modelleVergleichen() {
  const d = $("hilfe"), text = el("p", { class: "ergebnis", id: "kitest", role: "status" }, L("Der Test startet …", "The test is starting …"));
  const zu = el("button", { class: "haupt", onclick: () => d.close() }, L("Schließen", "Close"));
  d.replaceChildren(el("h2", { id: "hilfeTitel" }, L("Welches Modell passt am besten?", "Which model fits best?")),
    el("p", {}, L("Jedes geladene Modell bekommt dieselben Funkaufgaben. Das dauert ein paar Minuten.", "Every downloaded model gets the same radio tasks. This takes a few minutes.")), text, el("div", { class: "reihe" }, zu));
  d.showModal();
  const r = await aktion("kitest");
  text.id = "";
  text.textContent = r || (meldung ? meldung.text : L("Der Test wurde abgebrochen.", "The test was stopped."));
}
// Erste Hilfe bei verbundener Crew. Die genaue Pruefung braucht die Leitung zum
// Spiel fuer sich allein und trennt die Crew deshalb vorher.
function ersteHilfe() {
  const d = $("hilfe"), e = S.einstellungen, fehler = S.piloten.map(p => p.fehler).find(Boolean) || S.fehler;
  const zu = f => () => { d.close(); f(); };
  const punkt = (titel, text) => el("li", {}, el("strong", {}, titel), el("p", {}, text));
  d.replaceChildren(el("h2", { id: "hilfeTitel" }, L("Etwas klappt nicht?", "Something not working?")),
    el("ul", { class: "erste" },
      fehler ? punkt(L("Das meldet Wingvox", "Wingvox reports"), fehler) : null,
      punkt(L("Die Crew antwortet nicht", "The crew does not answer"), L("Sprich im Spiel über Funk und nenne den Namen, zum Beispiel: ", "Use the radio in game and say the name, for example: ") + (e.crew.find(Boolean) || "Nova") + L(", hörst du mich? Warte dann einen Moment.", ", can you hear me? Then wait a moment.")),
      punkt(L("Die Antworten dauern lange", "Answers take long"), e.anbieter === "ollama" ? L("Die erste Antwort nach dem Verbinden kann je nach PC Minuten dauern, weil sich die KI einliest. Danach geht es meist schneller. Wird es nicht besser, schließe andere Programme, zum Beispiel den Browser, oder wähle unter KI ein kleineres Modell.", "The first answer after connecting can take minutes depending on the PC, because the AI is reading in. After that it is usually faster. If it does not get better, close other programs such as the browser, or choose a smaller model under AI.") : L("Oben links steht „denkt nach“, solange die KI arbeitet. Hilft Warten nicht, wähle unter KI einen anderen Weg.", "The status shows “thinking” while the AI is working. If waiting does not help, choose another way under AI.")),
      punkt(L("Die Crew soll ganz still sein", "The crew should be quiet"), L("Stelle auf der Brücke „Nur auf Anfrage“ ein.", "Choose “Only when asked” on the bridge."))),
    spielEinstellungen(),
    el("div", { class: "reihe" }, el("button", { class: "haupt", onclick: zu(() => trenneDann(verbinde)) }, L("Neu verbinden", "Reconnect")),
      el("button", { class: "neben", onclick: zu(() => trenneDann(hilfeZeigen)) }, L("Trennen und genau prüfen", "Disconnect and check")),
      el("button", { class: "neben", onclick: () => d.close() }, L("Schließen", "Close"))));
  d.showModal();
}
// Was nach einem Fehler aussieht, ist oft eine Einstellung im Spiel.
function spielEinstellungen() {
  const punkt = (titel, text) => el("li", {}, el("strong", {}, titel), el("p", {}, text));
  return el("details", { class: "imSpiel" }, el("summary", {}, L("Im Spiel richtig einstellen", "Set it up right in the game")), el("ul", { class: "erste" },
    punkt(L("Die Crew kauft und handelt nicht", "The crew does not buy or trade"), L("Auf der Seite „KI-Begleiter“ steht „Was sie ausgeben können“. Der Regler ist am Anfang auf null. Zieh ihn nach rechts.", "The “AI companions” page has “What they may spend”. The slider starts at zero. Drag it to the right.")),
    punkt(L("Ein Begleiter hat kein Schiff", "A companion has no ship"), L("Vertraue ihm auf derselben Seite ein Schiff an. Das Schiff, das du selbst fliegst, geht nicht.", "Entrust a ship to it on the same page. The ship you fly yourself does not work.")),
    punkt(L("Die Crew tut nichts von allein", "The crew does nothing by itself"), L("Schalte bei dem Begleiter BRAIN ein. Ohne BRAIN wartet er auf deine Befehle.", "Switch BRAIN on for that companion. Without BRAIN it waits for your orders.")),
    punkt(L("Die Crew redet zu viel oder zu wenig", "The crew talks too much or too little"), L("Das bestimmt „Meldet sich“ neben BRAIN: von „Nur auf Anfrage“ bis „Oft“. Es wirkt nur, wenn BRAIN an ist.", "“Speaks up” next to BRAIN decides that, from “Only when asked” to “Often”. It only works with BRAIN on.")),
    punkt(L("Der Erzähler meldet sich selten", "The story master rarely calls"), L("Er hat eine eigene Seite „Erzähler“ im Spiel. Dort stellst du eingehende Anrufe und das Erzähltempo ein.", "It has its own “Story master” page in the game. Set incoming calls and the pace there.")),
    punkt(L("Eine Mission wird nicht angenommen", "A mission is not accepted"), L("Das Schiff des Begleiters muss an der Station angedockt sein, an der die Mission aushängt.", "The companion’s ship has to be docked at the station that offers the mission."))));
}
async function hilfeZeigen() {
  if (gesperrt()) return ersteHilfe();
  const d = $("hilfe"), text = el("p", { class: "ergebnis", role: "status" }, L("Wingvox prüft KI und Spiel. Das dauert bis zu einer Minute …", "Wingvox is checking the AI and the game. This takes up to a minute …"));
  d.replaceChildren(el("h2", { id: "hilfeTitel" }, L("Prüfung", "Check")), text, spielEinstellungen(), el("div", { class: "reihe" }, el("button", { class: "haupt", onclick: () => d.close() }, L("Schließen", "Close")),
    S.mitschnitt ? el("button", { class: "neben", onclick: () => aktion("protokollDatei") }, L("Protokolldatei öffnen", "Open log file")) : ""));
  d.showModal();
  text.textContent = await aktion("hilfe") || (meldung ? meldung.text : L("Die Prüfung wurde abgebrochen.", "The check was stopped."));
}

// Nach einem Update einmal von selbst, sonst ueber die Einstellungen.
async function neuerungenZeigen() {
  const liste = await aktion("neuerungen"), d = $("hilfe");
  if (!Array.isArray(liste) || !liste.length || d.open) return;
  d.replaceChildren(el("h2", { id: "hilfeTitel" }, L("Neu in Wingvox ", "New in Wingvox ") + liste[0].version),
    el("div", { class: "neues", tabindex: "0" }, ...liste.flatMap((n, i) => [i ? el("h3", {}, L("Aus Version ", "From version ") + n.version) : null,
      el("ul", { class: "erste" }, ...n.punkte.map(p => el("li", {}, el("strong", {}, p.titel), el("p", {}, p.text))))]).filter(Boolean)),
    el("div", { class: "reihe" }, el("button", { class: "haupt", onclick: () => d.close() }, L("Alles klar", "Got it"))));
  d.addEventListener("close", () => aktion("neuGelesen"), { once: true });
  d.showModal();
  d.querySelector(".haupt").focus();
}
// Geladene Modelle ansehen und loeschen. Der zweite Klick auf den Knopf loescht.
async function modelleZeigen() {
  const d = $("hilfe"), liste = await aktion("modelleGeladen");
  if (!Array.isArray(liste) || d.open) return;
  const loesche = (m, ev) => {
    const k = ev.currentTarget;
    if (!k.dataset.sicher) { k.dataset.sicher = "1"; k.textContent = L("Wirklich löschen?", "Really delete?"); return; }
    d.querySelectorAll("button").forEach(b => { b.disabled = true; });
    k.textContent = L("Wird gelöscht …", "Deleting …");
    aktion("modellLoeschen", { modell: m.id }).then(t => { d.close(); if (t) melde(t, true); });
  };
  d.replaceChildren(el("h2", { id: "hilfeTitel" }, L("Geladene KI-Modelle", "Downloaded AI models")),
    el("p", {}, liste.length ? L("Diese Modelle liegen im Wingvox-Ordner. Gelöschte kannst du jederzeit neu laden.", "These models are in the Wingvox folder. You can download deleted ones again at any time.") : L("Im Wingvox-Ordner liegt kein Modell.", "There is no model in the Wingvox folder.")),
    ...liste.map(m => el("div", { class: "tatzeile" }, el("button", { class: "neben", disabled: gesperrt(), onclick: ev => loesche(m, ev) }, L("Löschen", "Delete")),
      el("span", {}, el("strong", {}, m.name), " · " + m.groesse + (m.benutzt ? L(" · wird gerade benutzt. Ohne dieses Modell musst du die KI neu einrichten.", " · currently in use. Without this model you have to set up the AI again.") : "")))),
    liste.length && gesperrt() ? el("p", {}, L("Zum Löschen trennst du zuerst die Crew.", "Disconnect the crew first to delete.")) : "",
    el("div", { class: "reihe" }, el("button", { class: "haupt", onclick: () => d.close() }, L("Schließen", "Close"))));
  d.showModal();
  d.querySelector(".haupt").focus();
}
async function textZeigen(titel, datei, ersatz) {
  const d = $("hilfe"), text = el("pre", { class: "ergebnis lizenzen", tabindex: "0" });
  d.replaceChildren(el("h2", { id: "hilfeTitel" }, titel), text, el("div", { class: "reihe" }, el("button", { class: "haupt", onclick: () => d.close() }, L("Schließen", "Close"))));
  d.showModal();
  try { text.textContent = await (await fetch(datei)).text(); }
  catch { text.textContent = "https://github.com/elron1708/wingvox/blob/main/" + ersatz; }
}
const lizenzenZeigen = () => textZeigen(L("Lizenzen", "Licences"), "LIZENZEN.txt", "THIRD-PARTY-NOTICES.md");
const datenschutzZeigen = () => { const f = L("DATENSCHUTZ.txt", "DATENSCHUTZ-EN.txt"); textZeigen(L("Datenschutz", "Privacy"), f, "internal/webui/seite/" + f); };
const ab18 = id => el("p", { class: "ab18" }, id === "openrouter" ? L("Ab 18 Jahren. ", "Age 18 and over. ") : L("Beachte die Altersgrenze des Dienstes. ", "Mind the age limit of the service. "), L("Deine Funksprüche, Spieldaten und Bilder vom Spiel, wenn die Crew hinschaut, gehen dann an diesen Dienst. ", "Your radio messages, game data and pictures of the game, when the crew looks at it, then go to this service. "), el("button", { class: "verweis", onclick: datenschutzZeigen }, L("Datenschutz", "Privacy")));

/* ---------- Formulare: nur neu zeichnen, wenn niemand gerade tippt ---------- */
function form(id, schluessel, bau) {
  const s = $("s-" + id), key = JSON.stringify([schluessel, S.einstellungen.sprache, S.laeuft || S.startet]);
  if (formStand[id] === key) return;
  const tippt = document.activeElement;
  if (formStand[id] && s.contains(tippt) && tippt.matches("input:not([type=checkbox])") && tippt.value !== tippt.defaultValue) return;
  formStand[id] = key;
  const y = s.scrollTop, felder = () => [...s.querySelectorAll("button,input,select,summary")], fokus = felder().indexOf(document.activeElement);
  s.replaceChildren(el("div", {}, ...bau()));
  s.scrollTop = y;
  if (fokus >= 0) felder()[fokus]?.focus({ preventScroll: true });
}
const gesperrt = () => S.laeuft || S.startet || S.stoppt;
const sperrText = (text) => gesperrt() ? el("div", { class: "gesperrt" }, text || L("Solange die Crew verbunden ist, sind diese Angaben gesperrt.", "These values are locked while the crew is connected."), el("button", { class: "neben", disabled: S.stoppt, onclick: trenne }, L("Crew trennen", "Disconnect crew"))) : null;
const schalter = (feld, titel, text, frei) => el("label", { class: "schalter" }, el("input", { type: "checkbox", checked: S.einstellungen[feld], disabled: !frei && gesperrt(), onchange: e => speichere({ [feld]: e.target.checked }) }), el("span", {}, titel, el("small", {}, text)));
let feldNr = 0;
function zeile(titel, feld, text) {
  const ziel = feld.matches("input,select,button") ? feld : feld.querySelector("input,select,button"), id = ziel.id || "feld" + ++feldNr;
  ziel.id = id;
  if (text) ziel.setAttribute("aria-describedby", id + "Text");
  return el("div", { class: "zeile" }, el("label", { for: ziel.matches("button") ? null : id }, titel), feld, text ? el("small", { id: id + "Text" }, text) : null);
}
const balken = () => el("div", { class: "balken", role: "progressbar", "aria-label": L("Fortschritt", "Progress"), "aria-valuenow": S.lokalProzent }, el("i", { style: `width:${S.lokalProzent}%` }));

// Der Sparschalter steht gut sichtbar unter Einstellungen und KI und gilt sofort.
function sparKarte() {
  const e = S.einstellungen, lokal = e.anbieter === "ollama", limit = e.anbieter === "openrouter" && S.grenze > 0 && S.grenze <= 50;
  // Denkt alles auf dem eigenen PC, bewirkt der Schalter nichts und bleibt weg.
  if (lokal && !e.erzaehlerBereit) return null;
  return el("section", { class: "sparen" + (e.sparModus && !lokal ? " an" : "") },
    schalter("sparModus", L("Token sparen", "Save tokens"), L("Für KI-Dienste im Internet.", "For AI services on the internet."), true),
    el("ul", {},
      el("li", {}, el("strong", {}, L("An: ", "On: ")), L("Die Crew ist gedrosselt. Sie meldet sich seltener von allein, reagiert auf Ereignisse später und merkt sich weniger vom Gespräch.", "The crew is throttled. It speaks up less on its own, reacts later to events and remembers less of the conversation.")),
      el("li", {}, el("strong", {}, L("Aus: ", "Off: ")), L("Das volle Spielgefühl. Das Spiel gibt den Takt vor, das verbraucht mehr.", "The full experience. The game sets the pace, which uses more.")),
      el("li", {}, L("Deine Fragen und Befehle bremst der Schalter nicht.", "The switch does not slow down your questions and orders."))),
    lokal ? el("p", {}, L("Deine Crew denkt auf deinem PC, dort ändert der Schalter nichts. Er gilt nur für den Storyteller.", "Your crew thinks on your PC, the switch changes nothing there. It only applies to the storyteller."))
      : limit && !e.sparModus ? el("p", { class: "rat" }, L("Ohne den Schalter ist das kostenlose Tageslimit von OpenRouter schneller verbraucht.", "Without this switch the free daily limit of OpenRouter is used up faster.")) : null);
}

// Mit aufgeladenem Konto erlaubt OpenRouter mehr Gratis-Anfragen am Tag. Das
// weiss Wingvox nicht von selbst, darum stellt man es hier ein.
function orLimit() {
  const e = S.einstellungen, wert = e.openrouterLimit || 0, echt = e.openrouterEcht;
  if (!e.verbunden.includes("openrouter")) return null;
  const wahl = [[0, echt ? L(`Automatisch: ${echt} am Tag laut OpenRouter`, `Automatic: ${echt} a day according to OpenRouter`) : L("Automatisch (sonst 50 am Tag)", "Automatic (otherwise 50 a day)")], [1000, L("1000 am Tag (Guthaben gekauft)", "1000 a day (credits purchased)")], [-1, L("Wingvox bremst nicht, nur OpenRouter", "Wingvox sets no limit, only OpenRouter does")]];
  if (!wahl.some(w => w[0] === wert)) wahl.push([wert, L(`${wert} am Tag (eigener Wert)`, `${wert} a day (custom value)`)]);
  return el("div", { class: "abstand" }, zeile(L("OpenRouter-Tageslimit", "OpenRouter daily limit"),
    el("select", { id: "orLimit", disabled: gesperrt(), onchange: ev => speichere({ openrouterLimit: Number(ev.target.value) }) }, ...wahl.map(([w, t]) => el("option", { value: w, selected: w === wert }, t))),
    L("Hast du bei OpenRouter schon einmal genug Guthaben gekauft, erlaubt es dir mehr kostenlose Anfragen. Ab wie viel, steht bei OpenRouter. Mit „Automatisch“ fragt Wingvox dein echtes Limit selbst ab. Es werden weiter nur kostenlose Modelle benutzt.", "If you have ever purchased enough credits at OpenRouter, it allows you more free requests. OpenRouter's website says how much is needed. With “Automatic” Wingvox asks for your real limit itself. Still only free models are used.")));
}

let einladungOffen = false;
function crewSeite() {
  const e = S.einstellungen;
  form("crew", [e.crew, e.storyteller], () => {
    const namen = [...e.crew], zu = gesperrt();
    const belegt = namen.filter(Boolean).length, plaetze = Math.min(8, belegt + 1);
    const suchen = async ev => { const k = ev.currentTarget; k.disabled = true; const n = await aktion("suchen"); k.disabled = false; if (n) melde(L("Gefunden: ", "Found: ") + n, true); };
    const einladung = ev => { ev.preventDefault(); const text = ev.clipboardData.getData("text"); ev.target.blur(); aktion("einladung", { text }).then(n => n && melde(L(n + " ist an Bord.", n + " is on board."), true)); };
    const platz = i => el("label", { class: namen[i] ? "" : "frei", style: namen[i] ? "--f:" + farbe(namen[i]) : null }, el("i"),
      el("input", { value: namen[i] || "", disabled: zu, maxlength: 60, placeholder: L("Name wie im Spiel", "Name as in the game"), "aria-label": L("Name auf Platz ", "Name in slot ") + (i + 1), onchange: ev => { namen[i] = ev.target.value.trim(); speichere({ crew: namen }); } }));
    return [el("h1", {}, L("Wer fliegt mit?", "Who is flying with you?")),
      el("p", {}, L("Lade im Spiel unter „AI companions“ bis zu acht Begleiter ein. Beim Verbinden findet Wingvox sie von selbst.", "Invite up to eight companions in game under “AI companions”. Wingvox finds them by itself when connecting.")),
      sperrText(),
      el("div", { class: "suche" }, el("button", { class: "haupt", disabled: zu, onclick: suchen }, L("Im Spiel suchen", "Search in game")), el("p", {}, L("Das Spiel muss laufen und dein Spielstand geladen sein.", "The game must be running with your save loaded."))),
      el("h2", {}, belegt ? L("Deine Crew", "Your crew") : L("Noch ist niemand dabei", "Nobody is here yet")),
      el("div", { class: "plaetze" }, ...Array.from({ length: plaetze }, (_, i) => platz(i))),
      el("details", { open: einladungOffen, ontoggle: ev => { einladungOffen = ev.target.open; } }, el("summary", {}, L("Die Suche findet niemanden?", "The search finds nobody?")), zeile(L("Einladung", "Invitation"), el("input", { id: "einladung", disabled: zu, placeholder: L("Hier einfügen (Strg+V)", "Paste here (Ctrl+V)"), onpaste: einladung }), L("Kopiere im Spiel den Einladungstext und füge ihn hier ein.", "Copy the invitation text in the game and paste it here."))),
      el("div", { class: "gruppen" }, schalter("storyteller", L("Storyteller mitnehmen", "Bring the storyteller"), L("Erzählt die Living Story und bietet dir Aufträge an. Womit er denkt, stellst du unter KI ein.", "Tells the Living Story and offers you missions. Choose what it thinks with under AI.")))];
  });
}

// Das kleine Modell der Crew vergibt einfache Auftraege. Fuer lange Geschichten
// gibt es ein grosses, auf dem eigenen PC oder im Internet.
function erzaehlerTeil() {
  const e = S.einstellungen, zu = gesperrt(), wartet = S.warteErz && S.warte, id = e.erzaehlerAnbieter, bereit = e.erzaehlerBereit;
  const dienste = S.anbieter.filter(a => a.id !== "ollama" && (a.id !== "custom" || a.id === id)), d = dienste.find(a => a.id === id);
  const nimm = dienst => speichere({ erzaehlerAnbieter: dienst });
  const abbrechen = text => el("button", { class: "neben", onclick: () => aktion("abbrechen") }, text);
  const weg = (dienst, titel, text, knopf, los) => { const da = bereit && id === dienst; return el("div", { class: "weg" + (da ? " benutzt" : "") }, el("div", {}, el("h3", {}, titel), el("p", {}, text), ab18(dienst)), el("div", { class: "tat" },
    wartet === dienst ? abbrechen(L("Wartet auf dich, abbrechen", "Waiting for you, cancel")) : da ? el("strong", { class: "aktiv" }, L("In Benutzung", "In use"))
      : e.verbunden.includes(dienst) ? el("button", { class: "haupt", disabled: zu, onclick: () => nimm(dienst) }, L("Benutzen", "Use")) : el("button", { class: "haupt", disabled: zu, onclick: () => { melde(null); los(); } }, knopf))); };
  const teile = d ? [el("p", {}, d.kosten)] : [];
  const modellZeile = () => zeile(L("Modell", "Model"), el("select", { disabled: zu, onchange: ev => speichere({ erzaehlerModell: ev.target.value }) }, el("option", { value: "" }, L("Automatisch wählen", "Choose automatically")), ...d.modelle.map(m => el("option", { value: m.id, selected: m.id === e.erzaehlerModell }, m.name))));
  if (id === "custom") teile.push(eigeneZeile(e.erzaehlerModell));
  else if (id === "chatgpt") { if (bereit) teile.push(zeile(L("ChatGPT-Abo", "ChatGPT plan"), chatgptKonto(zu), L("Der Storyteller nutzt dein ChatGPT-Abo.", "Using ChatGPT plan.")), modellZeile()); }
  else if (d) {
    const ein = el("input", { id: "erzSchluessel", type: "password", autocomplete: "off", disabled: zu, placeholder: d.id === "cloudflare" ? "Account ID:API Token" : bereit ? L("Gespeichert. Zum Ändern neu einfügen", "Saved. Paste again to change it") : L("Schlüssel hier einfügen", "Paste the key here") });
    ein.onchange = () => { const v = ein.value.trim(); if (v) { ein.value = ""; ein.blur(); melde(null); aktion("schluessel", { text: v, dienst: d.id, erzaehler: true }); } };
    const holen = d.hatLink ? el("button", { class: "neben", disabled: zu, onclick: () => { melde(null); aktion("schluesselHolen", { dienst: d.id, erzaehler: true }); } }, L("Webseite öffnen", "Open web page")) : null;
    teile.push(zeile(L("API-Schlüssel", "API key"), el("div", { class: "reihe" }, holen, ein), d.anleitung), modellZeile());
  }
  const karten = ["literouter", "openrouter", "chatgpt"], andere = d && (id === "literouter" || id === "chatgpt" && bereit || !karten.includes(id));
  // Ganz ohne Dienst: ein zweites, grosses Modell auf dem eigenen PC.
  const pc = id === "pc", pcWeg = el("div", { class: "weg" + (pc ? " benutzt" : "") }, el("div", {}, el("h3", {}, L("Eigenes großes Modell auf deinem PC", "Its own large model on your PC")),
    el("p", {}, L("Für lange Geschichten, ohne Konto. Lädt etwa " + e.erzaehlerPCGB + " GB. Dein PC sollte 24 GB Grafikspeicher und 32 GB Arbeitsspeicher haben, dann übernimmt es auch deine Crew. Neu und auf echten Grafikkarten noch nicht gemessen.", "For long stories, no account. Downloads about " + e.erzaehlerPCGB + " GB. Your PC should have 24 GB of graphics memory and 32 GB of memory, then it also takes over your crew. New and not yet measured on real graphics cards.")),
    el("p", {}, e.erzaehlerPCRat)), el("div", { class: "tat" },
    S.lokalLaeuft ? el("div", {}, balken(), el("p", {}, S.lokalText)) : pc && e.erzaehlerPCPassend ? el("strong", { class: "aktiv" }, L("In Benutzung", "In use"))
      : e.erzaehlerPC ? el("button", { class: "haupt", disabled: zu, onclick: () => speichere({ erzaehlerAnbieter: "pc", erzaehlerModell: e.erzaehlerPCModell }) }, L("Benutzen", "Use"))
        : el("button", { class: e.erzaehlerPCPasst ? "haupt" : "neben", disabled: zu, onclick: () => { melde(null); ladeLokal(e.erzaehlerPCModell); } }, pc ? L("Passendes Modell laden", "Download matching model") : L("Herunterladen", "Download"))));
  // Zurueck zur KI der Crew, ohne zweites Modell und ohne Dienst.
  const crewWeg = el("div", { class: "weg" + (bereit ? "" : " benutzt") }, el("div", {}, el("h3", {}, L("Mit der KI deiner Crew", "With your crew’s AI")),
    el("p", {}, L("Einfache Aufträge und kurze Geschichten. Kein Konto, kein weiterer Download, und alles bleibt auf deinem PC.", "Simple missions and short stories. No account, no further download, and everything stays on your PC."))), el("div", { class: "tat" },
    bereit ? el("button", { class: "haupt", disabled: zu, onclick: () => nimm("") }, L("Benutzen", "Use")) : el("strong", { class: "aktiv" }, L("In Benutzung", "In use"))));
  const genauer = andere ? el("section", { class: "gewaehlt" }, el("h3", {}, d.name), ...teile, id === "custom" ? null : ab18(id.startsWith("openrouter") ? "openrouter" : id)) : null;
  const knopf = a => el("button", { role: "radio", "aria-checked": String(a.id === id), disabled: zu, onclick: () => nimm(a.id) }, el("strong", {}, a.id.startsWith("openrouter") ? a.name : a.name.replace(/ \(.*\)$/, "")), el("small", {}, dienstKurz(a.id)));
  const netz = el("div", { class: "weg" + (bereit && !pc ? " benutzt" : "") }, el("div", {}, el("h3", {}, L("Dienst im Internet", "Service on the internet")),
    el("p", {}, L("Für lange Geschichten, auch wenn dein PC dafür zu schwach ist. Du brauchst dort ein eigenes Konto.", "For long stories, even if your PC is not powerful enough. You need your own account there.")),
    el("p", { class: "ab18" }, L("Deine Gespräche mit den Figuren und Spieldaten gehen dann an diesen Dienst, auch wenn deine Crew auf deinem PC denkt.", "Your conversations with the characters and game data then go to that service, even if your crew thinks on your PC."))), el("div", { class: "tat" },
    bereit && !pc ? el("strong", { class: "aktiv" }, d.name) : null, el("button", { class: "neben", "aria-expanded": String(erzNetz), onclick: () => { erzNetz = !erzNetz; formStand = {}; zeichne(); } }, erzNetz ? L("Dienste ausblenden", "Hide services") : L("Dienste ansehen", "Show services"))));
  const zeigeNetz = erzNetz || !!wartet || id && !pc && !bereit;
  return [el("p", {}, L("Woher soll der Storyteller seine Geschichten nehmen?", "Where should the storyteller take its stories from?")),
    el("div", { class: "wege" }, crewWeg, pcWeg, netz),
    ...(zeigeNetz ? [el("div", { class: "wege innen" },
      weg("literouter", L("LiteRouter mit eigenem Schlüssel", "LiteRouter with your own key"), L("Laut Anbieter bis zu 200 kostenlose Anfragen pro Stunde, dazu ein Tageslimit je Modell. Deine Texte können zum Trainieren von KI genutzt werden, gib nichts Persönliches ein.", "Up to 200 free requests per hour according to the provider, plus a daily limit per model. Your texts may be used to train AI, do not enter anything personal."), L("Jetzt einrichten", "Set up now"), () => nimm("literouter")),
      weg("openrouter", L("Mit OpenRouter anmelden", "Sign in with OpenRouter"), L("Mit Google oder E-Mail anmelden, den Rest macht Wingvox. Etwa 50 Anfragen am Tag, das reicht nur für einen kurzen Spielabend.", "Sign in with Google or email, Wingvox does the rest. About 50 requests a day, enough for a short evening only."), L("Jetzt anmelden", "Sign in now"), () => aktion("anmelden", { erzaehler: true })),
      weg("chatgpt", L("Mit ChatGPT-Abo", "With a ChatGPT plan"), chatgptText(), L("Weiter mit ChatGPT", "Continue with ChatGPT"), () => chatgptHinweise(true))),
      id === "literouter" ? genauer : null,
      el("h3", { class: "abstand", id: "erzAndere" }, L("Weitere Dienste mit eigenem Schlüssel", "More services with your own key")),
      el("p", {}, L("Klicke einen an. Darunter steht dann Schritt für Schritt, wie du den Zugang bekommst.", "Click one. Below you then see step by step how to get access.")),
      el("div", { class: "dienste kacheln", role: "radiogroup", "aria-labelledby": "erzAndere" }, ...dienste.filter(a => !karten.includes(a.id)).sort((a, b) => a.name.localeCompare(b.name)).map(knopf)),
      id === "literouter" ? null : genauer,
      eigenerHinweis(),
      d && !andere && id !== "chatgpt" ? el("details", { class: "abstand", open: erzMehr, ontoggle: ev => { erzMehr = ev.target.open; } }, el("summary", {}, L("Eigener API-Schlüssel oder anderes Modell für ", "Your own API key or other model for ") + d.name), ...teile) : null] : [])].filter(Boolean);
}

// Oeffnet die KI-Seite gleich mit der passenden Auswahl.
const zurKI = teil => { offenerTeil = teil; formStand = {}; wechsle("ki"); };

// Eine Karte je Rolle: Wer denkt womit, und ein Knopf zum Ändern.
function rolle(id, titel, wofuer, womit, gut, ...knoepfe) {
  const auf = offenerTeil === id;
  return el("section", { class: "rolle" + (auf ? " auf" : "") }, el("h2", {}, titel), el("p", {}, wofuer), el("strong", { class: gut ? "aktiv" : "" }, womit),
    el("div", { class: "reihe" }, ...knoepfe.filter(Boolean)));
}
const aendern = (id, text) => el("button", { class: "neben", "aria-expanded": String(offenerTeil === id), onclick: () => { offenerTeil = offenerTeil === id ? "" : id; formStand = {}; zeichne(); } }, offenerTeil === id ? L("Fertig", "Done") : text || L("Ändern", "Change"));
function storytellerRolle() {
  const e = S.einstellungen, lokal = e.anbieter === "ollama", id = e.erzaehlerAnbieter, zu = gesperrt(), wofuer = L("Erzählt die Geschichte im Spiel und vergibt Aufträge.", "Tells the story in game and hands out missions.");
  if (!e.storyteller) return rolle("story", "Storyteller", wofuer, L("Ausgeschaltet", "Switched off"), false, el("button", { class: "haupt", disabled: zu, onclick: () => speichere({ storyteller: true }) }, L("Einschalten", "Switch on")));
  const womit = !lokal ? L("Nutzt dieselbe KI wie deine Crew", "Uses the same AI as your crew") : !e.erzaehlerBereit ? L("Nutzt die KI deiner Crew", "Uses your crew’s AI") : id === "pc" ? L("Eigenes großes Modell auf deinem PC", "Its own large model on your PC") : (S.anbieter.find(a => a.id === id) || {}).name + (S.erzGrenze ? L(`, heute ${S.erzHeute} von etwa ${S.erzGrenze} Anfragen`, `, ${S.erzHeute} of about ${S.erzGrenze} requests today`) : "");
  return rolle("story", "Storyteller", wofuer, womit, true, lokal ? aendern("story") : null, el("button", { class: "neben", disabled: zu, onclick: () => { if (offenerTeil === "story") offenerTeil = ""; speichere({ storyteller: false }); } }, L("Ausschalten", "Switch off")));
}

// Ein Satz je Dienst, damit niemand erst jede Webseite oeffnen muss.
const dienstKurz = id => ({
  cloudflare: L("Jeden Tag ein begrenztes kostenloses Kontingent", "A limited free allowance every day"),
  literouter: L("Viele kostenlose Anfragen pro Stunde, Texte können zum Trainieren genutzt werden", "Many free requests per hour, texts may be used for training"),
  cerebras: L("Testguthaben für 30 Tage, braucht eine Zahlungsart", "Trial credit for 30 days, needs a payment method"),
  "openrouter-guthaben": L("Kostet Guthaben, größte Auswahl an Modellen", "Uses paid credits, largest choice of models"),
  deepseek: L("Kostet Guthaben", "Uses paid credits"),
  huggingface: L("Kostet Guthaben oder ein PRO-Abo", "Uses paid credits or a PRO subscription"),
  chatgpt: L("Über dein bezahltes ChatGPT-Abo", "Through your paid ChatGPT plan"),
  custom: L("Selbst eingetragen, auf eigene Gefahr", "Entered by yourself, at your own risk"),
})[id] || "";

// Vor der Anmeldung stehen alle Hinweise, erst die Zustimmung schaltet sie frei.
function chatgptHinweise(erz) {
  const d = $("hilfe"), ja = el("input", { type: "checkbox" }), punkt = (titel, text) => el("li", {}, el("strong", {}, titel), el("p", {}, text));
  const weiter = el("button", { class: "haupt", disabled: true, onclick: () => { d.close(); melde(null); aktion("anmelden", { dienst: "chatgpt", erzaehler: erz }); } }, L("Weiter mit ChatGPT", "Continue with ChatGPT"));
  ja.onchange = () => { weiter.disabled = !ja.checked; };
  d.replaceChildren(el("h2", { id: "hilfeTitel" }, L("Dein ChatGPT-Abo in Wingvox nutzen", "Use your ChatGPT plan in Wingvox")), el("p", {}, L("Sieben Hinweise vorab. Scrolle bis zum Ende.", "Seven notes first. Scroll to the end.")),
    el("div", { class: "neues hinweise", tabindex: "0" }, el("ul", { class: "erste" },
      punkt(L("Nur mit bezahltem Abo", "Paid plan only"), L("Du brauchst ChatGPT Plus oder Pro. Mit dem kostenlosen Konto geht es nicht. Wingvox selbst kostet nichts.", "You need ChatGPT Plus or Pro. It does not work with the free account. Wingvox itself costs nothing.")),
      punkt(L("Es zählt auf dein Limit", "It counts towards your limit"), L("Jede Anfrage der Crew verbraucht etwas von deinem Abo-Limit. Bei Plus gilt es für fünf Stunden und für ChatGPT und alle verbundenen Programme zusammen. Ist es erreicht, macht die Crew Pause. Hast du bei ChatGPT zusätzliches Guthaben, kann auch das verbraucht werden. Ein eigenes Limit für Wingvox stellst du in den ChatGPT-Einstellungen unter Nutzung ein.", "Every request of the crew uses some of your plan limit. With Plus it covers five hours and is shared by ChatGPT and all connected apps. When it is reached, the crew pauses. If you have extra credits at ChatGPT, they may be used as well. You can set a separate limit for Wingvox in your ChatGPT settings under Usage.")),
      punkt(L("Die Crew fragt von selbst", "The crew asks by itself"), L("Solange sie verbunden ist, schickt sie auch dann Anfragen, wenn du gerade nichts sagst. Trennst du die Crew, hört das auf.", "While connected it sends requests even when you are not saying anything. Disconnect the crew and it stops.")),
      punkt(L("Das geht an OpenAI", "This goes to OpenAI"), L("Deine Funksprüche, Spieldaten und Bilder vom Spiel, wenn die Crew hinschaut. Sag nichts Persönliches. Was OpenAI damit macht, steht in den Regeln von OpenAI und in deinen Datenschutz-Einstellungen bei ChatGPT.", "Your radio messages, game data and pictures of the game, when the crew looks at it. Do not say anything personal. What OpenAI does with it is explained in OpenAI’s rules and in your privacy settings at ChatGPT.")),
      punkt(L("Das bekommt Wingvox", "This is what Wingvox receives"), L("Den Zugang zu deinem Abo, dazu Name und E-Mail. Name und E-Mail speichert Wingvox nicht. Der Zugang liegt verschlüsselt nur auf diesem PC, der Autor bekommt nichts davon.", "Access to your plan, plus name and email. Wingvox does not store name and email. The access is stored encrypted on this PC only, the author receives none of it.")),
      punkt(L("Deine Verantwortung", "Your responsibility"), L("Nutze nur dein eigenes Konto und beachte die Bedingungen und die Altersgrenze von OpenAI. Wingvox ist ein inoffizielles Hobby-Projekt und wird von OpenAI weder angeboten noch unterstützt. OpenAI kann diesen Zugang jederzeit ändern oder beenden.", "Use only your own account and follow OpenAI’s terms and age limit. Wingvox is an unofficial hobby project and is neither offered nor supported by OpenAI. OpenAI can change or end this access at any time.")),
      punkt(L("Jederzeit abmelden", "Sign out at any time"), L("Hier unter KI mit „Abmelden“ oder in den ChatGPT-Einstellungen.", "Here under AI with “Sign out” or in your ChatGPT settings.")))),
    el("p", {}, el("button", { class: "verweis", onclick: () => { datenschutzZeigen(); d.addEventListener("close", () => chatgptHinweise(erz), { once: true }); } }, L("Datenschutz von Wingvox", "Privacy in Wingvox")), " ", el("button", { class: "verweis", onclick: () => aktion("chatgptRegeln") }, L("Regeln von OpenAI", "OpenAI’s rules"))),
    el("label", { class: "schalter risiko" }, ja, el("span", {}, L("Ich habe alle Hinweise gelesen, nutze mein eigenes Konto auf eigenes Risiko und erlaube Wingvox, auch von selbst Anfragen über mein ChatGPT-Abo zu schicken.", "I have read all notes, use my own account at my own risk and allow Wingvox to send requests through my ChatGPT plan, also by itself."))),
    el("div", { class: "reihe" }, weiter, el("button", { class: "neben", onclick: () => d.close() }, L("Abbrechen", "Cancel"))));
  d.showModal();
}
// Einmal nach der ersten Anmeldung, so will es OpenAI.
let chatgptGezeigt = false;
function chatgptWillkommen() {
  const d = $("hilfe");
  if (!S.einstellungen.chatgptNeu || chatgptGezeigt || d.open) return;
  chatgptGezeigt = true;
  d.replaceChildren(el("h2", { id: "hilfeTitel" }, L("Du nutzt jetzt dein ChatGPT-Abo", "You’re using your ChatGPT plan")),
    el("p", {}, L("Anfragen deiner Crew laufen über dein ChatGPT-Abo. Die Nutzung verwaltest du in den ChatGPT-Einstellungen.", "Requests of your crew use your ChatGPT plan. Manage usage in your ChatGPT settings.")),
    el("div", { class: "reihe" }, el("button", { class: "haupt", onclick: () => d.close() }, L("Verstanden", "Got it")), el("button", { class: "neben", onclick: () => aktion("chatgptNutzung") }, L("Nutzung verwalten", "Manage usage"))));
  d.addEventListener("close", () => aktion("chatgptGelesen"), { once: true });
  d.showModal();
}
const chatgptText = () => L("Für Spieler mit bezahltem ChatGPT-Abo (Plus oder Pro). Du meldest dich im Browser an und brauchst keinen Schlüssel. Jede Anfrage zählt auf das Limit deines Abos.", "For players with a paid ChatGPT plan (Plus or Pro). You sign in with your browser and need no key. Every request counts towards the limit of your plan.");
const chatgptAbmelden = async () => { const r = await aktion("chatgptAbmelden"); if (r) melde(r, true); };
const chatgptKonto = zu => el("div", { class: "reihe" }, el("button", { class: "neben", onclick: () => aktion("chatgptNutzung") }, L("Nutzung verwalten", "Manage usage")), el("button", { class: "neben", disabled: zu, onclick: chatgptAbmelden }, L("Abmelden", "Sign out")));

const eigenerHinweis = () => el("p", { class: "eigen" }, L("Du hast schon einen Zugang zu einer anderen KI? ", "You already have access to another AI? "), el("button", { class: "verweis", onclick: eigeneKi }, L("Eigene KI einbinden", "Add your own AI")));
const eigeneZeile = modell => zeile(L("Eigene KI", "Your own AI"), el("button", { class: "neben", onclick: eigeneKi }, L("Ansehen und ändern", "View and change")), [S.einstellungen.basisUrl, modell].filter(Boolean).join(", "));
// Hier traegt jeder selbst einen Dienst ein, den Wingvox nicht anleitet.
function eigeneKi() {
  const e = S.einstellungen, d = $("hilfe"), nurStory = e.anbieter === "ollama", drin = e.anbieter === "custom" || e.erzaehlerAnbieter === "custom", zu = gesperrt();
  const feld = (id, wert, platz, art = "text") => el("input", { id, type: art, value: wert || "", placeholder: platz, autocomplete: "off", spellcheck: "false", disabled: zu });
  const adresse = feld("eigenAdresse", e.basisUrl, "https://…/v1"), modell = feld("eigenModell", e.anbieter === "custom" ? e.modell : e.erzaehlerAnbieter === "custom" ? e.erzaehlerModell : "", L("Genau wie beim Anbieter geschrieben", "Exactly as the provider writes it"));
  const schluessel = feld("eigenSchluessel", "", drin && e.verbunden.includes("custom") ? L("Gespeichert. Zum Ändern neu einfügen", "Saved. Paste again to change it") : L("Vom Anbieter kopieren und hier einfügen", "Copy it from the provider and paste it here"), "password");
  const wer = nurStory ? el("select", { id: "eigenWer", disabled: zu }, el("option", { value: "story" }, L("Nur der Storyteller, die Crew bleibt auf deinem PC", "Only the storyteller, the crew stays on your PC")), el("option", { value: "alle" }, L("Crew und Storyteller", "Crew and storyteller"))) : null;
  const risiko = el("input", { type: "checkbox", disabled: zu }), meldet = el("p", { class: "eigenfehler", role: "alert" });
  const sichern = async () => {
    const url = adresse.value.trim().replace(/\/+(chat\/completions\/*)?$/, ""), name = modell.value.trim(), key = schluessel.value.trim(), falsch = (text, wo) => { meldet.textContent = text; wo.focus(); };
    if (!/^(https:\/\/[^\s/?#@]+|http:\/\/(localhost|127\.0\.0\.1)(:\d+)?)(\/[^\s?#]*)?$/i.test(url)) return falsch(L("Die Adresse muss mit https:// beginnen, zum Beispiel https://anbieter.de/v1.", "The address has to start with https://, for example https://provider.com/v1."), adresse);
    if (!name) return falsch(L("Trage den Namen des Modells ein.", "Enter the name of the model."), modell);
    if (!risiko.checked) return falsch(L("Bestätige zuerst, dass du die Bedingungen geprüft hast.", "First confirm that you have checked the terms."), risiko);
    const story = wer && wer.value === "story", patch = story ? { erzaehlerAnbieter: "custom", basisUrl: url, erzaehlerModell: name } : { anbieter: "custom", basisUrl: url, modell: name };
    if (key) patch[story ? "erzaehlerSchluessel" : "schluessel"] = key;
    melde(null); meldet.textContent = "";
    if (!await speichere(patch)) { meldet.textContent = meldung ? meldung.text : L("Das hat nicht geklappt.", "That did not work."); return; }
    d.close(); formStand = {}; kiPruefen();
  };
  d.replaceChildren(el("h2", { id: "hilfeTitel" }, L("Eigene KI einbinden", "Add your own AI")),
    el("p", {}, L("Hier trägst du jeden KI-Dienst ein, der eine OpenAI-kompatible Schnittstelle hat. Adresse, Modellname und Schlüssel stehen auf der Webseite deines Anbieters. Das Modell muss Werkzeuge benutzen können („Tools“ oder „Function Calling“), sonst kann die Crew keine Befehle ausführen.", "Enter any AI service here that has an OpenAI-compatible interface. You find the address, model name and key on your provider’s website. The model has to be able to use tools (“tools” or “function calling”), otherwise the crew cannot carry out orders.")),
    ...[zu && el("p", { class: "gesperrt" }, L("Trenne zuerst die Crew, dann kannst du das ändern.", "Disconnect the crew first, then you can change this.")), wer && zeile(L("Für wen", "For whom"), wer), zeile(L("Adresse", "Address"), adresse), zeile(L("Modell", "Model"), modell), zeile(L("Schlüssel", "Key"), schluessel, L("Bleibt leer, wenn dein Dienst keinen braucht. Er geht nur an die Adresse oben.", "Leave empty if your service needs none. It is only sent to the address above."))].filter(Boolean),
    el("label", { class: "schalter risiko" }, risiko, el("span", {}, L("Ich habe die Bedingungen meines Anbieters geprüft und nutze diese KI auf eigenes Risiko.", "I have checked my provider’s terms and use this AI at my own risk."), el("small", {}, L("Wingvox prüft selbst eingetragene Dienste nicht. Deine Funksprüche, Spieldaten und Bilder vom Spiel, wenn die Crew hinschaut, gehen an die Adresse oben. Kosten und Altersgrenze bestimmt der Anbieter.", "Wingvox does not check services you enter yourself. Your radio messages, game data and pictures of the game, when the crew looks at it, go to the address above. The provider sets costs and age limit.")))),
    meldet, el("div", { class: "reihe" }, el("button", { class: "haupt", disabled: zu, onclick: sichern }, L("Speichern und prüfen", "Save and check")), el("button", { class: "neben", onclick: () => d.close() }, L("Schließen", "Close"))));
  d.showModal();
}

function kiSeite() {
  const e = S.einstellungen, d = dienst();
  if (e.anbieter === "openrouter-guthaben") holeOrModelle();
  form("ki", [e.storyteller, S.fehler, S.grenze, S.erzGrenze, e.openrouterLimit, e.openrouterEcht, (orModelle || []).length, S.warte, S.warteErz, S.erzHeute, e.erzaehlerAnbieter, e.erzaehlerModell, e.erzaehlerPCModell, e.erzaehlerPCPassend, e.erzaehlerBereit, e.erzaehlerPC, e.erzaehlerPCRat, S.erfolg, e.verbunden, e.anbieter, e.schluesselGesetzt, e.modell, e.basisUrl, e.leise, e.kontext, e.sparModus, e.fallbackLokal, e.bildschirm, S.empfehlung, S.pcGeprueft, S.passtLokal, d.modelle, S.lokalLaeuft && [S.lokalProzent, S.lokalText], S.testLaeuft, S.testText], () => {
    const zu = gesperrt() || S.lokalLaeuft, lokal = e.anbieter === "ollama";
    const wahl = a => el("button", { role: "radio", "aria-checked": String(a.id === e.anbieter), disabled: zu, onclick: () => a.id === "custom" ? eigeneKi() : a.id === "chatgpt" && !e.verbunden.includes("chatgpt") ? chatgptHinweise(false) : speichere({ anbieter: a.id }) }, a.name);
    const ist = (a, art) => art === "lokal" ? a.id === "ollama" : art === "frei" ? a.kostenlos && a.id !== "ollama" : !a.kostenlos && a.id !== "ollama";
    const gruppe = (titel, art) => [el("h2", {}, titel), el("div", { class: "dienste", role: "radiogroup", "aria-label": titel }, ...S.anbieter.filter(a => ist(a, art)).map(wahl))];
    const m = d.modelle.find(x => x.id === e.modell) || d.modelle.find(x => x.empfohlen) || d.modelle[0];
    const liste = el("select", { disabled: zu, onchange: ev => speichere({ modell: ev.target.value }) },
      ...(lokal ? [] : [el("option", { value: "" }, L("Automatisch wählen", "Choose automatically"))]),
      ...(!lokal && e.modell && !d.modelle.some(x => x.id === e.modell) ? [el("option", { value: e.modell, selected: true }, e.modell)] : []),
      ...d.modelle.map(x => el("option", { value: x.id, selected: lokal ? x === m : x.id === e.modell }, x.name + (x.eigen ? L(" (von dir geladen)", " (downloaded by you)") : x.installiert ? L(" (installiert)", " (installed)") : ""))));
    const fertig = kiFertig();
    const kopfTeil = [el("h1", {}, fertig ? L("Deine KI", "Your AI") : L("Womit soll deine Crew denken?", "What should your crew think with?")),
      el("p", {}, fertig ? L("Alles ist eingerichtet. Du musst hier nichts ändern.", "Everything is set up. You do not have to change anything here.") : L("Such dir einen Weg aus, mehr brauchst du nicht. Ändern kannst du ihn jederzeit.", "Pick one way, that is all you need. You can change it at any time.")),
      sperrText()];
    const geht = id => id === "ollama" ? lokal && lokalDa : e.verbunden.includes(id), wartet = !S.warteErz && S.warte;
    const weg = (id, titel, text, ...rest) => el("div", { class: "weg" + (e.anbieter === id && geht(id) ? " benutzt" : "") }, el("div", {}, el("h2", {}, titel), el("p", {}, text), id === "ollama" ? null : ab18(id)), el("div", { class: "tat" }, ...rest));
    const aktivOder = (id, knopf) => e.anbieter === id && geht(id) ? el("strong", { class: "aktiv" }, L("In Benutzung", "In use")) : geht(id) ? el("button", { class: "haupt", disabled: zu, onclick: () => speichere({ anbieter: id }) }, L("Benutzen", "Use")) : knopf;
    const lokalDa = lokalStand().da;
    const wege = [
      weg("openrouter", L("Mit OpenRouter anmelden", "Sign in with OpenRouter"), L("Es öffnet sich eine Webseite. Melde dich dort mit Google oder deiner E-Mail an und bestätige. Den Rest macht Wingvox. ", "A web page opens. Sign in there with Google or your email and confirm. Wingvox does the rest. ") + orReicht(),
        wartet === "openrouter" ? el("button", { class: "neben", onclick: () => aktion("abbrechen") }, L("Wartet auf dich, abbrechen", "Waiting for you, cancel")) : aktivOder("openrouter", el("button", { class: "haupt", disabled: zu, onclick: () => { melde(null); aktion("anmelden"); } }, L("Jetzt anmelden", "Sign in now")))),
      weg("ollama", L("Auf deinem eigenen PC", "On your own PC"), L("Kostenlos und ohne Konto. Deine Gespräche bleiben auf deinem PC. Ein Klick lädt alles und richtet es ein, danach kannst du spielen. Es fallen nur deine Stromkosten an. ", "Free and without an account. Your conversations stay on your PC. One click downloads and sets up everything, then you can play. You only pay for your electricity. ") + (kiFertig() || !S.pcGeprueft ? S.empfehlung : ""),
        S.lokalLaeuft ? el("div", {}, balken(), el("p", {}, S.lokalText)) : lokal && lokalDa ? el("strong", { class: "aktiv" }, L("In Benutzung", "In use"))
          : el("button", { class: "haupt", disabled: zu, onclick: lokalNehmen }, lokalDa ? L("Benutzen", "Use") : L("Herunterladen", "Download")))];
    wege.unshift(wege.pop());
    wege.push(weg("chatgpt", L("Mit ChatGPT-Abo", "With a ChatGPT plan"), chatgptText(),
      wartet === "chatgpt" ? el("button", { class: "neben", onclick: () => aktion("abbrechen") }, L("Wartet auf dich, abbrechen", "Waiting for you, cancel")) : aktivOder("chatgpt", el("button", { class: "haupt", disabled: zu, onclick: () => chatgptHinweise(false) }, L("Weiter mit ChatGPT", "Continue with ChatGPT")))));
    const reserve = e.verbunden.some(id => id !== e.anbieter && !(lokal && id === e.erzaehlerAnbieter) && S.anbieter.some(a => a.id === id && a.kostenlos)) || (e.verbunden.length && e.fallbackLokal && lokalDa);
    const oeffnen = async id => { alleDienste = true; formStand = {}; if (id !== e.anbieter) await speichere({ anbieter: id }); zeichne(); $("feinheiten")?.scrollIntoView(); };
    const weitere = [el("h2", { class: "abstand", id: "kiAndere" }, L("Weitere Dienste mit eigenem Schlüssel", "More services with your own key")),
      el("p", {}, L("Klicke einen an. Darunter steht dann, wie du den Zugang bekommst.", "Click one. Below you then see how to get access.")),
      el("div", { class: "dienste kacheln", role: "radiogroup", "aria-labelledby": "kiAndere" }, ...S.anbieter.filter(a => !["openrouter", "ollama", "custom", "chatgpt"].includes(a.id)).sort((a, b) => a.name.localeCompare(b.name)).map(a => el("button", { role: "radio", "aria-checked": String(a.id === e.anbieter), disabled: zu, onclick: () => oeffnen(a.id) }, el("strong", {}, a.id.startsWith("openrouter") ? a.name : a.name.replace(/ \(.*\)$/, "")), el("small", {}, dienstKurz(a.id)))))];
    // Steht die KI, zeigt die Seite nur noch zwei Karten: Crew und Storyteller.
    const jetzt = fertig ? el("div", { class: "rollen" },
      rolle("crew", "Crew", L("Spricht mit dir im Funk und steuert deine Schiffe.", "Talks to you on the radio and flies your ships."), lokal ? L("KI auf deinem PC", "AI on your PC") + (m ? ": " + m.name.replace(/[,(].*$/, "").trim() : "") : d.name + (e.modell ? ": " + e.modell : ""), true,
        aendern("crew"), el("button", { class: "neben", disabled: S.lokalLaeuft || (lokal && gesperrt()), onclick: kiPruefen }, L("Jetzt prüfen", "Check now"))),
      storytellerRolle()) : null;
    const reserveText = el("p", { class: "reserve" }, reserve ? L("Reserve steht bereit: Macht ein Dienst Pause, springt automatisch der nächste ein.", "Backup is ready: if one service pauses, the next one takes over automatically.") : L("Du kannst auch zwei Wege einrichten. Macht einer Pause, springt automatisch der andere ein.", "You can also set up two of these. If one pauses, the other takes over automatically."));
    const andereWege = [el("div", { class: "wege" }, ...wege.filter(Boolean)), ...weitere, eigenerHinweis()];
    const teilCrew = offenerTeil === "crew" || !!wartet, teilStory = lokal && e.storyteller && (offenerTeil === "story" || !!S.warteErz || (e.erzaehlerAnbieter && !e.erzaehlerBereit));
    const einfach = [S.erfolg ? el("p", { class: "ergebnis gut" }, S.erfolg) : null, jetzt,
      fertig && S.lokalLaeuft && !teilStory ? el("div", { class: "abstand" }, balken(), el("p", {}, S.lokalText)) : null,
      fertig && !lokal ? ab18(d.id.startsWith("openrouter") ? "openrouter" : d.id) : null,
      e.anbieter === "chatgpt" && e.schluesselGesetzt ? el("div", { class: "pruefung" }, el("p", {}, L("Deine Crew nutzt dein ChatGPT-Abo.", "Using ChatGPT plan.")), chatgptKonto(zu)) : null,
      orLimit(),
      ...(!fertig ? [S.pcGeprueft ? rat() : null, ...andereWege] : teilCrew ? [el("h2", { class: "schritt" }, L("KI der Crew ändern", "Change the crew’s AI")), reserveText, ...andereWege] : []),
      ...(fertig && teilStory ? [el("h2", { class: "schritt" }, L("Storyteller ändern", "Change the storyteller")), ...erzaehlerTeil()] : [])];
    const auswahl = [...gruppe(L("Kostenlos mit eigenem Konto", "Free with your own account"), "frei"), ...gruppe(L("Lokal auf deinem PC", "Locally on your PC"), "lokal"), ...gruppe(L("Bezahlt oder eigene KI", "Paid or your own AI"), "bezahlt")];
    const teile = [el("h2", {}, d.name), el("p", {}, d.kosten), lokal ? null : ab18(d.id.startsWith("openrouter") ? "openrouter" : d.id)].filter(Boolean);
    if (lokal) {
      teile.push(el("p", { style: "margin:8px 0 14px;color:var(--ring)" }, S.empfehlung), zeile(L("Modell", "Model"), liste, m && m.hinweis),
        zeile(L("Läuft auf", "Runs on"), el("select", { disabled: zu, onchange: ev => speichere({ leise: ev.target.value === "1" }) }, el("option", { value: "1", selected: e.leise }, L("Prozessor, sehr langsam", "Processor, very slow")), el("option", { value: "0", selected: !e.leise }, L("Grafikkarte", "Graphics card"))), L("Auf dem Prozessor kann eine Antwort Minuten dauern.", "On the processor an answer can take minutes.")),
        zeile(L("Gedächtnis im Gespräch", "Memory in the talk"), el("select", { disabled: zu, onchange: ev => speichere({ kontext: +ev.target.value }) }, ...[[0, L("Automatisch", "Automatic")], [16384, "16K"], [32768, "32K"], [65536, "64K"]].map(([v, t]) => el("option", { value: v, selected: v === e.kontext }, t))), L("Kontextgröße der lokalen KI. Mehr heißt: Sie erinnert sich an mehr Sätze, braucht aber mehr Grafikspeicher. Ruckelt das Spiel, stell es zurück auf Automatisch.", "Context size of the local AI. More means it remembers more sentences but needs more graphics memory. If the game stutters, set it back to automatic.")));
      if (d.modelle.some(x => x.installiert)) teile.push(zeile(L("Vergleichen", "Compare"), el("button", { class: "neben", style: "justify-self:start", disabled: zu, onclick: modelleVergleichen }, L("Bestes Modell finden", "Find the best model")), L("Testet die geladenen Modelle mit nachgestellten Funkaufgaben. Starte vorher das Spiel, dann siehst du auch das Tempo daneben.", "Tests the downloaded models with simulated radio tasks. Start the game first to see the speed next to it.")));
      if (S.lokalLaeuft) teile.push(balken(), el("p", {}, S.lokalText));
      else if (!m.eigen) teile.push(zeile(L("Einrichten", "Set up"), el("div", { class: "reihe" }, el("button", { class: "haupt", disabled: zu, onclick: () => ladeLokal(m.id) }, m.installiert ? L("Prüfen und reparieren", "Check and repair") : L("Herunterladen und einrichten", "Download and set up"))), m.installiert ? null : L("Lädt Ollama und das Modell. Beende vorher das Spiel.", "Downloads Ollama and the model. Close the game first.")));
    } else if (e.anbieter === "custom") teile.push(eigeneZeile(e.modell));
    else if (e.anbieter === "chatgpt") {
      teile.push(zeile(L("ChatGPT-Abo", "ChatGPT plan"), e.schluesselGesetzt ? chatgptKonto(zu) : el("button", { class: "haupt", disabled: zu, onclick: () => chatgptHinweise(false) }, L("Weiter mit ChatGPT", "Continue with ChatGPT")), e.schluesselGesetzt ? L("Deine Crew nutzt dein ChatGPT-Abo.", "Using ChatGPT plan.") : d.anleitung));
      if (e.schluesselGesetzt) teile.push(zeile(L("Modell", "Model"), liste, L("Automatisch heißt: das kleinste Modell, es schont dein Limit.", "Automatic means the smallest model, it saves your limit.")));
    }
    else {
      const nimm = text => { formStand = {}; melde(null); aktion("schluessel", { text, dienst: d.id }); };
      const feld = (id, platz) => el("input", { id, type: "password", autocomplete: "off", disabled: zu, placeholder: e.schluesselGesetzt ? L("Gespeichert. Zum Ändern neu einfügen", "Saved. Paste again to change it") : platz });
      const holen = d.hatLink ? el("button", { class: "neben", disabled: zu, onclick: () => { melde(null); aktion("schluesselHolen", { dienst: d.id }); } }, L("1. Webseite öffnen", "1. Open web page")) : null;
      if (d.id === "cloudflare") {
        const senden = () => { const [k, t] = ["cfKonto", "cfToken"].map(i => $(i).value.trim()); if (k && t) { $("cfToken").blur(); nimm(k + ":" + t); } };
        const konto = feld("cfKonto", "Account ID"), token = feld("cfToken", "API Token");
        konto.type = "text"; konto.onchange = token.onchange = senden;
        teile.push(zeile("Account ID", el("div", { class: "reihe" }, konto, holen), d.anleitung), zeile("API Token", token));
      } else {
        const ein = feld("schluessel", L("Oder hier einfügen", "Or paste it here"));
        ein.onchange = () => { const v = ein.value.trim(); if (v) { ein.value = ""; ein.blur(); nimm(v); } };
        teile.push(zeile(L("Schlüssel", "Key"), el("div", { class: "reihe" }, holen,
          el("button", { class: "neben", disabled: zu, onclick: () => { formStand = {}; melde(null); aktion("einfuegen", { dienst: d.id }); } }, holen ? L("2. Kopierten Schlüssel einfügen", "2. Paste copied key") : L("Kopierten Schlüssel einfügen", "Paste copied key")), ein),
          S.warte === d.id ? L("Wingvox wartet auf den Schlüssel. Sobald du ihn kopierst, geht es von selbst weiter.", "Wingvox is waiting for the key. As soon as you copy it, this continues by itself.") : d.anleitung));
      }
      teile.push(zeile(L("Modell", "Model"), liste));
      if (d.id === "openrouter-guthaben") {
        const suche = el("input", { list: "orListe", disabled: zu, autocomplete: "off", placeholder: L("Name eintippen, z. B. claude", "Type a name, e.g. claude") });
        suche.onchange = () => {
          const id = suche.value.trim();
          if (!id) return;
          if (orModelle?.length && !orModelle.some(x => x.id === id)) return melde(L(`„${id}“ gibt es bei den bezahlten Modellen nicht. Wähle einen Namen aus der Liste.`, `“${id}” is not one of the paid models. Choose a name from the list.`));
          suche.value = ""; suche.blur(); melde(null); speichere({ modell: id });
        };
        teile.push(zeile(L("Anderes Modell", "Other model"), el("div", {}, suche, el("datalist", { id: "orListe" }, ...(orModelle || []).map(x => el("option", { value: x.id }, x.name)))), orModelle?.length ? L(`${orModelle.length} bezahlte Modelle zur Auswahl. Sie können alle Befehle geben.`, `${orModelle.length} paid models to choose from. All of them can give orders.`) : L("Die Liste wird geladen.", "The list is loading.")));
      }
    }
    teile.push(zeile(L("Verbindung", "Connection"), el("div", { class: "reihe" }, el("button", { class: "neben", disabled: zu || S.testLaeuft, onclick: () => aktion("testen") }, S.testLaeuft ? L("Teste …", "Testing …") : L("Verbindung testen", "Test connection"))), L("Prüft KI und Spiel zusammen.", "Checks the AI and the game together.")));
    if (S.testText) teile.push(el("p", { class: "ergebnis" }, S.testText));
    if (!lokal) teile.push(el("div", { class: "gruppen" }, schalter("fallbackLokal", L("Bei Tageslimit lokal weiterfunken", "Continue locally at the daily limit"), L("Braucht ein eingerichtetes lokales Modell.", "Needs a local model that is set up."))));
    return [...kopfTeil, ...einfach, fertig ? sparKarte() : null, el("details", { id: "feinheiten", open: alleDienste, ontoggle: ev => { alleDienste = ev.target.open; } }, el("summary", {}, L("Für Fortgeschrittene: Modelle, Schlüssel, Verbindung testen", "Advanced: models, keys, connection test")), el("div", { class: "kiraster" }, el("div", {}, ...auswahl), el("div", {}, ...teile)))];
  });
}

const bericht = async frage => { const t = await aktion("bericht", { frage }); if (t) melde(t, true); };
const tatzeile = ([titel, tat, text]) => el("div", { class: "tatzeile" }, el("button", { class: "neben", onclick: tat }, titel), el("span", {}, text));
function optionenSeite() {
  const e = S.einstellungen;
  form("optionen", [S.grenze, e.sparModus, e.anbieter, e.erzaehlerBereit, e.autostart, e.autoUpdate, e.bildschirm, e.spielOrdner, S.version], () => [
    el("h1", {}, L("Einstellungen", "Settings")), el("p", {}, L("Änderungen gelten sofort.", "Changes apply immediately.")),
    zeile(L("Sprache", "Language"), el("select", { onchange: ev => speichere({ sprache: ev.target.value }) }, el("option", { value: "de", selected: e.sprache !== "en" }, "Deutsch"), el("option", { value: "en", selected: e.sprache === "en" }, "English"))),
    el("div", { class: "gruppen" },
      schalter("autostart", L("Crew automatisch verbinden", "Connect crew automatically"), L("Du startest nur das Spiel und lädst deinen Spielstand, den Rest macht Wingvox.", "You only start the game and load your save, Wingvox does the rest."), true),
      schalter("autoUpdate", L("Automatisch aktualisieren", "Update automatically"), L("Neue Versionen werden geprüft und beim Start eingespielt.", "New versions are verified and installed at startup."), true),
      schalter("bildschirm", L("Crew darf auf den Bildschirm schauen", "Crew may look at the screen"), L("Frag zum Beispiel „Was steht auf meinem Bildschirm?“ oder „Warum ist der Knopf grau?“. Die Crew liest dann, was dort steht. Bei einem KI-Dienst im Internet geht der Bildschirminhalt an diesen Dienst und kostet Token.", "Ask for example \"What is on my screen?\" or \"Why is the button grey?\". The crew then reads what is there. With an AI service on the internet the screen content goes to that service and costs tokens."))),
    sperrText(L("Den Blick auf den Bildschirm kannst du erst ändern, wenn die Crew getrennt ist.", "You can only change the screen setting while the crew is disconnected.")),
    el("h2", {}, L("Hilfe", "Help")),
    ...[[L("Problem finden", "Find the problem"), hilfeZeigen, L("Prüft KI und Spiel und sagt, was zu tun ist.", "Checks the AI and the game and says what to do.")],
      [L("Nach Updates suchen", "Check for updates"), async () => { const t = await aktion("updateSuchen"); if (t) melde(t, true); }, L("Du hast Version ", "You have version ") + S.version + "."],
      [L("Was ist neu?", "What is new?"), neuerungenZeigen, L("Zeigt, was diese Version besser macht.", "Shows what this version does better.")],
      ...(S.mitschnitt ? [[L("Protokolldatei öffnen", "Open log file"), () => aktion("protokollDatei"), L("Nur in Testversionen.", "Only in test versions.")]] : []),
      [L("Fehlerbericht speichern", "Save error report"), () => bericht(), L("Speichert auf deinem PC, was Wingvox zuletzt getan hat. Namen werden ersetzt. Gut für Fehlermeldungen, verschickt wird nichts.", "Saves on your PC what Wingvox did last. Names are replaced. Good for bug reports, nothing is sent.")],
      [L("Geladene KI-Modelle", "Downloaded AI models"), modelleZeigen, L("Zeigt, wie viel Platz sie belegen. Hier löschst du sie auch.", "Shows how much space they take. You can also delete them here.")],
      [L("Datenschutz ansehen", "Show privacy notice"), datenschutzZeigen, L("Welche Daten wohin gehen.", "Which data goes where.")],
      [L("Wingvox beenden", "Quit Wingvox"), () => aktion("beenden"), L("Trennt auch die Crew.", "Also disconnects the crew.")]
    ].map(tatzeile),
    el("details", { class: "selten" }, el("summary", {}, L("Selten gebraucht", "Rarely needed")),
    el("div", { class: "tatzeile" }, el("button", { class: "neben", onclick: eigeneKi }, L("Eigene KI einbinden", "Add your own AI")), el("span", {}, L("Für Dienste, die Wingvox nicht anleitet. Du nutzt sie auf eigenes Risiko.", "For services Wingvox gives no instructions for. You use them at your own risk."))),
    ...[
      [L("Gedächtnis löschen", "Delete memory"), async () => { const t = await aktion("vergessen"); if (t) melde(t, true); }, L("Die lokale KI merkt sich auf deinem PC, was du der Crew erzählst. Hier löschst du es.", "The local AI remembers on your PC what you tell the crew. Delete it here.")],
      [L("Fehlerbericht mit Namen", "Error report with names"), () => bericht("namen"), L("Wie oben, aber die Namen von Crew, Schiffen und Orten bleiben stehen.", "As above, but the names of crew, ships and places stay in.")],
      [L("Lizenzen ansehen", "Show licences"), lizenzenZeigen, L("Wingvox, eingebaute Teile und KI-Modelle.", "Wingvox, built-in components and AI models.")]
    ].map(tatzeile),
    zeile(L("Spielordner", "Game folder"), el("div", { class: "reihe" }, el("input", { id: "spielOrdner", value: e.spielOrdner, disabled: gesperrt(), placeholder: L("Wird automatisch gefunden", "Found automatically"), onchange: ev => speichere({ spielOrdner: ev.target.value.trim() }) })), L("Nur nötig, wenn Wingvox das Spiel nicht findet.", "Only needed if Wingvox cannot find the game."))),
    el("p", { style: "margin-top:28px;color:var(--leise);max-width:75ch" }, L("Wingvox ", "Wingvox ") + S.version + L(" ist ein kostenloses, inoffizielles Hobby-Projekt unter GPLv3 und steht in keiner Verbindung zum Entwickler von Galaxy Unwritten oder zu den KI-Anbietern. Alle genannten Produkt-, Firmen- und Markennamen gehören ihren jeweiligen Inhabern und dienen nur der Beschreibung. Verbrauch und Kosten beim KI-Dienst laufen über dein eigenes Konto. Die Preise stehen beim Anbieter. Ollama und die lokalen KI-Modelle lädt Wingvox auf deinen Wunsch direkt bei ihren Quellen. Sie gehören ihren Herstellern und stehen unter freien Lizenzen (MIT, Apache 2.0, OpenMDW).", " is a free, unofficial hobby project under GPLv3 and is not affiliated with the developer of Galaxy Unwritten or the AI providers. All product, company and brand names mentioned belong to their respective owners and are used for description only. Usage and costs at the AI service run on your own account. You find the prices at the provider. Wingvox downloads Ollama and the local AI models directly from their sources when you ask for it. They belong to their makers and are under free licences (MIT, Apache 2.0, OpenMDW).")), el("p", { style: "margin-top:12px;color:var(--leise);max-width:75ch" }, L("KI kann sich irren: Antworten, Tipps und Befehle der Crew können falsch sein. Du nutzt Wingvox auf eigenes Risiko und ohne Gewährleistung. Der Autor haftet nur für Vorsatz und darüber hinaus nur, wo das Gesetz es zwingend vorschreibt. Was du mit Wingvox und deinem KI-Konto machst, verantwortest du selbst. Das gilt auch für jede KI, die du selbst einträgst. Den Vertrag mit dem KI-Dienst schließt du, nicht der Autor.", "AI can be wrong: answers, tips and orders of the crew may be incorrect. You use Wingvox at your own risk and without warranty. The author is liable only for intent and beyond that only where the law makes it mandatory. You are responsible for what you do with Wingvox and your AI account. This also applies to any AI you enter yourself. The contract with the AI service is yours, not the author’s."))]);
}

function zeichne() {
  if (!S) return;
  document.documentElement.lang = S.einstellungen.sprache;
  kopf(); zeigeMeldung(); chatgptWillkommen();
  ({ bruecke, crew: crewSeite, ki: kiSeite, optionen: optionenSeite })[ansicht]();
}

$("hilfeKnopf").addEventListener("click", hilfeZeigen);
$("spielStart").addEventListener("click", spielStarten);
$("mitschnitt").addEventListener("click", () => aktion("mitschnitt"));
$("funkNeu").addEventListener("click", nachUnten);
$("funk").addEventListener("scroll", () => { const o = $("funk"); if (o.scrollHeight - o.scrollTop - o.clientHeight < 60) $("funkNeu").hidden = true; }, { passive: true });
// Ist das Fenster laenger nicht zu sehen, entlaedt Wingvox diese Seite. Vorher
// muss es wissen, wo sie stand und ob eine Eingabe angefangen ist.
const angefangen = () => [...document.querySelectorAll("#einladung,#probeText,input[type=password],input[list],dialog[open] input:not([type=checkbox])")].some(i => i.value !== i.defaultValue);
function ruhe() {
  const weg = document.hidden || !document.hasFocus();
  document.body.classList.toggle("ruht", weg);
  if (weg && S) aktion("ansicht", { text: ansicht, offen: angefangen() });
}
for (const [o, ereignis] of [[window, "blur"], [window, "focus"], [document, "visibilitychange"]]) o.addEventListener(ereignis, ruhe);
addEventListener("keydown", ev => { // wie im Browser gewohnt: Strg und + oder -
  const schritt = ev.ctrlKey && { "+": 1, "=": 1, "-": -1 }[ev.key];
  if (!schritt || !S) return;
  ev.preventDefault();
  setzeSchrift(Math.min(2, Math.max(0, S.einstellungen.schriftstufe + schritt)));
});
$("alles").addEventListener("change", zeichne);
$("probe").addEventListener("submit", async ev => {
  ev.preventDefault();
  const frage = $("probeText").value.trim();
  if (!frage || testAntwort) return;
  testAntwort = "…"; $("probe").querySelector("button").disabled = true; zeichne();
  const ok = await aktion("probefunk", { frage });
  testAntwort = null; $("probe").querySelector("button").disabled = false;
  if (ok) $("probeText").value = "";
  zeichne();
});
(function sterne() { // fester Sternenhimmel, bewusst sparsam
  let z = 7; const r = () => (z = z * 16807 % 2147483647) / 2147483647;
  for (let i = 0; i < 46; i++) { const c = document.createElementNS("http://www.w3.org/2000/svg", "circle"); c.setAttribute("cx", r() * 640); c.setAttribute("cy", r() * 380); c.setAttribute("r", .5 + r()); c.setAttribute("fill", "#A3B3DC"); $("sterne").append(c); }
})();
const strom = new EventSource("/strom?t=" + T);
strom.onmessage = ev => { S = Object.assign(S || {}, JSON.parse(ev.data)); for (const a of S.anbieter ||= []) a.modelle ||= []; S.piloten ||= []; S.protokoll ||= []; if (S.kiTest && $("kitest")) $("kitest").textContent = S.kiTest; if (erstesMal) { erstesMal = false; const zuletzt = new URLSearchParams(location.search).get("seite"); wechsle(seiten().some(([id]) => id === zuletzt) ? zuletzt : "bruecke"); if (S.neu) neuerungenZeigen(); } else zeichne(); };
setInterval(() => { if (S && !document.hidden && ansicht === "bruecke") monde(); }, 1000);
