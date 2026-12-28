package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ─── Types souples ──────────────────────────────────────────────────────────
// Les fiches déjà enregistrées par l'appli web n'ont pas toujours le même type
// pour un même champ (nombre ou texte, valeur seule ou liste). Ces types
// acceptent toutes les variantes en lecture et écrivent toujours la même forme.

type Texte string

func (t *Texte) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*t = Texte(enTexte(v))
	return nil
}

func enTexte(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

type Liste []string

func (l *Liste) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*l = Liste{}
	elements, ok := v.([]any)
	if !ok {
		elements = []any{v}
	}
	for _, e := range elements {
		if s := enTexte(e); s != "" {
			*l = append(*l, s)
		}
	}
	return nil
}

func (l Liste) MarshalJSON() ([]byte, error) {
	if l == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]string(l))
}

func (l Liste) Contient(s string) bool    { return slices.Contains(l, s) }
func (l Liste) Joindre(sep string) string { return strings.Join(l, sep) }

// indexe lit un objet {"0":…,"1":…} ou un tableau […].
func indexe(b []byte) (map[string]any, error) {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	switch x := v.(type) {
	case map[string]any:
		return x, nil
	case []any:
		m := map[string]any{}
		for i, e := range x {
			m[strconv.Itoa(i)] = e
		}
		return m, nil
	}
	return nil, nil
}

// Choix : réponse texte par numéro de ligne ("oui"/"non", "bon"…).
type Choix map[string]string

func (c *Choix) UnmarshalJSON(b []byte) error {
	m, err := indexe(b)
	if *c == nil {
		*c = Choix{}
	}
	for k, v := range m {
		(*c)[k] = enTexte(v)
	}
	return err
}
func (c Choix) A(i int) string { return c[strconv.Itoa(i)] }

// Coches : case cochée par numéro de ligne.
type Coches map[string]bool

func (c *Coches) UnmarshalJSON(b []byte) error {
	m, err := indexe(b)
	if *c == nil {
		*c = Coches{}
	}
	for k, v := range m {
		(*c)[k] = v == true || v == "true" || v == "oui"
	}
	return err
}
func (c Coches) A(i int) bool { return c[strconv.Itoa(i)] }

func choixVides(n int) Choix {
	c := Choix{}
	for i := range n {
		c[strconv.Itoa(i)] = ""
	}
	return c
}
func cochesVides(n int) Coches {
	c := Coches{}
	for i := range n {
		c[strconv.Itoa(i)] = false
	}
	return c
}

// ─── Formulaires ────────────────────────────────────────────────────────────
// Les clés JSON sont celles de l'appli web : les deux versions relisent les
// mêmes enregistrements. Elles servent aussi de noms de champs HTML.

type Operateur struct {
	Equipe     Texte `json:"equipe"`
	Intervalle Texte `json:"intervalle"`
	HeureImm   Texte `json:"heureImm"`
	Prof       Texte `json:"prof"`
	TpsFond    Texte `json:"tpsFond"`
	P12        Texte `json:"p12"`
	P9         Texte `json:"p9"`
	P6         Texte `json:"p6"`
	P3         Texte `json:"p3"`
	Sortie     Texte `json:"sortie"`
	Duree      Texte `json:"duree"`
	AirDebut   Texte `json:"airDebut"`
	AirFin     Texte `json:"airFin"`
	AuxDebut   Texte `json:"auxDebut"`
	AuxFin     Texte `json:"auxFin"`
	Btl        Texte `json:"btl"`
	Aide       Texte `json:"aide"`
	Secours    Texte `json:"secours"`
	Surv       Texte `json:"surv"`
	Coh        Texte `json:"coh"`
}

type Securite struct {
	Date         Texte       `json:"date"`
	Site         Texte       `json:"site"`
	Semaine      Texte       `json:"semaine"`
	PlongeeNum   Texte       `json:"plongeeNum"`
	Methode      Texte       `json:"methode"`
	Classe       Texte       `json:"classe"`
	Melange      Texte       `json:"melange"`
	Support      Texte       `json:"support"`
	EtatMer      Texte       `json:"etatMer"`
	Altitude     Texte       `json:"altitude"`
	Vent         Texte       `json:"vent"`
	Houle        Texte       `json:"houle"`
	Courant      Texte       `json:"courant"`
	Visibilite   Texte       `json:"visibilite"`
	Temps        Texte       `json:"temps"`
	TempEau      Texte       `json:"tempEau"`
	Observations Texte       `json:"observations"`
	Casques      Liste       `json:"casques"`
	TableauGaz   Texte       `json:"tableauGaz"`
	Operateurs   []Operateur `json:"operateurs"`
}

type Notice struct {
	Chantier       Texte `json:"chantier"`
	DateArrivee    Texte `json:"dateArrivee"`
	DateDepart     Texte `json:"dateDepart"`
	Nom            Texte `json:"nom"`
	Prenom         Texte `json:"prenom"`
	Poste          Texte `json:"poste"`
	TypeSalarie    Texte `json:"typeSalarie"`
	Ctrl1          Texte `json:"ctrl1"`
	Ctrl2          Texte `json:"ctrl2"`
	Ctrl3          Texte `json:"ctrl3"`
	Formation      Choix `json:"formation"`
	Risques        Choix `json:"risques"`
	Definition     Choix `json:"definition"`
	Profondeur     Texte `json:"profondeur"`
	SupportType    Liste `json:"supportType"`
	PlongeeType    Liste `json:"plongeeType"`
	GazFond        Liste `json:"gazFond"`
	GazPalier      Liste `json:"gazPalier"`
	RespNom        Texte `json:"respNom"`
	SalNom         Texte `json:"salNom"`
	DateSign       Texte `json:"dateSign"`
	Commentaires   Texte `json:"commentaires"`
	SigResponsable Texte `json:"sigResponsable"`
	SigSalarie     Texte `json:"sigSalarie"`
}

type Accueil struct {
	Chantier          Texte  `json:"chantier"`
	Date              Texte  `json:"date"`
	Nom               Texte  `json:"nom"`
	Prenom            Texte  `json:"prenom"`
	TypeSalarie       Texte  `json:"typeSalarie"`
	Risques           Coches `json:"risques"`
	RisquesTexte      Texte  `json:"risquesTexte"`
	Engagements       Coches `json:"engagements"`
	Evaluation        Choix  `json:"evaluation"`
	Continuer         Texte  `json:"continuer"`
	ChefNom           Texte  `json:"chefNom"`
	SalNom            Texte  `json:"salNom"`
	DateSign          Texte  `json:"dateSign"`
	DateEval          Texte  `json:"dateEval"`
	ChefNomEval       Texte  `json:"chefNomEval"`
	SalNomEval        Texte  `json:"salNomEval"`
	SigChefAccueil    Texte  `json:"sigChefAccueil"`
	SigSalarieAccueil Texte  `json:"sigSalarieAccueil"`
	SigChefEval       Texte  `json:"sigChefEval"`
	SigSalarieEval    Texte  `json:"sigSalarieEval"`
}

const (
	typeSecurite = "securite"
	typeNotice   = "notice"
	typeAccueil  = "accueil"

	lignesMin = 5  // OP1 à OP5 toujours présents
	lignesMax = 20 // au-delà, seules les fiches déjà plus longues gardent leurs lignes
)

var typesFormulaire = []string{typeSecurite, typeNotice, typeAccueil}

// nouveau renvoie un formulaire vierge (pointeur), ou nil si le type est inconnu.
func nouveau(typ string) any {
	switch typ {
	case typeSecurite:
		return &Securite{Casques: Liste{}, Operateurs: make([]Operateur, lignesMin)}
	case typeNotice:
		return &Notice{
			Formation:   choixVides(len(noticeFormation)),
			Risques:     choixVides(len(noticeRisques)),
			Definition:  choixVides(len(noticeDefinition)),
			SupportType: Liste{}, PlongeeType: Liste{}, GazFond: Liste{}, GazPalier: Liste{},
		}
	case typeAccueil:
		return &Accueil{
			Risques:     cochesVides(len(accueilRisques)),
			Engagements: cochesVides(len(accueilEngagements)),
			Evaluation:  choixVides(len(accueilEvaluation)),
		}
	}
	return nil
}

// remplir copie les valeurs envoyées par le navigateur dans un formulaire
// vierge. Les noms de champs HTML sont les clés JSON ; les lignes numérotées
// s'écrivent "formation.3" et "operateurs.0.prof".
func remplir(form any, v url.Values) {
	remplirStruct(reflect.ValueOf(form).Elem(), v, "")
	if s, ok := form.(*Securite); ok {
		n := 0
		for i := range s.Operateurs {
			if s.Operateurs[i] != (Operateur{}) {
				n = i + 1
			}
		}
		s.Operateurs = s.Operateurs[:max(n, lignesMin)]
	}
}

func remplirStruct(s reflect.Value, v url.Values, prefixe string) {
	for i := range s.NumField() {
		nom := prefixe + s.Type().Field(i).Tag.Get("json")
		switch champ := s.Field(i).Addr().Interface().(type) {
		case *Texte:
			*champ = Texte(strings.TrimSpace(v.Get(nom)))
		case *Liste:
			*champ = Liste{}
			for _, x := range v[nom] {
				if x != "" && !champ.Contient(x) {
					*champ = append(*champ, x)
				}
			}
		case *Choix:
			for k := range *champ {
				(*champ)[k] = v.Get(nom + "." + k)
			}
		case *Coches:
			for k := range *champ {
				(*champ)[k] = v.Get(nom+"."+k) != ""
			}
		case *[]Operateur:
			n := lignesMax
			for v.Has(fmt.Sprintf("%s.%d.equipe", nom, n)) && n < 200 {
				n++
			}
			*champ = make([]Operateur, n)
			for j := range *champ {
				remplirStruct(reflect.ValueOf(&(*champ)[j]).Elem(), v, fmt.Sprintf("%s.%d.", nom, j))
			}
		default:
			panic("type de champ non géré : " + nom)
		}
	}
}

// ─── Documents enregistrés ──────────────────────────────────────────────────

type Doc struct {
	ID       int64
	Type     string
	Chantier string
	Date     string
	Nom      string
	SavedAt  time.Time
	Data     json.RawMessage
	// Brut : payload tel que lu en base, pour ne pas perdre les champs que
	// cette version ne connaît pas encore.
	Brut map[string]json.RawMessage
}

var libellesLongs = map[string]string{
	typeSecurite: "Fiche Sécurité", typeNotice: "Notice Poste Hyperbare", typeAccueil: "Accueil QSE Renforcé",
}
var libellesCourts = map[string]string{
	typeSecurite: "Fiche Sécurité", typeNotice: "Notice Poste", typeAccueil: "Accueil QSE",
}
var icones = map[string]string{typeSecurite: "🤿", typeNotice: "📋", typeAccueil: "🛡️"}

func (d Doc) Libelle() string     { return libellesCourts[d.Type] }
func (d Doc) LibelleLong() string { return libellesLongs[d.Type] }
func (d Doc) Icone() string       { return icones[d.Type] }
func (d Doc) Horodatage() string  { return d.SavedAt.UTC().Format("2006-01-02T15:04:05.000Z") }
func (d Doc) ChantierConnu() bool { return d.Chantier != "" && d.Chantier != "—" }

// Formulaire décode les données du document dans son type.
func (d Doc) Formulaire() any {
	f := nouveau(d.Type)
	if f == nil || len(d.Data) == 0 {
		return f
	}
	if err := json.Unmarshal(d.Data, f); err != nil {
		log.Printf("document %d : données partiellement illisibles : %v", d.ID, err)
	}
	return f
}

// Securite renvoie la fiche, ou nil si le document est d'un autre type.
func (d Doc) Securite() *Securite {
	s, _ := d.Formulaire().(*Securite)
	return s
}

// nouveauDoc prépare un document à partir d'un formulaire rempli.
func nouveauDoc(typ string, form any, maintenant time.Time) (Doc, error) {
	data, err := json.Marshal(form)
	if err != nil {
		return Doc{}, err
	}
	d := Doc{ID: maintenant.UnixMilli(), Type: typ, SavedAt: maintenant, Data: data}
	var nom, prenom Texte
	switch f := form.(type) {
	case *Securite:
		d.Chantier, d.Date = string(f.Site), string(f.Date)
	case *Notice:
		d.Chantier, d.Date, nom, prenom = string(f.Chantier), string(f.DateArrivee), f.Nom, f.Prenom
	case *Accueil:
		d.Chantier, d.Date, nom, prenom = string(f.Chantier), string(f.Date), f.Nom, f.Prenom
	}
	if d.Chantier == "" {
		d.Chantier = "—"
	}
	if d.Date == "" {
		d.Date = maintenant.In(paris).Format(time.DateOnly)
	}
	if nom != "" {
		d.Nom = strings.TrimSpace(string(nom) + " " + string(prenom))
	}
	return d, nil
}

// remplacer renvoie le document existant mis à jour avec un nouveau contenu.
func (ancien Doc) remplacer(form any, maintenant time.Time) (Doc, error) {
	d, err := nouveauDoc(ancien.Type, form, maintenant)
	if err != nil {
		return d, err
	}
	d.ID, d.Brut = ancien.ID, ancien.Brut
	// Un document rangé à la main dans un autre dossier y reste tant que son
	// site/chantier n'est pas modifié dans le formulaire.
	if avant, err := nouveauDoc(ancien.Type, ancien.Formulaire(), maintenant); err == nil && avant.Chantier == d.Chantier {
		d.Chantier = ancien.Chantier
	}
	d.Data, err = fusionner(ancien.Data, d.Data)
	return d, err
}

// fusionner superpose les clés de b à celles de a.
func fusionner(a, b json.RawMessage) (json.RawMessage, error) {
	m := map[string]json.RawMessage{}
	if len(a) > 0 {
		if json.Unmarshal(a, &m) != nil || m == nil {
			m = map[string]json.RawMessage{}
		}
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return json.Marshal(m)
}

// enregistrement est la ligne de la table "documents".
type enregistrement struct {
	ID       json.Number     `json:"id"`
	Type     string          `json:"type"`
	Chantier string          `json:"chantier"`
	Date     string          `json:"date"`
	Nom      string          `json:"nom"`
	SavedAt  string          `json:"saved_at"`
	Payload  json.RawMessage `json:"payload"`
}

func (d Doc) ligne() (enregistrement, error) {
	p := map[string]any{}
	for k, v := range d.Brut {
		p[k] = v
	}
	p["id"], p["type"], p["label"] = d.ID, d.Type, d.LibelleLong()
	p["chantier"], p["date"], p["nom"] = d.Chantier, d.Date, d.Nom
	p["savedAt"], p["data"] = d.Horodatage(), d.Data
	payload, err := json.Marshal(p)
	return enregistrement{
		ID: json.Number(strconv.FormatInt(d.ID, 10)), Type: d.Type, Chantier: d.Chantier,
		Date: d.Date, Nom: d.Nom, SavedAt: d.Horodatage(), Payload: payload,
	}, err
}

func (l enregistrement) doc() (Doc, error) {
	id, err := l.ID.Int64()
	if err != nil {
		return Doc{}, fmt.Errorf("identifiant invalide %q", l.ID)
	}
	d := Doc{ID: id, Type: l.Type, Chantier: l.Chantier, Date: l.Date, Nom: l.Nom}
	if len(l.Payload) > 0 {
		if err := json.Unmarshal(l.Payload, &d.Brut); err != nil {
			return d, fmt.Errorf("document %d : payload illisible : %w", id, err)
		}
	}
	d.Data = d.Brut["data"]
	// Les colonnes font foi ; le payload ne sert que si elles sont vides.
	for cle, dest := range map[string]*string{"type": &d.Type, "chantier": &d.Chantier, "date": &d.Date, "nom": &d.Nom} {
		if *dest == "" {
			var t Texte
			json.Unmarshal(d.Brut[cle], &t)
			*dest = string(t)
		}
	}
	if nouveau(d.Type) == nil {
		return d, fmt.Errorf("document %d : type inconnu %q", id, d.Type)
	}
	if d.SavedAt, err = time.Parse(time.RFC3339, l.SavedAt); err != nil {
		d.SavedAt = time.UnixMilli(id)
	}
	return d, nil
}
