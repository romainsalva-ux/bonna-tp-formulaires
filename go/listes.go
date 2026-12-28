package main

import "slices"

// Contenu fixe des formulaires (035_QSE_FO, 043_QSE_FO et fiche de sécurité).

type Option struct{ Valeur, Libelle string }

func options(valeurs ...string) []Option {
	var o []Option
	for _, v := range valeurs {
		o = append(o, Option{v, v})
	}
	return o
}

// avec ajoute à la liste les valeurs déjà enregistrées qui n'y figurent plus,
// pour ne pas les perdre à la modification d'une ancienne fiche.
func avec(o []Option, valeurs ...string) []Option {
	o = slices.Clone(o)
	for _, v := range valeurs {
		if v != "" && !slices.ContainsFunc(o, func(x Option) bool { return x.Valeur == v }) {
			o = append(o, Option{v, v})
		}
	}
	return o
}

var (
	optMethode = []Option{{"narguilé", "Narguilé"}, {"scaphandre", "Scaphandre autonome"}, {"recycleur", "Recycleur"}}
	optClasse  = []Option{{"A", "Classe A"}, {"B", "Classe B"}}
	optEtatMer = options("Calme", "Ridée", "Belle", "Peu agitée", "Agitée", "Forte", "Très forte", "Grosse", "Très grosse", "Énorme")
	optTemps   = options("Beau", "Mauvais", "Bas", "Couvert", "Sans nuages", "Froid", "Gris", "Humide", "Maussade", "Chaud", "Venteux", "Lourd", "Orageux", "Variable", "Incertain")
	optVent    = options("0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12")

	optSalarieNotice  = options("CDI", "CDD/Intérimaire", "Retour arrêt > 3 mois")
	optSalarieAccueil = options("Salarié en CDD", "Salarié Intérimaire", "Salarié Nouvel embauché (< 1 an)", "Retour après arrêt de travail > 3 mois")
	optSupport        = options("Quai", "Navire")
	optPlongee        = options("Narguilé", "Bouteille", "Inspection", "Dérogation")
	optGazFond        = options("Air", "Mélange")
	optGazPalier      = options("Air", "Mélange", "O2")
	optOuiNon         = options("Oui", "Non")
	optEvaluation     = []Option{{"mauvais", "Mauvais"}, {"moyen", "Moyen"}, {"bon", "Bon"}, {"tres_bon", "Très bon"}}

	// Copie de la liste "Matériel de plongée" de QualifManager.
	optCasques = options(
		"Kirby Morgan KMB 18 — 14165B",
		"Kirby Morgan KMB 18 — 14260B",
		"Kirby Morgan Super lite 27 — 5B134",
		"Kirby Morgan KMB 28 — 10389",
		"Kirby Morgan KMB 28 — 21501",
		"Kirby Morgan KMB 28 — 20050",
		"Kirby Morgan KMB 37 — K22251",
		"Facial Guardian FFM DE ZEEMAN — 23070492",
		"Facial Guardian FFM DE ZEEMAN — 23030243",
	)
	optTableauxGaz = options(
		"Tableau Gaz Marea — DQ-DCS-2-02",
		"Tableau Gaz Kirby Morgan KMACS-5NS — G125.11",
		"Aeroflex Twin",
	)
)

var noticeControles = []string{
	"1. Aptitude médicale et restrictions",
	"2. Habilitations nécessaires au chantier",
	"3. Sauveteur Secouriste du Travail",
}

var noticeFormation = []string{
	"Horaires de travail (max 10h/j, 48h/sem)", "Lieux de vie",
	"Conduite à tenir en cas d'accident", "Accès et issues de secours",
	"Circulations sur chantier (piétons, engins)",
	"Dispositifs et mesures de protections collectives",
	"Droit de retrait en cas de danger grave et imminent",
	"Poste de travail, responsables de chantier & équipe",
	"Type de support de plongée", "Moyens d'accès à l'eau", "Type de plongée",
	"Profondeur maximum", "Type de gaz Fond", "Type de gaz Palier",
	"Sensibilisation aux situations de plongée dégradée",
}

var noticeRisques = []string{
	"Analyse de Risques spécifique (DU, MSH, PPSPS, Fiches FAS…)",
	"Risques liés à l'environnement",
	"Risques liés aux autres entreprises (co-activité, sites industriels)",
	"Risques exportés par nos travaux",
	"Retour d'Expérience des précédents Accidents du Travail",
	"EPC — Protections collectives à mettre en place et/ou à maintenir",
	"EPI — Protections individuelles spécifiques",
}

var noticeDefinition = []string{
	"Le salarié exécute sa tâche conformément aux directives transmises",
	"Le salarié respecte les consignes des Analyses de risque présentées",
	"Le salarié signale à ses supérieurs l'apparition d'un écart ou situation dangereuse",
	"Le salarié remonte à ses supérieurs toute opportunité d'amélioration QSE",
}

var accueilRisques = []string{
	"Remise du livret d'accueil « 020_QSE_IN » de l'OPPBTP",
	"Présentation : Politique QSE, Organigramme, Règlement Intérieur, Document Unique",
	"Identifier les RISQUES et MESURES DE PREVENTION",
	"Travaux INTERDITS pour intérimaires et CDD = Amiante",
	"Travaux avec Facteurs de Pénibilité = Travaux de nuit / Travaux subaquatiques",
	"Ne pas utiliser de matériel/outil externe à BONNA TP non contrôlé",
	"Signaler à son Responsable l'apparition d'un écart ou situation dangereuse",
}

var accueilEngagements = []string{
	"Repérer les dangers, pour moi & pour les autres",
	"Analyser la situation avant d'intervenir", "Respect des consignes",
	"Alerter en cas de situation dangereuse",
	"Demande d'explications quand incompréhension", "Soin du matériel",
	"Utilisation de moyens de manutention pour réduire ses efforts",
	"Respect des consignes pour les produits dangereux",
	"Utilisation et maintien des protections collectives",
	"Port des vêtements de travail et EPI", "Respect des consignes d'hygiène",
	"Respect des installations d'hygiène mises à disposition",
}

var accueilEvaluation = []string{
	"Analyser la situation, repérer les dangers", "Respect des consignes",
	"Alerter en cas de situation dangereuse",
	"Demande d'explications quand incompréhension", "Soin du matériel",
	"Respect des consignes pour les produits dangereux",
	"Utilisation et maintien des protections collectives",
	"Port des vêtements de travail et EPI",
	"Respect des consignes d'hygiène et installations",
}
