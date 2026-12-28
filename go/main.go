// BONNA TP — Formulaires Terrain, version test en Go.
//
// Réglages par variables d'environnement : voir README.md.
package main

import (
	"cmp"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	adresse, cle := os.Getenv("SUPABASE_URL"), os.Getenv("SUPABASE_ANON_KEY")
	reel := os.Getenv("BONNA_DONNEES") == "reelles"
	suffixe := "_test"
	if reel {
		suffixe = ""
	}

	var stock Stockage
	switch {
	case adresse != "" && cle != "":
		sb := nouveauSupabase(adresse, cle, suffixe)
		log.Printf("données : Supabase, tables %s et %s", sb.documents, sb.chantiers)
		stock = sb
	case adresse != "" || cle != "" || reel:
		log.Fatal("SUPABASE_URL et SUPABASE_ANON_KEY doivent être définies toutes les deux")
	default:
		chemin := cmp.Or(os.Getenv("BONNA_FICHIER"), "donnees/bonnatp_test.json")
		f, err := ouvrirFichier(chemin)
		if err != nil {
			log.Fatal(err)
		}
		log.Print("données : fichier local ", chemin)
		stock = f
	}

	port := cmp.Or(os.Getenv("PORT"), "8080")
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           (&Serveur{stock: stock, test: !reel}).routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Print("BONNA TP prêt : http://localhost:", port)
	log.Fatal(srv.ListenAndServe())
}
