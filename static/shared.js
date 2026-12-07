// MoveSmart – gemeinsame Funktionen für Fahrgast-Ansicht (app.js) und Admin-Seite.
// Wird per <script src="shared.js"> vor dem jeweiligen Skript geladen.
"use strict";

const $ = (id) => document.getElementById(id);

/** Erzeugt ein Element mit optionaler CSS-Klasse und Text. */
function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

/** Holt JSON; wirft bei HTTP-Fehlern einen Error mit der Server-Meldung. */
async function fetchJSON(url, options) {
  const res = await fetch(url, options);
  const data = await res.json().catch(() => null);
  if (!res.ok) throw new Error((data && data.error) || `HTTP ${res.status}`);
  return data;
}

// ---------------------------------------------------------------------------
// Badges: einheitliche Darstellung von Merkmalen (Symbol + kurzer Text)
// ---------------------------------------------------------------------------

/**
 * Ein Badge. Es zeigt immer Text (Hover gibt es am Handy nicht); das Symbol
 * ist für Screenreader ausgeblendet, weil der Text es schon beschreibt.
 *   kind:      "accessible", "elevator", "bus", "train", "delay", "cancel" oder "ok" (Farbe)
 *   title:     optionale längere Erklärung
 *   ariaLabel: optional, wenn der sichtbare Text allein zu knapp ist (z. B. "MRB");
 *              Screenreader lesen dann diesen Text statt Symbol und Kürzel
 */
function badge(kind, symbol, text, title, ariaLabel) {
  const node = el("span", "badge " + kind);
  const icon = el("span", "badge-icon", symbol);
  icon.setAttribute("aria-hidden", "true");
  node.append(icon, el("span", "", text));
  if (title) node.title = title;
  if (ariaLabel) {
    node.setAttribute("role", "img");
    node.setAttribute("aria-label", ariaLabel);
  }
  return node;
}

/**
 * Badge für Verkehrsmittel und Anbieter: "🚌 MRB", "🚌 PB", "🚆 ÖBB".
 * Ohne Anbieter (z. B. alte Einträge im localStorage) wie früher "🚌 Bus" / "🚆 Zug".
 */
function operatorBadge(conn) {
  const isBus = conn.mode === "Bus";
  const kind = isBus ? "bus" : "train";
  const symbol = isBus ? "🚌" : "🚆";
  const modeName = isBus ? "Bus" : "Zug";
  const op = conn.operator;
  if (!op || !op.short) {
    return badge(kind, symbol, modeName, isBus ? "Diese Verbindung fährt mit dem Bus (Niederflur)." : "");
  }
  const full = `${modeName} – ${op.name || op.short}`;
  return badge(kind, symbol, op.short, full, full);
}

/** Badge für den Störungsstatus einer Verbindung, oder null wenn alles ok ist. */
function statusBadge(status, delayMinutes) {
  if (status === "cancel") return badge("cancel", "✖", "Fällt aus", "Diese Verbindung fällt aus.");
  if (status === "delay") return badge("delay", "⏱", `+${delayMinutes} min`, `Voraussichtlich ${delayMinutes} Minuten Verspätung.`);
  return null;
}

/**
 * Alle Badges einer Verbindung in einer Zeile: Störung, Barrierefreiheit,
 * Aufzugsstörungen, Verkehrsmittel mit Anbieter. Nicht barrierefreie
 * Verbindungen bekommen bewusst kein Badge.
 */
function connectionBadges(conn) {
  const list = [statusBadge(conn.status, conn.delayMinutes)];
  if (conn.accessible) {
    list.push(badge("accessible", "♿", "Barrierefrei", "Stufenloser Zugang an allen Orten dieser Verbindung."));
  }
  for (const name of conn.elevatorOutages || []) {
    list.push(badge("elevator", "⚠", `Aufzug außer Betrieb: ${name}`, `In ${name} ist ein Aufzug außer Betrieb. Bahnsteige sind evtl. nicht stufenlos erreichbar.`));
  }
  list.push(operatorBadge(conn));

  const row = el("div", "badges");
  row.append(...list.filter(Boolean));
  return row;
}
