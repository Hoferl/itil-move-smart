// MoveSmart (Pendler-Assistent) – Fahrgast-Ansicht (Vanilla JS, kein Build-Schritt)
"use strict";

// ---------------------------------------------------------------------------
// Hilfsfunktionen
// ---------------------------------------------------------------------------

// $, el, fetchJSON und die Badge-Funktionen stehen in shared.js.

/** Aktuelle Uhrzeit als "HH:MM". */
function nowHHMM() {
  const d = new Date();
  return String(d.getHours()).padStart(2, "0") + ":" + String(d.getMinutes()).padStart(2, "0");
}

/** Dauer in Minuten lesbar machen: 75 → "1 h 15 min". */
function formatDuration(min) {
  const h = Math.floor(min / 60);
  const m = min % 60;
  return h > 0 ? `${h} h ${String(m).padStart(2, "0")} min` : `${m} min`;
}

// ---------------------------------------------------------------------------
// Autovervollständigung für "Von" und "Nach"
// Die ID des gewählten Orts steht in input.dataset.id. Wird getippt, ohne
// einen Vorschlag zu wählen, ist dataset.id leer.
//   onSelect:     ein Vorschlag wurde gewählt (Maus oder Tastatur)
//   onInvalidate: der bisher gewählte Ort gilt nicht mehr (Text geändert/gelöscht)
//   onLeave:      das Feld hat den Fokus verloren
// Vorschläge werden auf mousedown mit preventDefault() gewählt: Das Feld behält
// dabei den Fokus, es gibt also keinen Fokusverlust mit dem halb getippten Wert.
// ---------------------------------------------------------------------------

function setupAutocomplete(input, list, hint, { onSelect, onInvalidate, onLeave }) {
  let timer = null;
  let items = [];
  let active = -1;

  function close() {
    list.hidden = true;
    active = -1;
  }

  function choose(stop) {
    input.value = stop.name;
    input.dataset.id = stop.id;
    markValid(input, hint, true);
    close();
    onSelect();
  }

  function render() {
    list.replaceChildren();
    if (items.length === 0) {
      list.append(el("li", "empty", "Keine passende Haltestelle"));
    }
    items.forEach((stop, i) => {
      const li = el("li", i === active ? "active" : "", stop.name);
      // mousedown statt click, damit das Feld vorher nicht den Fokus verliert
      li.addEventListener("mousedown", (e) => {
        e.preventDefault();
        choose(stop);
      });
      list.append(li);
    });
    list.hidden = false;
  }

  async function load() {
    try {
      items = await fetchJSON("/api/stops?q=" + encodeURIComponent(input.value));
      active = -1;
      if (document.activeElement === input) render();
    } catch {
      close();
    }
  }

  input.addEventListener("input", () => {
    const hadStop = !!input.dataset.id;
    delete input.dataset.id; // Freitext gilt erst nach Auswahl als gültig
    if (hadStop) onInvalidate();
    clearTimeout(timer);
    timer = setTimeout(load, 200);
  });
  input.addEventListener("focus", () => {
    clearTimeout(timer);
    timer = setTimeout(load, 200);
  });
  input.addEventListener("blur", () => {
    close();
    onLeave();
  });

  // Tastatur: Pfeiltasten, Enter, Escape
  input.addEventListener("keydown", (e) => {
    if (list.hidden || items.length === 0) return;
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const step = e.key === "ArrowDown" ? 1 : -1;
      active = (active + step + items.length) % items.length;
      render();
    } else if (e.key === "Enter" && active >= 0) {
      e.preventDefault();
      choose(items[active]);
    } else if (e.key === "Escape") {
      close();
    }
  });
}

function markValid(input, hint, valid) {
  input.classList.toggle("invalid", !valid);
  hint.hidden = valid;
}

// ---------------------------------------------------------------------------
// Ergebnis-Karten
// ---------------------------------------------------------------------------

/** Baut eine Karte für eine Verbindung. */
function renderCard(conn) {
  const elevator = conn.status === "ok" && (conn.elevatorOutages || []).length > 0;
  const card = el("article", "card " + conn.status + (elevator ? " elevator" : ""));
  card.dataset.id = conn.id;

  card.append(el("div", "times", `${conn.departure} → ${conn.arrival}`));
  const badges = connectionBadges(conn);
  if (badges) card.append(badges);

  card.append(el("div", "route", `${conn.from} → ${conn.to}`));

  const transfers = conn.transfers === 1 ? "1 Umstieg" : `${conn.transfers} Umstiege`;
  const via = conn.via.length > 0 ? "über " + conn.via.join(", ") : "direkt";
  card.append(el("div", "details", `${formatDuration(conn.duration)} · ${transfers} · ${via}`));

  const watching = watched.has(conn.id);
  const btn = el("button", "watch-btn" + (watching ? " active" : ""), watching ? "Beobachtung beenden" : "Beobachten");
  btn.type = "button";
  // Merkt sich, ob "Nur barrierefreie Verbindungen" beim Beobachten aktiv war (US06)
  btn.addEventListener("click", () => toggleWatch(conn, $("accessible").checked));
  card.append(btn);

  return card;
}

// ---------------------------------------------------------------------------
// Suche
//
// Regel: Es wird nie eine veraltete Route angezeigt. Ergebnisse gelten immer
// für genau die Eingabe in der Überschrift darüber; ändert sich die Strecke,
// werden sie sofort ausgeblendet und durch die neue Suche (oder einen Hinweis)
// ersetzt.
//
// Die automatische Suche ist erst aktiv, nachdem einmal per Button gesucht
// wurde (hasSearched); vorher kann man das Formular in Ruhe ausfüllen. Danach
// wird automatisch gesucht bei: Auswahl eines Vorschlags in "Von"/"Nach",
// Fokusverlust eines dieser Felder mit geändertem Ort, "Tauschen",
// Abfahrt/Ankunft und An-/Abhaken von "Nur barrierefreie" (sofort). Das
// Zeitfeld löst keine Suche aus (dafür bleibt der Button). Gleiche Eingabe wie
// bei der letzten Suche → keine neue Anfrage.
// ---------------------------------------------------------------------------

const MIN_LOADING_MS = 400; // Ladeanzeige mindestens so lange zeigen (nur Frontend)
const CHOOSE_STOPS_TEXT = "Bitte Start und Ziel aus der Liste auswählen.";
const SAME_STOPS_TEXT = "Start und Ziel sind gleich. Bitte ein anderes Ziel wählen.";

let lastResults = [];     // zuletzt angezeigte Verbindungen
let lastQuery = null;     // Eingabe der letzten (laufenden oder fertigen) Suche, sonst null
let searchId = 0;         // Zähler: nur die Antwort der neuesten Suche wird angezeigt
let hasSearched = false;  // erst nach der ersten Suche per Button ist die automatische Suche aktiv

function showMessage(text, isError) {
  const msg = $("message");
  msg.textContent = text;
  msg.classList.toggle("error", !!isError);
  msg.hidden = !text;
}

function renderResults() {
  $("results").replaceChildren(...lastResults.map(renderCard));
}

/** Aktuelle Eingabe des Formulars. from/to sind leer, wenn kein Ort ausgewählt ist. */
function currentQuery() {
  return {
    from: $("from").dataset.id || "",
    to: $("to").dataset.id || "",
    fromName: $("from").value,
    toName: $("to").value,
    time: $("time").value,
    mode: document.querySelector('input[name="mode"]:checked').value,
    accessible: $("accessible").checked,
  };
}

/** Gleiche Suche? (Start, Ziel, Zeit, Modus, Filter) */
function sameQuery(a, b) {
  return !!a && !!b && a.from === b.from && a.to === b.to && a.time === b.time
    && a.mode === b.mode && a.accessible === b.accessible;
}

/** Überschrift über den Ergebnissen, z. B. "Wien Hbf → St. Pölten Hbf · Abfahrt ab 18:57". */
function resultsHeadingText(q) {
  const when = q.mode === "arrival" ? `Ankunft bis ${q.time}` : `Abfahrt ab ${q.time}`;
  return `${q.fromName} → ${q.toName} · ${when}${q.accessible ? " · nur barrierefrei" : ""}`;
}

function setResultsHeading(q) {
  $("results-heading").textContent = q ? resultsHeadingText(q) : "";
  $("results-heading").hidden = !q;
}

/**
 * Entfernt Ergebnisse, Überschrift und Ladeanzeige sofort und zeigt stattdessen
 * einen Hinweis. Eine noch laufende Suche wird verworfen.
 */
function clearResults(message, isError) {
  searchId++;
  lastQuery = null;
  lastResults = [];
  renderResults();
  setResultsHeading(null);
  $("loading").hidden = true;
  showMessage(message, isError);
}

/**
 * Führt eine Suche aus (Button und automatische Suche). Die alten Ergebnisse
 * werden sofort ausgeblendet, die Ladeanzeige bleibt mindestens
 * MIN_LOADING_MS sichtbar. Ist inzwischen eine neuere Suche gestartet oder die
 * Eingabe ungültig geworden, wird die Antwort verworfen.
 */
async function runSearch(q) {
  const id = ++searchId;
  lastQuery = q;
  lastResults = []; // auch SSE-Updates zeigen jetzt keine alte Liste mehr
  renderResults();
  setResultsHeading(null);
  showMessage("");
  $("loading").hidden = false;

  const params = new URLSearchParams({ from: q.from, to: q.to, time: q.time, mode: q.mode });
  if (q.accessible) params.set("accessible", "true");
  const minDelay = new Promise((resolve) => setTimeout(resolve, MIN_LOADING_MS));

  let results = null;
  let error = null;
  try {
    results = await fetchJSON("/api/connections?" + params);
  } catch (err) {
    error = err;
  }
  await minDelay;
  if (id !== searchId) return; // überholt: neuere Suche oder Eingabe geändert

  $("loading").hidden = true;
  if (error) {
    lastQuery = null; // nächste Änderung darf erneut suchen
    showMessage("Suche fehlgeschlagen: " + error.message, true);
    return;
  }
  lastResults = results;
  renderResults();
  setResultsHeading(q);
  showMessage(results.length === 0
    ? (q.accessible
      ? "Keine barrierefreien Verbindungen zu dieser Zeit gefunden. Bitte eine andere Uhrzeit versuchen."
      : "Keine Verbindungen zu dieser Zeit gefunden. Bitte eine andere Uhrzeit versuchen.")
    : "");
}

/**
 * Suche per Button "Verbindungen suchen": prüft die Felder und sucht immer.
 * Die erste gültige Suche schaltet die automatische Suche ein (hasSearched).
 */
function search(event) {
  event.preventDefault();
  const from = $("from");
  const to = $("to");

  // Nur ausgewählte Vorschläge (mit ID) werden abgeschickt.
  const fromOk = !!from.dataset.id;
  const toOk = !!to.dataset.id;
  markValid(from, $("from-hint"), fromOk);
  markValid(to, $("to-hint"), toOk);
  if (!fromOk || !toOk) {
    clearResults(CHOOSE_STOPS_TEXT);
    return;
  }
  if (from.dataset.id === to.dataset.id) {
    clearResults(SAME_STOPS_TEXT, true);
    return;
  }
  hasSearched = true;
  runSearch(currentQuery());
}

/**
 * Automatische Neusuche nach einer Änderung der Strecke oder der Optionen.
 * Nur aktiv, nachdem einmal per Button gesucht wurde; sucht nur mit zwei
 * gültigen, verschiedenen Orten und nur, wenn sich die Eingabe gegenüber der
 * letzten Suche geändert hat.
 */
function autoSearch() {
  if (!hasSearched) return; // erste Suche immer per Button
  const q = currentQuery();
  if (!q.from || !q.to) {
    // Kein gültiger Ort: nie alte Ergebnisse stehen lassen
    if (lastQuery || lastResults.length > 0) clearResults(CHOOSE_STOPS_TEXT);
    return;
  }
  if (q.from === q.to) {
    clearResults(SAME_STOPS_TEXT, true);
    return;
  }
  if (sameQuery(q, lastQuery)) return; // nichts geändert → keine doppelte Anfrage
  runSearch(q);
}

/** Fokusverlust von "Von"/"Nach": nur suchen, wenn sich der Ort geändert hat. */
function stopFieldLeft() {
  const q = currentQuery();
  if (lastQuery && q.from === lastQuery.from && q.to === lastQuery.to) return;
  autoSearch();
}

/** "Von"/"Nach" geändert, ohne neuen Ort zu wählen: alte Ergebnisse sofort entfernen. */
function stopInvalidated() {
  if (lastQuery || lastResults.length > 0) clearResults(CHOOSE_STOPS_TEXT);
}

function swapStops() {
  const from = $("from");
  const to = $("to");
  [from.value, to.value] = [to.value, from.value];
  const fromId = from.dataset.id;
  const toId = to.dataset.id;
  if (toId) from.dataset.id = toId; else delete from.dataset.id;
  if (fromId) to.dataset.id = fromId; else delete to.dataset.id;
  autoSearch();
}

// ---------------------------------------------------------------------------
// Beobachtete Verbindungen (User Story 2)
// Gespeichert im Speicher (Map) und zusätzlich in localStorage, damit sie
// ein Neuladen überstehen. Der Server kennt keine Beobachtungen.
// ---------------------------------------------------------------------------

const STORAGE_KEY = "pendler-assistent.watched";
const watched = new Map(); // connectionId → Verbindung (wie von /api/connections)

function loadWatched() {
  try {
    const list = JSON.parse(localStorage.getItem(STORAGE_KEY) || "[]");
    list.forEach((conn) => watched.set(conn.id, conn));
  } catch {
    // localStorage nicht verfügbar oder kaputt: einfach leer starten
  }
}

function saveWatched() {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify([...watched.values()]));
  } catch {
    // ignorieren, Beobachtung funktioniert dann nur bis zum Neuladen
  }
}

function toggleWatch(conn, accessibleOnly) {
  // Bleibt bewusst im aktuellen Tab; eine kurze Bestätigung reicht.
  if (watched.has(conn.id)) {
    watched.delete(conn.id);
    showToast("Beobachtung beendet", "info", { autoHide: 2500 });
  } else {
    watched.set(conn.id, { ...conn, accessibleOnly: !!accessibleOnly, lastNotified: null });
    askNotificationPermission();
    showToast(`${conn.from} → ${conn.to} (${conn.departure}) wird beobachtet`, "info", { autoHide: 2500 });
  }
  saveWatched();
  renderAll();
}

function renderWatched() {
  const list = [...watched.values()].sort((a, b) => a.departure.localeCompare(b.departure));
  $("watched").replaceChildren(...list.map(renderWatchedCard));
  $("watched-empty").hidden = list.length > 0;

  // Tab-Beschriftung: Anzahl und roter Punkt, wenn etwas gestört ist
  $("watched-count").textContent = `(${list.length})`;
  $("watched-alert").hidden = !list.some(isDisturbed);
}

/** Ist eine Verbindung gestört (Verspätung, Ausfall oder Aufzug außer Betrieb)? */
function isDisturbed(conn) {
  return conn.status !== "ok" || (conn.elevatorOutages || []).length > 0;
}

// ---------------------------------------------------------------------------
// Alternativen (US05): bei gestörten beobachteten Verbindungen
// ---------------------------------------------------------------------------

const NO_ALTERNATIVE_TEXT = "Leider keine Alternative innerhalb der nächsten 90 Minuten gefunden.";
const alternatives = new Map(); // connectionId → Alternativen (nur im Speicher)

/**
 * Braucht eine beobachtete Verbindung eine Alternative? Bei Ausfall oder
 * Verspätung > 5 min immer; bei Aufzugsstörung nur, wenn sie barrierefrei
 * beobachtet wird (US06).
 */
function needsAlternative(w) {
  if (w.status === "cancel" || (w.status === "delay" && w.delayMinutes > NOTIFY_DELAY_MINUTES)) return true;
  return !!w.accessibleOnly && (w.elevatorOutages || []).length > 0;
}

/** Lädt bis zu 2 Alternativen; barrierefrei, wenn mit Filter beobachtet. */
function loadAlternatives(w) {
  const params = new URLSearchParams({ connectionId: w.id, accessible: String(!!w.accessibleOnly) });
  return fetchJSON("/api/alternatives?" + params);
}

/** Lädt die Alternativen aller gestörten beobachteten Verbindungen neu. */
async function refreshAlternatives() {
  for (const w of [...watched.values()]) {
    if (!needsAlternative(w)) {
      alternatives.delete(w.id);
      continue;
    }
    try {
      alternatives.set(w.id, await loadAlternatives(w));
    } catch {
      // offline: alte Liste behalten
    }
  }
  renderWatched();
}

/** Eine Alternative kompakt: Zeiten und Badges (inkl. Verkehrsmittel und Anbieter). */
function renderAlternative(alt) {
  const row = el("div", "alt");
  row.append(el("div", "alt-times", `${alt.departure} → ${alt.arrival}`));
  row.append(connectionBadges(alt));
  return row;
}

/** Kurzform für die Systembenachrichtigung. */
function alternativeShortText(alts) {
  if (!alts) return "";
  if (alts.length === 0) return " " + NO_ALTERNATIVE_TEXT;
  const a = alts[0];
  return ` Alternative: ${a.mode} ${a.departure} → ${a.arrival}${a.accessible ? " (barrierefrei)" : ""}.`;
}

/** Inhalt für das Pop-up: die beste Alternative oder der Hinweis, dass es keine gibt. */
function popupAlternative(alts) {
  const box = el("div", "toast-alt");
  if (alts.length === 0) {
    box.append(el("p", "alt-none", NO_ALTERNATIVE_TEXT));
    return box;
  }
  box.append(el("div", "alt-label", "Alternative:"), renderAlternative(alts[0]));
  return box;
}

/**
 * Zeigt ein Störungs-Pop-up mit Alternative. Die Alternative wird vor dem
 * Anzeigen geladen; ist der Server nicht erreichbar, kommt das Pop-up ohne.
 */
async function notifyWithAlternative(w, text, type, tag) {
  let alts = null;
  try {
    alts = await loadAlternatives(w);
    alternatives.set(w.id, alts);
  } catch {
    // ohne Alternative weiter
  }
  showToast(text, type, { view: true, extra: alts ? popupAlternative(alts) : null });
  showSystemNotification(text + alternativeShortText(alts), tag);
}

/** Karte im Tab "Beobachtet": wie in der Suche, plus Block "Alternative". */
function renderWatchedCard(w) {
  const card = renderCard(w);
  if (w.accessibleOnly) {
    const mark = el("div", "watch-mode");
    const icon = el("span", "", "♿ ");
    icon.setAttribute("aria-hidden", "true");
    mark.append(icon, "Barrierefrei beobachtet");
    mark.title = "Alternativen werden nur barrierefrei und ohne Aufzugsstörung vorgeschlagen.";
    card.prepend(mark);
  }
  if (!needsAlternative(w)) return card;

  const box = el("div", "alternatives");
  box.append(el("div", "alt-heading", "Alternative"));
  const alts = alternatives.get(w.id);
  if (!alts) {
    box.append(el("p", "alt-none", "Alternativen werden geladen …"));
  } else if (alts.length === 0) {
    box.append(el("p", "alt-none", NO_ALTERNATIVE_TEXT));
  }
  for (const alt of alts || []) {
    const row = renderAlternative(alt);
    const btn = el("button", "alt-watch", watched.has(alt.id) ? "Wird beobachtet" : "Alternative beobachten");
    btn.type = "button";
    btn.disabled = watched.has(alt.id);
    btn.addEventListener("click", () => toggleWatch(alt, w.accessibleOnly));
    row.append(btn);
    box.append(row);
  }
  // Block vor den Beobachten-Button setzen
  card.insertBefore(box, card.querySelector(".watch-btn"));
  return card;
}

// ---------------------------------------------------------------------------
// Tabs "Suche" und "Beobachtet"
// Der aktive Tab steht im URL-Hash (#suche, #beobachtet), damit er ein
// Neuladen übersteht. Kein Router: der inaktive Bereich wird per Klasse ausgeblendet.
// ---------------------------------------------------------------------------

const TABS = ["suche", "beobachtet"];

function showTab(name) {
  if (!TABS.includes(name)) name = "suche";
  for (const tab of TABS) {
    const active = tab === name;
    $("tab-" + tab).setAttribute("aria-selected", String(active));
    $("panel-" + tab).classList.toggle("active", active);
  }
  if (location.hash !== "#" + name) history.replaceState(null, "", "#" + name);
}

function setupTabs() {
  for (const tab of TABS) {
    $("tab-" + tab).addEventListener("click", () => {
      showTab(tab);
      window.scrollTo(0, 0);
    });
  }
  window.addEventListener("hashchange", () => showTab(location.hash.slice(1)));
  showTab(location.hash.slice(1));
}

function renderAll() {
  renderResults();
  renderWatched();
}

// ---------------------------------------------------------------------------
// Benachrichtigungen
// ---------------------------------------------------------------------------

/** Fragt die Erlaubnis für Systembenachrichtigungen an (nur einmal, beim ersten "Beobachten"). */
function askNotificationPermission() {
  if ("Notification" in window && Notification.permission === "default") {
    Notification.requestPermission().catch(() => {});
  }
}

// ---------------------------------------------------------------------------
// Benachrichtigungsregeln für Verspätungen und Ausfälle (an einer Stelle)
//
// Pro beobachteter Verbindung merkt sich das Frontend den zuletzt gemeldeten
// Zustand (watched-Eintrag: lastNotified = {status, delayMinutes} oder null).
//   nichts/ok        → Verspätung ≤ 5 min   : nein (nur Badge)
//   nichts/ok        → Verspätung > 5 min   : ja
//   Verspätung X     → mind. X + 5 min      : ja ("erhöht sich auf …")
//   Verspätung X     → weniger/gleich       : nein
//   nicht Ausfall    → Ausfall              : ja, immer (rotes Pop-up)
//   Ausfall          → erneut Ausfall       : nein
//   beliebig         → aufgehoben           : nein, nur Toast "Störung aufgehoben"
// ---------------------------------------------------------------------------

const NOTIFY_DELAY_MINUTES = 5;  // Verspätungen darüber werden gemeldet
const ESCALATION_MINUTES = 5;    // um so viel muss eine gemeldete Verspätung steigen

/** Schwere eines Zustands: 0 = nicht meldenswert, sonst Minuten, Ausfall = ∞. */
function severity(state) {
  if (!state) return 0;
  if (state.status === "cancel") return Infinity;
  if (state.status === "delay" && state.delayMinutes > NOTIFY_DELAY_MINUTES) return state.delayMinutes;
  return 0;
}

/** Soll für den neuen Zustand next benachrichtigt werden (previous = zuletzt gemeldet)? */
function shouldNotify(previous, next) {
  if (next.status === "cancel") return !previous || previous.status !== "cancel";
  if (severity(next) === 0) return false;                       // ok oder ≤ 5 min
  if (severity(previous) === 0) return true;                    // erste meldenswerte Verspätung
  if (previous.status === "cancel") return false;               // Ausfall → Verspätung ist besser
  return next.delayMinutes >= previous.delayMinutes + ESCALATION_MINUTES;
}

/**
 * Neuer gemerkter Zustand nach einem Event: nach einer Meldung der neue
 * Zustand; nach "aufgehoben" nichts (eine neue Störung meldet sich wieder).
 * Wird die Lage ohne Meldung besser, merken wir uns die bessere Lage, damit
 * eine erneute Verschlechterung wieder gemeldet wird.
 */
function rememberedState(previous, next, notified) {
  if (next.status === "ok") return null;
  if (notified) return next;
  if (severity(next) < severity(previous)) return severity(next) > 0 ? next : null;
  return previous;
}

/** Text der Benachrichtigung für ein Störungs-Event. */
function notificationText(ev, previous) {
  const conn = `Ihre Verbindung ${ev.from} → ${ev.to} (${ev.departure})`;
  if (ev.type === "cancel") return `${conn} fällt aus.`;
  if (previous && previous.status === "delay") return `Verspätung erhöht sich: ${conn} hat jetzt +${ev.delayMinutes} min.`;
  return `${conn} hat +${ev.delayMinutes} min Verspätung.`;
}

// Störungs-Pop-ups schließen sich nach dieser Zeit selbst. Die Dauer steht nur
// hier; sie geht als CSS-Variable --popup-duration an die Balken-Animation.
const POPUP_DURATION_MS = 10000;
const POPUP_FADE_MS = 200; // kurzes Ausblenden beim automatischen Schließen

/**
 * Zeigt ein Pop-up (Toast) oben auf der Seite.
 *   type:     "info", "ok", "delay", "cancel" oder "elevator" (bestimmt die Farbe)
 *   options:  extra    – zusätzlicher Inhalt unter dem Text (DOM-Knoten)
 *             view     – Button "Ansehen" (wechselt zum Tab "Beobachtet")
 *             autoHide – nach so vielen ms automatisch schließen (für kurze Bestätigungen)
 * Störungs-Pop-ups (ohne autoHide) haben "Schließen" und einen Balken am
 * unteren Rand. Der Balken läuft per CSS-Animation in POPUP_DURATION_MS ab;
 * an deren Ende (animationend) schließt sich das Pop-up. Bei Hover oder Fokus
 * pausiert die Animation per CSS und damit auch das Schließen.
 */
function showToast(text, type, options = {}) {
  const toast = el("div", "toast " + type);
  toast.setAttribute("role", type === "info" || type === "ok" ? "status" : "alert");
  toast.append(el("p", "", text));
  if (options.extra) {
    const extra = el("div", "toast-extra");
    extra.append(options.extra);
    toast.append(extra);
  }

  if (!options.autoHide) {
    const actions = el("div", "toast-actions");
    if (options.view) {
      const view = el("button", "toast-view", "Ansehen");
      view.type = "button";
      view.addEventListener("click", () => {
        closeToast(toast);
        showTab("beobachtet");
      });
      actions.append(view);
    }
    const close = el("button", "toast-close", "Schließen");
    close.type = "button";
    close.addEventListener("click", () => closeToast(toast));
    actions.append(close);
    toast.append(actions);

    // Ablaufender Balken = Timer. Jedes Pop-up hat seinen eigenen, vollen Balken.
    const timer = el("div", "toast-timer");
    timer.setAttribute("aria-hidden", "true");
    timer.addEventListener("animationend", () => closeToast(toast, true));
    toast.style.setProperty("--popup-duration", POPUP_DURATION_MS + "ms");
    toast.style.setProperty("--popup-fade", POPUP_FADE_MS + "ms");
    toast.append(timer);
  } else {
    setTimeout(() => toast.remove(), options.autoHide);
  }
  $("toasts").prepend(toast);
  return toast;
}

/**
 * Schließt ein Pop-up genau einmal: per Button sofort, nach Ablauf (fade) mit
 * kurzem Ausblenden. Mit dem Element verschwindet auch seine Balken-Animation,
 * es bleibt also kein Timer übrig, der später noch einmal schließt.
 */
function closeToast(toast, fade = false) {
  if (toast.dataset.closing) return;
  toast.dataset.closing = "true";
  if (!fade) {
    toast.remove();
    return;
  }
  toast.classList.add("closing");
  setTimeout(() => toast.remove(), POPUP_FADE_MS);
}

/** Systembenachrichtigung, falls erlaubt. */
function showSystemNotification(text, tag) {
  try {
    if ("Notification" in window && Notification.permission === "granted") {
      new Notification("Pendler-Assistent", { body: text, tag });
    }
  } catch {
    // z. B. nicht unterstützt: Pop-up in der Seite reicht
  }
}

/**
 * Verarbeitet ein Störungs-Event: Status in Ergebnisliste und bei den
 * beobachteten Verbindungen aktualisieren. Ob benachrichtigt wird,
 * entscheiden die Regeln oben (shouldNotify) – nicht das Feld notify des Servers.
 */
async function handleDisruption(ev) {
  const status = ev.type === "resolved" ? "ok" : ev.type;
  const delay = ev.type === "delay" ? ev.delayMinutes : 0;

  for (const conn of lastResults) {
    if (conn.id === ev.connectionId) {
      conn.status = status;
      conn.delayMinutes = delay;
    }
  }

  const w = watched.get(ev.connectionId);
  if (w) {
    const wasDisturbed = w.status !== "ok";
    const previous = w.lastNotified || null;
    const next = { status, delayMinutes: delay };
    const notify = shouldNotify(previous, next);
    w.status = status;
    w.delayMinutes = delay;
    w.lastNotified = rememberedState(previous, next, notify);
    saveWatched();

    if (status === "ok" && wasDisturbed) {
      showToast(`Störung aufgehoben: ${w.from} → ${w.to} (${w.departure})`, "ok", { autoHide: 4000 });
    }
    renderAll();
    if (notify) await notifyWithAlternative(w, notificationText(ev, previous), ev.type, ev.connectionId);
  } else {
    renderAll();
  }
  // Andere Störungen ändern evtl. die Alternativen gestörter Verbindungen
  refreshAlternatives();
}

/** Alle bekannten Verbindungen (Suchergebnisse und beobachtete). */
function allKnownConnections() {
  return [...lastResults, ...watched.values()];
}

/**
 * Verarbeitet ein Aufzugs-Event ({stopId, stopName, status: "out"|"resolved"}):
 * Badge bei allen Verbindungen über diesen Ort setzen bzw. entfernen. Bei
 * "out" bekommt jede betroffene beobachtete Verbindung ein Pop-up – egal ob
 * sie barrierefrei beobachtet wird oder nicht. "resolved" ohne Pop-up.
 */
function handleElevator(ev) {
  const affectedWatched = [];
  for (const conn of allKnownConnections()) {
    if (!(conn.stopIds || []).includes(ev.stopId)) continue;
    const known = conn.elevatorOutages || [];
    const isNew = ev.status === "out" && !known.includes(ev.stopName);
    conn.elevatorOutages = known.filter((n) => n !== ev.stopName);
    if (ev.status === "out") conn.elevatorOutages.push(ev.stopName);
    // Pop-up nur für beobachtete Verbindungen, für die die Störung neu ist
    if (isNew && watched.get(conn.id) === conn) affectedWatched.push(conn);
  }
  saveWatched();
  renderAll();

  for (const conn of affectedWatched) {
    const text = `Aufzug in ${ev.stopName} außer Betrieb – betrifft Ihre Verbindung ${conn.from} → ${conn.to} (${conn.departure}).`;
    if (conn.accessibleOnly) {
      // Barrierefrei beobachtet: Aufzugsstörung zählt als Störung → mit Alternative
      notifyWithAlternative(conn, text, "elevator", "elevator-" + conn.id);
    } else {
      showToast(text, "elevator", { view: true });
      showSystemNotification(text, "elevator-" + conn.id);
    }
  }
  refreshAlternatives(); // barrierefreie Alternativen hängen von Aufzügen ab
}

/**
 * Gleicht den Status der beobachteten Verbindungen mit dem Server ab
 * (beim Laden und nach einem Neuverbinden), damit verpasste Events nicht
 * verloren gehen. Nur geänderte Verbindungen werden wie ein Event behandelt.
 */
async function syncWatched() {
  if (watched.size === 0) return;
  try {
    // Verspätungen und Ausfälle
    const active = await fetchJSON("/admin/disruptions");
    const byId = new Map(active.map((d) => [d.connectionId, d]));
    for (const w of [...watched.values()]) {
      const d = byId.get(w.id);
      if (d && (d.type !== w.status || d.delayMinutes !== w.delayMinutes)) {
        handleDisruption(d);
      } else if (!d && w.status !== "ok") {
        handleDisruption({ connectionId: w.id, type: "resolved", delayMinutes: 0, notify: false });
      }
    }

    // Aufzüge: neue Störungen wie ein Event behandeln (mit Pop-up),
    // behobene still entfernen.
    const outages = await fetchJSON("/admin/elevator-outages");
    for (const w of [...watched.values()]) {
      const current = outages.filter((o) => (w.stopIds || []).includes(o.stopId));
      const known = w.elevatorOutages || [];
      w.elevatorOutages = known.filter((name) => current.some((o) => o.stopName === name));
      for (const o of current) {
        if (!w.elevatorOutages.includes(o.stopName)) handleElevator({ ...o, status: "out" });
      }
    }
    saveWatched();
    renderAll();
    refreshAlternatives();
  } catch {
    // nächster Versuch beim nächsten Verbinden
  }
}

// ---------------------------------------------------------------------------
// Live-Verbindung zum Server (SSE)
// ---------------------------------------------------------------------------

function connectEvents() {
  const source = new EventSource("/api/events");
  source.addEventListener("disruption", (e) => {
    try {
      handleDisruption(JSON.parse(e.data));
    } catch (err) {
      console.error("Ungültiges Event", err);
    }
  });
  source.addEventListener("elevator", (e) => {
    try {
      handleElevator(JSON.parse(e.data));
    } catch (err) {
      console.error("Ungültiges Event", err);
    }
  });
  source.addEventListener("open", () => {
    $("offline").hidden = true;
    syncWatched();
  });
  // EventSource verbindet sich selbst neu, wir zeigen nur einen Hinweis.
  source.addEventListener("error", () => {
    $("offline").hidden = false;
  });
}

// ---------------------------------------------------------------------------
// Start
// ---------------------------------------------------------------------------

function init() {
  setupTabs();
  const stopCallbacks = { onSelect: autoSearch, onInvalidate: stopInvalidated, onLeave: stopFieldLeft };
  setupAutocomplete($("from"), $("from-suggestions"), $("from-hint"), stopCallbacks);
  setupAutocomplete($("to"), $("to-suggestions"), $("to-hint"), stopCallbacks);
  $("swap").addEventListener("click", swapStops);
  $("time").value = nowHHMM();
  $("search-form").addEventListener("submit", search);
  // Automatische Neusuche auch bei Abfahrt/Ankunft und dem Barrierefrei-Filter
  // (nicht beim Zeitfeld: das feuert beim Tippen zu oft, dafür gibt es den Button).
  document.querySelectorAll('input[name="mode"]').forEach((r) => r.addEventListener("change", autoSearch));
  $("accessible").addEventListener("change", autoSearch);

  loadWatched();
  renderWatched();
  connectEvents();
}

init();