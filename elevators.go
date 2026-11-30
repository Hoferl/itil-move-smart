package main

import (
	"encoding/json"
	"net/http"
	"sync"
)

// presetElevatorOutage ist beim Serverstart außer Betrieb, damit die Anzeige
// in der Demo sofort sichtbar ist.
const presetElevatorOutage = "st-poelten-hbf"

// Aufzugsstörungen hängen an Orten (Stop-ID → außer Betrieb).
var (
	elevatorMu      sync.RWMutex
	elevatorOutages = map[string]bool{presetElevatorOutage: true}
)

// elevatorOutageNames liefert die Namen aller Orte der Verbindung (Start,
// Via, Ziel), an denen ein Aufzug außer Betrieb ist. Nie nil.
func elevatorOutageNames(c Connection) []string {
	elevatorMu.RLock()
	defer elevatorMu.RUnlock()
	names := []string{}
	for _, id := range c.StopIDs() {
		if elevatorOutages[id] {
			names = append(names, stopsByID[id].Name)
		}
	}
	return names
}

// hasElevatorOutage: ist die Verbindung von einer Aufzugsstörung betroffen?
func hasElevatorOutage(c Connection) bool {
	return len(elevatorOutageNames(c)) > 0
}

// elevatorEvent ist der Inhalt des SSE-Events "elevator" und ein Eintrag der
// Liste /admin/elevator-outages.
type elevatorEvent struct {
	StopID   string `json:"stopId"`
	StopName string `json:"stopName"`
	Status   string `json:"status"` // "out" oder "resolved"
}

// setElevatorOutage ändert den Status eines Orts und sendet bei einer
// Änderung ein SSE-Event. Liefert false, wenn sich nichts geändert hat.
func setElevatorOutage(stopID string, out bool) bool {
	elevatorMu.Lock()
	changed := elevatorOutages[stopID] != out
	if out {
		elevatorOutages[stopID] = true
	} else {
		delete(elevatorOutages, stopID)
	}
	elevatorMu.Unlock()

	if changed {
		status := "resolved"
		if out {
			status = "out"
		}
		events.publish("elevator", elevatorEvent{StopID: stopID, StopName: stopsByID[stopID].Name, Status: status})
	}
	return changed
}

// POST /admin/elevator-outage  Body: {"stopId": "..."}
func handleSetElevatorOutage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		StopID string `json:"stopId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "ungültiges JSON")
		return
	}
	stop, ok := stopsByID[req.StopID]
	if !ok {
		writeError(w, http.StatusBadRequest, "unbekannte stopId")
		return
	}
	setElevatorOutage(stop.ID, true) // erneutes Melden ist erlaubt, sendet aber kein Event
	writeJSON(w, http.StatusOK, elevatorEvent{StopID: stop.ID, StopName: stop.Name, Status: "out"})
}

// DELETE /admin/elevator-outage/{stopId}
func handleClearElevatorOutage(w http.ResponseWriter, r *http.Request) {
	stop, ok := stopsByID[r.PathValue("stopId")]
	if !ok {
		writeError(w, http.StatusBadRequest, "unbekannte stopId")
		return
	}
	if !setElevatorOutage(stop.ID, false) {
		writeError(w, http.StatusNotFound, "an diesem Ort ist kein Aufzug außer Betrieb")
		return
	}
	writeJSON(w, http.StatusOK, elevatorEvent{StopID: stop.ID, StopName: stop.Name, Status: "resolved"})
}

// GET /admin/elevator-outages – aktuelle Aufzugsstörungen (Reihenfolge wie stops)
func handleListElevatorOutages(w http.ResponseWriter, r *http.Request) {
	elevatorMu.RLock()
	list := []elevatorEvent{}
	for _, s := range stops {
		if elevatorOutages[s.ID] {
			list = append(list, elevatorEvent{StopID: s.ID, StopName: s.Name, Status: "out"})
		}
	}
	elevatorMu.RUnlock()
	writeJSON(w, http.StatusOK, list)
}
