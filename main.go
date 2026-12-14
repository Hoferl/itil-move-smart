// MoveSmart (Pendler-Assistent) – Prototyp, Sprint 1 und 2.
//
// Start: go run .   →   http://localhost:8080
package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
)

//go:embed static
var staticFiles embed.FS

const addr = ":8080"

// newMux registriert alle Routen. Als eigene Funktion, damit Tests den
// kompletten Server mit httptest starten können.
func newMux() *http.ServeMux {
	mux := http.NewServeMux()

	static, err := fs.Sub(staticFiles, "static")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("GET /", http.FileServerFS(static))

	// Suche (User Story 1)
	mux.HandleFunc("GET /api/stops", handleStops)
	mux.HandleFunc("GET /api/connections", handleConnections)
	mux.HandleFunc("GET /api/alternatives", handleAlternatives)

	// Störungen und Live-Events (User Story 2)
	mux.HandleFunc("GET /api/events", handleEvents)
	mux.HandleFunc("POST /admin/disruption", handleSetDisruption)
	mux.HandleFunc("DELETE /admin/disruption/{connectionId}", handleClearDisruption)
	mux.HandleFunc("GET /admin/disruptions", handleListDisruptions)

	// Aufzugsstörungen (Sprint 2)
	mux.HandleFunc("POST /admin/elevator-outage", handleSetElevatorOutage)
	mux.HandleFunc("DELETE /admin/elevator-outage/{stopId}", handleClearElevatorOutage)
	mux.HandleFunc("GET /admin/elevator-outages", handleListElevatorOutages)

	// Test-Login (Sprint 4, nur Demo-Zugänge)
	mux.HandleFunc("POST /api/login", handleLogin)

	// Admin-Seite für die Demo
	mux.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, static, "admin.html")
	})

	return mux
}

func main() {
	log.Printf("Pendler-Assistent läuft auf http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, newMux()))
}
