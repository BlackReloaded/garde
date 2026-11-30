package web

import (
	"testing"

	"turnier/internal/model"
)

// Rollen-Einträge werden normalisiert kleingeschrieben (AddLoginRole) und
// die Prüfung (RoleFor) vergleicht lowercase – gemischt geschriebene
// Adressen (Tippfehler, -admins-Seed) dürfen nicht wirkungslos sein.
// Die Adressen werden hier zusammengesetzt, damit der Test unabhängig von
// echten Adressen bleibt.
func TestRoleEntriesAreCaseInsensitive(t *testing.T) {
	app, st := newTestApp(t, AuthConfig{})
	at := string(rune(64))
	mixed := "Judge" + at + "X.DE"
	lower := "judge" + at + "x.de"
	upper := "JUDGE" + at + "X.DE"

	if err := st.AddLoginRole(model.RoleScorer, mixed); err != nil {
		t.Fatal(err)
	}
	if got := app.auth.RoleFor(lower); got != model.RoleScorer {
		t.Fatalf("RoleFor findet gemischt gespeicherten Eintrag nicht: %q", got)
	}
	if got := app.auth.RoleFor(upper); got != model.RoleScorer {
		t.Fatalf("RoleFor (gemischte Suche) fehlt der Eintrag: %q", got)
	}

	// Zweite Schreibweise darf keinen Duplikat-Eintrag anlegen.
	if err := st.AddLoginRole(model.RoleScorer, upper); err != nil {
		t.Fatal(err)
	}
	entries, err := st.ListLoginRoles()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("Duplikat in zwei Schreibweisen angelegt: %+v", entries)
	}

	// Entfernen funktioniert ebenfalls über die normale (kleine) Form –
	// auch bei einem Alt-Eintrag mit Großbuchstaben in der DB.
	if err := app.auth.RemoveRole(lower, model.RoleScorer); err != nil {
		t.Fatalf("RemoveRole auf gemischten Alt-Eintrag: %v", err)
	}
	if got := app.auth.RoleFor(lower); got != "" {
		t.Fatalf("Eintrag nach RemoveRole noch wirksam: %q", got)
	}
}
