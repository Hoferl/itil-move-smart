package main

import (
	"cmp"
	"net/http"
	"slices"
)

const (
	maxAlternatives          = 2  // so viele Alternativen liefert die API höchstens
	alternativeWindowMinutes = 90 // Abfahrt höchstens so viele Minuten nach der gestörten Verbindung
)

// actualArrival ist die Ankunft inklusive aktueller Verspätung.
func actualArrival(c Connection) int {
	_, delay := connectionStatus(c.ID)
	return c.Arrival + delay
}

// findAlternatives sucht bis zu 2 Alternativen für eine gestörte Verbindung:
//  1. gleiche Strecke (Start und Ziel), aber nicht die Verbindung selbst
//  2. Abfahrt frühestens zur planmäßigen Abfahrt, höchstens 90 min danach
//  3. selbst nicht ausgefallen und nicht mehr als 5 min verspätet
//  4. bei accessibleOnly: nur barrierefrei und ohne Aufzugsstörung
//  5. sortiert nach tatsächlicher Ankunft (planmäßig + Verspätung)
//
// Gibt es keine Alternative, ist die Liste leer (nicht nil).
func findAlternatives(orig Connection, accessibleOnly bool) []Connection {
	result := []Connection{}
	for _, c := range connections {
		if c.From != orig.From || c.To != orig.To || c.ID == orig.ID { // Regel 1
			continue
		}
		if c.Departure < orig.Departure || c.Departure > orig.Departure+alternativeWindowMinutes { // Regel 2
			continue
		}
		if status, delay := connectionStatus(c.ID); status == "cancel" || delay > notifyDelayThreshold { // Regel 3
			continue
		}
		if accessibleOnly && (!c.Accessible || hasElevatorOutage(c)) { // Regel 4
			continue
		}
		result = append(result, c)
	}
	slices.SortStableFunc(result, func(a, b Connection) int { // Regel 5
		return cmp.Or(cmp.Compare(actualArrival(a), actualArrival(b)), cmp.Compare(a.Departure, b.Departure))
	})
	return result[:min(len(result), maxAlternatives)]
}

// GET /api/alternatives?connectionId=<id>&accessible=true|false
func handleAlternatives(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	orig, ok := connectionsByID[q.Get("connectionId")]
	if !ok {
		writeError(w, http.StatusBadRequest, "unbekannte connectionId")
		return
	}
	accessible, err := parseAccessible(q.Get("accessible"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toJSONList(findAlternatives(orig, accessible)))
}
