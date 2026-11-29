package store

import (
	"path/filepath"
	"testing"

	"turnier/internal/model"
)

// orderNrs liefert die Startnummern in Startreihenfolge (sort_order).
func orderNrs(t *testing.T, s *Store, discID int64) []string {
	t.Helper()
	parts, err := s.ListParticipants(discID)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = p.StartNr
	}
	return out
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func newDisc(t *testing.T, s *Store, name string) int64 {
	t.Helper()
	sid, err := s.CreateSession("2026/27")
	if err != nil {
		t.Fatal(err)
	}
	cid, err := s.CreateCompetition(sid, "Testturnier")
	if err != nil {
		t.Fatal(err)
	}
	did, err := s.CreateDiscipline(cid, model.Discipline{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return did
}

func addAuto(t *testing.T, s *Store, did int64, nr string) {
	t.Helper()
	if _, err := s.CreateParticipantAutoPlace(
		model.Participant{Discipline: did, StartNr: nr, Name: "T" + nr}); err != nil {
		t.Fatal(err)
	}
}

// Einfügeregel als Einheitstest: 0-Nummern absteigend vorn, Rest
// aufsteigend; nicht-nummerisch ans Ende.
func TestInsertStartPos(t *testing.T) {
	mk := func(nrs ...string) []model.Participant {
		var out []model.Participant
		for _, nr := range nrs {
			out = append(out, model.Participant{StartNr: nr})
		}
		return out
	}
	cases := []struct {
		list []model.Participant
		nr   string
		want int
	}{
		// Nachmeldung in fertigem 0-Block (absteigend): zwischen 004
		// (Index 1) und 002 (Index 2) einfügen.
		{mk("005", "004", "002", "001", "1", "2"), "003", 2},
		// Größte 0-Nummer ganz nach vorn (absteigend).
		{mk("005", "004", "003"), "006", 0},
		// Kleinste 0-Nummer: hinter alle 0ern, vor die Normalnummern.
		{mk("005", "004", "1", "2"), "003", 2},
		// Normalnummern aufsteigend: "4" vor "5".
		{mk("001", "1", "2", "3", "5", "6"), "4", 4},
		// Lücken und Endbereich.
		{mk("1", "2", "3", "5"), "4", 3},
		{mk("1", "2", "3"), "30", 3},
		// Nicht-nummerisch: ans Ende.
		{mk("1", "2", "3"), "12a", 3},
		// Leere Liste.
		{mk(), "7", 0},
	}
	for _, c := range cases {
		if got := insertStartPos(c.list, c.nr); got != c.want {
			t.Errorf("insertStartPos(%v, %q) = %d, wollen %d", c.list, c.nr, got, c.want)
		}
	}
}

// Über Admin-Maske/Import angelegte Teilnehmer landen nicht am Listenende,
// sondern an ihrer Nummer-Position – auch wenn sie in anderer Reihenfolge
// eingegeben werden.
func TestCreateAutoPlaceOrder(t *testing.T) {
	s := newTestStore(t)
	did := newDisc(t, s, "Solo")
	addAuto(t, s, did, "001")
	addAuto(t, s, did, "002") // Nachmeldungen absteigend: 002 vor 001
	addAuto(t, s, did, "1")
	addAuto(t, s, did, "3")
	addAuto(t, s, did, "2") // muss zwischen 1 und 3 rutschen
	addAuto(t, s, did, "003")
	want := []string{"003", "002", "001", "1", "2", "3"}
	if got := orderNrs(t, s, did); !eq(got, want) {
		t.Fatalf("Reihenfolge = %v, wollen %v", got, want)
	}
}

// sort_order gilt pro Disziplin: eine volle Solo-Liste verschiebt keine
// Garden und umgekehrt.
func TestCreateAutoPlacePerDiscipline(t *testing.T) {
	s := newTestStore(t)
	sid, err := s.CreateSession("2026/27")
	if err != nil {
		t.Fatal(err)
	}
	cid, err := s.CreateCompetition(sid, "T")
	if err != nil {
		t.Fatal(err)
	}
	d1, err := s.CreateDiscipline(cid, model.Discipline{Name: "Garde"})
	if err != nil {
		t.Fatal(err)
	}
	d2, err := s.CreateDiscipline(cid, model.Discipline{Name: "Solo"})
	if err != nil {
		t.Fatal(err)
	}
	addAuto(t, s, d1, "1")
	addAuto(t, s, d2, "001")
	addAuto(t, s, d2, "2")
	if got := orderNrs(t, s, d2); !eq(got, []string{"001", "2"}) {
		t.Fatalf("Solo-Reihenfolge = %v", got)
	}
	if got := orderNrs(t, s, d1); !eq(got, []string{"1"}) {
		t.Fatalf("Garde-Reihenfolge = %v", got)
	}
}

// Name-Edit lässt die Startposition in Ruhe (auch bei bewusst
// aufsteigend gezogter 0-Block-Liste nicht relevant – hier: gegen das
// Muster per ↓/↑ gesetzte Reihenfolge bleibt). Nummern-Edit setzt das
// Einzel-Element nach den Einfügeregeln neu.
func TestUpdateRepositionOnlyOnNumberChange(t *testing.T) {
	s := newTestStore(t)
	did := newDisc(t, s, "Solo")
	// Bewusst gegen das Muster: 5,4,3,2,1 – wie per ↑/↓ zurechtgeschoben.
	for _, nr := range []string{"5", "4", "3", "2", "1"} {
		if _, err := s.CreateParticipant(
			model.Participant{Discipline: did, StartNr: nr, Name: "T" + nr}); err != nil {
			t.Fatal(err)
		}
	}
	parts, _ := s.ListParticipants(did)
	if len(parts) != 5 {
		t.Fatalf("Ausgangsliste = %v", parts)
	}
	// Name-Edit: Position bleibt.
	nameEdit := parts[0]
	nameEdit.Name = "umbenannt"
	if err := s.UpdateParticipant(nameEdit); err != nil {
		t.Fatal(err)
	}
	if got := orderNrs(t, s, did); !eq(got, []string{"5", "4", "3", "2", "1"}) {
		t.Fatalf("nach Name-Edit = %v (Position darf sich nicht ändern)", got)
	}
	// Nummern-Edit am Ende: "1" → "6" findet keine größere Nummer und
	// bleibt am Ende.
	numEdit := parts[4]
	numEdit.StartNr = "6"
	if err := s.UpdateParticipant(numEdit); err != nil {
		t.Fatal(err)
	}
	if got := orderNrs(t, s, did); !eq(got, []string{"5", "4", "3", "2", "6"}) {
		t.Fatalf("nach Nummern-Edit 1→6 = %v", got)
	}
	// Nummern-Edit vorn: "5" (jetzt erster) → "3". Aufsteigend-Suche:
	// die erste größere Nummer ist das bestehende "4" – und das steht in
	// dieser bewusst verkehrten Liste ganz vorn, also rutscht die neue 3
	// vor die 4 (in muster-konformer Liste käme sie zwischen 2 und 4).
	front := parts[0]
	front.StartNr = "3"
	if err := s.UpdateParticipant(front); err != nil {
		t.Fatal(err)
	}
	if got := orderNrs(t, s, did); !eq(got, []string{"3", "4", "3", "2", "6"}) {
		t.Fatalf("nach Nummern-Edit 5→3 = %v", got)
	}
}

// ↑/↓ muss mit dem NACHBARN tauschen. Der alte Bug: rauf wurde mit dem
// ersten, runter mit dem letzten Listenelement getauscht (ORDER BY falsch
// herum) – für mittlere Einträge sah das aus wie „geht nicht“.
func TestMoveParticipantSwapsNeighbor(t *testing.T) {
	s := newTestStore(t)
	did := newDisc(t, s, "Solo")
	for _, nr := range []string{"10", "20", "30", "40"} {
		if _, err := s.CreateParticipant(
			model.Participant{Discipline: did, StartNr: nr, Name: "T" + nr}); err != nil {
			t.Fatal(err)
		}
	}
	parts, _ := s.ListParticipants(did)
	// "20" (zweiter) runter: tauscht mit dem Nachbarn "30", nicht mit "40".
	if err := s.MoveParticipant(parts[1].ID, +1); err != nil {
		t.Fatal(err)
	}
	if got := orderNrs(t, s, did); !eq(got, []string{"10", "30", "20", "40"}) {
		t.Fatalf("runter = %v, wollen 10,30,20,40", got)
	}
	parts, _ = s.ListParticipants(did)
	// Dieselbe "20" (jetzt dritter) rauf zurück.
	if err := s.MoveParticipant(parts[2].ID, -1); err != nil {
		t.Fatal(err)
	}
	if got := orderNrs(t, s, did); !eq(got, []string{"10", "20", "30", "40"}) {
		t.Fatalf("rauf zurück = %v", got)
	}
	// Erster rauf / letzter runter: tut nichts, darf nicht fehlschlagen.
	parts, _ = s.ListParticipants(did)
	if err := s.MoveParticipant(parts[0].ID, -1); err != nil {
		t.Fatal(err)
	}
	if err := s.MoveParticipant(parts[3].ID, +1); err != nil {
		t.Fatal(err)
	}
	if got := orderNrs(t, s, did); !eq(got, []string{"10", "20", "30", "40"}) {
		t.Fatalf("Randfall = %v", got)
	}
}

// Der Sortier-Button: komplett falsch-herum reingetippte Liste → nach dem
// Aufruf gilt das Nummern-Muster (0er absteigend vorn, Rest aufsteigend,
// nicht-nummerisch hinten). Zweiter Aufruf erkennt „schon in Ordnung“.
func TestSortParticipantsByStartNr(t *testing.T) {
	s := newTestStore(t)
	did := newDisc(t, s, "Solo")
	for _, nr := range []string{"3", "1", "001", "2", "002", "12a", "003", "30"} {
		if _, err := s.CreateParticipant(
			model.Participant{Discipline: did, StartNr: nr, Name: "T" + nr}); err != nil {
			t.Fatal(err)
		}
	}
	changed, err := s.SortParticipantsByStartNr(did)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("Sortieren meldet keine Änderung, Liste war falsch")
	}
	want := []string{"003", "002", "001", "1", "2", "3", "30", "12a"}
	if got := orderNrs(t, s, did); !eq(got, want) {
		t.Fatalf("sortiert = %v, wollen %v", got, want)
	}
	changed, err = s.SortParticipantsByStartNr(did)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("zweiter Aufruf will nochmal sortieren")
	}
	if got := orderNrs(t, s, did); !eq(got, want) {
		t.Fatalf("zweiter Aufruf hat was verstellt: %v", got)
	}
}

// CSV-Import: eine Startliste in echter Musterordnung (Nachmeldungen
// absteigend vorn, dann aufsteigend) importiert unverändert – die
// Einfügeregel biegt nichts um. Eine Nachmeldung, die in der Datei
// hintenangestellt wurde, findet trotzdem ihre Nummer-Position.
func TestImportCSVPlacesByNumber(t *testing.T) {
	s := newTestStore(t)
	sid, err := s.CreateSession("2026/27")
	if err != nil {
		t.Fatal(err)
	}
	cid, err := s.CreateCompetition(sid, "T")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateDiscipline(cid, model.Discipline{Name: "Solo"}); err != nil {
		t.Fatal(err)
	}
	// Einmal komplett, Nachmeldung "003" steht an ihrer Muster-Position.
	csv := "2026/27;T;Solo;005;A;V;0;0\n" +
		"2026/27;T;Solo;004;B;V;0;0\n" +
		"2026/27;T;Solo;003;C;V;0;0\n" +
		"2026/27;T;Solo;002;D;V;0;0\n" +
		"2026/27;T;Solo;001;E;V;0;0\n" +
		"2026/27;T;Solo;1;F;V;0;0\n" +
		"2026/27;T;Solo;2;G;V;0;0\n"
	if _, _, err := s.ImportCSV(csv); err != nil {
		t.Fatal(err)
	}
	want := []string{"005", "004", "003", "002", "001", "1", "2"}
	discs, err := s.ListDisciplines(cid)
	if err != nil {
		t.Fatal(err)
	}
	if got := orderNrs(t, s, discs[0].ID); !eq(got, want) {
		t.Fatalf("Import 1 = %v, wollen %v", got, want)
	}
	// Zweiter Import: neue Nummer "006" hinten in der Datei – gehört als
	// größte 0-Nummer nach ganz vorn (absteigender 0-Block).
	if _, _, err := s.ImportCSV("2026/27;T;Solo;006;H;V;0;0\n"); err != nil {
		t.Fatal(err)
	}
	want = []string{"006", "005", "004", "003", "002", "001", "1", "2"}
	if got := orderNrs(t, s, discs[0].ID); !eq(got, want) {
		t.Fatalf("Import 2 = %v, wollen %v", got, want)
	}
	// Und: der zweite Import darf die bestehenden Positionen nicht
	// durcheinanderbringen, nur die Neue einsortieren (s.o.).
}
