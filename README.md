# Garde

Live-Wertung für Gardetanz-Turniere als **Single-Binary**: Go +
[HTMX](https://htmx.org) + SQLite ([modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite),
ohne CGO) + Login per OIDC oder generischem OAuth2, z. B. mailcow
(`golang.org/x/oauth2`, `coreos/go-oidc`). Templates, CSS und
HTMX sind via `//go:embed` im Binary eingebettet – lauffähig auch auf Messe-PCs
**ohne Internetanschluss** (siehe [Login & Rechte](#login--rechte)).

## Aufbau

```
turnier
├── main.go                     # Entry-Point, //go:embed web, Flags
├── internal/
│   ├── model/                  # Datenmodell + Wertungslogik (Drop-High/Low, Tiebreak, Ränge)
│   ├── schedule/               # ETA-Berechnung aus den Noten-Zeitstempeln
│   └── store/                  # SQLite-Zugriff, CSV-Import/-Export
│   └── web/                    # HTTP-Router, Go-Template-Rendering (Live + Admin)
└── web/
    ├── templates/              #   base.html, live.html, admin.html, parts/*
    └── static/                 #   htmx.min.js (2.0.4), style.css
```

## Starten

```sh
go build -o garde .
```

Beispiel mit **mailcow** als Login-Provider (empfohlen, s. unten):

```sh
./garde \
  -oauth2-base-url https://EXAMPLE \
  -oidc-client-id turnier \
  -oidc-client-secret <geheim> \
  -admins "orga1@verein.de,orga2@verein.de"
```

> `-admins` nur **beim ersten Start** nötig (seedet die Admin-Adressen in
> die DB, idempotent). Danach reicht das Flag wegzulassen – Rollen werden
> in der Admin-UI (Admin → *Berechtigungen*) gepflegt.

Beispiel mit einem **OIDC-Provider** (Keycloak, Google, …):

```sh
./garde \
  -oidc-issuer https://idp.example.com \
  -oidc-client-id turnier \
  -oidc-client-secret <geheim> \
  -admins "orga1@verein.de,orga2@verein.de"
```

- `-addr` (Default `:8080`): HTTP-Adresse (mit `-tls-domain`: nur ACME + Redirect)
- `-db` (Default `turnier.db`): Pfad zur SQLite-Datei
- `-tls-domain` (Default: leer): öffentlicher Hostname → HTTPS mit
  automatischen Let's-Encrypt-Zertifikaten (siehe [HTTPS-Betrieb](#https-betrieb))
- `-https-addr` (Default `:8443`): HTTPS-Bind-Adresse (mit `-tls-domain`)
- `-tls-cache` (Default `acme-cache`): Cert-Cache-Verzeichnis (persistieren)

### Docker

Image aus dem Repo bauen und starten (Daten in einem Volume persistieren):

```sh
docker build -t garde .
docker run -d --name turnier -p 8080:8080 \
  -v turnier-data:/data \
  turnier \
  -oauth2-base-url https://XXXX \
  -oidc-client-id garde \
  -oidc-client-secret <geheim> \
  -admins "orga1@verein.de"
```

- SQLite-Datei liegt in `/data/turnier.db` – Volume `turnier-data` mounten.
- Zeitanzeigen (Turnier-Start, Zeitplan, Prognosen) sind immer
  **Europe/Berlin** – die Zone steckt im Binary (`time/tzdata`), der
  Container darf in UTC laufen.
- Alle anderen Flags wie oben (`-addr`, `-db`, OIDC/OAuth2, …).
- CI pusht bei jedem Push nach `main` bzw. Tag (`v*`) ein Multi-Arch-Image
  (amd64/arm64) nach **GHCR**: `ghcr.io/<owner>/turnier`
  (Tags: `latest` + `sha-<hash>`; bei Version-Tags zusätzlich `<tag>`).

### HTTPS-Betrieb

Mit `-tls-domain` terminiert die App TLS **selbst** – kein nginx/Traefik
davor nötig (`golang.org/x/crypto/acme/autocert`). Das Zertifikat wird beim
ersten HTTPS-Kontakt bei Let's Encrypt geholt und automatisch erneuert
(~2/3 der Laufzeit); der Cache liegt in `-tls-cache` (Docker: im
`turnier-data`-Volume, überlebt also den Container-Neubau). Der
HTTP-Listener (`-addr`) beantwortet ACME-Challenges (HTTP-01) und leitet den
Rest auf HTTPS um; auf `-https-addr` läuft die App über TLS (+ TLS-ALPN-01).

Voraussetzungen:

- **Öffentlicher DNS-Name** – Let's Encrypt signiert keine nackten
  IP-Adressen. IPv6-only reicht: ein AAAA-Record auf die Adresse genügt,
  die Challenges holt LE über IPv6 ab.
- Zugriffe laufen über `https://<domain>` (HostWhitelist – direkte
  IP-Zugriffe scheitern im TLS-Handshake). Beim Issuance/Renewal (~alle
  60 Tage) muss Internet bestehen; ohne Internet **und** ohne Cache gibt es
  kein Zertifikat.
- Docker: Ports `80:8080` (ACME/Redirect) + `443:8443` (App) mappen; die
  App bindet auf unprivilegierten Ports (nonroot-User im Image).

Beispiel (öffentlicher Betrieb, HTTPS-Ports direkt gemappt):

```sh
./garde \
  -tls-domain turnier.verein.de \
  -addr :80 -https-addr :443 \
  -oauth2-base-url https://EXAMPLE \
  -oidc-client-id garde \
  -oidc-client-secret <geheim> \
  -oidc-redirect-url https://turnier.verein.de/auth/callback
```

Die Redirect-URL in der mailcow-UI als `https://…/auth/callback` registrieren
(muss exakt passen); bei `https`-Callback setzt garde den `Secure`-Flag der
Session-Cookies automatisch. Fürs Turnier-LAN ohne DNS/Internet:
`-tls-domain` leer lassen – dann läuft die App wie gehabt auf plain HTTP
(gecachte Zertifikate laufen offline bis zum Ablauf weiter).

## Login & Rechte

**Ohne Login-Konfiguration startet die App nicht** – Datenänderungen sind immer
login-pflichtig. Genau **ein** Provider wird konfiguriert (beide Flags nicht
gleichzeitig):

1. **Generisches OAuth2** (empfohlen, z. B. mailcow):
   `-oauth2-base-url https://EXAMPLE` – Endpoints
   `/oauth/authorize`, `/oauth/token`, `/oauth/profile` werden daraus
   abgeleitet (Override: `-oauth2-authorize-url`, `-oauth2-token-url`,
   `-oauth2-profile-url`, Scope: `-oauth2-scope`, Default `profile`).
   Flow: Authorization-Code-Flow mit State (kein PKCE/Nonce – der Provider
   kennt beides nicht), dann Benutzerdaten per Profile-Endpunkt.
2. **OIDC**: `-oidc-issuer <Discovery-URL>` (Keycloak, Google, …) –
   Authorization-Code-Flow mit PKCE, State + Nonce, ID-Token-Verifizierung.

Gemeinsam (Pflicht für beide Modi):

- `-oidc-client-id`: Client-ID der registrierten turnier-App
- `-oidc-client-secret` (Pflicht): Client-Secret – besser per Env
  `TURNIER_OIDC_CLIENT_SECRET` (taucht sonst in der Prozessliste auf)
- `-oidc-redirect-url` (Default `http://localhost:8080/auth/callback`):
  Callback-URL, **muss exakt so im Provider registriert sein**
- `-admins` (optional, v. a. erster Start): Komma-Liste E-Mail-Adressen, die
  beim Start als *admin* in die Datenbank übernommen werden (idempotent –
  fügt nur fehlende hinzu, entfernt nichts). Danach ist die DB die einzige
  Rollen-Quelle.
- `-session-hours` (Default `0` → 6 Monate): Laufzeit von Login-Sessions und
  Zugangs-Cookies in Stunden (z. B. `720` = 30 Tage)

**Rollen liegen in der Datenbank** (Tabelle `login_role`, gefüllt über die
Admin-UI) und werden dort gepflegt:

| Status | Rechte |
|---|---|
| nicht angemeldet | reines Lese-Recht: Live-Ansicht, Ranglisten, Zeitplan |
| Zugangspasswort (`-password`) | Live-Ansicht lesen – auch wenn sie sonst geschützt wäre |
| Bewertungs-Passwort (`-score-password`) | + Noten eintragen (`POST /score`), geteilter Zugang |
| angemeldet (in der DB als *bewerten*) | + Noten eintragen (`POST /score`) |
| angemeldet (in der DB als *admin*) | + kompletter Admin-Bereich |

### Zugangs-Passwörter (ohne oder neben dem Provider)

Es gibt zwei unabhängige Passwörter: `-password` (Env `TURNIER_PASSWORD`)
öffnet die **Lese-Ansicht** für alle, die es kennen; `-score-password`
(Env `TURNIER_SCORE_PASSWORD`) erlaubt nach Eingabe zusätzlich die
**Noteneingabe** – Richter brauchen dafür kein eigenes Login-Konto
(geteilter Zugang, die Richter-Nummer kommt aus dem Formular). Beide
werden auf einer gemeinsamen Zugangsseite (`/access`) eingegeben; sitzt
ein Provider-Knopf daneben, ist OAuth damit direkt auf der ersten Seite
möglich. Ohne Provider-Flags ist mindestens ein Passwort Pflicht, sonst
startet die App nicht; mit Provider sind Passwörter optional und setzen
vor die Lese-Ansicht bzw. vor `/score`.

Zugangs-Cookies laufen nach `-session-hours` ab (Default: 6 Monate); der
Signatur-Schlüssel dazu liegt in der DB (Tabelle `auth_secret`), sie gelten
daher auch über Neustarts hinweg – bis zum Ablauf oder zum Widerruf im
Admin-Bereich. Pro IP folgen auf 5 Fehlversuche 60 s Pause. Eine gültige
Provider-Session mit Rolle passiert alle Gates ohne Passwort-Eingabe.

**Verteilen als Link statt Passwort abzutippen:** Im Admin-Bereich
(*Zugangs-Links*) stehen für jedes gesetzte Passwort fertige Links der
Form `GET /join/<token>` (mit Host des Aufrufs, zum Kopieren). Beim
Öffnen setzen sie dasselbe Zugangs-Cookie wie die Passworteingabe und
leiten auf die Live-Ansicht. Die Tokens sind Zufallswerte (96 Bit, in der
Tabelle `join_token` gespeichert, nie aus dem Passwort abgeleitet), nur im
geschützten Admin-Bereich sichtbar und im Request-Log maskiert. Links
gelten bis zum Widerruf – auch über Neustarts; derselbe Karte liegt ein
Knopf *Zugangs-Links widerrufen* bei, der alle alten Links **und** alle
Zugangs-Cookies auf einen Schlag entwertet. Achtung: Wer den Link
abfängt, hat damit auch Zugang – nur dort aufhängen/verteilen, wo niemand
Fremdes mitliest; im Zweifel widerrufen.

Nicht in der DB → Login wird im Callback abgewiesen (403-Seite). Die Rolle
wird bei **jedem Request** gegen die aktuelle DB-Liste geprüft: Wird eine
Adresse entfernt, verliert die Session sofort ihre Rechte.

**Rollen in der Admin-UI verwalten** (Admin → *Berechtigungen*):
E-Mail-Adressen als *admin* oder *bewerten* **hinzufügen** und wieder
**entfernen** (auch die per `-admins` gesetzten – die sind danach normale
DB-Einträge). Wirkt **sofort** (nächster Request prüft die Rolle neu) –
ohne Neustart. Nur der Admin kann die Listen ändern
(Routen `POST /admin/role/add` bzw. `/admin/role/remove`).

> **Hinweis:** Startet die App mit leerer DB und ohne `-admins`, gibt es
> noch keinen Admin – der Start loggt eine Warnung. Dann `-admins` beim
> nächsten Start setzen (seedet die DB) oder per DB-Datei pflegen.

### Login mit mailcow (empfohlen)

mailcow hat einen **eingebauten OAuth2-Provider** (kein OIDC – daher
`-oauth2-base-url` statt `-oidc-issuer`). Kein Zusatzsoftware, und wer in
mailcow 2FA/WebAuthn aktiviert hat, schützt damit auch den turnier-Login.

Einmalig einrichten (mailcow-UI, Admin):

1. *Configuration → Access → OAuth2 → **Add OAuth2 client***
2. **Redirect URI** exakt wie der turnier-Flag `-oidc-redirect-url`
   setzen, z. B. `http://192.168.1.50:8080/auth/callback` (lokale Nutzung)
   oder `https://turnier.verein.de/auth/callback` (Web-Hosting).
3. Client-ID + Secret aus der UI übernehmen → Start:

```sh
./turnier \
  -oauth2-base-url https://EXAMPLE \
  -oidc-client-id turnier \
  -oidc-client-secret <geheim> \
  -admins "orga1@verein.de"   # nur beim ersten Start (seedet die DB)
```

Login-UX: Der User wird zur **mailcow-Login-Seite** umgeleitet (inkl. 2FA,
falls aktiviert), dort eine **Consent-Seite** bestätigen („turnier darf sich
anmelden?") und landet wieder in der App. Identität = Mailbox-Adresse; nur
Adressen, die in der DB-Rollen-Liste stehen, bekommen Rechte (siehe oben).
Die Richter (*bewerten*) legt der Admin dann in der Admin-UI an.

Weitere Anbieter (Google, Apple, Keycloak, …) gehen später als **OIDC-Modus**
(`-oidc-issuer`); zur Zeit wird genau ein Provider unterstützt.

**Offline-Verhalten:** Die App startet und die Live-Ansicht (Lese-Recht)
funktioniert auch, wenn der Provider nicht erreichbar ist (z. B. kein
Internet auf dem Messe-PC). Bereits eingeloggte Sessions laufen weiter
(Standard-Laufzeit: 6 Monate, s. `-session-hours`); nur neue Logins
scheitern, bis der Provider erreichbar ist.

**Daten laden:** Die App startet mit leerer Datenbank – es gibt **keinen
automatischen Seed**. Auslosungslisten werden manuell per CSV-Import geladen
(Admin → CSV Import, Format siehe unten).
Durchgestrichene PDF-Einträge (Zugänge) werden als `withdrawn` importiert und
im Admin-Bereich per Checkbox umschaltbar. In der Live-Ansicht erscheinen sie
im Zeitplan **gestrichen** (Badge „gestrichen“, ohne Zeit), solange die Liste
bei ihnen steht, und werden bei der Zeitprognose **übersprungen** – kein Slot,
keine ETA, nicht als Nächstes. Sind sie gelaufen, fallen sie aus der Liste
heraus (der Zeitplan zeigt nur die noch ausstehenden Tänze, siehe unten).

## Wertungsregeln (implementiert)

- 7 Richter, ganzzahlige Noten **0–100**.
- **Höchste und niedrigste Note werden gestrichen**, die mittleren 5 summiert.
- Die gestrichenen Noten bleiben in der Tabelle sichtbar (durchgestrichen, grau).
- **Tiebreak:** Zuerst die gestrichenen Noten (üblicherweise die höchste)
  vergleichen, danach alle 7 Richter-Noten. Bei Gleichstand: **gleicher Platz**,
  der nächste Platz wird übersprungen (1, 1, 3).
- **Stern-Finalisten** (im PDF mit `*` markiert) erhalten eine **eigene
  Platzierung** neben der regulären. Gibt es in einer Disziplin gar keine
  Stern-Tänzer (oder nur welche), wird der jeweilige Platzierungs-Block
  komplett ausgeblendet – die Export-Links erscheinen dann im verbleibenden
  Block.
- Unvollständige Wertungen (n/7) erscheinen grau im Bereich „In Bewertung"
  mit Fortschritts-Badge, nicht in der Platzierung.

## Zeitplanung / ETAs

Es gibt **keine Start-/Stopp-Buttons** – alle Zeitangaben werden ausschließlich
aus den Zeitstempeln der eingegebenen Noten abgeleitet:

- **Slot-Beobachtung:** Abstand zwischen den 7. Noten zweier direkt
  aufeinander folgender (komplett bewerteter) Tänzer.
- **Punktezeit-Beobachtung:** letztes minus erstes Noten-Zeitstempel eines
  komplett bewerteten Tänzers (Teilnoten fließen nicht ein, da unvollständig).
- **Falls keine Beobachtungen:** `Slot = Aufritt (60 s) + max. Tanz
  (120 s) + Punktezeit (120 s)`, d. h. Default 5:00.
- **Aktueller Tänzer:** Restzeit = `Punktezeit · (7 − n) / 7` (bei n Noten);
  bei 0 Noten: Ende ≈ jetzt + Slot.
- **Folgende Tänzer k:** `Start_k = Ende_{k−1}`, `Ende_k = Start_k + Slot`
  (nachfolgende Slots starten, sobald der vorherige fertig ist).
- **Block-Ende:** Ende des letzten Tänzers – die „Jetzt an der Reihe"-Karte
  zeigt nur diese Uhrzeit („Block vorbei ca. …"), keine Start-/Ende-ETAs des
  einzelnen Tanzes mehr.

**Die Zeitplan-Tabelle zeigt nur die noch ausstehenden Tänze:** Ein Tanz
fliegt raus, sobald die erste Note eingetragen ist – dann steht er im Bereich
„In Bewertung" (bzw. mit 7/7 in der Rangliste) und muss nicht zusätzlich
weiterhin als Zeitplan-Zeile mitlaufen. Gleiches gilt für zurückgezogene
Tänzer, sobald die Liste über sie hinweg ist. Sind alle Tänze gelaufen, zeigt
die Karte nur noch den Hinweis „Keine Tänze mehr voraus".

**Geplante Startzeit (pro Turnier, Admin → „Turniere"):** Man kann je
Turnier eine **Turnier-Startzeit** (Uhrzeit, leer = nicht gesetzt)
hinterlegen. Daraus wird ein Fahrplan abgeleitet: Start der Disziplin =
Turnier-Start + Dauer der vorherigen Disziplinen (Teilnehmer ×
Slot-Default) und ggf. eingeplanter Blöcke (Mittagspause, Siegerehrung) –
die Abschnitte laufen direkt aneinander, es gibt **keine feste Pause**
zwischen den Disziplinen. Sichtbar in der Live-Ansicht (Kopfzeile
„Turnier-Start", Disziplin-Fahrplan über der Zeitplan-Tabelle, „Nächste
Disziplin/Als Nächstes: … ca. HH:MM" in der Status-Card). Der Fahrplan
haftet nicht starr an diesen Planzeiten: Wo schon Noten-Zeitstempel
existieren, zeigt er die **gemessenen Zeiten** (fertige Disziplinen ihre
echte Start-/Endzeit, Pausen bis zur echten Wiederkehr der nächsten
Disziplin), und die Prognose des Rests rechnet ab dem realen Stand weiter
(Realität schlägt Plan). Solange in der aktuellen Disziplin **noch keine
einzige Note** existiert und der berechnete Start in der Zukunft liegt,
startet die Prognose pünktlich dorthin statt „ab jetzt".

Alle Werte aktualisieren sich live mit jedem Poll (5 s) und nach jeder
Score-Eingabe (HTMX OOB-Swap). In der Kopfzeile ist der verwendete
`Ø Slot`-Schätzwert eingeblendet.

## Ergebnis-Export als PDF / CSV (Wertungsheft)

Rechts in den Kartenköpfen sitzen die Export-Links (`GET /export/…`,
Selektoren wie auf der Seite). Alle vier Wege brauchen keine Anmeldung
(reines Lese-Recht, wie die Live-Ansicht):

| Link | Route | Inhalt |
| --- | --- | --- |
| Disziplin als PDF | `/export/protocol?s=&t=&d=` | Wertungsbogen der gewählten Disziplin |
| Disziplin als CSV | `/export/protocol.csv?s=&t=&d=` | dieselben Werte als Datei |
| Turnier als PDF | `/export/competition?s=&t=` | ein Blatt je Disziplin dieses Turniers |
| Turnier als CSV | `/export/competition.csv?s=&t=` | dieselben Werte als Datei |

Die PDFs sind Querformat A4 und zeigen alle komplett bewerteten Tänze **in
Startreihenfolge** mit Startnummer, Name, Verein, den Einzelnoten aller
Richter, Gesamtsumme und Platz; oben stehen Turnier/Disziplin, Stand-Zeit
und die Zahl fertig bewerteter Tänze, unten auf jeder Seite Disziplin und
Seitenzahl. Gestrichene Noten stehen in Klammern, eine offiziell genannte
Summe ist mit `*` markiert, Sternchen-Tänze mit `(S)` vor dem Namen. Im
Turnier-PDF fehlen Disziplinen ohne komplette Wertung (Hinweis auf dem
ersten Blatt) – das spart Papier, solange noch bewertet wird.

Jedes PDF hat dieselben Werte als CSV-Anhang eingebettet (`;` getrennt,
UTF-8 mit BOM, Spalten
`disziplin;startnr;name;verein;stern;R1…R7;gesamt;platz;anmerkung`), damit
ein ausgedruckter Bogen nachträglich noch in eine Tabelle kann. Weil man am
Handy an einen PDF-Anhang nicht herankommt, gibt es die CSV auch direkt.

Erzeugt wird das alles im Binary selbst (`go-pdf/fpdf`, Standard-Schrift
Helvetica/cp1252) – kein externer Dienst, kein Headless-Browser, offline
funktionierend.

## Turnier als „beendet" markieren (read-only)

Jedes Turnier kann im Admin-Bereich auf der Turniere-Karte mit **🔒 Beenden**
als read-only markiert werden (danach nur noch „Sperre aufheben" – ein
versehentliches Dauer-Zumatieren ist so nicht möglich). Solange die
Markierung steht, sind **für alle** Änderungen gesperrt:

- Noteneingabe (`POST /score`, auch `total_override`) → Antwort 403, das
  Score-Panel der Live-Ansicht zeigt statt der Eingabefelder nur den Hinweis
  „Turnier beendet"; die Topbar markiert den Pfad mit „(beendet)".
- Alle Turnier-Bearbeitungen im Admin-Bereich (Umbenennen, Zeiten, Blöcke,
  Disziplinen, Teilnehmer, Noten-Reset) → Flash-Fehler „Änderungen gesperrt",
  die Editier-Formulare werden ausgeblendet (Lesansicht bleibt).
- CSV-Import überspringt Zeilen, deren Turnier beendet ist (der Rest wird
  normal importiert; der Flash meldet „x Zeilen übersprungen"). Das erlaubt
  z. B. das Nachimportieren eines Archiv-Exports, ohne Beendetes zu verändern.

Die Markierung ist eine Spalte `finished` an `competition` (beim ersten
Start automatisch nachgerüstet) und bleibt damit über Neustarts erhalten.

## Offline-Mitschrift (Outbox)

Reißt während der Wertung die Verbindung zum Server ab (Keller-WLAN,
Hotspot-Aussetzer), gehen Noten nicht verloren: Scheitert eine
Noteneingabe am Netzwerk (Desktop: HTMX-Request, Touch: fetch; auch nach
8 s Timeout gilt eine Anfrage als fehlgeschlagen), landet sie mit allen
Formularfeldern in einer Warteschlange im Browser (localStorage,
überlebt Seiten-Neuladen). Eine schwebende Leiste zeigt dann
"Offline · n Bewertungen warten", betroffene Eingabefelder sind orange
(`pending`) statt grün markiert.

Sobald wieder eine Anfrage durchkommt (Polling, `online`-Event oder
ein erfolgreicher Score-POST), arbeitet die App die Queue der Reihe nach
ab: nacheinander `POST /score`, danach ein Refresh, der Ranglisten und
Panel auf den echten Serverstand zieht. Details:

- Jeder Eintrag trägt seinen **Erfassungszeitpunkt** (`at`-Feld). Der
  Server übernimmt ihn als `updated_at`, wenn er plausibel ist (nicht in
  der Zukunft, höchstens 24 h alt) – Zeitplan-ETA und die graue
  "zuletzt bewertet"-Markierung folgen damit der echten Reihenfolge,
  nicht dem Sync-Moment.
- Dasselbe Feld wird offline mehrfach bearbeitet: nur der **letzte**
  Wert zählt und wird nachgesandt (Eintrag wird in der Queue ersetzt).
- Leerer Wert bleibt ein Lösch-Auftrag: beim Nachschicken wird die Note
  auf dem Server gelöscht, wie online.
- Antwortt der Server beim Nachsenden mit einem Fehler (z. B. 403
  "Turnier beendet"), wird der Eintrag verworfen und der Richter
  per Dialog gewarnt – stille Datenverluste gibt es nicht.
- Login abgelaufen (Antwort mit `HX-Redirect`): die Queue bleibt
  erhalten, die App führt erst zur Anmeldung; nach dem Einloggen wird
  automatisch weitergesynct.

Grenzen: Andere Bildschirme (Publikums-Rangliste) sehen die Puffer-Noten
erst nach dem Sync – LIVE-Scoring ohne Netz ist nicht möglich. Und die
Queue hängt am Browser-Gerät: Wird der Tab im privaten Modus geschlossen,
ist sie weg.

## CSV-Import / Export (Admin-Bereich)

```
session;turnier;disziplin;startnr;name;verein;star;withdrawn
2026/27;Stadtmeisterschaft 15.03.2026;Jugend Garde;3;Beispielgruppe;Tanzverein Beispiel e.V.;0;0
```

- Trenner `;` oder `,`; Kopfzeile optional; Flags `1`/`x`/`*`/`ja` = wahr.
- **Zeilenreihenfolge = Startreihenfolge**, und zwar auch bei erneutem
  Import und bei Bearbeitungen: Bestehende Einträge behalten ihre Position.
  **Neue** Teilnehmer werden nach ihrer Startnummer einsortiert – Nummern
  mit führender Null („00x" = Nachmeldungen) vorn in absteigender Folge
  (002 startet vor 001), alle anderen in aufsteigender. Der Datei- bzw.
  Masken-Input findet damit immer seine Stelle, ohne dass die drawte Liste
  umgewürfelt wird. Wer es anders will, schiebt mit ↑/↓ um (die Nummer ist
  nur die Einfügeregel für NEUE/umnummerierte Einträge, keine Dauerfessel);
  eine geänderte Startnummer setzt das Einzel-Element neu.
- `startnr` ist **Text** (`001` ≠ `1`); die Nummer steuert die
  Einfügeposition neuer Einträge, die manuelle ↑/↓-Reihenfolge bleibt
  sonst unangetastet.
- Im Teilnehmer-Panel gibt es den Button **„Nach Startnummer sortieren"**:
  baut die komplette Startreihenfolge der Disziplin nach dem Nummern-Muster
  neu auf (für Listen, die vor der Automatik falsch entstanden sind, oder
  nach dem Umbenennen von Nummern). Frei per ↑/↓ gesetzte Positionen werden
  dabei überschrieben – ↑/↓ ist ab sofort wieder verlässlicher Nachbar-Tausch
  (vorher: Tausch mit dem entferntesten Listenelement).
- Import ist **idempotent**: Session/Turnier/Disziplin werden nach Name
  (case-insensitiv) angelegt oder wiederverwendet; Teilnehmer werden pro
  (Disziplin, Startnummer) neu angelegt bzw. aktualisiert.
- Export: `GET /admin/csv/export?s=<session-id>` (Download).

## Datenmodell

```
Session ──> Competition („Turnier"; finished = read-only) ──> Discipline
                                        ├── max_dance_sec  = 120  (max. Tanzlänge)
                                        ├── scoring_def_sec= 120  (Default Punktezeit)
                                        ├── walk_on_sec    = 60   (Aufritt/Wechsel)
                                        └── num_judges     = 7
Participant (start_nr TEXT, name, verein, starred, withdrawn, sort_order)
  └── Score (judge 1..n, value 0..100, updated_at; UNIQUE(participant, judge), Upsert)

LoginUser    (provider, provider_sub, UNIQUE(provider+sub); email, name, role,
              created_at, last_login_at)
LoginSession (token TEXT PK, user_id FK→login_user, created_at, expires_at)
LoginRole    (role TEXT, email TEXT, created_at; PK(role+email))
              └─ UI-verwaltete Rollen (Admin → Berechtigungen); ergänzt die
                 Start-Flags, wirkt sofort
AuthSecret   (key TEXT PK, value TEXT)
              └─ Signier-Schlüssel für Zugangs-Cookies (Zufallswert, beim
                 ersten Start erzeugt; DB-Datei damit wie ein Passwort
                 behandeln)
JoinToken    (scope TEXT PK, token TEXT)
              └─ je ein langlebiger Zugangs-Link-Token für Lese-/Bewerten-
                 Zugang; Admin-Knopf „Zugangs-Links widerrufen" ersetzt
                 Schlüssel und Tokens und entwertet alles auf einmal
```

`Session` bezeichnet ein Jahr (eine Saison), z. B. `2026/27`.

Zugelassene Disziplinen werden einheitlich mit 7 Richtern bewertet – auch
Schautanz. `withdrawn`-Teilnehmer werden aus Live-Scoring, Zeitprognose
(ETAs/Slots) und Platzierungen ausgeschlossen, aber im Zeitplan gestrichen
angezeigt – und im Admin-Bereich mit Badge sichtbar.

## Weboberfläche

| Route | Zweck |
|---|---|
| `GET /` | Live-Ansicht (Session/Turnier/Disziplin via Query `s/t/d` + Cookie) – offen oder (mit `-password`) hinter dem Zugangs-Passwort |
| `GET /partials/refresh` | OOB-Partial-Updates (Status, beide Platzierungen, Zeitplan) – Polling alle 5 s; Score-Panel nur mit explizitem `sel` (wird beim Polling nicht neu gerendert, damit Fokus/Eingabe erhalten bleiben) |
| `POST /score` | `participant_id`, `judge`, `value` (leer = Note löschen); antwortet mit OOB-Updates – **nur mit Session (Rolle bewerten/admin) oder Bewertungs-Passwort-Cookie**; in als „beendet" markierten Turnieren 403 (read-only) |
| `GET /admin`, `POST /admin/*` | Verwaltung: Session/Turnier/Disziplin anlegen · umbenennen · löschen, Turnier-Startzeit, Turnier als „beendet" markieren/entsperren (`POST /admin/comp/finish`), Disziplin-Zeiten, Teilnehmer (inline bearbeiten, ↑↓ verschieben, löschen), Stern/Zurückgezogen, Noten-Reset, CSV-Import/-Export, Zugangs-Links anzeigen – **nur mit Session (Rolle admin)**; in belegten Turnieren sind alle Schreib-Endpoints gesperrt |
| `GET /access` | Zugangs-Passwort-Formular (+ OAuth-Button bei Provider) – nur mit gesetztem Passwort aktiv |
| `GET /join/{token}` | Zugangs-Link: setzt das Zugangs-Cookie wie die Passworteingabe und leitet weiter (Token im Log maskiert, Links im Admin-Bereich) |
| `GET /auth/login` | Login-Start (Redirect zum Provider, `next=` für Ziel-URL) |
| `GET /auth/callback` | Callback: State (OIDC: +Nonce/PKCE) prüfen, Identität per ID-Token bzw. Profile-Endpunkt, Rolle aus Allowlist, Session-Cookie setzen |
| `POST /auth/logout` | Session löschen (POST gegen <img>-CSRF) |
| `GET /healthz` | Health-Check |

Nicht angemeldet: Score-Panel zeigt nur „Nur Lese-Recht … anmelden"; der
Admin-Link ist nur für Admins sichtbar; alle geschützten Routen leiten auf
`/auth/login` bzw. – bei konfiguriertem Zugangs-Passwort – auf `/access`
(HTMX folgt dem Redirect).

**Score-Panel:** Zeigt standardmäßig den aktuellen Tänzer; über das Select
können auch bereits bewertete Tänzer zum Korrigieren ausgewählt werden
(Auswahl bleibt bis zum Abschluss – dann automatisch zurück zum aktuellen).
Enter im Feld speichert und springt ins nächste freie Feld (Tastatur bleibt
offen); leeres Feld + Enter löscht die Note. Auf iPhone/iPad ohne
Hardware-Tastatur hat die Zahlentastatur gar keinen Enter, und `enterkeyhint`
wird dort ignoriert – dort speichert bereits das Verlassen des Feldes
(nächstes Feld antippen oder „Fertig“ über der Tastatur): Zweig `coarse` +
`focusout` in `base.html`. Weil iOS die Tastatur nach „Fertig“ schließt und
ein Fokus ohne Nutzer-Geste nicht wieder öffnet, bleibt danach 5 s ein
**Tippfenster** offen (nur iOS): Das erste Tippen auf freie Fläche zählt als
Geste und springt aufs nächste freie Feld, wo die Tastatur wieder aufgeht
(Quick-Tipp-Block in `base.html`; Wischen und Feld-/Button-Tipps schließen das
Fenster ohne Sprung). Ein Doppel-Submit
verhindert die pro Feld gemerkte Serverwert-Referenz (der Noten-Zeitstempel
steuert die ETA und soll nicht unnötig aktualisiert werden).

## Entwicklung

```sh
go build ./...
go vet ./...
go test ./...
```

Tests decken die Wertungslogik (Drop-High/Low, Tiebreaks, Ränge mit
Gleichstand), die ETA-Berechnung (mit und ohne Beobachtungen), die
Startplatz-Einsortierung neuer Teilnehmer (Nummern-Regel) sowie das Auth-Modell ab:
Rollen-Guards, State-Payload-Signatur, Provider-Modus-
Validierung und beide kompletten Login-Flows (Login → Provider → Callback):
OIDC gegen einen in-Test-Fake-Provider mit RS256-signierten ID-Tokens und
generisches OAuth2 (mailcow-Style: authorize/token/profile, ohne
Discovery/ID-Token).
