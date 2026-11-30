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
 *   kind:  "accessible", "elevator", "bus", "delay", "cancel" oder "ok" (Farbe)
 *   title: optionale längere Erklärung
 */
function badge(kind, symbol, text, title) {
  const node = el("span", "badge " + kind);
  const icon = el("span", "badge-icon", symbol);
  icon.setAttribute("aria-hidden", "true");
  node.append(icon, el("span", "", text));
  if (title) node.title = title;
  return node;
}

/** Badge für den Störungsstatus einer Verbindung, oder null wenn alles ok ist. */
function statusBadge(status, delayMinutes) {
  if (status === "cancel") return badge("cancel", "✖", "Fällt aus", "Diese Verbindung fällt aus.");
  if (status === "delay") return badge("delay", "⏱", `+${delayMinutes} min`, `Voraussichtlich ${delayMinutes} Minuten Verspätung.`);
  return null;
}

/**
 * Alle Badges einer Verbindung in einer Zeile: Störung, Barrierefreiheit,
 * Aufzugsstörungen, Bus. Nicht barrierefreie Verbindungen bekommen bewusst
 * kein Badge. Liefert null, wenn es nichts anzuzeigen gibt.
 *   options.showMode: Verkehrsmittel immer zeigen, auch "Zug" (für Alternativen)
 */
function connectionBadges(conn, options = {}) {
  const list = [statusBadge(conn.status, conn.delayMinutes)];
  if (conn.accessible) {
    list.push(badge("accessible", "♿", "Barrierefrei", "Stufenloser Zugang an allen Orten dieser Verbindung."));
  }
  for (const name of conn.elevatorOutages || []) {
    list.push(badge("elevator", "⚠", `Aufzug außer Betrieb: ${name}`, `In ${name} ist ein Aufzug außer Betrieb. Bahnsteige sind evtl. nicht stufenlos erreichbar.`));
  }
  if (conn.mode === "Bus") {
    list.push(badge("bus", "🚌", "Bus", "Diese Verbindung fährt mit dem Bus (Niederflur)."));
  } else if (options.showMode) {
    list.push(badge("train", "🚆", "Zug"));
  }

  const badges = list.filter(Boolean);
  if (badges.length === 0) return null;
  const row = el("div", "badges");
  row.append(...badges);
  return row;
}
