package main

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

// Écriture minimale de classeurs .xlsx (Office Open XML), sans dépendance.

type Feuille struct {
	Nom      string
	Lignes   [][]any // string, int ou float64 ; "" laisse la case vide
	Largeurs []int
	Fusions  []string // ex. "A1:L1"
}

func xmlTexte(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func colonne(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

// nomFeuille respecte les limites d'Excel : 31 caractères, sans []:*?/\.
func nomFeuille(s string) string {
	r := []rune(strings.Map(func(c rune) rune {
		if strings.ContainsRune(`[]:*?/\'`, c) {
			return ' '
		}
		return c
	}, s))
	return strings.TrimSpace(string(r[:min(len(r), 31)]))
}

func ecrireXLSX(w io.Writer, feuilles ...Feuille) error {
	const entete = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	const ns = "http://schemas.openxmlformats.org/"
	z := zip.NewWriter(w)
	var types, liens, onglets strings.Builder
	parties := map[string]string{}
	for i, f := range feuilles {
		n := i + 1
		fmt.Fprintf(&types, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, n)
		fmt.Fprintf(&liens, `<Relationship Id="rId%d" Type="%sofficeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, n, ns, n)
		fmt.Fprintf(&onglets, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, xmlTexte(nomFeuille(f.Nom)), n, n)
		parties[fmt.Sprintf("xl/worksheets/sheet%d.xml", n)] = f.xml(ns)
	}
	parties["[Content_Types].xml"] = `<Types xmlns="` + ns + `package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` + types.String() + `</Types>`
	parties["_rels/.rels"] = `<Relationships xmlns="` + ns + `package/2006/relationships"><Relationship Id="rId1" Type="` + ns + `officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`
	parties["xl/_rels/workbook.xml.rels"] = `<Relationships xmlns="` + ns + `package/2006/relationships">` + liens.String() + `</Relationships>`
	parties["xl/workbook.xml"] = `<workbook xmlns="` + ns + `spreadsheetml/2006/main" xmlns:r="` + ns + `officeDocument/2006/relationships"><sheets>` + onglets.String() + `</sheets></workbook>`

	var noms []string
	for n := range parties {
		noms = append(noms, n)
	}
	slices.Sort(noms) // "[Content_Types].xml" se retrouve en tête, comme attendu
	for _, n := range noms {
		p, err := z.Create(n)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(p, entete+parties[n]); err != nil {
			return err
		}
	}
	return z.Close()
}

func (f Feuille) xml(ns string) string {
	var b strings.Builder
	b.WriteString(`<worksheet xmlns="` + ns + `spreadsheetml/2006/main">`)
	if len(f.Largeurs) > 0 {
		b.WriteString("<cols>")
		for i, l := range f.Largeurs {
			fmt.Fprintf(&b, `<col min="%d" max="%d" width="%d" customWidth="1"/>`, i+1, i+1, l)
		}
		b.WriteString("</cols>")
	}
	b.WriteString("<sheetData>")
	for i, ligne := range f.Lignes {
		fmt.Fprintf(&b, `<row r="%d">`, i+1)
		for j, v := range ligne {
			ref := fmt.Sprint(colonne(j), i+1)
			switch x := v.(type) {
			case string:
				if x != "" {
					fmt.Fprintf(&b, `<c r="%s" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, xmlTexte(x))
				}
			case int:
				fmt.Fprintf(&b, `<c r="%s"><v>%d</v></c>`, ref, x)
			case float64:
				fmt.Fprintf(&b, `<c r="%s"><v>%s</v></c>`, ref, num(x))
			}
		}
		b.WriteString("</row>")
	}
	b.WriteString("</sheetData>")
	if len(f.Fusions) > 0 {
		fmt.Fprintf(&b, `<mergeCells count="%d">`, len(f.Fusions))
		for _, x := range f.Fusions {
			fmt.Fprintf(&b, `<mergeCell ref="%s"/>`, x)
		}
		b.WriteString("</mergeCells>")
	}
	b.WriteString("</worksheet>")
	return b.String()
}

// nombreOuVide met un vrai nombre dans la case, ou la laisse vide.
func nombreOuVide(t Texte) any {
	if f, ok := nombre(t); ok {
		return f
	}
	return ""
}

func excelPenibilite(p Penibilite, le time.Time) []Feuille {
	registre := [][]any{
		{"BONNA TP — PÉNIBILITÉ " + p.Annee}, {"Exporté le : " + dateFR(le)}, {},
		{"N°", "Nom", "Date", "Site", "Prof (m)", "Tps fond (min)", "Durée (min)", "Méthode"},
	}
	for i, x := range p.Plongees {
		registre = append(registre, []any{i + 1, x.Nom, x.Date, x.Site, x.Prof, nombreOuVide(x.TpsFond), nombreOuVide(x.Duree), x.Methode})
	}
	registre = append(registre, []any{}, []any{"TOTAL :", len(p.Plongees)})

	statuts := map[string]string{"alerte": "SEUIL ATTEINT", "proche": "Proche", "ok": "OK"}
	synthese := [][]any{{"SYNTHÈSE"}, {}, {"Nom", "Nb ≥12m", "Prof.moy(m)", "Tps fond(min)", "Seuil", "Statut"}}
	for _, x := range p.Plongeurs {
		synthese = append(synthese, []any{x.Nom, x.Nb(), arrondi1(x.ProfMoy()), x.FondTotal(), seuilC2P, statuts[x.Etat()]})
	}
	return []Feuille{
		{Nom: "Registre ≥12m", Lignes: registre, Largeurs: []int{9, 25, 12, 25, 10, 14, 12, 14}},
		{Nom: "Synthèse", Lignes: synthese, Largeurs: []int{25, 10, 12, 14, 8, 16}},
	}
}

func excelCarnet(p Plongeur, le time.Time) []Feuille {
	registre := [][]any{
		{"BONNA TP — CARNET DE PLONGÉE"}, {"Plongeur : " + p.Nom}, {"Exporté le : " + dateFR(le)}, {},
		{"STATISTIQUES"},
		{"Nombre de plongées", p.Nb()},
		{"Profondeur maximale (m)", p.ProfMax()},
		{"Profondeur moyenne (m)", arrondi1(p.ProfMoy())},
		{"Temps total (min)", p.DureeTotale()}, {},
		{"N°", "Date", "Site / Chantier", "Profondeur (m)", "Tps fond (min)", "Durée totale (min)", "Palier 12m (min)", "Palier 9m (min)", "Palier 6m (min)", "Palier 3m (min)", "Gaz respiré", "Méthode"},
	}
	var mois []Plongeur
	for i, x := range p.Chronologique() {
		registre = append(registre, []any{i + 1, x.Date, x.Site, x.Prof, nombreOuVide(x.TpsFond), nombreOuVide(x.Duree),
			nombreOuVide(x.P12), nombreOuVide(x.P9), nombreOuVide(x.P6), nombreOuVide(x.P3), x.Gaz, x.Methode})
		m := x.Date[:min(len(x.Date), 7)]
		if len(mois) == 0 || mois[len(mois)-1].Nom != m {
			mois = append(mois, Plongeur{Nom: m})
		}
		dernier := &mois[len(mois)-1]
		dernier.Plongees = append(dernier.Plongees, x)
	}
	registre = append(registre, []any{}, []any{"TOTAL", "", "", "", "", p.DureeTotale()})

	synthese := [][]any{{"SYNTHÈSE MENSUELLE — " + p.Nom}, {}, {"Mois", "Nb plongées", "Prof. moy (m)", "Tps fond total (min)", "Durée totale (min)"}}
	for _, m := range mois {
		synthese = append(synthese, []any{m.Nom, m.Nb(), arrondi1(m.ProfMoy()), m.FondTotal(), m.DureeTotale()})
	}
	synthese = append(synthese, []any{}, []any{"TOTAL", p.Nb(), arrondi1(p.ProfMoy()), p.FondTotal(), p.DureeTotale()})
	return []Feuille{
		{Nom: "Carnet " + p.Nom, Lignes: registre, Largeurs: []int{4, 12, 25, 14, 14, 16, 14, 13, 13, 13, 14, 12}, Fusions: []string{"A1:L1", "A2:L2", "A3:L3"}},
		{Nom: "Synthèse mensuelle", Lignes: synthese, Largeurs: []int{12, 14, 14, 20, 16}},
	}
}
