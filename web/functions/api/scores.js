// Cloudflare Pages Function for the global leaderboard, backed by D1 (SQLite).
// Same-origin as the game, so no CORS needed.
//
//   GET  /api/scores?limit=8        -> [{ "initials": "ABC", "score": 1234, "level": 6 }, ...]
//   POST /api/scores  { initials, score, level }
//
// The D1 database is bound as `env.DB` (see wrangler.toml / Pages settings).

export async function onRequestGet({ request, env }) {
  const url = new URL(request.url);
  let limit = parseInt(url.searchParams.get("limit") || "8", 10);
  if (!Number.isFinite(limit) || limit < 1) limit = 8;
  if (limit > 50) limit = 50;

  const { results } = await env.DB
    .prepare(
      "SELECT initials, score, level FROM scores ORDER BY score DESC, created_at ASC LIMIT ?"
    )
    .bind(limit)
    .all();

  return Response.json(results ?? []);
}

export async function onRequestPost({ request, env }) {
  let body;
  try {
    body = await request.json();
  } catch {
    return new Response("bad request", { status: 400 });
  }

  // Sanitize everything the client sends - never trust it.
  const initials =
    String(body.initials ?? "")
      .toUpperCase()
      .replace(/[^A-Z0-9]/g, "")
      .slice(0, 10) || "AAA";
  const score = Math.floor(Number(body.score));
  const level = Math.floor(Number(body.level));

  if (!Number.isFinite(score) || score <= 0 || score > 10_000_000) {
    return Response.json({ ok: false, error: "invalid score" }, { status: 400 });
  }
  const safeLevel = Number.isFinite(level) && level > 0 && level < 1000 ? level : 1;

  await env.DB
    .prepare("INSERT INTO scores (initials, score, level) VALUES (?, ?, ?)")
    .bind(initials, score, safeLevel)
    .run();

  return Response.json({ ok: true });
}
