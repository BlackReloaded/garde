package web

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"turnier/internal/model"
	"turnier/internal/schedule"
	"turnier/internal/store"
)

// ---------- Rank-Blöcke: nur nötige Ergebnislisten anzeigen ----------

func renderRank(t *testing.T, app *App, did int64) string {
	t.Helper()
	ld, err := app.loadLive(did, time.Now().In(schedule.Zone))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := app.tmpl["live"].ExecuteTemplate(&buf, "rank", ld); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// seedDisc legt Session → Turnier → Disziplin an und setzt die Starter
// (fertig bewertbar ist dafür nichts nötig – es zählt nur die Besetzung
// der Stern-/Nicht-Stern-Gruppen).
func seedDisc(t *testing.T, st *store.Store, parts ...model.Participant) int64 {
	t.Helper()
	sid, err := st.CreateSession("2026/27")
	if err != nil {
		t.Fatal(err)
	}
	cid, err := st.CreateCompetition(sid, "Testturnier")
	if err != nil {
		t.Fatal(err)
	}
	did, err := st.CreateDiscipline(cid, model.Discipline{Name: "Garde"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range parts {
		p.Discipline = did
		if _, err := st.CreateParticipant(p); err != nil {
			t.Fatal(err)
		}
	}
	return did
}

const (
	plainHead = "<h3>Platzierung</h3>"
	starHead  = "Platzierung (Stern)"
	exportTxt = "Disziplin als PDF"
)

// Ohne Sternchen-Tänzer fällt die „Platzierung (Stern)"-Karte komplett weg.
func TestRankHidesStarBlockWithoutStars(t *testing.T) {
	app, st := newTestApp(t, AuthConfig{})
	did := seedDisc(t, st,
		model.Participant{StartNr: "1", Name: "Garde Eins", Verein: "KG Test"})
	body := renderRank(t, app, did)
	if !strings.Contains(body, plainHead) {
		t.Fatal("normale Platzierungs-Karte fehlt trotz Nicht-Stern-Tänzern")
	}
	if strings.Contains(body, starHead) {
		t.Fatal("Stern-Karte wird angezeigt, obwohl kein Starter ein Stern ist")
	}
	if !strings.Contains(body, exportTxt) {
		t.Fatal("Export-Links fehlen in der normalen Platzierungs-Karte")
	}
}

// Sind ALLE Tänzer mit Stern, fällt stattdessen die normale Karte weg –
// und die Export-Links wandern in die Stern-Karte (nicht verloren).
func TestRankHidesPlainBlockWhenAllStarred(t *testing.T) {
	app, st := newTestApp(t, AuthConfig{})
	did := seedDisc(t, st,
		model.Participant{StartNr: "1", Name: "Garde Eins", Starred: true},
		model.Participant{StartNr: "2", Name: "Garde Zwei", Starred: true})
	body := renderRank(t, app, did)
	if strings.Contains(body, plainHead) {
		t.Fatal("normale Platzierungs-Karte wird angezeigt, obwohl alle Tänzer Stern sind")
	}
	if !strings.Contains(body, starHead) {
		t.Fatal("Stern-Karte fehlt")
	}
	if !strings.Contains(body, exportTxt) {
		t.Fatal("Export-Links fehlen, als die normale Karte entfiel")
	}
}

// Gemischt: beide Karten, Export-Links aber nur einmal.
func TestRankShowsBothBlocksWhenMixed(t *testing.T) {
	app, st := newTestApp(t, AuthConfig{})
	did := seedDisc(t, st,
		model.Participant{StartNr: "1", Name: "Garde Eins"},
		model.Participant{StartNr: "2", Name: "Garde Zwei", Starred: true})
	body := renderRank(t, app, did)
	if !strings.Contains(body, plainHead) || !strings.Contains(body, starHead) {
		t.Fatal("bei gemischter Besetzung müssen beide Platzierungs-Karten erscheinen")
	}
	if n := strings.Count(body, `class="export-links"`); n != 1 {
		t.Fatalf("Export-Links %d-mal statt 1-mal", n)
	}
}
