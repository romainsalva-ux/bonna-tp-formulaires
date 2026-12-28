package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var errAbsent = errors.New("document introuvable")

// Stockage enregistre les documents et les dossiers chantier.
// Documents est trié du plus récent au plus ancien, Chantiers par nom.
type Stockage interface {
	Documents(ctx context.Context) ([]Doc, error)
	Document(ctx context.Context, id int64) (Doc, error)
	Inserer(ctx context.Context, d Doc) error
	Modifier(ctx context.Context, d Doc) error
	Supprimer(ctx context.Context, id int64) error
	Chantiers(ctx context.Context) ([]string, error)
	AjouterChantier(ctx context.Context, nom string) error
	RenommerChantier(ctx context.Context, ancien, nouveau string) error
	SupprimerChantier(ctx context.Context, nom string) error
}

func enDocs(lignes []enregistrement) []Doc {
	var docs []Doc
	for _, l := range lignes {
		d, err := l.doc()
		if err != nil {
			log.Print("ignoré : ", err)
			continue
		}
		docs = append(docs, d)
	}
	return docs
}

// ─── Supabase (API REST PostgREST) ──────────────────────────────────────────

type supabase struct {
	base, cle            string
	documents, chantiers string // noms des tables
	client               *http.Client
}

func nouveauSupabase(adresse, cle, suffixe string) *supabase {
	adresse = strings.TrimRight(strings.TrimSpace(adresse), "/")
	return &supabase{
		base:      strings.TrimRight(strings.TrimSuffix(adresse, "/rest/v1"), "/") + "/rest/v1/",
		cle:       strings.TrimSpace(cle),
		documents: "documents" + suffixe, chantiers: "chantiers" + suffixe,
		client: &http.Client{Timeout: 20 * time.Second},
	}
}

func (s *supabase) appel(ctx context.Context, methode, table string, q url.Values, corps, res any) error {
	var r io.Reader
	if corps != nil {
		b, err := json.Marshal(corps)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, methode, s.base+table+"?"+q.Encode(), r)
	if err != nil {
		return err
	}
	req.Header.Set("apikey", s.cle)
	req.Header.Set("Authorization", "Bearer "+s.cle)
	req.Header.Set("Content-Type", "application/json")
	if methode != http.MethodGet {
		if res != nil {
			req.Header.Set("Prefer", "return=representation")
		} else {
			req.Header.Set("Prefer", "return=minimal")
		}
	}
	rep, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("base de données injoignable : %w", err)
	}
	defer rep.Body.Close()
	if rep.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(rep.Body, 500))
		return fmt.Errorf("base de données : %s %s → %s %s", methode, table, rep.Status, bytes.TrimSpace(b))
	}
	if res == nil {
		return nil
	}
	return json.NewDecoder(rep.Body).Decode(res)
}

// exiger échoue si l'opération n'a touché aucune ligne (absente, ou protégée
// par une règle Supabase, qui ne renvoie pas d'erreur dans ce cas).
func (s *supabase) exiger(ctx context.Context, methode, table string, q url.Values, corps any) error {
	var touchees []json.RawMessage
	q.Set("select", "id")
	if err := s.appel(ctx, methode, table, q, corps, &touchees); err != nil {
		return err
	}
	if len(touchees) == 0 {
		return errAbsent
	}
	return nil
}

func egal(col, val string) url.Values { return url.Values{col: {"eq." + val}} }
func egalID(id int64) url.Values      { return egal("id", strconv.FormatInt(id, 10)) }

func (s *supabase) Documents(ctx context.Context) ([]Doc, error) {
	const page = 500
	var toutes []enregistrement
	for debut := 0; ; debut += page {
		var lignes []enregistrement
		q := url.Values{"select": {"*"}, "order": {"saved_at.desc,id.desc"}, "limit": {strconv.Itoa(page)}, "offset": {strconv.Itoa(debut)}}
		if err := s.appel(ctx, "GET", s.documents, q, nil, &lignes); err != nil {
			return nil, err
		}
		toutes = append(toutes, lignes...)
		if len(lignes) < page {
			return enDocs(toutes), nil
		}
	}
}

func (s *supabase) Document(ctx context.Context, id int64) (Doc, error) {
	var lignes []enregistrement
	if err := s.appel(ctx, "GET", s.documents, egalID(id), nil, &lignes); err != nil {
		return Doc{}, err
	}
	if len(lignes) == 0 {
		return Doc{}, errAbsent
	}
	return lignes[0].doc()
}

func (s *supabase) Inserer(ctx context.Context, d Doc) error {
	l, err := d.ligne()
	if err != nil {
		return err
	}
	return s.appel(ctx, "POST", s.documents, nil, l, nil)
}

func (s *supabase) Modifier(ctx context.Context, d Doc) error {
	l, err := d.ligne()
	if err != nil {
		return err
	}
	return s.exiger(ctx, "PATCH", s.documents, egalID(d.ID), l)
}

func (s *supabase) Supprimer(ctx context.Context, id int64) error {
	return s.exiger(ctx, "DELETE", s.documents, egalID(id), nil)
}

type ligneChantier struct {
	Nom string `json:"nom"`
}

func (s *supabase) Chantiers(ctx context.Context) ([]string, error) {
	var lignes []ligneChantier
	if err := s.appel(ctx, "GET", s.chantiers, url.Values{"select": {"nom"}, "order": {"nom.asc"}}, nil, &lignes); err != nil {
		return nil, err
	}
	var noms []string
	for _, l := range lignes {
		if n := strings.TrimSpace(l.Nom); n != "" && n != "—" {
			noms = append(noms, l.Nom)
		}
	}
	return noms, nil
}

func (s *supabase) AjouterChantier(ctx context.Context, nom string) error {
	return s.appel(ctx, "POST", s.chantiers, nil, ligneChantier{nom}, nil)
}
func (s *supabase) RenommerChantier(ctx context.Context, ancien, nouveau string) error {
	return s.exiger(ctx, "PATCH", s.chantiers, egal("nom", ancien), ligneChantier{nouveau})
}
func (s *supabase) SupprimerChantier(ctx context.Context, nom string) error {
	return s.exiger(ctx, "DELETE", s.chantiers, egal("nom", nom), nil)
}

// ─── Fichier local ──────────────────────────────────────────────────────────

// fichier garde tout dans un seul fichier JSON : pour essayer l'application
// sans base de données.
type fichier struct {
	chemin string
	mu     sync.Mutex
	c      struct {
		Documents []enregistrement `json:"documents"`
		Chantiers []string         `json:"chantiers"`
	}
}

func ouvrirFichier(chemin string) (*fichier, error) {
	f := &fichier{chemin: chemin}
	b, err := os.ReadFile(chemin)
	if errors.Is(err, os.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &f.c); err != nil {
		return nil, fmt.Errorf("%s : %w", chemin, err)
	}
	return f, nil
}

// changer applique une modification puis réécrit le fichier d'un bloc.
func (f *fichier) changer(modif func() error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	avant := f.c
	avant.Documents, avant.Chantiers = slices.Clone(f.c.Documents), slices.Clone(f.c.Chantiers)
	err := modif()
	if err == nil {
		err = f.ecrire()
	}
	if err != nil {
		f.c = avant
	}
	return err
}

func (f *fichier) ecrire() error {
	b, err := json.Marshal(f.c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.chemin), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(f.chemin+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(f.chemin+".tmp", f.chemin)
}

func (f *fichier) position(id int64) int {
	return slices.IndexFunc(f.c.Documents, func(l enregistrement) bool { return l.ID.String() == strconv.FormatInt(id, 10) })
}

func (f *fichier) Documents(context.Context) ([]Doc, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	docs := enDocs(f.c.Documents)
	slices.SortStableFunc(docs, func(a, b Doc) int {
		return cmp.Or(b.SavedAt.Compare(a.SavedAt), cmp.Compare(b.ID, a.ID))
	})
	return docs, nil
}

func (f *fichier) Document(_ context.Context, id int64) (Doc, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	i := f.position(id)
	if i < 0 {
		return Doc{}, errAbsent
	}
	return f.c.Documents[i].doc()
}

func (f *fichier) Inserer(_ context.Context, d Doc) error {
	l, err := d.ligne()
	if err != nil {
		return err
	}
	return f.changer(func() error {
		if f.position(d.ID) >= 0 {
			return fmt.Errorf("document %d déjà enregistré", d.ID)
		}
		f.c.Documents = append(f.c.Documents, l)
		return nil
	})
}

func (f *fichier) Modifier(_ context.Context, d Doc) error {
	l, err := d.ligne()
	if err != nil {
		return err
	}
	return f.changer(func() error {
		i := f.position(d.ID)
		if i < 0 {
			return errAbsent
		}
		f.c.Documents[i] = l
		return nil
	})
}

func (f *fichier) Supprimer(_ context.Context, id int64) error {
	return f.changer(func() error {
		i := f.position(id)
		if i < 0 {
			return errAbsent
		}
		f.c.Documents = slices.Delete(f.c.Documents, i, i+1)
		return nil
	})
}

func (f *fichier) Chantiers(context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Sorted(slices.Values(f.c.Chantiers)), nil
}

func (f *fichier) AjouterChantier(_ context.Context, nom string) error {
	return f.changer(func() error { f.c.Chantiers = append(f.c.Chantiers, nom); return nil })
}

func (f *fichier) RenommerChantier(_ context.Context, ancien, nouveau string) error {
	return f.changer(func() error {
		i := slices.Index(f.c.Chantiers, ancien)
		if i < 0 {
			return errAbsent
		}
		f.c.Chantiers[i] = nouveau
		return nil
	})
}

func (f *fichier) SupprimerChantier(_ context.Context, nom string) error {
	return f.changer(func() error {
		i := slices.Index(f.c.Chantiers, nom)
		if i < 0 {
			return errAbsent
		}
		f.c.Chantiers = slices.Delete(f.c.Chantiers, i, i+1)
		return nil
	})
}
