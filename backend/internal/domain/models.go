package domain

const (
	RoleJefeAlmacen = "jefe_almacen"
	RoleAsistente   = "asistente"
	RolePersonal    = "personal"
)

const (
	EstadoPendiente  = "pendiente"
	EstadoCompletado = "completado"
	EstadoRechazado  = "rechazado"
)

// IsValidRole returns true when role matches one of the supported warehouse roles.
func IsValidRole(role string) bool {
	switch role {
	case RoleJefeAlmacen, RoleAsistente, RolePersonal:
		return true
	default:
		return false
	}
}

// IsManagerRole returns true for roles allowed to manage registrations and create/reject orders.
func IsManagerRole(role string) bool {
	return role == RoleJefeAlmacen || role == RoleAsistente
}

// IsValidEstado returns true for supported pedido states.
func IsValidEstado(estado string) bool {
	switch estado {
	case EstadoPendiente, EstadoCompletado, EstadoRechazado:
		return true
	default:
		return false
	}
}

// Usuario represents an authenticated warehouse user without exposing password hashes.
type Usuario struct {
	CI        int64  `json:"ci"`
	Nombre    string `json:"nombre"`
	Cargo     string `json:"cargo"`
	Activo    bool   `json:"activo"`
	CreatedAt string `json:"created_at"`
}

// UsuarioAuth is used internally by auth flows that need password_hash inspection.
type UsuarioAuth struct {
	Usuario
	PasswordHash *string
}

// SolicitudRegistro represents a pending registration request awaiting manager approval.
type SolicitudRegistro struct {
	ID        int64  `json:"id"`
	Nombre    string `json:"nombre"`
	CI        int64  `json:"ci"`
	CreatedAt string `json:"created_at"`
}

// Sesion represents a hashed cookie session stored in SQLite.
type Sesion struct {
	TokenHash  string
	UsuarioCI  int64
	CreatedAt  string
	LastSeenAt string
	ExpiresAt  string
}

// Medicamento represents a catalog medication item.
type Medicamento struct {
	ID        int64   `json:"id"`
	Nombre    string  `json:"nombre"`
	AltNombre *string `json:"alt_nombre"`
	Tipo      string  `json:"tipo"`
}

// Lote represents a medication batch with optimistic concurrency version.
type Lote struct {
	ID            int64   `json:"id"`
	MedicamentoID int64   `json:"medicamento_id"`
	Concentracion *string `json:"concentracion"`
	Codigo        string  `json:"codigo"`
	CodigoBarras  *string `json:"codigo_barras,omitempty"`
	Vencimiento   *string `json:"vencimiento"`
	Cantidad      int     `json:"cantidad"`
	Version       int     `json:"version"`
	UltimoSalida  bool    `json:"ultimo_salida,omitempty"`
}

// LoteLookupResult pairs a matched lote with its parent medicamento for barcode/code lookup.
type LoteLookupResult struct {
	Lote        Lote        `json:"lote"`
	Medicamento Medicamento `json:"medicamento"`
}

// Pedido represents a medication order joined with display metadata.
type Pedido struct {
	ID                int64  `json:"id"`
	UsuarioID         int64  `json:"usuario_id"`
	MedicamentoID     int64  `json:"medicamento_id"`
	LoteID            int64  `json:"lote_id"`
	Cantidad          int    `json:"cantidad"`
	Fecha             string `json:"fecha"`
	Estado            string `json:"estado"`
	Version           int    `json:"version"`
	UpdatedAt         string `json:"updated_at"`
	NombreMedicamento string `json:"nombre_medicamento"`
	NombreUsuario     string `json:"nombre_usuario"`
	CodigoLote        string `json:"codigo_lote"`
	StockActual       int    `json:"stock_actual"`
	LoteVersion       int    `json:"lote_version"`
}

// Registro represents an immutable audit log entry (except its editable note).
type Registro struct {
	ID                int64  `json:"id"`
	MedicamentoID     int64  `json:"medicamento_id"`
	UsuarioID         int64  `json:"usuario_id"`
	LoteID            int64  `json:"lote_id"`
	Fecha             string `json:"fecha"`
	Entrada           int    `json:"entrada"`
	Salida            int    `json:"salida"`
	Nota              string `json:"nota"`
	MedicamentoNombre string  `json:"medicamento_nombre"`
	Tipo              string  `json:"tipo"`
	CodigoLote        string  `json:"codigo_lote"`
	Concentracion     *string `json:"concentracion,omitempty"`
	NombreUsuario     string  `json:"nombre_usuario"`
}

// InventoryExportRow represents a medicamento joined with an in-stock lote for Excel export.
type InventoryExportRow struct {
	MedicamentoID     int64
	MedicamentoNombre string
	MedicamentoTipo   string
	LoteID            int64
	LoteCodigo        string
	Concentracion     *string
	Vencimiento       *string
	Cantidad          int
}

// LoteVencimiento represents an in-stock lote that is expired or expiring soon.
type LoteVencimiento struct {
	LoteID            int64   `json:"lote_id"`
	MedicamentoID     int64   `json:"medicamento_id"`
	MedicamentoNombre string  `json:"medicamento_nombre"`
	Tipo              string  `json:"tipo"`
	Concentracion     *string `json:"concentracion"`
	Codigo            string  `json:"codigo"`
	Vencimiento       string  `json:"vencimiento"`
	Cantidad          int     `json:"cantidad"`
	Version           int     `json:"version"`
	DiasRestantes     int     `json:"dias_restantes"`
}

// VencimientosResponse groups expired and expiring-soon lotes separately.
type VencimientosResponse struct {
	Vencidos  []LoteVencimiento `json:"vencidos"`
	PorVencer []LoteVencimiento `json:"por_vencer"`
}

// AuditEntry represents an immutable administrative or edit audit event.
type AuditEntry struct {
	ID          int64  `json:"id"`
	Fecha       string `json:"fecha"`
	ActorCI     int64  `json:"actor_ci"`
	ActorNombre string `json:"actor_nombre"`
	Accion      string `json:"accion"`
	Entidad     string `json:"entidad"`
	EntidadID   string `json:"entidad_id"`
	Detalle     string `json:"detalle"`
}
