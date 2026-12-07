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
	ID         string
	From       string   // Stop-ID
	To         string   // Stop-ID
	Departure  int      // Minuten seit Mitternacht
	Arrival    int      // Minuten seit Mitternacht
	Transfers  int      // Anzahl Umstiege
	Via        []string // Stop-IDs der Umstiegsorte, darf leer sein
	Accessible bool     // barrierefrei
	Mode       string   // Verkehrsmittel: "Zug" oder "Bus"
	OperatorID string   // Verkehrsanbieter, Schlüssel in operators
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
	Minutes    int      // Fahrzeit
	Via        []string // Stop-IDs der Umstiegsorte; Umstiege = len(Via)
	Accessible bool     // barrierefrei
	Mode       string   // "Zug" oder "Bus"
}

// routePair sind alle Varianten zwischen zwei Orten (eine Richtung; die
// Gegenrichtung wird automatisch erzeugt).
type routePair struct {
	From, To string
	Variants []routeVariant
}

// Verkehrsmittel
const (
	modeTrain = "Zug"
	modeBus   = "Bus"
)

// Operator ist ein Verkehrsanbieter.
type Operator struct {
	ID    string `json:"id"`    // z. B. "postbus"
	Name  string `json:"name"`  // voller Name, z. B. "ÖBB-Postbus"
	Short string `json:"short"` // Kürzel für die Oberfläche, z. B. "PB"
}

// operators: alle Anbieter. Ein weiterer Anbieter ist eine Zeile hier plus
// eine Regel in operatorFor.
var operators = map[string]Operator{
	"oebb":    {"oebb", "ÖBB", "ÖBB"},
	"postbus": {"postbus", "ÖBB-Postbus", "PB"},
	"mrb":     {"mrb", "Mostviertel Regionalbus", "MRB"},
}

// regionalBusStop: Busse, die diesen Ort anfahren (Start, Via oder Ziel),
// fährt der regionale Anbieter "mrb".
const regionalBusStop = "st-poelten-hbf"

// operatorFor ordnet einer Verbindung ihren Anbieter zu:
//   - Zug → "oebb"
//   - Bus, wenn St. Pölten Hbf Start, Ziel oder Via-Halt ist → "mrb"
//   - sonstiger Bus → "postbus"
//
// stopIDs sind alle Orte der Verbindung (Start, Via, Ziel).
func operatorFor(mode string, stopIDs []string) string {
	if mode != modeBus {
		return "oebb"
	}
	if slices.Contains(stopIDs, regionalBusStop) {
		return "mrb"
	}
	return "postbus"
}

// train ist eine Kurzschreibweise für eine Zugvariante.
func train(minutes int, accessible bool, via ...string) routeVariant {
	return routeVariant{Minutes: minutes, Via: via, Accessible: accessible, Mode: modeTrain}
}

// pair legt ein Ortspaar an und ergänzt automatisch eine Bus-Variante:
// direkt, barrierefrei (Niederflur), ca. 40 % langsamer als der schnellste Zug.
func pair(from, to string, trains ...routeVariant) routePair {
	fastest := trains[0].Minutes
	for _, t := range trains {
		fastest = min(fastest, t.Minutes)
	}
	busMinutes := (fastest*14/10 + 4) / 5 * 5 // +40 %, auf 5 min aufgerundet
	bus := routeVariant{Minutes: busMinutes, Accessible: true, Mode: modeBus}
	return routePair{From: from, To: to, Variants: append(trains, bus)}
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

// pairs: je Ortspaar 2–3 Zugvarianten (mind. eine barrierefrei, mind. eine
// nicht barrierefrei) plus automatisch eine Bus-Variante.
// Erste Zugvariante: alle 30 min ab :00; weitere stündlich ab :15 bzw. :30;
// Bus stündlich ab :40.
var pairs = []routePair{
	// Wien Hbf
	pair("wien-hbf", "wien-meidling", train(5, true), train(8, false)),
	pair("wien-hbf", "moedling", train(14, true), train(22, false, "wien-meidling")),
	pair("wien-hbf", "baden", train(22, true), train(31, false, "moedling")),
	pair("wien-hbf", "wiener-neustadt-hbf", train(30, true), train(45, false, "baden")),
	pair("wien-hbf", "st-poelten-hbf", train(26, true), train(42, false, "wien-meidling")),
	pair("wien-hbf", "linz-hbf", train(75, true), train(85, true, "wien-meidling"), train(98, false, "st-poelten-hbf")),
	// Wien Meidling
	pair("wien-meidling", "moedling", train(9, true), train(15, false)),
	pair("wien-meidling", "baden", train(17, true), train(26, false, "moedling")),
	pair("wien-meidling", "wiener-neustadt-hbf", train(26, true), train(38, false, "baden")),
	pair("wien-meidling", "st-poelten-hbf", train(24, true), train(40, false, "wien-hbf")),
	pair("wien-meidling", "linz-hbf", train(72, true), train(95, false, "st-poelten-hbf")),
	// Mödling
	pair("moedling", "baden", train(8, false), train(12, true)),
	pair("moedling", "wiener-neustadt-hbf", train(18, true), train(30, false, "baden")),
	pair("moedling", "st-poelten-hbf", train(45, true, "wien-meidling"), train(58, false, "wien-hbf")),
	pair("moedling", "linz-hbf", train(92, true, "wien-meidling"), train(115, false, "wien-meidling", "st-poelten-hbf")),
	// Baden
	pair("baden", "wiener-neustadt-hbf", train(12, true), train(20, false)),
	pair("baden", "st-poelten-hbf", train(55, true, "wien-meidling"), train(85, false, "moedling", "wien-meidling")),
	pair("baden", "linz-hbf", train(100, true, "wien-meidling"), train(125, false, "wien-meidling", "st-poelten-hbf")),
	// Wiener Neustadt
	pair("wiener-neustadt-hbf", "st-poelten-hbf", train(60, true, "wien-meidling"), train(90, false, "baden", "wien-meidling")),
	pair("wiener-neustadt-hbf", "linz-hbf", train(105, true, "wien-meidling"), train(130, false, "wien-meidling", "st-poelten-hbf")),
	// St. Pölten
	pair("st-poelten-hbf", "linz-hbf", train(48, true), train(70, false)),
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
	connections = generateConnections(pairs)
	for _, c := range connections {
		connectionsByID[c.ID] = c
	}
}

// generateConnections erzeugt aus den Varianten (beide Richtungen) alle
// Abfahrten eines Tages, sortiert nach Abfahrtszeit.
func generateConnections(pairs []routePair) []Connection {
	var result []Connection
	for _, p := range pairs {
		for i, v := range p.Variants {
			// Name in der ID sowie Takt: r1 alle 30 min ab :00, r2/r3 stündlich
			// ab :15/:30, Bus stündlich ab :40.
			name, interval, offset := fmt.Sprintf("r%d", i+1), 60, 15*i
			switch {
			case v.Mode == modeBus:
				name, offset = "bus", 40
			case i == 0:
				interval, offset = 30, 0
			}

			back := slices.Clone(v.Via)
			slices.Reverse(back)
			directions := []struct {
				from, to string
				via      []string
			}{{p.From, p.To, v.Via}, {p.To, p.From, back}}

			for _, d := range directions {
				for dep := firstDeparture + offset; dep <= lastDeparture; dep += interval {
					c := Connection{
						ID:         fmt.Sprintf("%s_%s_%s_%s", d.from, d.to, name, compactTime(dep)),
						From:       d.from,
						To:         d.to,
						Departure:  dep,
						Arrival:    dep + v.Minutes,
						Transfers:  len(d.via),
						Via:        d.via,
						Accessible: v.Accessible,
						Mode:       v.Mode,
					}
					c.OperatorID = operatorFor(c.Mode, c.StopIDs())
					result = append(result, c)
				}
			}
		}
	}
	slices.SortStableFunc(result, func(a, b Connection) int { return a.Departure - b.Departure })
	return result
}

// StopIDs liefert alle Orte der Verbindung: Start, Umstiege, Ziel.
func (c Connection) StopIDs() []string {
	ids := append([]string{c.From}, c.Via...)
	return append(ids, c.To)
}

// stopNames wandelt Stop-IDs in Namen um.
func stopNames(ids []string) []string {
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		names = append(names, stopsByID[id].Name)
	}
	return names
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
