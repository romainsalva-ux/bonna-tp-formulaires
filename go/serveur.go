package main

import (
	"bytes"
	"cmp"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // fuseau de Paris même sur une machine qui ne l'a pas
)

//go:embed templates
var fichiersTemplates embed.FS

//go:embed static
var fichiersStatiques embed.FS

var paris = func() *time.Location {
	l, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		panic(err)
	}
	return l
}()

func dateFR(t time.Time) string { return t.In(paris).Format("02/01/2006") }

type Serveur struct {
	stock Stockage
	test  bool // tables _test : affiche le bandeau MODE TEST
}

// ─── Gabarits ───────────────────────────────────────────────────────────────

type Champ struct {
	Nom, Libelle, Aide string
	Valeur             Texte
	Valeurs            Liste
	Options            []Option
}

type Ligne struct {
	Num int // numéro OP
	Operateur
}

var signatureValide = regexp.MustCompile(`^data:image/(png|jpeg);base64,[A-Za-z0-9+/]+=*$`)

var fonctions = template.FuncMap{
	"champ": func(nom, libelle string, v Texte, aide string) Champ {
		return Champ{Nom: nom, Libelle: libelle, Valeur: v, Aide: aide}
	},
	"choix": func(nom, libelle string, v Texte, aide string, o []Option) Champ {
		return Champ{Nom: nom, Libelle: libelle, Valeur: v, Aide: aide, Options: avec(o, string(v))}
	},
	"multi": func(nom, libelle string, v Liste, aide string, o []Option) Champ {
		return Champ{Nom: nom, Libelle: libelle, Valeurs: v, Aide: aide, Options: avec(o, v...)}
	},
	// image n'accepte que les signatures produites par l'appli.
	"image": func(t Texte) template.URL {
		if signatureValide.MatchString(string(t)) {
			return template.URL(t)
		}
		return ""
	},
	"lignes": func(ops []Operateur, toutes bool) []Ligne {
		if toutes {
			ops = append(slices.Clone(ops), make([]Operateur, max(0, lignesMax-len(ops)))...)
		}
		var l []Ligne
		for i, n := range numerosOP(ops) {
			l = append(l, Ligne{n, ops[i]})
		}
		return l
	},
	"rolesOP": func(v Texte) []Option {
		var o []Option
		for i := range lignesMin {
			n := "OP" + strconv.Itoa(i+1)
			o = append(o, Option{n, n})
		}
		return avec(o, string(v))
	},
	"liste": func(nom string) any {
		return map[string]any{
			"methode": optMethode, "classe": optClasse, "etatMer": optEtatMer, "temps": optTemps, "vent": optVent,
			"salarieNotice": optSalarieNotice, "salarieAccueil": optSalarieAccueil, "support": optSupport,
			"plongee": optPlongee, "gazFond": optGazFond, "gazPalier": optGazPalier, "ouiNon": optOuiNon,
			"evaluation": optEvaluation, "casques": optCasques, "tableauxGaz": optTableauxGaz,
			"controles": noticeControles, "formation": noticeFormation, "noticeRisques": noticeRisques,
			"definition": noticeDefinition, "accueilRisques": accueilRisques,
			"engagements": accueilEngagements, "evaluations": accueilEvaluation,
		}[nom]
	},
	"plus1":   func(i int) int { return i + 1 },
	"num":     num,
	"num1":    num1,
	"maj":     strings.ToUpper,
	"libelle": func(typ string) string { return libellesCourts[typ] },
	"types":   func() []string { return typesFormulaire },
	"dict": func(kv ...any) map[string]any {
		m := map[string]any{}
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	},
}

func gabarit(noms ...string) *template.Template {
	for i := range noms {
		noms[i] = "templates/" + noms[i] + ".html"
	}
	return template.Must(template.New("").Funcs(fonctions).ParseFS(fichiersTemplates, noms...))
}

var (
	pages = map[string]*template.Template{}

	impression       = gabarit("impression")
	impressionCarnet = gabarit("impression_carnet")
)

func init() {
	for _, p := range []string{typeSecurite, typeNotice, typeAccueil, "documents", "penibilite", "carnet", "materiel", "erreur"} {
		pages[p] = gabarit("page", "champs", p)
	}
}

type Onglet struct{ ID, Num, Libelle string }

var onglets = []Onglet{
	{typeSecurite, "FO-SEC", "Fiche Sécurité"}, {typeNotice, "035_QSE", "Notice Poste"}, {typeAccueil, "043_QSE", "Accueil QSE"},
	{"documents", "ARCHIVE", "Documents"}, {"penibilite", "C2P", "Pénibilité"}, {"carnet", "CARNET", "Carnet Plongée"}, {"materiel", "STATS", "Matériel"},
}

type Page struct {
	Onglet  string
	Onglets []Onglet
	Test    bool
	Auto    bool // la page se met à jour seule quand un autre appareil enregistre
	Message string
	C       any
}

func (s *Serveur) page(w http.ResponseWriter, code int, nom string, p Page) {
	p.Onglet, p.Onglets, p.Test = cmp.Or(p.Onglet, nom), onglets, s.test
	rendre(w, code, pages[nom], "page", p)
}

func rendre(w http.ResponseWriter, code int, t *template.Template, nom string, donnees any) {
	var b bytes.Buffer
	if err := t.ExecuteTemplate(&b, nom, donnees); err != nil {
		log.Print("gabarit : ", err)
		http.Error(w, "Erreur interne", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	b.WriteTo(w)
}

func codeErreur(err error) int {
	if errors.Is(err, errAbsent) {
		return http.StatusNotFound
	}
	return http.StatusBadGateway
}

// messageErreur donne un texte pour l'utilisateur ; le détail va au journal.
func messageErreur(err error) string {
	log.Print("erreur : ", err)
	if errors.Is(err, errAbsent) {
		return "Cet élément n'existe plus (supprimé ou renommé depuis un autre appareil)."
	}
	return "La base de données n'a pas répondu correctement. Rien n'a été enregistré, réessayez."
}

func (s *Serveur) erreur(w http.ResponseWriter, err error) {
	s.page(w, codeErreur(err), "erreur", Page{Onglet: "documents", C: messageErreur(err)})
}

func ecrireJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func erreurJSON(w http.ResponseWriter, code int, message string) {
	ecrireJSON(w, code, map[string]string{"erreur": message})
}

// ─── Routes ─────────────────────────────────────────────────────────────────

func (s *Serveur) routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/securite", http.StatusFound)
	})
	m.Handle("GET /static/", http.FileServerFS(fichiersStatiques))
	for _, typ := range typesFormulaire {
		m.HandleFunc("GET /"+typ, func(w http.ResponseWriter, r *http.Request) { s.formulaire(w, r, typ) })
		m.HandleFunc("POST /imprimer/"+typ, func(w http.ResponseWriter, r *http.Request) { s.apercu(w, r, typ) })
		m.HandleFunc("POST /api/"+typ, func(w http.ResponseWriter, r *http.Request) { s.enregistrer(w, r, typ) })
	}
	m.HandleFunc("POST /api/analyse", s.analyse)
	m.HandleFunc("GET /documents", s.documents)
	m.HandleFunc("GET /imprimer", s.imprimer)
	m.HandleFunc("POST /documents/deplacer", s.deplacer)
	m.HandleFunc("POST /documents/supprimer", s.supprimer)
	m.HandleFunc("POST /chantiers", s.creerChantier)
	m.HandleFunc("POST /chantiers/renommer", s.renommerChantier)
	m.HandleFunc("POST /chantiers/supprimer", s.supprimerChantier)
	m.HandleFunc("GET /penibilite", s.penibilite)
	m.HandleFunc("GET /penibilite.xlsx", s.penibiliteExcel)
	m.HandleFunc("GET /carnet", s.carnet)
	m.HandleFunc("GET /carnet/imprimer", s.carnetImprimer)
	m.HandleFunc("GET /carnet.xlsx", s.carnetExcel)
	m.HandleFunc("GET /materiel", s.materiel)

	// Refuse les envois déclenchés depuis un autre site.
	h := http.NewCrossOriginProtection().Handler(m)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		h.ServeHTTP(w, r)
	})
}

// ─── Formulaires ────────────────────────────────────────────────────────────

func (s *Serveur) formulaire(w http.ResponseWriter, r *http.Request, typ string) {
	form, edition := nouveau(typ), ""
	if edition = r.FormValue("edition"); edition != "" {
		id, _ := strconv.ParseInt(edition, 10, 64)
		d, err := s.stock.Document(r.Context(), id)
		if errors.Is(err, errAbsent) || err == nil && d.Type != typ {
			// Fiche supprimée entre-temps : la saisie en cours redevient une nouvelle fiche.
			http.Redirect(w, r, "/"+typ+"?nouveau=1", http.StatusFound)
			return
		}
		if err != nil {
			s.erreur(w, err)
			return
		}
		form = d.Formulaire()
	}
	s.page(w, http.StatusOK, typ, Page{C: map[string]any{"D": form, "Type": typ, "Edition": edition}})
}

func lireFormulaire(r *http.Request, typ string) (any, error) {
	if err := r.ParseForm(); err != nil {
		return nil, err
	}
	form := nouveau(typ)
	remplir(form, r.PostForm)
	return form, nil
}

// enregistrer crée un document, ou modifie celui désigné par "edition".
func (s *Serveur) enregistrer(w http.ResponseWriter, r *http.Request, typ string) {
	form, err := lireFormulaire(r, typ)
	if err != nil {
		erreurJSON(w, http.StatusBadRequest, "Envoi illisible : "+err.Error())
		return
	}
	if edition := r.URL.Query().Get("edition"); edition != "" {
		id, _ := strconv.ParseInt(edition, 10, 64)
		d, err := s.stock.Document(r.Context(), id)
		if err == nil && d.Type != typ {
			err = errAbsent
		}
		if err == nil {
			d, err = d.remplacer(form, time.Now())
		}
		if err == nil {
			err = s.stock.Modifier(r.Context(), d)
		}
		if err != nil {
			erreurJSON(w, codeErreur(err), messageErreur(err))
			return
		}
		ecrireJSON(w, http.StatusOK, map[string]string{"message": "✓ Modifié et synchronisé"})
		return
	}
	d, err := nouveauDoc(typ, form, time.Now())
	if err == nil {
		err = s.stock.Inserer(r.Context(), d)
	}
	if err != nil {
		erreurJSON(w, codeErreur(err), messageErreur(err))
		return
	}
	ecrireJSON(w, http.StatusCreated, map[string]string{"message": "✓ Sauvegardé et synchronisé"})
}

func (s *Serveur) analyse(w http.ResponseWriter, r *http.Request) {
	typ, texte := r.PostFormValue("type"), strings.TrimSpace(r.PostFormValue("texte"))
	switch {
	case nouveau(typ) == nil:
		erreurJSON(w, http.StatusBadRequest, "Formulaire inconnu")
	case texte == "":
		erreurJSON(w, http.StatusBadRequest, "Entrez une description…")
	case len(texte) > 8000:
		erreurJSON(w, http.StatusBadRequest, "Description trop longue")
	case os.Getenv("ANTHROPIC_API_KEY") == "":
		erreurJSON(w, http.StatusServiceUnavailable, "Remplissage par IA non configuré (ANTHROPIC_API_KEY manquante)")
	default:
		champs, err := analyser(r.Context(), typ, texte, time.Now().In(paris))
		if err != nil {
			log.Print("analyse : ", err)
			msg, _, _ := strings.Cut(err.Error(), " : ")
			erreurJSON(w, http.StatusBadGateway, msg)
			return
		}
		ecrireJSON(w, http.StatusOK, champs)
	}
}

// ─── Impression ─────────────────────────────────────────────────────────────

type Imprime struct {
	Doc
	D any
}

func (s *Serveur) rendreImpression(w http.ResponseWriter, docs []Doc) {
	var l []Imprime
	for _, d := range docs {
		l = append(l, Imprime{d, d.Formulaire()})
	}
	titre := "Export BONNA TP"
	if len(l) == 1 {
		titre = strings.TrimSpace(l[0].LibelleLong() + " " + l[0].Nom + " " + l[0].Date)
	}
	rendre(w, http.StatusOK, impression, "impression", map[string]any{"Titre": titre, "Docs": l, "Le": dateFR(time.Now())})
}

// apercu imprime le formulaire en cours de saisie, sans l'enregistrer.
func (s *Serveur) apercu(w http.ResponseWriter, r *http.Request, typ string) {
	form, err := lireFormulaire(r, typ)
	if err != nil {
		http.Error(w, "Envoi illisible", http.StatusBadRequest)
		return
	}
	d, err := nouveauDoc(typ, form, time.Now())
	if err != nil {
		s.erreur(w, err)
		return
	}
	s.rendreImpression(w, []Doc{d})
}

// imprimer imprime un ou plusieurs documents enregistrés (?id=…&id=…).
func (s *Serveur) imprimer(w http.ResponseWriter, r *http.Request) {
	ids := r.URL.Query()["id"]
	docs, err := s.stock.Documents(r.Context())
	if err == nil {
		docs = slices.DeleteFunc(docs, func(d Doc) bool { return !slices.Contains(ids, strconv.FormatInt(d.ID, 10)) })
		if len(docs) == 0 {
			err = errAbsent
		}
	}
	if err != nil {
		s.erreur(w, err)
		return
	}
	s.rendreImpression(w, docs)
}

// ─── Documents et dossiers chantier ─────────────────────────────────────────

func memeChantier(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

type Dossier struct {
	Nom  string
	Docs []Doc
}

func (d Dossier) Recents() []Doc { return d.Docs[:min(2, len(d.Docs))] }
func (d Dossier) Autres() int    { return max(0, len(d.Docs)-2) }

var messages = map[string]string{
	"supprime": "✓ Document supprimé", "deplace": "✓ Document déplacé",
	"cree": "✓ Dossier créé", "renomme": "✓ Dossier renommé", "dossier-supprime": "✓ Dossier supprimé",
	"existe": "⚠ Ce nom de dossier existe déjà", "vide": "⚠ Indiquez un nom de dossier",
}

func (s *Serveur) documents(w http.ResponseWriter, r *http.Request) {
	docs, err := s.stock.Documents(r.Context())
	if err != nil {
		s.erreur(w, err)
		return
	}
	chantiers, err := s.stock.Chantiers(r.Context())
	if err != nil {
		s.erreur(w, err)
		return
	}
	q := r.URL.Query()
	vue, ouvert, typ := q.Get("vue"), q.Get("dossier"), q.Get("type")
	var dossiers []Dossier
	for _, c := range chantiers {
		x := Dossier{Nom: c}
		for _, d := range docs {
			if memeChantier(d.Chantier, c) {
				x.Docs = append(x.Docs, d)
			}
		}
		dossiers = append(dossiers, x)
	}
	var liste []Doc
	for _, d := range docs {
		switch {
		case ouvert != "":
			if memeChantier(d.Chantier, ouvert) && (typ == "" || d.Type == typ) {
				liste = append(liste, d)
			}
		case vue == "liste":
			if typ == "" || d.Type == typ {
				liste = append(liste, d)
			}
		default: // documents sans dossier
			if !slices.ContainsFunc(chantiers, func(c string) bool { return memeChantier(c, d.Chantier) }) {
				liste = append(liste, d)
			}
		}
	}
	filtre := func(t string) string {
		p := url.Values{}
		if ouvert != "" {
			p.Set("dossier", ouvert)
		} else {
			p.Set("vue", "liste")
		}
		if t != "" {
			p.Set("type", t)
		}
		return "/documents?" + p.Encode()
	}
	q.Del("ok")
	s.page(w, http.StatusOK, "documents", Page{Auto: true, Message: messages[r.URL.Query().Get("ok")], C: map[string]any{
		"Liste": liste, "Dossiers": dossiers, "Vue": vue, "Ouvert": ouvert, "Type": typ,
		"Filtres": []Option{
			{filtre(""), "Tous"}, {filtre(typeSecurite), libellesCourts[typeSecurite]},
			{filtre(typeNotice), libellesCourts[typeNotice]}, {filtre(typeAccueil), libellesCourts[typeAccueil]},
		},
		"Actif": filtre(typ), "Retour": "/documents?" + q.Encode(),
	}})
}

// retour revient à la page des documents d'où vient l'action.
func retour(w http.ResponseWriter, r *http.Request, message string) {
	q := url.Values{}
	if u, err := url.Parse(r.PostFormValue("retour")); err == nil {
		q = u.Query()
	}
	q.Set("ok", message)
	http.Redirect(w, r, "/documents?"+q.Encode(), http.StatusSeeOther)
}

func (s *Serveur) deplacer(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PostFormValue("id"), 10, 64)
	chantier := r.PostFormValue("chantier")
	d, err := s.stock.Document(r.Context(), id)
	if err == nil && chantier != "" {
		d.Chantier = chantier
		err = s.stock.Modifier(r.Context(), d)
	}
	if err != nil {
		s.erreur(w, err)
		return
	}
	retour(w, r, "deplace")
}

func (s *Serveur) supprimer(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PostFormValue("id"), 10, 64)
	if err := s.stock.Supprimer(r.Context(), id); err != nil {
		s.erreur(w, err)
		return
	}
	retour(w, r, "supprime")
}

func (s *Serveur) creerChantier(w http.ResponseWriter, r *http.Request) {
	nom := strings.TrimSpace(r.PostFormValue("nom"))
	if nom == "" {
		retour(w, r, "vide")
		return
	}
	existants, err := s.stock.Chantiers(r.Context())
	if err == nil {
		if slices.ContainsFunc(existants, func(c string) bool { return memeChantier(c, nom) }) {
			retour(w, r, "existe")
			return
		}
		err = s.stock.AjouterChantier(r.Context(), nom)
	}
	if err != nil {
		s.erreur(w, err)
		return
	}
	retour(w, r, "cree")
}

// renommerChantier renomme le dossier puis reclasse ses documents.
func (s *Serveur) renommerChantier(w http.ResponseWriter, r *http.Request) {
	ancien, nom := r.PostFormValue("ancien"), strings.TrimSpace(r.PostFormValue("nom"))
	if nom == "" {
		retour(w, r, "vide")
		return
	}
	existants, err := s.stock.Chantiers(r.Context())
	if err != nil {
		s.erreur(w, err)
		return
	}
	if slices.ContainsFunc(existants, func(c string) bool { return c != ancien && memeChantier(c, nom) }) {
		retour(w, r, "existe")
		return
	}
	docs, err := s.stock.Documents(r.Context())
	if err == nil {
		err = s.stock.RenommerChantier(r.Context(), ancien, nom)
	}
	if err != nil {
		s.erreur(w, err)
		return
	}
	for _, d := range docs {
		if memeChantier(d.Chantier, ancien) {
			d.Chantier = nom
			if err := s.stock.Modifier(r.Context(), d); err != nil && !errors.Is(err, errAbsent) {
				log.Print("renommage : ", err)
				s.page(w, http.StatusBadGateway, "erreur", Page{Onglet: "documents",
					C: fmt.Sprintf("Le dossier s'appelle maintenant « %s », mais certains de ses documents n'ont pas pu suivre : ils apparaissent dans « Sans dossier ». Déplacez-les avec 📁.", nom)})
				return
			}
		}
	}
	retour(w, r, "renomme")
}

func (s *Serveur) supprimerChantier(w http.ResponseWriter, r *http.Request) {
	if err := s.stock.SupprimerChantier(r.Context(), r.PostFormValue("nom")); err != nil {
		s.erreur(w, err)
		return
	}
	retour(w, r, "dossier-supprime")
}

// ─── Pénibilité, carnets, matériel ──────────────────────────────────────────

func anneeCourante() string { return time.Now().In(paris).Format("2006") }

func (s *Serveur) penibilite(w http.ResponseWriter, r *http.Request) {
	docs, err := s.stock.Documents(r.Context())
	if err != nil {
		s.erreur(w, err)
		return
	}
	s.page(w, http.StatusOK, "penibilite", Page{Auto: true, C: penibilite(docs, r.FormValue("annee"), anneeCourante())})
}

func envoyerExcel(w http.ResponseWriter, nom string, feuilles []Feuille) {
	var b bytes.Buffer
	if err := ecrireXLSX(&b, feuilles...); err != nil {
		http.Error(w, "Erreur interne", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	// Nom sans accents pour les navigateurs qui ignorent filename*.
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename=%q; filename*=UTF-8''%s`, sansAccents(nom), url.PathEscape(nom)))
	w.Header().Set("Cache-Control", "no-store")
	b.WriteTo(w)
}

func (s *Serveur) penibiliteExcel(w http.ResponseWriter, r *http.Request) {
	docs, err := s.stock.Documents(r.Context())
	if err != nil {
		s.erreur(w, err)
		return
	}
	le := time.Now()
	p := penibilite(docs, annee(r.FormValue("annee")), anneeCourante())
	envoyerExcel(w, "Penibilite_BONNATP_"+p.Annee+"_"+le.In(paris).Format(time.DateOnly)+".xlsx", excelPenibilite(p, le))
}

func (s *Serveur) carnet(w http.ResponseWriter, r *http.Request) {
	docs, err := s.stock.Documents(r.Context())
	if err != nil {
		s.erreur(w, err)
		return
	}
	s.page(w, http.StatusOK, "carnet", Page{Auto: true, C: regrouper(plongees(docs))})
}

func (s *Serveur) plongeur(r *http.Request) (Plongeur, error) {
	docs, err := s.stock.Documents(r.Context())
	if err != nil {
		return Plongeur{}, err
	}
	for _, p := range regrouper(plongees(docs)) {
		if p.Nom == r.FormValue("nom") {
			return p, nil
		}
	}
	return Plongeur{}, errAbsent
}

func (s *Serveur) carnetImprimer(w http.ResponseWriter, r *http.Request) {
	p, err := s.plongeur(r)
	if err != nil {
		s.erreur(w, err)
		return
	}
	rendre(w, http.StatusOK, impressionCarnet, "impression_carnet", map[string]any{"P": p, "Le": dateFR(time.Now())})
}

func (s *Serveur) carnetExcel(w http.ResponseWriter, r *http.Request) {
	p, err := s.plongeur(r)
	if err != nil {
		s.erreur(w, err)
		return
	}
	le := time.Now()
	nom := strings.Map(func(c rune) rune {
		if strings.ContainsRune(` /\:*?"<>|`, c) {
			return '_'
		}
		return c
	}, p.Nom)
	envoyerExcel(w, "Carnet_"+nom+"_"+le.In(paris).Format(time.DateOnly)+".xlsx", excelCarnet(p, le))
}

func (s *Serveur) materiel(w http.ResponseWriter, r *http.Request) {
	docs, err := s.stock.Documents(r.Context())
	if err != nil {
		s.erreur(w, err)
		return
	}
	s.page(w, http.StatusOK, "materiel", Page{Auto: true, C: materiel(docs, r.FormValue("annee"), anneeCourante())})
}
