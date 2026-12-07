package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
)

// maxResults ist die Anzahl Verbindungen, die eine Suche liefert.
const maxResults = 5

// umlautReplacer sorgt dafür, dass "Pölten", "pölten" und "poelten" gleich behandelt werden.
var umlautReplacer = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss")

// normalize macht Text vergleichbar: Kleinbuchstaben, Umlaute ausgeschrieben.
func normalize(s string) string {
	return umlautReplacer.Replace(strings.ToLower(strings.TrimSpace(s)))
}

// searchStops liefert alle Orte, deren Name q enthält. Leeres q → alle Orte.
func searchStops(q string) []Stop {
	nq := normalize(q)
	result := []Stop{}
	for _, s := range stops {
		if strings.Contains(normalize(s.Name), nq) {
			result = append(result, s)
		}
	}
	return result
}

// parseTime wandelt "HH:MM" in Minuten seit Mitternacht um.
func parseTime(s string) (int, error) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, errors.New("ungültige Zeit, erwartet HH:MM")
	}
	return t.Hour()*60 + t.Minute(), nil
}

// parseAccessible liest den optionalen Parameter accessible ("", "true", "false").
func parseAccessible(s string) (bool, error) {
	switch s {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	}
	return false, errors.New("accessible muss true oder false sein")
}

// searchConnections sucht Verbindungen von from nach to.
//   - mode "departure": die nächsten 5 mit Abfahrt ab timeStr
//   - mode "arrival":   die letzten 5 mit Ankunft bis timeStr
//   - accessibleOnly:   nur barrierefreie Verbindungen
//
// Das Ergebnis ist immer aufsteigend nach Abfahrt sortiert.
func searchConnections(from, to, timeStr, mode string, accessibleOnly bool) ([]Connection, error) {
	if _, ok := stopsByID[from]; !ok {
		return nil, errors.New("unbekannter Startort")
	}
	if _, ok := stopsByID[to]; !ok {
		return nil, errors.New("unbekannter Zielort")
	}
	if from == to {
		return nil, errors.New("Start und Ziel dürfen nicht gleich sein")
	}
	t, err := parseTime(timeStr)
	if err != nil {
		return nil, err
	}

	var matches []Connection // connections ist bereits nach Abfahrt sortiert
	for _, c := range connections {
		if c.From == from && c.To == to && (c.Accessible || !accessibleOnly) {
			matches = append(matches, c)
		}
	}

	result := []Connection{}
	switch mode {
	case "departure":
		for _, c := range matches {
			if c.Departure >= t && len(result) < maxResults {
				result = append(result, c)
			}
		}
	case "arrival":
		for _, c := range matches {
			if c.Arrival <= t {
				result = append(result, c)
			}
		}
		// Die 5 mit der spätesten Ankunft behalten, dann wieder nach Abfahrt sortieren.
		slices.SortStableFunc(result, func(a, b Connection) int { return a.Arrival - b.Arrival })
		result = result[max(0, len(result)-maxResults):]
		slices.SortStableFunc(result, func(a, b Connection) int { return a.Departure - b.Departure })
	default:
		return nil, errors.New("ungültiger Modus, erlaubt: departure oder arrival")
	}
	return result, nil
}

// connectionJSON ist die Darstellung einer Verbindung in der API.
type connectionJSON struct {
	ID           string   `json:"id"`
	From         string   `json:"from"` // Name des Startorts
	To           string   `json:"to"`   // Name des Zielorts
	Departure    string   `json:"departure"`
	Arrival      string   `json:"arrival"`
	Duration     int      `json:"duration"`
	Transfers    int      `json:"transfers"`
	Via          []string `json:"via"`
	Status       string   `json:"status"` // "ok", "delay" oder "cancel"
	DelayMinutes int      `json:"delayMinutes"`
	Accessible   bool     `json:"accessible"`
	Mode         string   `json:"mode"`     // "Zug" oder "Bus"
	Operator     Operator `json:"operator"` // Verkehrsanbieter
	StopIDs      []string `json:"stopIds"`  // Start, Via, Ziel
	// Namen der Orte dieser Verbindung mit Aufzugsstörung, sonst leer
	ElevatorOutages []string `json:"elevatorOutages"`
}

func toJSON(c Connection) connectionJSON {
	status, delay := connectionStatus(c.ID)
	return connectionJSON{
		ID:           c.ID,
		From:         stopsByID[c.From].Name,
		To:           stopsByID[c.To].Name,
		Departure:    formatTime(c.Departure),
		Arrival:      formatTime(c.Arrival),
		Duration:     c.Duration(),
		Transfers:    c.Transfers,
		Via:          stopNames(c.Via), // API zeigt weiterhin Namen
		Status:       status,
		DelayMinutes: delay,
		Accessible:   c.Accessible,
		Mode:         c.Mode,
		Operator:     operators[c.OperatorID],
		StopIDs:      c.StopIDs(),

		ElevatorOutages: elevatorOutageNames(c),
	}
}

// GET /api/stops?q=<text>
func handleStops(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, searchStops(r.URL.Query().Get("q")))
}

// GET /api/connections?from=<id>&to=<id>&time=HH:MM&mode=departure|arrival[&accessible=true]
func handleConnections(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	accessible, err := parseAccessible(q.Get("accessible"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	found, err := searchConnections(q.Get("from"), q.Get("to"), q.Get("time"), q.Get("mode"), accessible)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toJSONList(found))
}

func toJSONList(list []Connection) []connectionJSON {
	result := make([]connectionJSON, 0, len(list))
	for _, c := range list {
		result = append(result, toJSON(c))
	}
	return result
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
