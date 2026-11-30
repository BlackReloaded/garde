package web

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"turnier/internal/model"
)

// „Zurück zur aktuellen Tänzerin"-Button: manuelle Korrektur-Auswahl
// (Cookie/sel) soll per back=1 aufhebbar sein, ohne das Auswahl-Cookie
// weiterwirken zu lassen.
func TestJumpBackToCurrentDancer(t *testing.T) {
	app, st := newTestApp(t, AuthConfig{})
	seedLive(t, st)
	sessions, _ := st.ListSessions()
	comps, _ := st.ListCompetitions(sessions[0].ID)
	discs, _ := st.ListDisciplines(comps[0].ID)
	did := discs[0].ID

	// Zweite Tänzerin ergänzen und die erste komplett bewerten (7/7) –
	// damit ist die Zweite „aktuell" und die Erste nur noch Korrektur-Ansicht.
	if _, err := st.CreateParticipant(model.Participant{
		Discipline: did, StartNr: "2", Name: "Zweite Garde"}); err != nil {
		t.Fatal(err)
	}
	parts, err := st.ListParticipants(did)
	if err != nil || len(parts) != 2 {
		t.Fatalf("Teilnehmer: %d", len(parts))
	}
	first := parts[0]
	for j := 1; j <= 7; j++ {
		if err := st.SetScore(first.ID, j, 80); err != nil {
			t.Fatal(err)
		}
	}

	// Scorer-Session, damit das Eingabe-Panel überhaupt rendert.
	// (Kleingeschriebene Adresse: roleHas vergleicht kleingesucht.)
	giveRole(t, st, model.RoleScorer, "judge@jump.test")
	uid, err := st.UpsertLoginUser(model.LoginUser{
		Provider: "p", ProviderSub: "j", Email: "judge@jump.test", Role: model.RoleScorer})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CreateLoginSession("tok-jump", uid, time.Hour); err != nil {
		t.Fatal(err)
	}
	mux := app.Handler()

	get := func(path string, sel string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "tok-jump"})
		if sel != "" {
			req.AddCookie(&http.Cookie{Name: selCookieKey, Value: sel})
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	sel1 := strconv.FormatInt(first.ID, 10)
	const panelID = `id="scorepanel"`
	const jumpBtn = "jump-current"

	// 1. Korrektur-Auswahl der fertigen Ersten: Panel zeigt sie und bietet
	//    den Sprung-Button (Panel != aktuelle Tänzerin).
	body := get("/partials/refresh?s=1&t=1&d=1&sel="+sel1, "").Body.String()
	if !strings.Contains(body, panelID) {
		t.Fatalf("mit sel kein Panel:\n%.400s", body)
	}
	if !strings.Contains(body, "Testgarde") || !strings.Contains(body, jumpBtn) {
		t.Fatal("Korrektur-Panel zeigt nicht die Gewählte bzw. keinen Sprung-Button")
	}
	if !regexp.MustCompile(`selected>\s*1 · Testgarde`).MatchString(body) {
		t.Fatal("Selector: die gewählte Tänzerin ist nicht als ausgewählt markiert")
	}

	// 2. back=1 trotz gesetztem Auswahl-Cookie: Panel zurück auf die
	//    aktuelle Zweite, Button weg (Panel == aktuelle Tänzerin).
	w := get("/partials/refresh?s=1&t=1&d=1&back=1", sel1)
	body = w.Body.String()
	if !strings.Contains(body, panelID) {
		t.Fatal("back=1 rendert kein Panel")
	}
	if !regexp.MustCompile(`selected>\s*2 · Zweite Garde`).MatchString(body) {
		t.Fatal("back=1: Selector springt nicht zurück auf die aktuelle Tänzerin")
	}
	if strings.Contains(body, jumpBtn) {
		t.Fatal("back=1: Button bleibt, obwohl das Panel der Reihe folgt")
	}
	cleared := false
	for _, c := range w.Result().Cookies() {
		if c.Name == selCookieKey {
			cleared = c.MaxAge < 0
		}
	}
	if !cleared {
		t.Fatal("back=1 löscht das Auswahl-Cookie nicht")
	}

	// 3. Normales Polling (ohne sel/back) rendert weiterhin kein Panel.
	if strings.Contains(get("/partials/refresh?s=1&t=1&d=1", "").Body.String(), panelID) {
		t.Fatal("Polling rendert das Panel (Fokus ginge verloren)")
	}
}
