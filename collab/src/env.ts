function required(name: string): string {
  const v = process.env[name];
  if (!v) throw new Error(`missing required env var: ${name}`);
  return v;
}

function optional(name: string, dflt: string): string {
  return process.env[name] ?? dflt;
}

export const env = {
  PORT:           Number(optional("PORT", "1234")),
  PG_URL:         required("PG_URL"),
  GO_BASE_URL:    required("GO_BASE_URL"),
  INTERNAL_TOKEN: required("INTERNAL_TOKEN"),
  STATE_CACHE_UPDATES_BATCH: Number(optional("STATE_CACHE_UPDATES_BATCH", "50")),
  STATE_CACHE_SECONDS_BATCH: Number(optional("STATE_CACHE_SECONDS_BATCH", "30")),
  HEARTBEAT_INTERVAL_MS:     Number(optional("HEARTBEAT_INTERVAL_MS", "10000")),
  AUTO_SNAPSHOT_QUIET_MS:    Number(optional("AUTO_SNAPSHOT_QUIET_MS", "300000")),
  MENTION_DEBOUNCE_MS:       Number(optional("MENTION_DEBOUNCE_MS", "15000")),
};
