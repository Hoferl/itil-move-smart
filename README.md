# Pendler-Assistent – Prototyp (Sprint 1)

Prototyp für das Uni-Projekt: Fahrgäste suchen Verbindungen (User Story 1)
und werden live über Verspätungen und Ausfälle beobachteter Verbindungen
informiert (User Story 2). Keine echten Verkehrsdaten, alles im Speicher.

- Backend: Go ≥ 1.22, nur Standardbibliothek
- Frontend: HTML, CSS, Vanilla JavaScript (kein Build-Schritt)

## Starten

```bash
go run .
```

| Seite            | URL                          |
|------------------|------------------------------|
| Fahrgast-Ansicht | http://localhost:8080/       |
| Admin (Demo)     | http://localhost:8080/admin  |

Tests und Prüfungen:

```bash
go vet ./...
go test ./...
```

## Demo in 4 Schritten

1. `go run .` starten. In Chrome die **Fahrgast-Ansicht** öffnen, DevTools →
   Geräteansicht (z. B. iPhone 14). In einem zweiten Tab **/admin** öffnen.
2. Fahrgast-Ansicht: „Wien“ tippen, *Wien Hbf* aus den Vorschlägen wählen,
   ebenso „Linz“ → *Linz Hbf*. Uhrzeit z. B. 07:00, „Abfahrt“, **Verbindungen
   suchen**. Bei einer Verbindung (z. B. 07:30) auf **Beobachten** tippen und
   Systembenachrichtigungen erlauben.
3. Admin-Tab: Wien Hbf → Linz Hbf, 07:00, **Verbindungen laden**, die 07:30
   auswählen und **+10 min** klicken. Die Fahrgast-Ansicht zeigt sofort ein
   Pop-up („… hat +10 min Verspätung“), eine Systembenachrichtigung und den
   orangen Hinweis an der Karte.
4. Zum Vergleich **+5 min** (nur Statusanzeige, kein Pop-up, da nicht mehr als
   5 min), dann **Ausfall** (rotes Pop-up „… fällt aus“) und **Störung
   aufheben** (Status wieder normal).

## Störung per curl

```bash
# Verspätung
curl -X POST localhost:8080/admin/disruption \
  -H 'Content-Type: application/json' \
  -d '{"connectionId": "wien-hbf_linz-hbf_r1_0730", "type": "delay", "delayMinutes": 10}'

# Ausfall
curl -X POST localhost:8080/admin/disruption \
  -d '{"connectionId": "wien-hbf_linz-hbf_r1_0730", "type": "cancel"}'

# Aufheben
curl -X DELETE localhost:8080/admin/disruption/wien-hbf_linz-hbf_r1_0730

# Live-Events mitlesen
curl -N localhost:8080/api/events
```

Verbindungs-IDs haben die Form `<von>_<nach>_r<Variante>_<HHMM>` und stehen
auch in der Antwort von `/api/connections`.

## API

| Methode | Pfad | Zweck |
|---|---|---|
| GET | `/api/stops?q=<text>` | Autovervollständigung der Orte |
| GET | `/api/connections?from=<id>&to=<id>&time=HH:MM&mode=departure\|arrival` | 5 Verbindungen ab bzw. bis zur Zeit |
| GET | `/api/events` | SSE-Stream, Event `disruption` |
| POST | `/admin/disruption` | Störung setzen (`delay` oder `cancel`) |
| DELETE | `/admin/disruption/{connectionId}` | Störung aufheben (Event `type: "resolved"`) |
| GET | `/admin/disruptions` | aktive Störungen |

Fehler liefern HTTP 400 (bzw. 404 beim Aufheben ohne Störung) mit
`{"error": "..."}`.

## Projektstruktur

```
main.go         Server-Start, Routing, embed
data.go         Datenmodell, Orte, Routenvarianten, Generierung der Abfahrten
search.go       /api/stops, /api/connections
events.go       Störungen, SSE-Broker, Admin-Endpunkte, Benachrichtigungsschwelle
*_test.go       Unit-Tests
static/         index.html + app.js + style.css (Fahrgast), admin.html
```

## Hinweise

- Fahrplan wiederholt sich täglich (05:00–23:00); Datum spielt keine Rolle.
  Eine Suche nach der letzten Abfahrt liefert keine Verbindungen des Folgetags.
- Beobachtete Verbindungen merkt sich nur der Browser (`localStorage`).
  Störungen liegen im Speicher des Servers und sind nach einem Neustart weg.
- Ob eine Störung benachrichtigt wird (Ausfall oder Verspätung > 5 min),
  entscheidet `shouldNotify` in `events.go`; das Event trägt das Ergebnis als
  Feld `notify`.
