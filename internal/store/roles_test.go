package store

import (
	"path/filepath"
	"testing"
)

// Rollen-Einträge werden kleingeschrieben gespeichert; Löschungen und
// Suche müssen auch Alt-Einträge treffen, die noch gemischt geschrieben
// in der DB stehen (z. B. -admins-Seed vor der Normalisierung).
func TestLoginRoleCaseHandling(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "roles.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	const mixed = "Legacy.User" + string(rune(64)) + "X.DE"
	if _, err := st.db.Exec(
		`INSERT INTO login_role(role, email, created_at) VALUES('scorer', ?, '2026')`,
		mixed); err != nil {
		t.Fatal(err)
	}

	// Normalform daneben legen (Alt-Eintrag + Normalform koexistieren können,
	// weil SQLite UNIQUE case-sensitive prüft).
	if err := st.AddLoginRole("scorer", "legacy.user"+string(rune(64))+"x.de"); err != nil {
		t.Fatal(err)
	}

	// Entfernen über die kleine Form muss auch den gemischten Alt-Eintrag
	// erwischen (DELETE mit LOWER(email)).
	if err := st.RemoveLoginRole("scorer", "legacy.user"+string(rune(64))+"x.de"); err != nil {
		t.Fatalf("RemoveLoginRole erwischt Alt-Eintrag nicht: %v", err)
	}
	entries, err := st.ListLoginRoles()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		t.Fatalf("Eintrag nach Entfernen noch vorhanden: %+v", e)
	}
}
