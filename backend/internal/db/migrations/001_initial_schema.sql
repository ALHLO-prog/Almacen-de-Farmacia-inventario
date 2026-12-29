CREATE TABLE IF NOT EXISTS usuarios (
    ci            INTEGER PRIMARY KEY CHECK (ci > 0),
    nombre        TEXT    NOT NULL,
    cargo         TEXT    NOT NULL CHECK (cargo IN ('jefe_almacen', 'asistente', 'personal')),
    password_hash TEXT    NULL,
    activo        INTEGER NOT NULL DEFAULT 1 CHECK (activo IN (0, 1)),
    created_at    TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS solicitud_registro (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    nombre     TEXT    NOT NULL,
    ci         INTEGER NOT NULL UNIQUE CHECK (ci > 0),
    created_at TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS sesiones (
    token_hash   TEXT    PRIMARY KEY,
    usuario_ci   INTEGER NOT NULL,
    created_at   TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    last_seen_at TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    expires_at   TEXT    NOT NULL,
    FOREIGN KEY (usuario_ci) REFERENCES usuarios(ci) ON DELETE CASCADE ON UPDATE CASCADE
);

CREATE TABLE IF NOT EXISTS medicamentos (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    nombre     TEXT NOT NULL,
    alt_nombre TEXT NULL,
    tipo       TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS lotes (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    medicamento_id INTEGER NOT NULL,
    concentracion  TEXT    NULL,
    codigo         TEXT    NOT NULL,
    vencimiento    TEXT    NULL,
    cantidad       INTEGER NOT NULL DEFAULT 0 CHECK (cantidad >= 0),
    version        INTEGER NOT NULL DEFAULT 1,
    FOREIGN KEY (medicamento_id) REFERENCES medicamentos(id) ON DELETE RESTRICT ON UPDATE CASCADE
);

CREATE TABLE IF NOT EXISTS registros (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    medicamento_id INTEGER NOT NULL,
    usuario_id     INTEGER NOT NULL,
    lote_id        INTEGER NOT NULL,
    fecha          TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    entrada        INTEGER NOT NULL DEFAULT 0 CHECK (entrada >= 0),
    salida         INTEGER NOT NULL DEFAULT 0 CHECK (salida >= 0),
    nota           TEXT    NOT NULL DEFAULT '',
    FOREIGN KEY (medicamento_id) REFERENCES medicamentos(id) ON DELETE RESTRICT ON UPDATE CASCADE,
    FOREIGN KEY (usuario_id)     REFERENCES usuarios(ci)     ON DELETE RESTRICT ON UPDATE CASCADE,
    FOREIGN KEY (lote_id)        REFERENCES lotes(id)        ON DELETE RESTRICT ON UPDATE CASCADE
);

CREATE TABLE IF NOT EXISTS pedidos (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    usuario_id     INTEGER NOT NULL,
    medicamento_id INTEGER NOT NULL,
    lote_id        INTEGER NOT NULL,
    cantidad       INTEGER NOT NULL CHECK (cantidad > 0),
    fecha          TEXT    NOT NULL,
    estado         TEXT    NOT NULL DEFAULT 'pendiente' CHECK (estado IN ('pendiente', 'completado', 'rechazado')),
    version        INTEGER NOT NULL DEFAULT 1,
    updated_at     TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    FOREIGN KEY (usuario_id)     REFERENCES usuarios(ci)     ON DELETE RESTRICT ON UPDATE CASCADE,
    FOREIGN KEY (medicamento_id) REFERENCES medicamentos(id) ON DELETE RESTRICT ON UPDATE CASCADE,
    FOREIGN KEY (lote_id)        REFERENCES lotes(id)        ON DELETE RESTRICT ON UPDATE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_lotes_medicamento_vencimiento ON lotes (medicamento_id, vencimiento ASC);
CREATE INDEX IF NOT EXISTS idx_lotes_codigo ON lotes (codigo);
CREATE INDEX IF NOT EXISTS idx_medicamentos_nombre ON medicamentos (nombre);
CREATE INDEX IF NOT EXISTS idx_medicamentos_alt_nombre ON medicamentos (alt_nombre);
CREATE INDEX IF NOT EXISTS idx_registros_fecha ON registros (fecha DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_registros_lote_id ON registros (lote_id);
CREATE INDEX IF NOT EXISTS idx_registros_medicamento_id ON registros (medicamento_id);
CREATE INDEX IF NOT EXISTS idx_pedidos_fecha_estado ON pedidos (fecha DESC, estado);
CREATE INDEX IF NOT EXISTS idx_pedidos_usuario_id ON pedidos (usuario_id);
CREATE INDEX IF NOT EXISTS idx_sesiones_usuario_ci ON sesiones (usuario_ci);
CREATE INDEX IF NOT EXISTS idx_sesiones_expires_at ON sesiones (expires_at);
