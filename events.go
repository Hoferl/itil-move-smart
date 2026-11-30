package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"slices"
	"sync"
	"time"
)

// notifyDelayThreshold: Verspätungen müssen größer als dieser Wert (in
// Minuten) sein, damit Fahrgäste benachrichtigt werden.
const notifyDelayThreshold = 5

// pingInterval: so oft wird ein SSE-Kommentar gesendet, damit die
// Verbindung offen bleibt. Variable, damit Tests sie verkürzen können.
var pingInterval = 20 * time.Second

// ---------------------------------------------------------------------------
// Störungen (im Speicher)
// ---------------------------------------------------------------------------

var (
	disruptionsMu sync.RWMutex
	disruptions   = map[string]Disruption{} // Schlüssel: ConnectionID
)

// connectionStatus liefert den aktuellen Störungsstatus einer Verbindung:
// "ok", "delay" oder "cancel" sowie die Verspätung in Minuten.
func connectionStatus(id string) (string, int) {
	disruptionsMu.RLock()
	defer disruptionsMu.RUnlock()
	d, ok := disruptions[id]
	if !ok {
		return "ok", 0
	}
	return d.Type, d.DelayMinutes
}

// shouldNotify entscheidet, ob eine Störung eine Benachrichtigung auslöst:
// bei Ausfall immer, bei Verspätung nur über notifyDelayThreshold Minuten.
func shouldNotify(eventType string, delayMinutes int) bool {
	switch eventType {
	case "cancel":
		return true
	case "delay":
		return delayMinutes > notifyDelayThreshold
	default:
		return false
	}
}

// disruptionEvent ist der Inhalt eines SSE-Events und ein Eintrag in der
// Störungsliste der Admin-Seite.
type disruptionEvent struct {
	ConnectionID string `json:"connectionId"`
	Type         string `json:"type"` // "delay", "cancel" oder "resolved"
	DelayMinutes int    `json:"delayMinutes"`
	From         string `json:"from"`      // Name Startort
	To           string `json:"to"`        // Name Zielort
	Departure    string `json:"departure"` // planmäßige Abfahrt "HH:MM"
	Notify       bool   `json:"notify"`    // Ergebnis von shouldNotify
}

func newEvent(c Connection, eventType string, delay int) disruptionEvent {
	return disruptionEvent{
		ConnectionID: c.ID,
		Type:         eventType,
		DelayMinutes: delay,
		From:         stopsByID[c.From].Name,
		To:           stopsByID[c.To].Name,
		Departure:    formatTime(c.Departure),
		Notify:       shouldNotify(eventType, delay),
	}
}

// ---------------------------------------------------------------------------
// SSE-Broker: verteilt Events an alle verbundenen Clients
// ---------------------------------------------------------------------------

type broker struct {
	mu      sync.Mutex
	clients map[chan []byte]struct{}
}

var events = &broker{clients: map[chan []byte]struct{}{}}

func (b *broker) subscribe() chan []byte {
	ch := make(chan []byte, 16) // Puffer, damit ein langsamer Client niemanden blockiert
	b.mu.Lock()
	b.clients[ch] = struct{}{}
	b.mu.Unlock()
	return ch
}

func (b *broker) unsubscribe(ch chan []byte) {
	b.mu.Lock()
	delete(b.clients, ch)
	b.mu.Unlock()
}

func (b *broker) count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.clients)
}

// publish sendet ein Event mit Namen (z. B. "disruption", "elevator") und
// JSON-Daten an alle Clients. Ist der Puffer eines Clients voll, wird das
// Event für ihn verworfen statt zu blockieren.
func (b *broker) publish(name string, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		log.Printf("event: %v", err)
		return
	}
	msg := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", name, data))
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.clients {
		select {
		case ch <- msg:
		default:
		}
	}
}

// GET /api/events – SSE-Stream
func handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming nicht unterstützt", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := events.subscribe()
	defer events.unsubscribe(ch)

	fmt.Fprint(w, ": verbunden\n\n")
	flusher.Flush()

	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done(): // Client hat die Verbindung getrennt
			return
		case msg := <-ch:
			w.Write(msg)
			flusher.Flush()
		case <-ticker.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

// ---------------------------------------------------------------------------
// Admin-Endpunkte (nur für die Demo)
// ---------------------------------------------------------------------------

// POST /admin/disruption
// Body: {"connectionId": "...", "type": "delay", "delayMinutes": 10}
//
//	oder {"connectionId": "...", "type": "cancel"}
func handleSetDisruption(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ConnectionID string `json:"connectionId"`
		Type         string `json:"type"`
		DelayMinutes int    `json:"delayMinutes"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "ungültiges JSON")
		return
	}
	c, ok := connectionsByID[req.ConnectionID]
	if !ok {
		writeError(w, http.StatusBadRequest, "unbekannte connectionId")
		return
	}
	switch req.Type {
	case "delay":
		if req.DelayMinutes < 1 || req.DelayMinutes > 999 {
			writeError(w, http.StatusBadRequest, "delayMinutes muss zwischen 1 und 999 liegen")
			return
		}
	case "cancel":
		req.DelayMinutes = 0
	default:
		writeError(w, http.StatusBadRequest, "ungültiger Typ, erlaubt: delay oder cancel")
		return
	}

	disruptionsMu.Lock()
	disruptions[c.ID] = Disruption{ConnectionID: c.ID, Type: req.Type, DelayMinutes: req.DelayMinutes}
	disruptionsMu.Unlock()

	ev := newEvent(c, req.Type, req.DelayMinutes)
	events.publish("disruption", ev)
	writeJSON(w, http.StatusOK, ev)
}

// DELETE /admin/disruption/{connectionId}
func handleClearDisruption(w http.ResponseWriter, r *http.Request) {
	c, ok := connectionsByID[r.PathValue("connectionId")]
	if !ok {
		writeError(w, http.StatusBadRequest, "unbekannte connectionId")
		return
	}

	disruptionsMu.Lock()
	_, existed := disruptions[c.ID]
	delete(disruptions, c.ID)
	disruptionsMu.Unlock()

	if !existed {
		writeError(w, http.StatusNotFound, "für diese Verbindung gibt es keine Störung")
		return
	}
	ev := newEvent(c, "resolved", 0)
	events.publish("disruption", ev)
	writeJSON(w, http.StatusOK, ev)
}

// GET /admin/disruptions – aktuelle Störungen, sortiert nach Abfahrt
func handleListDisruptions(w http.ResponseWriter, r *http.Request) {
	disruptionsMu.RLock()
	list := make([]disruptionEvent, 0, len(disruptions))
	for _, d := range disruptions {
		list = append(list, newEvent(connectionsByID[d.ConnectionID], d.Type, d.DelayMinutes))
	}
	disruptionsMu.RUnlock()

	slices.SortFunc(list, func(a, b disruptionEvent) int {
		return cmp.Or(cmp.Compare(a.Departure, b.Departure), cmp.Compare(a.ConnectionID, b.ConnectionID))
	})
	writeJSON(w, http.StatusOK, list)
}
