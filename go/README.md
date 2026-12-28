# BONNA TP — version test en Go

Réécriture en Go de l'application « Formulaires Terrain » en mode test. Un seul
exécutable sert les pages, fait les calculs (pénibilité, carnets, matériel),
prépare les impressions PDF et les fichiers Excel, et parle à la base.
L'application en ligne (`../public`, `../api`) n'est pas modifiée.

## Lancer

Il faut Go 1.26 ou plus récent.

```sh
cd go
go run .        # puis ouvrir http://localhost:8080
go test .       # tests
go build        # produit l'exécutable « bonnatp »
```

## Réglages (variables d'environnement)

| Variable | Rôle |
|---|---|
| `SUPABASE_URL`, `SUPABASE_ANON_KEY` | Base de données. Sans elles, tout est gardé dans un fichier local. |
| `BONNA_FICHIER` | Fichier local, par défaut `donnees/bonnatp_test.json` |
| `BONNA_DONNEES=reelles` | Utilise les tables `documents` et `chantiers`. Sans ce réglage : `documents_test` et `chantiers_test`. |
| `ANTHROPIC_API_KEY` | Active le remplissage assisté par IA |
| `PORT` | 8080 par défaut |

L'application n'a pas de mot de passe : toute personne qui atteint son adresse
peut lire et modifier les fiches. À protéger avant toute mise en ligne.

## Fichiers

- `modele.go`, `listes.go` : formulaires, documents et textes fixes
- `calculs.go`, `excel.go` : regroupement des plongeurs, C2P, matériel, exports
- `stockage.go` : Supabase et fichier local
- `ia.go` : remplissage assisté
- `serveur.go`, `main.go`, `templates/`, `static/` : pages et routes
