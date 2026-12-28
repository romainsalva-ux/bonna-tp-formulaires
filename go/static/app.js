// Interactions que le HTML seul ne fait pas : saisie gardée d'un onglet à
// l'autre, lignes d'opérateurs, signatures, envoi sans quitter la page.
// Les calculs et l'enregistrement sont côté serveur, en Go.
"use strict";
const $ = (sel, dans = document) => dans.querySelector(sel);
const $$ = (sel, dans = document) => [...dans.querySelectorAll(sel)];

// ─── Messages ───────────────────────────────────────────────────────────────
const toast = $("#toast");
let minuterie;
function dire(message, duree = 3000) {
  toast.textContent = message;
  toast.hidden = !message;
  clearTimeout(minuterie);
  if (message) minuterie = setTimeout(() => { toast.hidden = true; }, duree);
}

// ─── Brouillons ─────────────────────────────────────────────────────────────
// La saisie en cours est gardée dans l'onglet du navigateur, un brouillon par
// formulaire : { edition: "id ou vide", champs: [[nom, valeur], …] }.
const cle = type => "bonna_go_brouillon_" + type;
function lireBrouillon(type) {
  try { return JSON.parse(sessionStorage.getItem(cle(type))); } catch { return null; }
}
function garder(type, brouillon) {
  try {
    if (brouillon) sessionStorage.setItem(cle(type), JSON.stringify(brouillon));
    else sessionStorage.removeItem(cle(type));
  } catch { /* stockage indisponible : la page reste utilisable */ }
}
// Un onglet dont le brouillon modifie une fiche doit rouvrir cette fiche.
function lierOnglets() {
  for (const a of $$("nav a")) {
    const b = lireBrouillon(a.dataset.page);
    a.href = "/" + a.dataset.page + (b && b.edition ? "?edition=" + b.edition : "");
  }
}

// ─── Formulaires ────────────────────────────────────────────────────────────
const form = $("form[data-type]");
if (form) {
  const type = form.dataset.type;
  const params = new URLSearchParams(location.search);
  let edition = form.dataset.edition;

  const memoriser = () => { garder(type, { edition, champs: [...new FormData(form)] }); lierOnglets(); };

  // appliquer({nom: [valeurs]}) remplit les champs cités et laisse les autres.
  const appliquer = champs => {
    for (const [nom, valeurs] of Object.entries(champs)) {
      for (const el of form.elements) {
        if (el.name !== nom) continue;
        if (el.type === "radio" || el.type === "checkbox") el.checked = valeurs.includes(el.value);
        else if (el.tagName === "SELECT") {
          const v = valeurs[0];
          if (v && el.dataset.role !== undefined && ![...el.options].some(o => o.value === v)) el.add(new Option(v, v));
          if ([...el.options].some(o => o.value === v)) el.value = v;
        } else el.value = valeurs[0];
      }
    }
    if (champs.date && !champs.semaine) majSemaine(); // un brouillon contient toujours sa semaine
    actualiser();
  };

  const restaurer = brouillon => {
    const champs = {};
    for (const el of form.elements) if (el.name) champs[el.name] = [];
    for (const [nom, v] of brouillon.champs) (champs[nom] ||= []).push(v);
    for (const [nom, v] of Object.entries(champs)) if (!v.length) champs[nom] = [""];
    appliquer(champs);
  };

  // ── Lignes d'opérateurs ──
  const sansAccents = t => t.normalize("NFD").replace(/[\u0300-\u036f]/g, "");
  const majOperateurs = () => {
    const zone = $("#operateurs");
    if (!zone) return;
    const lignes = {};
    for (const tr of $$("tr[data-ligne]", zone)) (lignes[tr.dataset.ligne] ||= []).push(tr);
    const toutes = Object.values(lignes);
    // OP1 à OP5 toujours visibles, puis une ligne de plus après le dernier nom.
    let visibles = 5;
    const noms = toutes.map((trs, i) => {
      const nom = $("[name$='.equipe']", trs[0]).value.trim();
      if (nom) visibles = Math.max(visibles, i + 2);
      else if (trs.some(tr => $$("input, select", tr).some(x => x.value.trim()))) visibles = Math.max(visibles, i + 1);
      return nom;
    });
    // Une même personne sur plusieurs lignes garde le même numéro OP.
    const vus = {};
    let n = 0, max = 5;
    toutes.forEach((trs, i) => {
      const k = sansAccents(noms[i]).toLowerCase().split(/\s+/).filter(Boolean).sort().join(" ");
      const num = k && vus[k] ? vus[k] : ++n;
      if (k) vus[k] = num;
      if (i < visibles) max = Math.max(max, num);
      for (const tr of trs) { tr.hidden = i >= visibles; $("[data-op]", tr).textContent = "OP" + num; }
    });
    for (const sel of $$("select[data-role]", zone)) {
      const v = sel.value;
      const choix = Array.from({ length: max }, (_, i) => "OP" + (i + 1));
      if (v && !choix.includes(v)) choix.push(v);
      if (sel.options.length === choix.length + 1 && sel.options[choix.length].value === choix.at(-1)) continue;
      sel.replaceChildren(new Option("—", ""), ...choix.map(c => new Option(c, c)));
      sel.value = v;
    }
  };

  // ── Casques ──
  const majCasques = () => {
    const zone = $("#casques");
    if (!zone) return;
    for (const c of $$("[name=casques]", zone)) {
      c.parentElement.hidden = !c.checked;
      const option = $$("option", zone).find(o => o.value === c.value);
      if (option) option.hidden = option.disabled = c.checked;
    }
    $("[data-ajout]", zone).value = "";
  };

  const majSignatures = () => {
    for (const z of $$("[data-signature]")) {
      const v = $("input", z).value, img = $("img", z);
      if (v) img.src = v; else img.removeAttribute("src");
      img.hidden = !v;
      $(".zone-signature span", z).hidden = !!v;
      $("[data-effacer]", z).hidden = !v;
    }
  };

  const majRappel = () => {
    const p = $("#rappel-observations");
    if (!p) return;
    p.hidden = !form.elements.risquesTexte.value;
    $("span", p).textContent = form.elements.risquesTexte.value;
  };

  // Numéro de semaine ISO 8601 de la date saisie.
  const majSemaine = () => {
    const { date, semaine } = form.elements;
    if (!semaine || !date.value) return;
    const j = new Date(date.value + "T00:00:00Z");
    j.setUTCDate(j.getUTCDate() + 4 - (j.getUTCDay() || 7));
    semaine.value = Math.ceil(((j - Date.UTC(j.getUTCFullYear(), 0, 1)) / 864e5 + 1) / 7);
  };

  const actualiser = () => { majOperateurs(); majCasques(); majSignatures(); majRappel(); };

  form.addEventListener("input", e => {
    if (e.target.name === "date") majSemaine();
    if (e.target.dataset.ajout !== undefined && e.target.value) {
      $$("[name=casques]").find(c => c.value === e.target.value).checked = true;
    }
    if (e.target.closest("#operateurs")) majOperateurs();
    if (e.target.closest("#casques")) majCasques();
    majRappel();
    if (!e.target.closest("[data-ia]")) memoriser();
  });

  // ── Enregistrer ──
  let bouton = null;
  const annonce = (message, adresse) => {
    try { sessionStorage.setItem("bonna_go_message", message); } catch { }
    location.href = adresse;
  };
  form.addEventListener("submit", async e => {
    const action = e.submitter && e.submitter.value;
    if (action === "pdf") return; // aperçu imprimable dans un nouvel onglet
    e.preventDefault();
    if (bouton || !action) return;
    bouton = e.submitter;
    bouton.disabled = true;
    const modifier = action === "modifier";
    try {
      const rep = await fetch("/api/" + type + (modifier ? "?edition=" + edition : ""), { method: "POST", body: new URLSearchParams(new FormData(form)) });
      const r = await rep.json().catch(() => ({}));
      if (!rep.ok) throw new Error(r.erreur || "Erreur " + rep.status);
      if (modifier) {
        edition = "";
        memoriser();
        annonce(r.message, "/" + type);
        return;
      }
      dire(r.message);
    } catch (err) {
      dire("⚠ " + (err instanceof TypeError ? "Pas de connexion : rien n'est enregistré, votre saisie est conservée ici." : err.message), 7000);
    } finally {
      bouton.disabled = false;
      bouton = null;
    }
  });
  for (const b of $$("[data-vider]")) b.addEventListener("click", () => { garder(type, null); location.href = "/" + type; });

  // Entrée dans un champ passe à la suite sans enregistrer par mégarde.
  form.addEventListener("keydown", e => {
    if (e.key !== "Enter" || e.target.tagName !== "INPUT") return;
    e.preventDefault();
    if (e.target.id === "ia-texte") $("[data-ia] button").click();
  });

  // ── Remplissage assisté ──
  const ia = $("[data-ia]");
  $("button", ia).addEventListener("click", async e => {
    const btn = e.currentTarget, texte = $("input", ia), etat = $("p", ia);
    const statut = (m, c = "") => { etat.textContent = m; etat.className = c; };
    if (!texte.value.trim()) return statut("Entrez une description…", "erreur");
    btn.disabled = true;
    statut("⬡ Analyse en cours…");
    try {
      const rep = await fetch("/api/analyse", { method: "POST", body: new URLSearchParams({ type, texte: texte.value }) });
      const r = await rep.json().catch(() => ({}));
      if (!rep.ok) throw new Error(r.erreur || "Erreur " + rep.status);
      if (!Object.keys(r).length) throw new Error("Aucune information reconnue dans ce texte");
      appliquer(r);
      memoriser();
      texte.value = "";
      statut("✓ Formulaire rempli — vérifiez les champs", "ok");
    } catch (err) {
      statut("⚠ " + (err instanceof TypeError ? "Erreur de connexion" : err.message), "erreur");
    }
    btn.disabled = false;
  });

  // ── Signatures ──
  const modale = $("#signature");
  if (modale) {
    const toile = $("canvas", modale), ctx = toile.getContext("2d");
    let champ, trace = false, vide = true;
    const blanc = () => { ctx.fillStyle = "#fff"; ctx.fillRect(0, 0, toile.width, toile.height); vide = true; };
    const point = e => { const r = toile.getBoundingClientRect(); return [(e.clientX - r.left) * toile.width / r.width, (e.clientY - r.top) * toile.height / r.height]; };
    for (const z of $$("[data-signature]")) {
      $("[data-signer]", z).addEventListener("click", () => {
        champ = $("input", z);
        $("b", modale).textContent = z.dataset.signature;
        modale.showModal();
        // La toile prend les proportions de l'écran : le tracé n'est pas déformé.
        toile.width = 900;
        toile.height = Math.round(900 * toile.clientHeight / toile.clientWidth);
        blanc();
        if (champ.value) {
          const img = new Image();
          img.onload = () => {
            const k = Math.min(toile.width / img.width, toile.height / img.height);
            ctx.drawImage(img, (toile.width - img.width * k) / 2, (toile.height - img.height * k) / 2, img.width * k, img.height * k);
            vide = false;
          };
          img.src = champ.value;
        }
      });
      $("[data-effacer]", z).addEventListener("click", () => { $("input", z).value = ""; majSignatures(); memoriser(); });
    }
    toile.addEventListener("pointerdown", e => {
      toile.setPointerCapture(e.pointerId);
      trace = true; vide = false;
      ctx.strokeStyle = "#1a3a6e"; ctx.lineWidth = 900 / toile.clientWidth * 2.5; ctx.lineCap = ctx.lineJoin = "round";
      ctx.beginPath(); ctx.moveTo(...point(e)); ctx.lineTo(...point(e)); ctx.stroke();
    });
    toile.addEventListener("pointermove", e => { if (trace) { ctx.lineTo(...point(e)); ctx.stroke(); } });
    for (const fin of ["pointerup", "pointercancel"]) toile.addEventListener(fin, () => { trace = false; });
    $("[data-blanc]", modale).addEventListener("click", blanc);
    $("[data-annuler]", modale).addEventListener("click", () => modale.close());
    $("[data-confirmer]", modale).addEventListener("click", () => {
      champ.value = vide ? "" : toile.toDataURL("image/png");
      modale.close(); majSignatures(); memoriser();
    });
  }

  // ── Ouverture de la page ──
  const brouillon = lireBrouillon(type);
  if (params.has("charger")) { // ✏️ depuis les documents : la fiche remplace la saisie
    history.replaceState(null, "", "/" + type + "?edition=" + edition);
    actualiser();
    memoriser();
    dire("Formulaire chargé — modifiez puis touchez Modifier");
  } else if (brouillon && brouillon.edition && brouillon.edition !== edition && !params.has("nouveau")) {
    location.replace("/" + type + "?edition=" + brouillon.edition);
  } else {
    // Un brouillon de nouvelle fiche ne doit pas recouvrir une fiche ouverte en modification.
    const reprendre = brouillon && (brouillon.edition === edition || params.has("nouveau"));
    if (reprendre) restaurer(brouillon); else actualiser();
    if (params.has("nouveau")) {
      history.replaceState(null, "", "/" + type);
      dire("⚠ Cette fiche a été supprimée : votre saisie sera enregistrée comme une nouvelle fiche.", 7000);
    }
    if (reprendre) memoriser();
  }
}
lierOnglets();

// ─── Documents, pénibilité, carnets, matériel ───────────────────────────────
function majSelection() {
  const f = $("#selection");
  if (!f) return;
  const cases = $$("[name=id]", f), n = cases.filter(c => c.checked).length;
  const tout = $("[data-tout]", f), btn = $("button.accent", f);
  tout.checked = n === cases.length;
  tout.indeterminate = n > 0 && n < cases.length;
  $(".barre-selection span", f).textContent = n ? `${n} sélectionné${n > 1 ? "s" : ""}` : "Tout sélectionner";
  btn.hidden = !n;
  btn.textContent = `📄 Exporter ${n} doc${n > 1 ? "s" : ""} en PDF`;
}
document.addEventListener("change", e => {
  if (e.target.matches("[data-envoi]")) e.target.form.submit();
  if (e.target.matches("[data-tout]")) $$("#selection [name=id]").forEach(c => { c.checked = e.target.checked; });
  if (e.target.closest("#selection")) majSelection();
});
document.addEventListener("click", e => {
  const b = e.target.closest("[data-ouvre]");
  if (b) {
    const d = document.getElementById(b.dataset.ouvre);
    for (const [k, v] of Object.entries(b.dataset)) {
      const champ = $(`input[name="${k}"]`, d);
      if (champ) champ.value = v;
    }
    const titre = $("[data-titre]", d);
    if (titre) titre.textContent = b.dataset.titre;
    for (const c of $$(".choix-dossier button", d)) c.classList.toggle("actuel", c.value === b.dataset.chantier);
    d.showModal();
  }
  if (e.target.closest("[data-ferme]")) e.target.closest("dialog").close();
});

// Ces pages se mettent à jour quand un autre appareil enregistre, sauf si une
// sélection, un dialogue ou une saisie est en cours.
const main = $("main[data-auto]");
if (main) {
  let dernier = null;
  setInterval(async () => {
    const occupe = () => document.hidden || $("dialog[open]") || $("#selection [name=id]:checked") || $("#nouveau-dossier[open]") || document.activeElement.matches("select, input");
    if (occupe()) return;
    try {
      const rep = await fetch(location.href);
      if (!rep.ok) return;
      const neuf = $("main", new DOMParser().parseFromString(await rep.text(), "text/html"));
      if (!neuf || neuf.innerHTML === (dernier ?? main.innerHTML) || occupe()) return;
      const ouverts = $$("details[open]", main).map(d => d.id);
      dernier = neuf.innerHTML;
      main.innerHTML = dernier;
      for (const id of ouverts) { const d = document.getElementById(id); if (d) d.open = true; }
      majSelection();
    } catch { /* hors ligne : on réessaiera */ }
  }, 10000);
}

// Message laissé par la page précédente ou par le serveur (?ok=…).
let message = toast.textContent;
try { message = sessionStorage.getItem("bonna_go_message") || message; sessionStorage.removeItem("bonna_go_message"); } catch { }
if (message) dire(message);
if (new URLSearchParams(location.search).has("ok")) {
  const u = new URL(location.href);
  u.searchParams.delete("ok");
  history.replaceState(null, "", u);
}
