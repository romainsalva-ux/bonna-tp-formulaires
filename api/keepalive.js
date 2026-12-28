// Appelé chaque jour par Vercel (voir vercel.json) : une petite lecture évite
// que Supabase mette la base en pause faute d'activité.
export default async function handler(req, res) {
  const base = (process.env.SUPABASE_URL || "").trim().replace(/\/+$/, "").replace(/\/rest\/v1$/i, "");
  const key = (process.env.SUPABASE_ANON_KEY || "").trim();
  if (!base || !key) return res.status(500).json({ error: "Supabase non configuré" });
  try {
    const r = await fetch(base + "/rest/v1/chantiers?select=id&limit=1", {
      headers: { apikey: key, Authorization: "Bearer " + key },
    });
    return res.status(r.ok ? 200 : 502).json({ ok: r.ok, status: r.status });
  } catch (e) {
    return res.status(502).json({ ok: false, error: e.message });
  }
}
