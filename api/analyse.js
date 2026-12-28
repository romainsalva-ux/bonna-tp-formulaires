export default async function handler(req, res) {
  // Autoriser uniquement les requêtes POST
  if (req.method !== "POST") {
    return res.status(405).json({ error: "Méthode non autorisée" });
  }

  // Headers CORS
  res.setHeader("Access-Control-Allow-Origin", "*");
  res.setHeader("Access-Control-Allow-Methods", "POST, OPTIONS");
  res.setHeader("Access-Control-Allow-Headers", "Content-Type");

  if (req.method === "OPTIONS") {
    return res.status(200).end();
  }

  try {
    const { prompt } = req.body;

    if (!prompt) {
      return res.status(400).json({ error: "Prompt manquant" });
    }

    const response = await fetch("https://api.anthropic.com/v1/messages", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "x-api-key": process.env.ANTHROPIC_API_KEY,
        "anthropic-version": "2023-06-01",
        "anthropic-beta": "server-side-fallback-2026-07-01",
      },
      body: JSON.stringify({
        model: "claude-sonnet-5-6",
        max_tokens: 8000,
        output_config: { effort: "low" },
        // Si le modèle décline à tort, l'API réessaie seule avec un autre
        fallbacks: "default",
        messages: [{ role: "user", content: prompt }],
      }),
    });

    if (!response.ok) {
      const err = await response.json().catch(() => ({}));
      return res.status(response.status).json({
        error: err?.error?.message || "Erreur API Anthropic",
      });
    }

    const data = await response.json();
    if (data.stop_reason !== "end_turn") {
      return res.status(502).json({ error: "L'analyse n'a pas abouti, reformulez ou réessayez" });
    }
    // La réponse peut commencer par un bloc de réflexion : ne garder que le texte
    const text = (data.content || []).filter(b => b.type === "text").map(b => b.text).join("") || "{}";
    return res.status(200).json({ text });

  } catch (error) {
    return res.status(500).json({ error: error.message || "Erreur serveur" });
  }
}
