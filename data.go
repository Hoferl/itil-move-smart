package main

import (
	"fmt"
	"slices"
)

// Stop ist eine Haltestelle bzw. ein Ort.
type Stop struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Connection ist eine einzelne Fahrt von From nach To.
// Zeiten sind Minuten seit Mitternacht (Werte > 1440 = nach Mitternacht).
type Connection struct {
	ID        string
	From      string   // Stop-ID
	To        string   // Stop-ID
	Departure int      // Minuten seit Mitternacht
	Arrival   int      // Minuten seit Mitternacht
	Transfers int      // Anzahl Umstiege
	Via       []string // Namen der Umstiegsorte, darf leer sein
}

// Duration liefert die Fahrzeit in Minuten.
func (c Connection) Duration() int { return c.Arrival - c.Departure }

// Disruption ist eine Störung (Verspätung oder Ausfall) einer Verbindung.
type Disruption struct {
	ConnectionID string
	Type         string // "delay" oder "cancel"
	DelayMinutes int    // nur bei "delay"
}

// routeVariant beschreibt eine Art, von A nach B zu kommen. Aus jeder
// Variante werden beim Start die einzelnen Abfahrten generiert.
type routeVariant struct {
	From, To  string
	Minutes   int
	Transfers int
	Via       []string
}

// stops sind die Orte des Prototyps (Ostösterreich).
var stops = []Stop{
	{"wien-hbf", "Wien Hbf"},
	{"wien-meidling", "Wien Meidling"},
	{"moedling", "Mödling"},
	{"baden", "Baden"},
	{"wiener-neustadt-hbf", "Wiener Neustadt Hbf"},
	{"st-poelten-hbf", "St. Pölten Hbf"},
	{"linz-hbf", "Linz Hbf"},
}

// variants: pro Ortspaar 2–3 Varianten. Hier steht nur eine Richtung,
// die Gegenrichtung wird automatisch erzeugt (Via in umgekehrter Reihenfolge).
// Die erste Variante je Paar fährt alle 30 min, alle weiteren alle 60 min.
var variants = [][]routeVariant{
	// Wien Hbf
	{{"wien-hbf", "wien-meidling", 5, 0, nil}, {"wien-hbf", "wien-meidling", 14, 1, []string{"Matzleinsdorfer Platz"}}},
	{{"wien-hbf", "moedling", 14, 0, nil}, {"wien-hbf", "moedling", 22, 1, []string{"Wien Meidling"}}},
	{{"wien-hbf", "baden", 22, 0, nil}, {"wien-hbf", "baden", 31, 1, []string{"Mödling"}}},
	{{"wien-hbf", "wiener-neustadt-hbf", 30, 0, nil}, {"wien-hbf", "wiener-neustadt-hbf", 45, 1, []string{"Baden"}}},
	{{"wien-hbf", "st-poelten-hbf", 26, 0, nil}, {"wien-hbf", "st-poelten-hbf", 42, 1, []string{"Wien Meidling"}}},
	{{"wien-hbf", "linz-hbf", 75, 0, nil}, {"wien-hbf", "linz-hbf", 98, 1, []string{"St. Pölten Hbf"}}, {"wien-hbf", "linz-hbf", 120, 2, []string{"Wien Meidling", "Amstetten"}}},
	// Wien Meidling
	{{"wien-meidling", "moedling", 9, 0, nil}, {"wien-meidling", "moedling", 17, 1, []string{"Liesing"}}},
	{{"wien-meidling", "baden", 17, 0, nil}, {"wien-meidling", "baden", 26, 1, []string{"Mödling"}}},
	{{"wien-meidling", "wiener-neustadt-hbf", 26, 0, nil}, {"wien-meidling", "wiener-neustadt-hbf", 38, 1, []string{"Baden"}}},
	{{"wien-meidling", "st-poelten-hbf", 24, 0, nil}, {"wien-meidling", "st-poelten-hbf", 55, 1, []string{"Wien Hütteldorf"}}},
	{{"wien-meidling", "linz-hbf", 72, 0, nil}, {"wien-meidling", "linz-hbf", 95, 1, []string{"St. Pölten Hbf"}}},
	// Mödling
	{{"moedling", "baden", 8, 0, nil}, {"moedling", "baden", 18, 1, []string{"Guntramsdorf"}}},
	{{"moedling", "wiener-neustadt-hbf", 18, 0, nil}, {"moedling", "wiener-neustadt-hbf", 30, 1, []string{"Baden"}}},
	{{"moedling", "st-poelten-hbf", 45, 1, []string{"Wien Meidling"}}, {"moedling", "st-poelten-hbf", 68, 2, []string{"Wien Meidling", "Wien Hütteldorf"}}},
	{{"moedling", "linz-hbf", 92, 1, []string{"Wien Meidling"}}, {"moedling", "linz-hbf", 115, 2, []string{"Wien Meidling", "St. Pölten Hbf"}}},
	// Baden
	{{"baden", "wiener-neustadt-hbf", 12, 0, nil}, {"baden", "wiener-neustadt-hbf", 20, 1, []string{"Bad Vöslau"}}},
	{{"baden", "st-poelten-hbf", 55, 1, []string{"Wien Meidling"}}, {"baden", "st-poelten-hbf", 85, 2, []string{"Mödling", "Wien Meidling"}}},
	{{"baden", "linz-hbf", 100, 1, []string{"Wien Meidling"}}, {"baden", "linz-hbf", 125, 2, []string{"Wien Meidling", "St. Pölten Hbf"}}},
	// Wiener Neustadt
	{{"wiener-neustadt-hbf", "st-poelten-hbf", 60, 1, []string{"Wien Meidling"}}, {"wiener-neustadt-hbf", "st-poelten-hbf", 90, 2, []string{"Baden", "Wien Meidling"}}},
	{{"wiener-neustadt-hbf", "linz-hbf", 105, 1, []string{"Wien Meidling"}}, {"wiener-neustadt-hbf", "linz-hbf", 130, 2, []string{"Wien Meidling", "St. Pölten Hbf"}}},
	// St. Pölten
	{{"st-poelten-hbf", "linz-hbf", 48, 0, nil}, {"st-poelten-hbf", "linz-hbf", 70, 0, nil}, {"st-poelten-hbf", "linz-hbf", 85, 1, []string{"Amstetten"}}},
}

// Fahrplan-Rahmen für die generierten Abfahrten.
const (
	firstDeparture = 5 * 60  // 05:00
	lastDeparture  = 23 * 60 // 23:00
)

// Indizes, die beim Start aufgebaut werden.
var (
	stopsByID       = map[string]Stop{}
	connections     []Connection // sortiert nach Abfahrt
	connectionsByID = map[string]Connection{}
)

func init() {
	for _, s := range stops {
		stopsByID[s.ID] = s
	}
	connections = generateConnections(variants)
	for _, c := range connections {
		connectionsByID[c.ID] = c
	}
}

// generateConnections erzeugt aus den Varianten (beide Richtungen) alle
// Abfahrten eines Tages, sortiert nach Abfahrtszeit.
func generateConnections(pairs [][]routeVariant) []Connection {
	var result []Connection
	for _, pair := range pairs {
		for i, v := range pair {
			back := routeVariant{From: v.To, To: v.From, Minutes: v.Minutes, Transfers: v.Transfers, Via: slices.Clone(v.Via)}
			slices.Reverse(back.Via)

			interval, offset := 60, 15*i // Variante 1: alle 30 min ab :00, sonst stündlich ab :15 / :30
			if i == 0 {
				interval, offset = 30, 0
			}
			for _, rv := range []routeVariant{v, back} {
				for dep := firstDeparture + offset; dep <= lastDeparture; dep += interval {
					result = append(result, Connection{
						ID:        fmt.Sprintf("%s_%s_r%d_%s", rv.From, rv.To, i+1, compactTime(dep)),
						From:      rv.From,
						To:        rv.To,
						Departure: dep,
						Arrival:   dep + rv.Minutes,
						Transfers: rv.Transfers,
						Via:       rv.Via,
					})
				}
			}
		}
	}
	slices.SortStableFunc(result, func(a, b Connection) int { return a.Departure - b.Departure })
	return result
}

// formatTime wandelt Minuten seit Mitternacht in "HH:MM" um.
func formatTime(min int) string {
	min %= 24 * 60
	return fmt.Sprintf("%02d:%02d", min/60, min%60)
}

// compactTime wie formatTime, aber ohne Doppelpunkt (für IDs): "0730".
func compactTime(min int) string {
	return fmt.Sprintf("%02d%02d", min/60%24, min%60)
}
