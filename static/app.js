// Pendler-Assistent – Fahrgast-Ansicht (Vanilla JS, kein Build-Schritt)
"use strict";

// ---------------------------------------------------------------------------
// Hilfsfunktionen
// ---------------------------------------------------------------------------

const $ = (id) => document.getElementById(id);

/** Erzeugt ein Element mit optionaler CSS-Klasse und Text. */
function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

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

/** Holt JSON; wirft bei HTTP-Fehlern einen Error mit der Server-Meldung. */
async function fetchJSON(url, options) {
  const res = await fetch(url, options);
  const data = await res.json().catch(() => null);
  if (!res.ok) throw new Error((data && data.error) || `HTTP ${res.status}`);
  return data;
}

// ---------------------------------------------------------------------------
// Autovervollständigung für "Von" und "Nach"
// Die ID des gewählten Orts steht in input.dataset.id. Wird getippt, ohne
// einen Vorschlag zu wählen, ist dataset.id leer.
// ---------------------------------------------------------------------------

function setupAutocomplete(input, list, hint) {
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
    delete input.dataset.id; // Freitext gilt erst nach Auswahl als gültig
    clearTimeout(timer);
    timer = setTimeout(load, 200);
  });
  input.addEventListener("focus", () => {
    clearTimeout(timer);
    timer = setTimeout(load, 200);
  });
  input.addEventListener("blur", close);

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

/** Text für den Störungshinweis, oder "" wenn alles ok ist. */
function statusText(conn) {
  if (conn.status === "cancel") return "Fällt aus";
  if (conn.status === "delay") return `+${conn.delayMinutes} min`;
  return "";
}

/** Baut eine Karte für eine Verbindung. */
function renderCard(conn) {
  const card = el("article", "card " + conn.status);
  card.dataset.id = conn.id;

  const top = el("div", "card-top");
  top.append(el("span", "times", `${conn.departure} → ${conn.arrival}`));
  if (conn.status !== "ok") top.append(el("span", "badge " + conn.status, statusText(conn)));
  card.append(top);

  card.append(el("div", "route", `${conn.from} → ${conn.to}`));

  const transfers = conn.transfers === 1 ? "1 Umstieg" : `${conn.transfers} Umstiege`;
  const via = conn.via.length > 0 ? "über " + conn.via.join(", ") : "direkt";
  card.append(el("div", "details", `${formatDuration(conn.duration)} · ${transfers} · ${via}`));

  return card;
}

// ---------------------------------------------------------------------------
// Suche
// ---------------------------------------------------------------------------

let lastResults = []; // zuletzt angezeigte Verbindungen

function showMessage(text, isError) {
  const msg = $("message");
  msg.textContent = text;
  msg.classList.toggle("error", !!isError);
  msg.hidden = !text;
}

function renderResults() {
  $("results").replaceChildren(...lastResults.map(renderCard));
}

async function search(event) {
  event.preventDefault();
  const from = $("from");
  const to = $("to");

  // Nur ausgewählte Vorschläge (mit ID) werden abgeschickt.
  const fromOk = !!from.dataset.id;
  const toOk = !!to.dataset.id;
  markValid(from, $("from-hint"), fromOk);
  markValid(to, $("to-hint"), toOk);
  if (!fromOk || !toOk) return;

  if (from.dataset.id === to.dataset.id) {
    showMessage("Start und Ziel sind gleich. Bitte ein anderes Ziel wählen.", true);
    return;
  }

  const params = new URLSearchParams({
    from: from.dataset.id,
    to: to.dataset.id,
    time: $("time").value,
    mode: document.querySelector('input[name="mode"]:checked').value,
  });

  try {
    lastResults = await fetchJSON("/api/connections?" + params);
    renderResults();
    showMessage(lastResults.length === 0
      ? "Keine Verbindungen zu dieser Zeit gefunden. Bitte eine andere Uhrzeit versuchen."
      : "");
  } catch (err) {
    lastResults = [];
    renderResults();
    showMessage("Suche fehlgeschlagen: " + err.message, true);
  }
}

function swapStops() {
  const from = $("from");
  const to = $("to");
  [from.value, to.value] = [to.value, from.value];
  const fromId = from.dataset.id;
  const toId = to.dataset.id;
  if (toId) from.dataset.id = toId; else delete from.dataset.id;
  if (fromId) to.dataset.id = fromId; else delete to.dataset.id;
}

// ---------------------------------------------------------------------------
// Start
// ---------------------------------------------------------------------------

function init() {
  setupAutocomplete($("from"), $("from-suggestions"), $("from-hint"));
  setupAutocomplete($("to"), $("to-suggestions"), $("to-hint"));
  $("swap").addEventListener("click", swapStops);
  $("time").value = nowHHMM();
  $("search-form").addEventListener("submit", search);
}

init();
