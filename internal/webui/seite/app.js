"use strict";
const T = new URLSearchParams(location.search).get("t") || "";
const $ = id => document.getElementById(id);
let alleDienste = false;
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
function kopf() {
  const key = ansicht + S.einstellungen.sprache;
  if ($("nav").dataset.key !== key) {
    $("nav").dataset.key = key;
    $("nav").replaceChildren(...seiten().map(([id, name]) => el("button", { "aria-current": id === ansicht ? "page" : null, onclick: () => wechsle(id) }, name)));
  }
  setze("schrift", S.einstellungen.grosseSchrift ? L("Schrift kleiner", "Smaller text") : L("Schrift größer", "Larger text"));
  $("schrift").onclick = () => speichere({ grosseSchrift: !S.einstellungen.grosseSchrift });
  document.documentElement.classList.toggle("gross", S.einstellungen.grosseSchrift);
  if (ansicht !== "bruecke") $("haupt").hidden = gefuehrt;
  const b = $("haupt"), an = S.laeuft || S.startet;
  b.className = "haupt" + (an ? " stopp" : "");
  setze("haupt", S.stoppt ? L("Stoppt …", "Stopping …") : S.startet ? L("Abbrechen", "Cancel") : S.laeuft ? L("Crew trennen", "Disconnect crew") : L("Crew verbinden", "Connect crew"));
  b.disabled = S.stoppt || S.lokalLaeuft;
  b.onclick = () => { melde(null); aktion(an ? "stopp" : "start"); };
}

/* ---------- Bruecke ---------- */
const STUFEN = () => [
  ["anfrage", L("Nur auf Anfrage", "Only when asked"), L("Die Crew antwortet nur, wenn du sie ansprichst. Braucht am wenigsten KI-Anfragen. Von sich aus handelt sie dann auch nicht.", "The crew only answers when you speak to them. Uses the fewest AI requests. They will not act on their own either.")],
  ["selten", L("Selten", "Rarely"), L("Die Crew meldet Gefahr und Wichtiges und ist sonst still. Passt für lokale und kostenlose KI.", "The crew reports danger and important news and is quiet otherwise. Suits local and free AI.")],
  ["normal", L("Gesprächig", "Talkative"), L("Die Crew kommentiert öfter und redet auch untereinander. Braucht deutlich mehr KI-Anfragen.", "The crew comments more often and talks among themselves. Uses far more AI requests.")]];

function ort(i, n) { // Platz auf der gekippten Ringbahn, in Prozent
  const w = Math.PI * (0.78 - 2 * i / n), k = -14 * Math.PI / 180, x = 262 * Math.cos(w), y = 92 * Math.sin(w);
  return [(320 + x * Math.cos(k) - y * Math.sin(k)) / 6.4, (190 + x * Math.sin(k) + y * Math.cos(k)) / 3.8];
}
function monde() {
  const crew = S.einstellungen.crew.filter(Boolean);
  if (S.einstellungen.storyteller) crew.push("Storyteller");
  const n = Math.max(crew.length + (crew.length < 8 ? 1 : 0), 3), jetzt = Date.now();
  const liste = crew.map(name => {
    const p = S.piloten.find(p => p.name === name) || { status: "getrennt" };
    return { name, kl: p.fehler ? "fehler" : p.status, spricht: p.spruchAm && jetzt - p.spruchAm < 6000, titel: p.fehler || p.spruch || "" };
  });
  if (crew.length < 8) liste.push({ name: L("Platz frei", "Free slot"), kl: "leer", leer: true, titel: "" });
  const key = JSON.stringify([liste, pilotFilter]);
  if ($("monde").dataset.key === key) return;
  $("monde").dataset.key = key;
  $("monde").replaceChildren(...liste.map((m, i) => {
    const [x, y] = ort(i, n);
    return el("button", {
      class: ["mond", m.kl, m.spricht ? "spricht" : "", pilotFilter === m.name ? "gewaehlt" : "", y < 50 ? "oben" : ""].join(" "), style: `left:${x}%;top:${y}%`, title: m.titel,
      onclick: () => { if (m.leer) return wechsle("crew"); pilotFilter = pilotFilter === m.name ? "" : m.name; $("funk").dataset.key = ""; zeichne(); }
    }, el("i"), el("span", {}, m.name));
  }));
}
function bruecke() {
  start3();
  monde();
  const da = S.piloten.filter(p => p.status === "wartet" || p.status === "arbeitet").length;
  let titel = L("Crew ist nicht verbunden", "Crew is not connected"), text = S.statusText;
  if (!S.laeuft && !S.startet && !S.wartetSpiel) text = gefuehrt ? L("Folge einfach den Schritten.", "Just follow the steps.") : L("Lade deinen Spielstand und verbinde dann die Crew.", "Load your save, then connect the crew.");
  if (S.startet || S.status === "verbinde") titel = L("Crew kommt an Bord", "Crew is coming aboard");
  else if (S.wartetSpiel) titel = L("Wartet auf das Spiel", "Waiting for the game");
  else if (S.status === "arbeitet") titel = L("Crew denkt nach", "Crew is thinking");
  else if (S.laeuft && da) titel = da === 1 ? L("Ein Begleiter hört zu", "One companion is listening") : L(`${da} Begleiter hören zu`, `${da} companions are listening`);
  if (S.laeuft && da && S.status !== "arbeitet") text = L("Sprich sie im Spiel über Funk an, am besten mit Namen.", "Talk to them over the in-game radio, ideally by name.");
  setze("lageTitel", titel); setze("lageText", text || "");
  stimme(S.laeuft && da > 0);
  setze("redenTitel", L("Wie viel darf die Crew reden?", "How much may the crew talk?"));
  const st = STUFEN(), wahl = S.einstellungen.redselig, k = wahl + S.einstellungen.sprache;
  if ($("redenWahl").dataset.key !== k) {
    $("redenWahl").dataset.key = k;
    $("redenWahl").replaceChildren(...st.map(([id, name]) => el("button", { role: "radio", "aria-checked": String(id === wahl), onclick: () => speichere({ redselig: id }) }, name)));
    setze("redenText", (st.find(s => s[0] === wahl) || st[1])[2]);
  }
  const b = [];
  if (S.grenze) b.push(L(`Heute ${S.heute} von etwa ${S.grenze} kostenlosen Anfragen genutzt.`, `Used ${S.heute} of about ${S.grenze} free requests today.`));
  if (S.geschwiegen) b.push(L(`${S.geschwiegen} Ereignisse ohne KI-Anfrage erledigt.`, `${S.geschwiegen} events handled without an AI request.`));
  if (S.token) b.push(L(`${S.token.toLocaleString("de")} Token in dieser Sitzung.`, `${S.token.toLocaleString("en")} tokens this session.`));
  setze("bilanz", b.join(" "));
  $("bilanz").hidden = !b.length;
  setze("hilfeKnopf", L("Etwas klappt nicht?", "Something not working?"));
  $("hilfeKnopf").disabled = gesperrt();
  funk();
}
// Das Spiel kann die Funksprueche selbst vorlesen, ab Werk ist das aus.
function stimme(verbunden) {
  const o = $("stimme"), an = verbunden && !S.einstellungen.stimmeTippZu;
  o.hidden = !an;
  if (!an || o.dataset.key === S.einstellungen.sprache) return;
  o.dataset.key = S.einstellungen.sprache;
  o.replaceChildren(el("h2", {}, L("Deine Crew kann laut sprechen", "Your crew can speak aloud")),
    el("p", {}, L("Öffne im Spiel das Menü „AI companions“ und schalte dort die Stimme der Begleiter ein. Sie entsteht auf deinem PC und braucht keine zusätzlichen KI-Anfragen.", "Open “AI companions” in the game menu and turn on the companion voice there. It is made on your PC and needs no extra AI requests.")),
    el("button", { class: "neben", onclick: () => speichere({ stimmeTippZu: true }) }, L("Alles klar", "Got it")));
}
function funk() {
  setze("funkTitel", pilotFilter ? L("Funk von ", "Radio from ") + pilotFilter : L("Funk", "Radio"));
  setze("allesText", L("Technik zeigen", "Show details"));
  $("probeText").placeholder = L("Probefunk ohne Spiel, z. B. Wer bist du?", "Test call without the game, e.g. Who are you?");
  $("probe").querySelector("button").textContent = testAntwort === "…" ? "…" : L("Funken", "Send");
  const alles = $("alles").checked;
  const z = S.protokoll.filter(p => (alles || p.art === "antwort" || p.art === "fehler" || p.art === "probe") && (!pilotFilter || p.pilot === pilotFilter)).slice(-200);
  const key = JSON.stringify([z.length, z[z.length - 1], pilotFilter, alles, S.einstellungen.sprache]);
  const o = $("funk");
  if (o.dataset.key === key) return;
  const unten = o.scrollHeight - o.scrollTop - o.clientHeight < 60 || !o.dataset.key;
  o.dataset.key = key;
  o.replaceChildren(...z.map(p => el("li", { class: p.art === "probe" ? "antwort" : p.art }, el("time", {}, p.zeit.slice(0, 5)), p.pilot ? el("b", {}, p.pilot + ": ") : null, p.text)));
  if (!z.length) o.append(el("li", { class: "leer" }, L("Hier steht, was deine Crew sagt. Noch ist es still.", "What your crew says appears here. It is quiet so far.")));
  if (unten) o.scrollTop = o.scrollHeight;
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
function start3() {
  const ki = kiFertig(), crew = !!S.einstellungen.crew[0];
  if (S.laeuft) gefuehrt = false; else if (!ki || !crew) gefuehrt = true;
  $("s-bruecke").classList.toggle("gefuehrt", gefuehrt);
  $("start3").hidden = !gefuehrt;
  $("haupt").hidden = gefuehrt;
  if (!gefuehrt) return;
  const nr = !ki ? 1 : crew && (S.startet || S.gleich || S.spiel === "" || S.spiel === "bereit") ? 4 : S.spiel === "bereit" ? 3 : 2;
  const key = JSON.stringify([nr, S.warte, S.startet, S.statusText, S.gleich, S.lokalLaeuft && [S.lokalProzent, S.lokalText], S.einstellungen.crew, S.einstellungen.sprache]);
  if ($("start3").dataset.key === key) return;
  $("start3").dataset.key = key;
  const p = text => el("p", {}, text), gross = (text, f) => el("button", { class: "haupt", onclick: f }, text), klein = (text, f) => el("button", { class: "neben", onclick: f }, text);
  const warten = text => el("p", { class: "warten" }, el("i"), text);
  const selbst = klein(L("Das habe ich schon gemacht", "I have already done that"), () => { melde(null); aktion("start"); });
  let titel, teile;
  if (nr === 1) {
    titel = L("Gib deiner Crew ein Gehirn", "Give your crew a brain");
    if (S.lokalLaeuft) teile = [p(S.lokalText), el("div", { class: "balken" }, el("i", { style: `width:${S.lokalProzent}%` })), p(L("Das dauert ein paar Minuten. Du musst nichts tun.", "This takes a few minutes. You do not need to do anything."))];
    else if (S.warte) teile = [p(L("Melde dich auf der Webseite an, die sich gerade geöffnet hat. Danach geht es hier von selbst weiter.", "Sign in on the web page that has just opened. Afterwards this continues by itself.")), warten(L("Wartet auf deine Anmeldung", "Waiting for you to sign in")), klein(L("Abbrechen", "Cancel"), () => aktion("abbrechen"))];
    else teile = [p(L("Damit deine Begleiter reden können, brauchen sie eine KI. Das ist kostenlos. Klicke auf den Knopf und melde dich mit Google oder deiner E-Mail an.", "To be able to talk, your companions need an AI. It is free. Click the button and sign in with Google or your email.")),
      gross(L("Kostenlos anmelden", "Sign in for free"), () => { melde(null); aktion("anmelden"); }), klein(L("Lieber ohne Anmeldung auf meinem PC", "Rather without signing in, on my PC"), () => wechsle("ki"))];
  } else if (nr === 2) {
    titel = L("Starte Galaxy Unwritten", "Start Galaxy Unwritten");
    teile = S.spiel === "offen" ? [p(L("Das Spiel läuft. Lade jetzt deinen Spielstand.", "The game is running. Now load your save.")), warten(L("Wartet auf deinen Spielstand", "Waiting for your save")), selbst]
      : [p(L("Starte das Spiel wie immer und lade deinen Spielstand. Lass Wingvox dabei offen.", "Start the game as usual and load your save. Leave Wingvox open.")), warten(L("Wartet auf das Spiel", "Waiting for the game")), selbst];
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
async function modelleVergleichen() {
  const d = $("hilfe"), text = el("p", { class: "ergebnis", id: "kitest" }, L("Der Test startet …", "The test is starting …"));
  const zu = el("button", { class: "haupt", onclick: () => d.close() }, L("Schließen", "Close"));
  d.replaceChildren(el("h2", {}, L("Welches Modell passt am besten?", "Which model fits best?")),
    el("p", {}, L("Jedes geladene Modell bekommt dieselben Funkaufgaben. Das dauert ein paar Minuten.", "Every downloaded model gets the same radio tasks. This takes a few minutes.")), text, el("div", { class: "reihe" }, zu));
  d.showModal();
  const r = await aktion("kitest");
  text.id = "";
  text.textContent = r || (meldung ? meldung.text : L("Der Test wurde abgebrochen.", "The test was stopped."));
}
async function hilfeZeigen() {
  const d = $("hilfe"), text = el("p", { class: "ergebnis" }, L("Wingvox prüft KI und Spiel. Das dauert bis zu einer Minute …", "Wingvox is checking the AI and the game. This takes up to a minute …"));
  d.replaceChildren(el("h2", {}, L("Prüfung", "Check")), text, el("div", { class: "reihe" }, el("button", { class: "haupt", onclick: () => d.close() }, L("Schließen", "Close")),
    el("button", { class: "neben", onclick: () => aktion("protokollDatei") }, L("Protokolldatei öffnen", "Open log file"))));
  d.showModal();
  text.textContent = await aktion("hilfe") || (meldung ? meldung.text : L("Die Prüfung wurde abgebrochen.", "The check was stopped."));
}

/* ---------- Formulare: nur neu zeichnen, wenn niemand gerade tippt ---------- */
function form(id, schluessel, bau) {
  const s = $("s-" + id), key = JSON.stringify([schluessel, S.einstellungen.sprache, S.laeuft || S.startet]);
  if (formStand[id] === key) return;
  if (s.contains(document.activeElement) && /INPUT|SELECT/.test(document.activeElement.tagName) && document.activeElement.type !== "checkbox" && formStand[id]) return;
  formStand[id] = key;
  const y = s.scrollTop;
  s.replaceChildren(el("div", {}, ...bau()));
  s.scrollTop = y;
}
const gesperrt = () => S.laeuft || S.startet || S.stoppt;
const sperrText = () => gesperrt() ? el("p", { class: "ergebnis" }, L("Trenne die Crew, um diese Angaben zu ändern.", "Disconnect the crew to change these values.")) : null;
const schalter = (feld, titel, text, frei) => el("label", { class: "schalter" }, el("input", { type: "checkbox", checked: S.einstellungen[feld], disabled: !frei && gesperrt(), onchange: e => speichere({ [feld]: e.target.checked }) }), el("span", {}, titel, el("small", {}, text)));
const zeile = (titel, feld, text) => el("div", { class: "zeile" }, el("span", {}, titel), feld, text ? el("small", {}, text) : null);

function crewSeite() {
  const e = S.einstellungen;
  form("crew", [e.crew, e.storyteller], () => {
    const namen = [...e.crew], zu = gesperrt();
    return [el("h1", {}, L("Wer fliegt mit?", "Who is flying with you?")),
      el("p", {}, L("Lade im Spiel unter „AI companions“ bis zu acht Begleiter ein. Beim Verbinden findet Wingvox sie von selbst. Du kannst auch hier suchen lassen oder die Namen eintragen.", "Invite up to eight companions in game under “AI companions”. Wingvox finds them by itself when connecting. You can also search here or enter the names.")),
      sperrText(),
      el("div", { class: "reihe" },
        el("input", { id: "einladung", disabled: zu, placeholder: L("Einladung hier einfügen (Strg+V)", "Paste the invitation here (Ctrl+V)"), onpaste: ev => { ev.preventDefault(); const text = ev.clipboardData.getData("text"); ev.target.blur(); aktion("einladung", { text }).then(n => n && melde(L(n + " ist an Bord.", n + " is on board."), true)); } }),
        el("button", { class: "neben", disabled: zu, onclick: async ev => { ev.target.disabled = true; const n = await aktion("suchen"); ev.target.disabled = false; if (n) melde(L("Gefunden: ", "Found: ") + n, true); } }, L("Im Spiel suchen", "Search in game"))),
      el("div", { class: "plaetze" }, ...namen.map((n, i) => el("label", {}, el("span", {}, L("Platz ", "Slot ") + (i + 1)),
        el("input", { value: n, disabled: zu, maxlength: 60, "aria-label": L("Name auf Platz ", "Name in slot ") + (i + 1), onchange: ev => { namen[i] = ev.target.value.trim(); speichere({ crew: namen }); } })))),
      el("div", { class: "gruppen" }, schalter("storyteller", L("Erzähler mitnehmen", "Bring the storyteller"), L("Steuert die Living Story im Spiel. Braucht viele KI-Anfragen und ein starkes Modell, lokal nicht zu empfehlen.", "Runs the Living Story in game. Needs many AI requests and a strong model, not recommended locally.")))];
  });
}

function kiSeite() {
  const e = S.einstellungen, d = dienst();
  form("ki", [S.warte, S.erfolg, e.verbunden, e.anbieter, e.schluesselGesetzt, e.modell, e.basisUrl, e.leise, e.sparModus, e.fallbackLokal, e.bildschirm, S.empfehlung, d.modelle, S.lokalLaeuft && [S.lokalProzent, S.lokalText], S.testLaeuft, S.testText], () => {
    const zu = gesperrt() || S.lokalLaeuft, lokal = e.anbieter === "ollama";
    const wahl = a => el("button", { role: "radio", "aria-checked": String(a.id === e.anbieter), disabled: zu, onclick: () => speichere({ anbieter: a.id }) }, a.name);
    const ist = (a, art) => art === "lokal" ? a.id === "ollama" : art === "frei" ? a.kostenlos && a.id !== "ollama" : !a.kostenlos && a.id !== "ollama";
    const gruppe = (titel, art) => [el("h2", {}, titel), el("div", { class: "dienste", role: "radiogroup", "aria-label": titel }, ...S.anbieter.filter(a => ist(a, art)).map(wahl))];
    const m = d.modelle.find(x => x.id === e.modell) || d.modelle.find(x => x.empfohlen) || d.modelle[0];
    const liste = el("select", { disabled: zu, onchange: ev => speichere({ modell: ev.target.value }) },
      ...(lokal ? [] : [el("option", { value: "" }, L("Automatisch wählen", "Choose automatically"))]),
      ...d.modelle.map(x => el("option", { value: x.id, selected: lokal ? x === m : x.id === e.modell }, x.name + (x.installiert ? L(" (installiert)", " (installed)") : ""))));
    const kopfTeil = [el("h1", {}, L("Womit denkt deine Crew?", "What does your crew think with?")),
      el("p", {}, L("Such dir einen Weg aus. Alle drei sind kostenlos.", "Pick one way. All three are free.")),
      sperrText()];
    const geht = id => e.verbunden.includes(id), wartet = S.warte;
    const weg = (fertig, titel, text, ...rest) => el("div", { class: "weg" + (fertig ? " fertig" : "") }, el("div", {}, el("h2", {}, titel), el("p", {}, text)), el("div", { class: "tat" }, ...rest));
    const aktivOder = (id, knopf) => e.anbieter === id && geht(id) ? el("strong", { class: "aktiv" }, L("In Benutzung", "In use")) : geht(id) ? el("button", { class: "haupt", disabled: zu, onclick: () => speichere({ anbieter: id }) }, L("Benutzen", "Use")) : knopf;
    const lokalDienst = S.anbieter.find(a => a.id === "ollama"), lm = lokalDienst.modelle.find(x => x.empfohlen) || lokalDienst.modelle[0], lokalDa = lokalDienst.modelle.some(x => x.installiert);
    const wege = [
      weg(geht("openrouter"), L("Kostenlos anmelden", "Sign in for free"), L("Es öffnet sich eine Webseite. Melde dich dort mit Google oder deiner E-Mail an und bestätige. Den Rest macht Wingvox. Reicht für 50 KI-Anfragen am Tag, Wingvox teilt sie über den Abend ein.", "A web page opens. Sign in there with Google or your email and confirm. Wingvox does the rest. Good for 50 AI requests a day, which Wingvox spreads over the evening."),
        wartet === "openrouter" ? el("button", { class: "neben", onclick: () => aktion("abbrechen") }, L("Wartet auf dich, abbrechen", "Waiting for you, cancel")) : aktivOder("openrouter", el("button", { class: "haupt", disabled: zu, onclick: () => { melde(null); aktion("anmelden"); } }, L("Jetzt anmelden", "Sign in now")))),
      weg(geht("nvidia"), L("Für lange Abende", "For long evenings"), L("NVIDIA erlaubt etwa 40 Anfragen pro Minute. Registriere dich auf der Webseite kostenlos, bestätige deine Handynummer, klicke auf „Get API Key“ und dann auf Kopieren. Wingvox bemerkt den Schlüssel von selbst.", "NVIDIA allows about 40 requests per minute. Register on the web page for free, confirm your mobile number, click “Get API Key” and then copy. Wingvox notices the key by itself."),
        wartet === "nvidia" ? el("button", { class: "neben", onclick: () => aktion("abbrechen") }, L("Wartet auf den Schlüssel, abbrechen", "Waiting for the key, cancel")) : aktivOder("nvidia", el("button", { class: "haupt", disabled: zu, onclick: () => { melde(null); aktion("schluesselHolen", { dienst: "nvidia" }); } }, L("Webseite öffnen", "Open web page")))),
      weg(lokalDa, L("Auf deinem eigenen PC", "On your own PC"), L("Kein Konto, keine Kosten, kein Limit. Am besten mit einer Grafikkarte ab 16 GB. ", "No account, no costs, no limit. Best with a graphics card with 16 GB or more. ") + S.empfehlung,
        S.lokalLaeuft ? el("div", {}, el("div", { class: "balken" }, el("i", { style: `width:${S.lokalProzent}%` })), el("p", {}, S.lokalText)) : lokal && lokalDa ? el("strong", { class: "aktiv" }, L("In Benutzung", "In use"))
          : el("button", { class: "haupt", disabled: zu, onclick: async () => { melde(null); if (await speichere({ anbieter: "ollama", fallbackLokal: true }) && !lokalDa) aktion("lokal", { modell: lm.id }); } }, lokalDa ? L("Benutzen", "Use") : L("Herunterladen", "Download")))];
    const reserve = e.verbunden.length > 1 || (e.verbunden.length && e.fallbackLokal && lokalDa);
    const einfach = [S.erfolg ? el("p", { class: "ergebnis gut" }, S.erfolg) : null, el("div", { class: "wege" }, ...wege),
      el("p", { class: "reserve" }, reserve ? L("Reserve steht bereit: Macht ein Dienst Pause, springt automatisch der nächste ein.", "Backup is ready: if one service pauses, the next one takes over automatically.") : L("Tipp: Richte zwei Wege ein. Macht einer Pause, springt automatisch der andere ein.", "Tip: set up two of these. If one pauses, the other takes over automatically."))];
    const auswahl = [...gruppe(L("Kostenlos mit eigenem Konto", "Free with your own account"), "frei"), ...gruppe(L("Lokal auf deinem PC", "Locally on your PC"), "lokal"), ...gruppe(L("Bezahlt oder eigener Endpunkt", "Paid or custom endpoint"), "bezahlt")];
    const teile = [el("h2", {}, d.name), el("p", {}, d.kosten)];
    if (lokal) {
      teile.push(el("p", { style: "margin:8px 0 14px;color:var(--ring)" }, S.empfehlung), zeile(L("Modell", "Model"), liste, m && m.hinweis),
        zeile(L("Läuft auf", "Runs on"), el("select", { disabled: zu, onchange: ev => speichere({ leise: ev.target.value === "1" }) }, el("option", { value: "1", selected: e.leise }, L("Prozessor, sehr langsam", "Processor, very slow")), el("option", { value: "0", selected: !e.leise }, L("Grafikkarte (empfohlen)", "Graphics card (recommended)"))), L("Auf dem Prozessor kann eine Antwort Minuten dauern.", "On the processor an answer can take minutes.")));
      if (d.modelle.some(x => x.installiert)) teile.push(zeile(L("Vergleichen", "Compare"), el("button", { class: "neben", style: "justify-self:start", disabled: zu, onclick: modelleVergleichen }, L("Bestes Modell finden", "Find the best model")), L("Testet die geladenen Modelle mit nachgestellten Funkaufgaben. Starte vorher das Spiel, dann siehst du auch das Tempo daneben.", "Tests the downloaded models with simulated radio tasks. Start the game first to see the speed next to it.")));
      if (S.lokalLaeuft) teile.push(el("div", { class: "balken", role: "progressbar", "aria-valuenow": S.lokalProzent }, el("i", { style: `width:${S.lokalProzent}%` })), el("p", {}, S.lokalText));
      else teile.push(zeile(L("Einrichten", "Set up"), el("div", { class: "reihe" }, el("button", { class: "haupt", disabled: zu, onclick: () => aktion("lokal", { modell: m.id }) }, m.installiert ? L("Prüfen und reparieren", "Check and repair") : L("Herunterladen und einrichten", "Download and set up"))), m.installiert ? null : L("Lädt Ollama und das Modell. Beende vorher das Spiel.", "Downloads Ollama and the model. Close the game first.")));
    } else {
      const eigen = e.anbieter === "custom";
      if (eigen) teile.push(zeile(L("Adresse", "Address"), el("input", { value: e.basisUrl, disabled: zu, placeholder: "https://", onchange: ev => speichere({ basisUrl: ev.target.value.trim() }) })));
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
      teile.push(        eigen ? zeile(L("Modell", "Model"), el("input", { value: e.modell, disabled: zu, onchange: ev => speichere({ modell: ev.target.value.trim() }) })) : zeile(L("Modell", "Model"), liste));
    }
    teile.push(zeile(L("Verbindung", "Connection"), el("div", { class: "reihe" }, el("button", { class: "neben", disabled: zu || S.testLaeuft, onclick: () => aktion("testen") }, S.testLaeuft ? L("Teste …", "Testing …") : L("Verbindung testen", "Test connection"))), L("Prüft KI und Spiel zusammen.", "Checks the AI and the game together.")));
    if (S.testText) teile.push(el("p", { class: "ergebnis" }, S.testText));
    teile.push(el("h2", {}, L("Sparen", "Saving")), el("div", { class: "gruppen" },
      schalter("sparModus", L("Extra sparsam", "Extra thrifty"), L("Kurze Anweisungen, wenige Werkzeuge, kurzes Gedächtnis.", "Short instructions, few tools, short memory.")),
      schalter("fallbackLokal", L("Bei Tageslimit lokal weiterfunken", "Continue locally at the daily limit"), L("Braucht ein eingerichtetes lokales Modell.", "Needs a local model that is set up.")),
      schalter("bildschirm", L("Crew darf auf den Bildschirm schauen", "Crew may look at the screen"), L("Schickt Spielbilder an die KI und kostet viele Token. Auf dem Prozessor dauert ein Bild lange.", "Sends game images to the AI and costs many tokens. On the processor an image takes long."))));
    return [...kopfTeil, ...einfach, el("details", { open: alleDienste, ontoggle: ev => { alleDienste = ev.target.open; } }, el("summary", {}, L("Alle Dienste und Feinheiten", "All services and details")), el("div", { class: "kiraster" }, el("div", {}, ...auswahl), el("div", {}, ...teile)))];
  });
}

function optionenSeite() {
  const e = S.einstellungen;
  form("optionen", [e.autostart, e.autoUpdate, e.spielOrdner, S.version], () => [
    el("h1", {}, L("Einstellungen", "Settings")), el("p", {}, L("Änderungen gelten sofort.", "Changes apply immediately.")),
    zeile(L("Sprache", "Language"), el("select", { onchange: ev => speichere({ sprache: ev.target.value }) }, el("option", { value: "de", selected: e.sprache !== "en" }, "Deutsch"), el("option", { value: "en", selected: e.sprache === "en" }, "English"))),
    zeile(L("Spielordner", "Game folder"), el("div", { class: "reihe" }, el("input", { value: e.spielOrdner, disabled: gesperrt(), placeholder: L("Wird automatisch gefunden", "Found automatically"), onchange: ev => speichere({ spielOrdner: ev.target.value.trim() }) })), L("Nur nötig, wenn Wingvox das Spiel nicht findet.", "Only needed if Wingvox cannot find the game.")),
    el("div", { class: "gruppen" },
      schalter("autostart", L("Automatisch verbinden", "Connect automatically"), L("Sobald Galaxy Unwritten läuft und ein Spielstand geladen ist.", "As soon as Galaxy Unwritten is running and a save is loaded."), true),
      schalter("autoUpdate", L("Automatisch aktualisieren", "Update automatically"), L("Neue Versionen werden geprüft und beim Start eingespielt.", "New versions are verified and installed at startup."), true)),
    el("h2", {}, L("Hilfe", "Help")),
    el("div", { class: "reihe", style: "margin-top:10px" },
      el("button", { class: "neben", disabled: gesperrt(), onclick: hilfeZeigen }, L("Problem finden", "Find the problem")),
      el("button", { class: "neben", onclick: async () => { const t = await aktion("updateSuchen"); if (t) melde(t, true); } }, L("Nach Updates suchen", "Check for updates")),
      el("button", { class: "neben", onclick: () => aktion("protokollDatei") }, L("Protokolldatei öffnen", "Open log file")),
      el("button", { class: "neben", onclick: () => aktion("klassisch") }, L("Klassisches Fenster", "Classic window")),
      el("button", { class: "neben", onclick: () => aktion("beenden") }, L("Wingvox beenden", "Quit Wingvox"))),
    el("p", { style: "margin-top:28px;color:var(--leise);max-width:75ch" }, L("Wingvox ", "Wingvox ") + S.version + L(" ist ein kostenloses, inoffizielles Hobby-Projekt unter GPLv3 und steht in keiner Verbindung zum Entwickler von Galaxy Unwritten. Verbrauch und Kosten beim KI-Dienst laufen über dein eigenes Konto.", " is a free, unofficial hobby project under GPLv3 and is not affiliated with the developer of Galaxy Unwritten. Usage and costs at the AI service run on your own account."))]);
}

function zeichne() {
  if (!S) return;
  document.documentElement.lang = S.einstellungen.sprache;
  kopf(); zeigeMeldung();
  ({ bruecke, crew: crewSeite, ki: kiSeite, optionen: optionenSeite })[ansicht]();
}

$("hilfeKnopf").addEventListener("click", hilfeZeigen);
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
strom.onmessage = ev => { S = JSON.parse(ev.data); for (const a of S.anbieter ||= []) a.modelle ||= []; S.piloten ||= []; S.protokoll ||= []; if (S.kiTest && $("kitest")) $("kitest").textContent = S.kiTest; if (erstesMal) { erstesMal = false; wechsle("bruecke"); } else zeichne(); };
setInterval(() => { if (S && ansicht === "bruecke") monde(); }, 1000);
