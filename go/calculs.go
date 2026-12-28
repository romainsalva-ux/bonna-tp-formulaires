package main

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const (
	profondeurC2P = 12 // m, seuil du décret n°2015-1888
	seuilC2P      = 60 // plongées par année civile
	alerteC2P     = 48
)

var debutNombre = regexp.MustCompile(`^\s*[+-]?(\d+([.,]\d*)?|[.,]\d+)`)

// nombre lit le nombre en tête de texte : "15", "15 m", "15,5".
func nombre(t Texte) (float64, bool) {
	m := debutNombre.FindString(string(t))
	if m == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.Replace(strings.TrimSpace(m), ",", ".", 1), 64)
	return f, err == nil
}

func nombreOuZero(t Texte) float64 {
	f, _ := nombre(t)
	return f
}

func arrondi1(f float64) float64 { return math.Round(f*10) / 10 }
func num(f float64) string       { return strconv.FormatFloat(f, 'f', -1, 64) }
func num1(f float64) string      { return strconv.FormatFloat(arrondi1(f), 'f', 1, 64) }

func semaineISO(date string) string {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return ""
	}
	_, s := d.ISOWeek()
	return strconv.Itoa(s)
}

func sansAccents(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, norm.NFD.String(s))
}

// mots découpe un nom en mots normalisés (sans accents, en majuscules).
func mots(nom string) []string {
	return strings.Fields(strings.ToUpper(sansAccents(strings.NewReplacer(",", " ", ";", " ").Replace(nom))))
}

// numerosOP donne le numéro OP de chaque ligne : une même personne saisie sur
// plusieurs lignes (2e plongée) garde le même numéro.
func numerosOP(ops []Operateur) []int {
	vus := map[string]int{}
	n := 0
	res := make([]int, len(ops))
	for i, op := range ops {
		m := strings.Fields(strings.ToLower(sansAccents(string(op.Equipe))))
		slices.Sort(m)
		cle := strings.Join(m, " ")
		if cle != "" && vus[cle] > 0 {
			res[i] = vus[cle]
			continue
		}
		n++
		res[i] = n
		if cle != "" {
			vus[cle] = n
		}
	}
	return res
}

// ─── Plongées et regroupement par plongeur ──────────────────────────────────

type Plongee struct {
	Nom, Date, Site string
	Prof            float64
	TpsFond, Duree  Texte
	P12, P9, P6, P3 Texte
	Gaz, Methode    string
}

func (p Plongee) Paliers() string {
	var l []string
	for _, x := range []struct {
		nom string
		v   Texte
	}{{"12m", p.P12}, {"9m", p.P9}, {"6m", p.P6}, {"3m", p.P3}} {
		if x.v != "" {
			l = append(l, x.nom+":"+string(x.v))
		}
	}
	return cmp.Or(strings.Join(l, " · "), "—")
}

// plongees extrait des fiches de sécurité toutes les plongées avec un nom et
// une profondeur.
func plongees(docs []Doc) []Plongee {
	var res []Plongee
	for _, d := range docs {
		s := d.Securite()
		if s == nil {
			continue
		}
		for _, op := range s.Operateurs {
			prof, ok := nombre(op.Prof)
			nom := strings.TrimSpace(string(op.Equipe))
			if nom == "" || !ok || prof <= 0 {
				continue
			}
			res = append(res, Plongee{
				Nom: nom, Prof: prof,
				Date: cmp.Or(string(s.Date), d.Date, "—"), Site: cmp.Or(string(s.Site), d.Chantier, "—"),
				TpsFond: op.TpsFond, Duree: op.Duree,
				P12: op.P12, P9: op.P9, P6: op.P6, P3: op.P3,
				Gaz: string(s.Melange), Methode: string(s.Methode),
			})
		}
	}
	return res
}

type Plongeur struct {
	Nom      string
	Plongees []Plongee // de la plus récente à la plus ancienne
}

func (p Plongeur) Nb() int { return len(p.Plongees) }
func (p Plongeur) ProfMax() float64 {
	m := 0.0
	for _, x := range p.Plongees {
		m = max(m, x.Prof)
	}
	return m
}
func (p Plongeur) ProfMoy() float64 { return profMoyenne(p.Plongees) }
func (p Plongeur) DureeTotale() float64 {
	t := 0.0
	for _, x := range p.Plongees {
		t += nombreOuZero(x.Duree)
	}
	return t
}
func (p Plongeur) FondTotal() float64 {
	t := 0.0
	for _, x := range p.Plongees {
		t += nombreOuZero(x.TpsFond)
	}
	return t
}
func (p Plongeur) Pourcent() int { return min(p.Nb()*100/seuilC2P, 100) }

// Etat : "alerte" au seuil C2P, "proche" juste en dessous, "ok" sinon.
func (p Plongeur) Etat() string {
	switch {
	case p.Nb() >= seuilC2P:
		return "alerte"
	case p.Nb() >= alerteC2P:
		return "proche"
	}
	return "ok"
}

// Chronologique renvoie les plongées de la plus ancienne à la plus récente.
func (p Plongeur) Chronologique() []Plongee {
	l := slices.Clone(p.Plongees)
	slices.SortStableFunc(l, func(a, b Plongee) int { return cmp.Compare(a.Date, b.Date) })
	return l
}

func profMoyenne(l []Plongee) float64 {
	if len(l) == 0 {
		return 0
	}
	t := 0.0
	for _, p := range l {
		t += p.Prof
	}
	return t / float64(len(l))
}

func nomAffiche(nom string) string {
	l := strings.Fields(strings.NewReplacer(",", " ", ";", " ").Replace(nom))
	for i, m := range l {
		r := []rune(strings.ToLower(m))
		r[0] = unicode.ToUpper(r[0])
		l[i] = string(r)
	}
	return strings.Join(l, " ")
}

// regrouper rassemble les plongées par personne, sans tenir compte des
// accents, de la casse ni de l'ordre des mots ("Julien MARAIS" = "MARAIS
// Julien"). Un nom seul ("Garbani") est rattaché à la personne complète
// ("Garbani Paul") s'il n'y en a qu'une possible.
func regrouper(l []Plongee) []Plongeur {
	type groupe struct {
		mots     []string
		nom      string
		plongees []Plongee
	}
	accent := func(s string) bool { return strings.ContainsFunc(s, func(r rune) bool { return r > 127 }) }
	parCle := map[string]*groupe{}
	var groupes []*groupe
	for _, p := range l {
		m := mots(p.Nom)
		if len(m) == 0 {
			continue
		}
		tri := slices.Sorted(slices.Values(m))
		cle := strings.Join(tri, "|")
		nom := nomAffiche(p.Nom)
		g := parCle[cle]
		if g == nil {
			g = &groupe{mots: tri, nom: nom}
			parCle[cle] = g
			groupes = append(groupes, g)
		}
		ln, lg := len([]rune(nom)), len([]rune(g.nom))
		if ln > lg || ln == lg && accent(nom) && !accent(g.nom) {
			g.nom = nom
		}
		g.plongees = append(g.plongees, p)
	}
	parNom := map[string]*Plongeur{}
	var noms []string
	for _, g := range groupes {
		cible := g
		if len(g.mots) == 1 {
			var possibles []*groupe
			for _, x := range groupes {
				if len(x.mots) > 1 && slices.Contains(x.mots, g.mots[0]) {
					possibles = append(possibles, x)
				}
			}
			if len(possibles) == 1 {
				cible = possibles[0]
			}
		}
		if parNom[cible.nom] == nil {
			parNom[cible.nom] = &Plongeur{Nom: cible.nom}
			noms = append(noms, cible.nom)
		}
		parNom[cible.nom].Plongees = append(parNom[cible.nom].Plongees, g.plongees...)
	}
	slices.Sort(noms)
	var res []Plongeur
	for _, n := range noms {
		p := parNom[n]
		slices.SortStableFunc(p.Plongees, func(a, b Plongee) int { return cmp.Compare(b.Date, a.Date) })
		res = append(res, *p)
	}
	return res
}

// ─── Années, pénibilité et matériel ─────────────────────────────────────────

func annee(date string) string {
	if len(date) < 4 {
		return ""
	}
	if _, err := strconv.ParseUint(date[:4], 10, 32); err != nil {
		return ""
	}
	return date[:4]
}

// annees liste les années présentes, l'année en cours comprise, de la plus
// récente à la plus ancienne.
func annees(dates []string, courante string) []string {
	l := []string{courante}
	for _, d := range dates {
		if a := annee(d); a != "" {
			l = append(l, a)
		}
	}
	slices.Sort(l)
	l = slices.Compact(l)
	slices.Reverse(l)
	return l
}

type Penibilite struct {
	Annee, Courante string
	Annees          []string
	Plongees        []Plongee
	Plongeurs       []Plongeur // du plus exposé au moins exposé
	ProfMoy         float64
	NbSeuil         int
}

// penibilite décompte les plongées à 12 m et plus par année civile.
func penibilite(docs []Doc, choisie, courante string) Penibilite {
	p := Penibilite{Annee: cmp.Or(choisie, courante), Courante: courante}
	var dates []string
	for _, x := range plongees(docs) {
		if x.Prof < profondeurC2P {
			continue
		}
		dates = append(dates, x.Date)
		if annee(x.Date) == p.Annee {
			p.Plongees = append(p.Plongees, x)
		}
	}
	p.Annees = annees(dates, courante)
	p.ProfMoy = profMoyenne(p.Plongees)
	p.Plongeurs = regrouper(p.Plongees)
	slices.SortStableFunc(p.Plongeurs, func(a, b Plongeur) int { return cmp.Compare(b.Nb(), a.Nb()) })
	for _, x := range p.Plongeurs {
		if x.Nb() >= seuilC2P {
			p.NbSeuil++
		}
	}
	return p
}

type Usage struct {
	Nom     string
	Nb      int
	Dernier string
}

func (u Usage) DernierFR() string {
	if u.Dernier == "" {
		return "—"
	}
	l := strings.Split(u.Dernier, "-")
	slices.Reverse(l)
	return strings.Join(l, "/")
}

type Materiel struct {
	Annee                string
	Annees               []string
	Casques, TableauxGaz []Usage
}

// materiel compte les fiches où chaque casque / tableau gaz a servi.
func materiel(docs []Doc, choisie, courante string) Materiel {
	casques, gaz := map[string]*Usage{}, map[string]*Usage{}
	var dates []string
	noter := func(m map[string]*Usage, nom, date string) {
		if nom == "" {
			return
		}
		if m[nom] == nil {
			m[nom] = &Usage{Nom: nom}
		}
		m[nom].Nb++
		m[nom].Dernier = max(m[nom].Dernier, date)
	}
	for _, d := range docs {
		s := d.Securite()
		if s == nil {
			continue
		}
		date := cmp.Or(string(s.Date), d.Date)
		dates = append(dates, date)
		if choisie != "" && annee(date) != choisie {
			continue
		}
		for _, c := range slices.Compact(slices.Sorted(slices.Values(s.Casques))) {
			noter(casques, c, date)
		}
		noter(gaz, string(s.TableauGaz), date)
	}
	lignes := func(ref []Option, m map[string]*Usage) []Usage {
		for _, o := range ref {
			if m[o.Valeur] == nil {
				m[o.Valeur] = &Usage{Nom: o.Valeur}
			}
		}
		var l []Usage
		for _, u := range m {
			l = append(l, *u)
		}
		slices.SortFunc(l, func(a, b Usage) int {
			return cmp.Or(cmp.Compare(b.Nb, a.Nb), cmp.Compare(a.Nom, b.Nom))
		})
		return l
	}
	return Materiel{
		Annee: choisie, Annees: annees(dates, courante),
		Casques: lignes(optCasques, casques), TableauxGaz: lignes(optTableauxGaz, gaz),
	}
}
