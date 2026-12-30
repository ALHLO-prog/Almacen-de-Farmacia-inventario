/**
 * @typedef {'jefe_almacen' | 'asistente' | 'personal'} UserRole
 * @typedef {'pendiente' | 'completado' | 'rechazado'} PedidoEstado
 *
 * @typedef {Object} Usuario
 * @property {number} ci
 * @property {string} nombre
 * @property {UserRole} cargo
 * @property {boolean} activo
 * @property {string} created_at
 *
 * @typedef {Object} SolicitudRegistro
 * @property {number} id
 * @property {string} nombre
 * @property {number} ci
 * @property {string} created_at
 *
 * @typedef {Object} Medicamento
 * @property {number} id
 * @property {string} nombre
 * @property {string | null} alt_nombre
 * @property {string} tipo
 *
 * @typedef {Object} Lote
 * @property {number} id
 * @property {number} medicamento_id
 * @property {string | null} concentracion
 * @property {string} codigo
 * @property {string | null} vencimiento
 * @property {number} cantidad
 * @property {number} version
 * @property {boolean} [ultimo_salida]
 *
 * @typedef {Object} Pedido
 * @property {number} id
 * @property {number} usuario_id
 * @property {number} medicamento_id
 * @property {number} lote_id
 * @property {number} cantidad
 * @property {string} fecha
 * @property {PedidoEstado} estado
 * @property {number} version
 * @property {string} updated_at
 * @property {string} nombre_medicamento
 * @property {string} nombre_usuario
 * @property {string} codigo_lote
 * @property {number} stock_actual
 * @property {number} lote_version
 *
 * @typedef {Object} Registro
 * @property {number} id
 * @property {number} medicamento_id
 * @property {number} usuario_id
 * @property {number} lote_id
 * @property {string} fecha
 * @property {number} entrada
 * @property {number} salida
 * @property {string} nota
 * @property {string} medicamento_nombre
 * @property {string} tipo
 * @property {string} codigo_lote
 * @property {string} nombre_usuario
 */

const VALID_ROLES = new Set(['jefe_almacen', 'asistente', 'personal'])
const VALID_ESTADOS = new Set(['pendiente', 'completado', 'rechazado'])

function isObject(value) {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
}

function assertCondition(condition, message) {
  if (!condition) {
    throw new Error(`Respuesta inválida del servidor: ${message}`)
  }
}

/**
 * @template T
 * @param {unknown} value
 * @param {(item: unknown) => T} itemValidator
 * @param {string} label
 * @returns {T[]}
 */
export function assertArrayOf(value, itemValidator, label) {
  assertCondition(Array.isArray(value), `se esperaba una lista de ${label}.`)
  return value.map((item) => itemValidator(item))
}

/** @returns {Usuario} */
export function assertUsuario(value) {
  assertCondition(
    isObject(value) &&
      typeof value.ci === 'number' &&
      typeof value.nombre === 'string' &&
      VALID_ROLES.has(value.cargo) &&
      typeof value.activo === 'boolean',
    'usuario con formato inesperado.'
  )
  return value
}

/** @returns {SolicitudRegistro} */
export function assertSolicitud(value) {
  assertCondition(
    isObject(value) &&
      typeof value.id === 'number' &&
      typeof value.nombre === 'string' &&
      typeof value.ci === 'number',
    'solicitud con formato inesperado.'
  )
  return value
}

/** @returns {Medicamento} */
export function assertMedicamento(value) {
  assertCondition(
    isObject(value) &&
      typeof value.id === 'number' &&
      typeof value.nombre === 'string' &&
      typeof value.tipo === 'string',
    'medicamento con formato inesperado.'
  )
  return value
}

/** @returns {Lote} */
export function assertLote(value) {
  assertCondition(
    isObject(value) &&
      typeof value.id === 'number' &&
      typeof value.medicamento_id === 'number' &&
      typeof value.codigo === 'string' &&
      typeof value.cantidad === 'number' &&
      typeof value.version === 'number',
    'lote con formato inesperado.'
  )
  return value
}

/** @returns {Pedido} */
export function assertPedido(value) {
  assertCondition(
    isObject(value) &&
      typeof value.id === 'number' &&
      typeof value.cantidad === 'number' &&
      typeof value.version === 'number' &&
      typeof value.stock_actual === 'number' &&
      typeof value.lote_version === 'number' &&
      VALID_ESTADOS.has(value.estado),
    'pedido con formato inesperado.'
  )
  return value
}

/** @returns {Registro} */
export function assertRegistro(value) {
  assertCondition(
    isObject(value) &&
      typeof value.id === 'number' &&
      typeof value.entrada === 'number' &&
      typeof value.salida === 'number' &&
      typeof value.fecha === 'string',
    'registro con formato inesperado.'
  )
  return value
}

/**
 * @param {unknown} value
 * @returns {{ registro: Registro, lote: Lote }}
 */
export function assertDirectMovementResult(value) {
  assertCondition(isObject(value), 'resultado de movimiento inválido.')
  return {
    registro: assertRegistro(value.registro),
    lote: assertLote(value.lote)
  }
}

export function assertLoteVencimiento(value) {
  assertCondition(
    isObject(value) &&
      typeof value.lote_id === 'number' &&
      typeof value.medicamento_id === 'number' &&
      typeof value.medicamento_nombre === 'string' &&
      typeof value.codigo === 'string' &&
      typeof value.vencimiento === 'string' &&
      typeof value.cantidad === 'number' &&
      typeof value.version === 'number' &&
      typeof value.dias_restantes === 'number',
    'lote de vencimiento con formato inesperado.'
  )
  return value
}

export function assertVencimientosResponse(value) {
  assertCondition(isObject(value), 'respuesta de vencimientos inválida.')
  return {
    vencidos: assertArrayOf(value.vencidos ?? [], assertLoteVencimiento, 'lotes vencidos'),
    por_vencer: assertArrayOf(value.por_vencer ?? [], assertLoteVencimiento, 'lotes por vencer')
  }
}

export function assertLoteLookupResult(value) {
  assertCondition(isObject(value), 'respuesta de búsqueda de lote inválida.')
  return {
    lote: assertLote(value.lote),
    medicamento: assertMedicamento(value.medicamento)
  }
}

export function assertAuditEntry(value) {
  assertCondition(
    isObject(value) &&
      typeof value.id === 'number' &&
      typeof value.fecha === 'string' &&
      typeof value.actor_nombre === 'string' &&
      typeof value.accion === 'string',
    'entrada de historial de cambios con formato inesperado.'
  )
  return value
}
