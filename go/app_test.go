package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// ─── Faux Supabase : le sous-ensemble de PostgREST utilisé par l'appli ──────

type fauxSupabase struct {
	mu      sync.Mutex
	tables  map[string][]map[string]any
	refuser bool
	acces   []string
}

func (f *fauxSupabase) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	table := strings.TrimPrefix(r.URL.Path, "/rest/v1/")
	f.acces = append(f.acces, table)
	if r.Header.Get("apikey") != "cle" || r.Header.Get("Authorization") != "Bearer cle" || f.refuser {
		http.Error(w, `{"message":"refusé"}`, http.StatusUnauthorized)
		return
	}
	q := r.URL.Query()
	filtre := func(l map[string]any) bool {
		for _, c := range []string{"id", "nom"} {
			if v := q.Get(c); v != "" && "eq."+texteDe(l[c]) != v {
				return false
			}
		}
		return true
	}
	var touchees []map[string]any
	switch r.Method {
	case "POST":
		var l map[string]any
		decoder(r.Body, &l)
		f.tables[table] = append(f.tables[table], l)
		w.WriteHeader(http.StatusCreated)
		return
	case "GET", "PATCH":
		var corps map[string]any
		if r.Method == "PATCH" {
			decoder(r.Body, &corps)
		}
		for _, l := range f.tables[table] {
			if filtre(l) {
				for k, v := range corps {
					l[k] = v
				}
				touchees = append(touchees, l)
			}
		}
	case "DELETE":
		f.tables[table] = slices.DeleteFunc(f.tables[table], func(l map[string]any) bool {
			if filtre(l) {
				touchees = append(touchees, l)
				return true
			}
			return false
		})
	}
	if q.Has("offset") {
		slices.SortStableFunc(touchees, func(a, b map[string]any) int {
			return strings.Compare(texteDe(b["saved_at"]), texteDe(a["saved_at"]))
		})
		debut, _ := strconv.Atoi(q.Get("offset"))
		n, _ := strconv.Atoi(q.Get("limit"))
		debut = min(debut, len(touchees))
		touchees = touchees[debut:min(debut+n, len(touchees))]
	}
	if touchees == nil {
		touchees = []map[string]any{}
	}
	json.NewEncoder(w).Encode(touchees)
}

func decoder(r io.Reader, v any) {
	d := json.NewDecoder(r)
	d.UseNumber()
	d.Decode(v)
}
func texteDe(v any) string {
	if n, ok := v.(json.Number); ok {
		return n.String()
	}
	s, _ := v.(string)
	return s
}

// chaqueStockage lance le même test sur le fichier local et sur Supabase.
func chaqueStockage(t *testing.T, test func(t *testing.T, s Stockage)) {
	t.Run("fichier", func(t *testing.T) {
		f, err := ouvrirFichier(filepath.Join(t.TempDir(), "sous", "d.json"))
		if err != nil {
			t.Fatal(err)
		}
		test(t, f)
	})
	t.Run("supabase", func(t *testing.T) {
		faux := &fauxSupabase{tables: map[string][]map[string]any{}}
		srv := httptest.NewServer(faux)
		defer srv.Close()
		test(t, nouveauSupabase(srv.URL+"/rest/v1/", "cle ", "_test"))
		for _, a := range faux.acces {
			if !strings.HasSuffix(a, "_test") {
				t.Errorf("mode test : accès à la table réelle %q", a)
			}
		}
	})
}

func fiche(ops ...string) url.Values {
	v := url.Values{"date": {"2026-03-02"}, "site": {"Port"}, "casques": {"Casque A", "Casque A"}, "tableauGaz": {"Aeroflex Twin"}, "melange": {"Air"}}
	for i := 0; i+1 < len(ops); i += 2 {
		p := "operateurs." + strconv.Itoa(i/2) + "."
		v.Set(p+"equipe", ops[i])
		v.Set(p+"prof", ops[i+1])
		v.Set(p+"tpsFond", "20")
		v.Set(p+"duree", "30")
	}
	return v
}

type client struct {
	t *testing.T
	h http.Handler
}

func (c client) envoyer(methode, chemin string, v url.Values) *httptest.ResponseRecorder {
	c.t.Helper()
	r := httptest.NewRequest(methode, chemin, strings.NewReader(v.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	return w
}
func (c client) attendre(code int, methode, chemin string, v url.Values) string {
	c.t.Helper()
	w := c.envoyer(methode, chemin, v)
	if w.Code != code {
		c.t.Fatalf("%s %s : code %d au lieu de %d : %s", methode, chemin, w.Code, code, w.Body)
	}
	return w.Body.String()
}

func TestParcoursComplet(t *testing.T) {
	chaqueStockage(t, func(t *testing.T, s Stockage) {
		ctx := context.Background()
		c := client{t, (&Serveur{stock: s, test: true}).routes()}
		c.attendre(303, "POST", "/chantiers", url.Values{"nom": {"Port"}})
		c.attendre(303, "POST", "/chantiers", url.Values{"nom": {" port "}}) // doublon refusé
		if l, _ := s.Chantiers(ctx); len(l) != 1 {
			t.Fatal("dossiers :", l)
		}
		c.attendre(201, "POST", "/api/securite", fiche("Jean Dupont", "15", "Paul <b>Martin</b>", "9"))
		docs, _ := s.Documents(ctx)
		if len(docs) != 1 || docs[0].Chantier != "Port" || docs[0].Date != "2026-03-02" {
			t.Fatalf("documents : %+v", docs)
		}
		id := strconv.FormatInt(docs[0].ID, 10)

		// Toutes les pages s'affichent, et le texte saisi est échappé.
		for _, u := range []string{"/securite", "/notice", "/accueil", "/securite?edition=" + id, "/documents", "/documents?vue=liste&type=securite",
			"/documents?dossier=Port", "/penibilite?annee=2026", "/carnet", "/materiel", "/imprimer?id=" + id, "/carnet/imprimer?nom=Jean+Dupont"} {
			b := c.attendre(200, "GET", u, nil)
			if strings.Contains(b, "<b>Martin") {
				t.Errorf("%s : HTML non échappé", u)
			}
			if !strings.HasSuffix(strings.TrimSpace(b), "</html>") {
				t.Errorf("%s : page tronquée", u)
			}
		}
		c.attendre(302, "GET", "/notice?edition="+id, nil) // mauvais type
		c.attendre(404, "POST", "/api/notice?edition="+id, url.Values{"nom": {"X"}})

		// Renommer le dossier emmène ses documents.
		c.attendre(303, "POST", "/chantiers/renommer", url.Values{"ancien": {"Port"}, "nom": {"Port de Brest"}})
		if d, _ := s.Document(ctx, docs[0].ID); d.Chantier != "Port de Brest" {
			t.Fatal("après renommage :", d.Chantier)
		}
		// Modifier la fiche sans toucher au site la laisse dans son dossier…
		v := fiche("Jean Dupont", "18")
		c.attendre(200, "POST", "/api/securite?edition="+id, v)
		d, _ := s.Document(ctx, docs[0].ID)
		if d.Chantier != "Port de Brest" || d.Securite().Operateurs[0].Prof != "18" || len(d.Securite().Operateurs) != 5 {
			t.Fatalf("après modification : %+v", d)
		}
		// … et changer le site la déplace.
		v.Set("site", "Lyon")
		c.attendre(200, "POST", "/api/securite?edition="+id, v)
		if d, _ := s.Document(ctx, docs[0].ID); d.Chantier != "Lyon" {
			t.Fatal("après changement de site :", d.Chantier)
		}
		c.attendre(303, "POST", "/documents/deplacer", url.Values{"id": {id}, "chantier": {"Port de Brest"}})
		if d, _ := s.Document(ctx, docs[0].ID); d.Chantier != "Port de Brest" {
			t.Fatal("après déplacement :", d.Chantier)
		}
		c.attendre(303, "POST", "/chantiers/supprimer", url.Values{"nom": {"Port de Brest"}})
		c.attendre(303, "POST", "/documents/supprimer", url.Values{"id": {id}})
		c.attendre(404, "POST", "/documents/supprimer", url.Values{"id": {id}})
		if docs, _ := s.Documents(ctx); len(docs) != 0 {
			t.Fatal("document non supprimé")
		}
	})
}

func TestPanneDeLaBase(t *testing.T) {
	srv := httptest.NewServer(&fauxSupabase{refuser: true})
	defer srv.Close()
	c := client{t, (&Serveur{stock: nouveauSupabase(srv.URL, "cle", "_test")}).routes()}
	if b := c.attendre(502, "POST", "/api/securite", fiche()); !strings.Contains(b, "Rien n'a été enregistré") {
		t.Error("l'échec doit être annoncé :", b)
	}
	c.attendre(502, "GET", "/documents", nil)
}

func TestPlusDe500Documents(t *testing.T) {
	faux := &fauxSupabase{tables: map[string][]map[string]any{}}
	for i := range 1203 {
		faux.tables["documents_test"] = append(faux.tables["documents_test"], map[string]any{"id": json.Number(strconv.Itoa(i + 1)), "type": "notice", "saved_at": "2026-01-01T00:00:00+00:00", "payload": map[string]any{}})
	}
	srv := httptest.NewServer(faux)
	defer srv.Close()
	docs, err := nouveauSupabase(srv.URL, "cle", "_test").Documents(context.Background())
	if err != nil || len(docs) != 1203 {
		t.Fatal(len(docs), err)
	}
}

func TestRequeteAutreSite(t *testing.T) {
	r := httptest.NewRequest("POST", "/documents/supprimer", nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	(&Serveur{}).routes().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}

func TestRelitLesAnciennesFiches(t *testing.T) {
	l := enregistrement{ID: "1718000000000", Type: "notice", SavedAt: "2026-05-01T10:00:00.12+00:00",
		Payload: json.RawMessage(`{"id":1718000000000,"chantier":"Brest","futur":1,"data":{"nom":"Le Goff","plongeeType":"Narguilé","gazFond":["Air"],"profondeur":15,"formation":["oui","non"],"inconnu":"garder"}}`)}
	d, err := l.doc()
	if err != nil || d.Chantier != "Brest" {
		t.Fatal(d, err)
	}
	n := d.Formulaire().(*Notice)
	if n.Profondeur != "15" || !n.PlongeeType.Contient("Narguilé") || n.Formation.A(1) != "non" || len(n.Formation) != len(noticeFormation) {
		t.Fatalf("%+v", n)
	}
	// Les champs que cette version ne connaît pas survivent à une modification.
	d, err = d.remplacer(n, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	r, _ := d.ligne()
	for _, x := range []string{`"futur":1`, `"inconnu":"garder"`, `"gazPalier":[]`, `"savedAt"`, `"label":"Notice Poste Hyperbare"`} {
		if !strings.Contains(string(r.Payload), x) {
			t.Errorf("%s absent de %s", x, r.Payload)
		}
	}
}

func TestNumerosOP(t *testing.T) {
	got := numerosOP([]Operateur{{Equipe: "Gaël Le Roux"}, {Equipe: "Paul"}, {Equipe: "le roux gael"}, {}, {Equipe: "Luc"}})
	if !reflect.DeepEqual(got, []int{1, 2, 1, 3, 4}) {
		t.Fatal(got)
	}
}

func TestRegrouper(t *testing.T) {
	var l []Plongee
	for _, n := range []string{"Julien MARAIS", "MARAIS Julien", "Gael Petit", "PETIT, Gaël", "Garbani", "Garbani Paul", "Durand", "Durand Luc", "Durand Marc"} {
		l = append(l, Plongee{Nom: n, Prof: 15})
	}
	got := map[string]int{}
	for _, p := range regrouper(l) {
		got[p.Nom] = p.Nb()
	}
	want := map[string]int{"Julien Marais": 2, "Petit Gaël": 2, "Garbani Paul": 2, "Durand": 1, "Durand Luc": 1, "Durand Marc": 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
}

func TestNombreEtSemaine(t *testing.T) {
	for s, w := range map[Texte]float64{"15": 15, " 15 m": 15, "15,5": 15.5, "12.25": 12.25} {
		if f, ok := nombre(s); !ok || f != w {
			t.Error(s, f)
		}
	}
	if _, ok := nombre("m 12"); ok {
		t.Error("texte accepté comme nombre")
	}
	for d, w := range map[string]string{"2026-01-01": "1", "2027-01-01": "53", "2024-12-30": "1", "": ""} {
		if g := semaineISO(d); g != w {
			t.Error(d, g)
		}
	}
}

func docSecurite(t *testing.T, date string, casque string, ops ...Operateur) Doc {
	t.Helper()
	d, err := nouveauDoc(typeSecurite, &Securite{Date: Texte(date), Casques: Liste{casque}, Operateurs: ops}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestPenibiliteEtMateriel(t *testing.T) {
	var docs []Doc
	for range 60 {
		docs = append(docs, docSecurite(t, "2026-02-01", "Neuf", Operateur{Equipe: "Jean Dupont", Prof: "12"}, Operateur{Equipe: "Paul Roy", Prof: "11,9"}))
	}
	docs = append(docs, docSecurite(t, "2025-02-01", "Neuf", Operateur{Equipe: "Jean Dupont", Prof: "30"}))
	p := penibilite(docs, "", "2026")
	if len(p.Plongees) != 60 || p.NbSeuil != 1 || len(p.Plongeurs) != 1 || p.Plongeurs[0].Etat() != "alerte" || !slices.Equal(p.Annees, []string{"2026", "2025"}) {
		t.Fatalf("%+v", p)
	}
	m := materiel(docs, "", "2026")
	if m.Casques[0] != (Usage{"Neuf", 61, "2026-02-01"}) || m.Casques[0].DernierFR() != "01/02/2026" || len(m.Casques) != len(optCasques)+1 {
		t.Fatalf("%+v", m.Casques[0])
	}
}

func TestSignatures(t *testing.T) {
	f := fonctions["image"].(func(Texte) template.URL)
	if f("data:image/png;base64,iVBORw0KGgo=") == "" {
		t.Error("signature refusée")
	}
	for _, x := range []Texte{"javascript:alert(1)", `data:image/png;base64,AA" onerror="x`, "data:text/html;base64,AAAA"} {
		if f(x) != "" {
			t.Error("accepté :", x)
		}
	}
}

func TestExcel(t *testing.T) {
	p := Plongeur{Nom: "Jean [Test] <Dupont> au nom vraiment très long", Plongees: []Plongee{{Date: "2026-01-02", Prof: 15.5, TpsFond: "20", Duree: "abc", Site: "A & B"}}}
	var b bytes.Buffer
	if err := ecrireXLSX(&b, excelCarnet(p, time.Now())...); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil || z.File[0].Name != "[Content_Types].xml" {
		t.Fatal(err)
	}
	if colonne(0) != "A" || colonne(25) != "Z" || colonne(26) != "AA" {
		t.Error("colonnes")
	}
}

func TestAplatirReponseIA(t *testing.T) {
	got, err := aplatir([]byte(`{"site":"Brest","vent":"","gazFond":["Air","Mélange"],"operateurs":[{"equipe":"Jean","prof":"15"},{"equipe":"","prof":""}]}`))
	want := map[string][]string{"site": {"Brest"}, "gazFond": {"Air", "Mélange"}, "operateurs.0.equipe": {"Jean"}, "operateurs.0.prof": {"15"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	if _, err := aplatir([]byte("non")); !errors.Is(err, errIA) {
		t.Error(err)
	}
	// Tout champ demandé à l'IA doit exister dans le formulaire.
	for _, typ := range typesFormulaire {
		b, _ := json.Marshal(nouveau(typ))
		var champs map[string]any
		json.Unmarshal(b, &champs)
		for k := range schemaIA(typ)["properties"].(map[string]any) {
			if _, ok := champs[k]; !ok {
				t.Errorf("%s : champ inconnu %q", typ, k)
			}
		}
	}
}

// L'appel à Claude : requête envoyée et réponses anormales.
func TestAnalyse(t *testing.T) {
	var recu map[string]any
	reponse := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recu = nil
		json.NewDecoder(r.Body).Decode(&recu)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, reponse)
	}))
	defer srv.Close()
	t.Setenv("ANTHROPIC_BASE_URL", srv.URL)
	t.Setenv("ANTHROPIC_API_KEY", "x")
	c := client{t, (&Serveur{}).routes()}
	demande := url.Values{"type": {"accueil"}, "texte": {"Marie Martin, CDD"}}
	reponse = `{"id":"m","type":"message","role":"assistant","model":"x","stop_reason":"end_turn","content":[{"type":"text","text":"{\"nom\":\"Martin\",\"prenom\":\"Marie\"}"}],"usage":{"input_tokens":1,"output_tokens":1}}`
	if b := c.attendre(200, "POST", "/api/analyse", demande); !strings.Contains(b, `"nom":["Martin"]`) {
		t.Error(b)
	}
	if recu["model"] != modeleIA || recu["fallbacks"] != "default" || recu["output_config"] == nil {
		t.Errorf("requête : %v", recu)
	}
	reponse = strings.Replace(reponse, "end_turn", "refusal", 1)
	c.attendre(502, "POST", "/api/analyse", demande)
	t.Setenv("ANTHROPIC_API_KEY", "")
	c.attendre(503, "POST", "/api/analyse", demande)
}
