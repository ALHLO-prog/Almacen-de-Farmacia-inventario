-- Audit trail for administrative user actions and record edits.
CREATE TABLE IF NOT EXISTS audit_log (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  fecha        TEXT NOT NULL,
  actor_ci     INTEGER NOT NULL,
  actor_nombre TEXT NOT NULL,
  accion       TEXT NOT NULL,
  entidad      TEXT NOT NULL,
  entidad_id   TEXT NOT NULL DEFAULT '',
  detalle      TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_audit_log_fecha ON audit_log(fecha DESC);
CREATE INDEX IF NOT EXISTS idx_audit_log_accion ON audit_log(accion);
