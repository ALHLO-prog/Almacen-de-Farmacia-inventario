import { api } from './client.js'
import {
  assertArrayOf,
  assertAuditEntry,
  assertDirectMovementResult,
  assertLote,
  assertLoteLookupResult,
  assertMedicamento,
  assertPedido,
  assertRegistro,
  assertSolicitud,
  assertUsuario,
  assertVencimientosResponse
} from './validators.js'

export const authApi = {
  /** @param {{ nombre: string, ci: number }} payload */
  async requestAccount(payload) {
    const data = await api.post('/auth/request', payload, { skipAuthHandler: true })
    return {
      mensaje: data?.mensaje || 'Solicitud enviada.',
      solicitud: assertSolicitud(data?.solicitud)
    }
  },

  /** @param {number} ci */
  async loginStart(ci) {
    const data = await api.post('/auth/login/start', { ci }, { skipAuthHandler: true })
    if (data?.status !== 'needs_password_setup' && data?.status !== 'needs_password') {
      throw new Error('Respuesta inesperada al verificar la cédula.')
    }
    return data
  },

  /** @param {{ ci: number, password: string }} payload */
  async setupPassword(payload) {
    const data = await api.post('/auth/login/setup-password', payload, { skipAuthHandler: true })
    return assertUsuario(data?.usuario)
  },

  /** @param {{ ci: number, password: string }} payload */
  async login(payload) {
    const data = await api.post('/auth/login', payload, { skipAuthHandler: true })
    return assertUsuario(data?.usuario)
  },

  async logout() {
    await api.post('/auth/logout', undefined, { skipAuthHandler: true })
  },

  async me() {
    const data = await api.get('/auth/me', { skipAuthHandler: true })
    return assertUsuario(data?.usuario)
  },

  async listRequests() {
    const data = await api.get('/auth/requests')
    return assertArrayOf(data, assertSolicitud, 'solicitudes')
  },

  /** @param {{ ci: number, cargo: import('./validators.js').UserRole }} payload */
  async approveRequest({ ci, cargo }) {
    const data = await api.post(`/auth/requests/${ci}/approve`, { cargo })
    return assertUsuario(data?.usuario)
  },

  /** @param {number} ci */
  async rejectRequest(ci) {
    await api.delete(`/auth/requests/${ci}`)
  }
}

export const usuariosApi = {
  async list() {
    const data = await api.get('/usuarios')
    return assertArrayOf(data, assertUsuario, 'usuarios')
  },

  /** @param {number} ci */
  async getByCI(ci) {
    const data = await api.get(`/usuarios/${ci}`)
    return assertUsuario(data)
  },

  /** @param {{ ci: number, cargo?: import('./validators.js').UserRole, activo?: boolean }} payload */
  async update({ ci, ...body }) {
    const data = await api.patch(`/usuarios/${ci}`, body)
    return assertUsuario(data)
  },

  /** @param {number} ci */
  async resetPassword(ci) {
    const data = await api.post(`/usuarios/${ci}/reset-password`)
    return {
      mensaje: data?.mensaje || 'Contraseña reseteada.',
      usuario: assertUsuario(data?.usuario)
    }
  }
}

export const medsApi = {
  async list() {
    const data = await api.get('/meds')
    return assertArrayOf(data, assertMedicamento, 'medicamentos')
  },

  /** @param {{ q?: string, tipo?: string }} params */
  async search({ q = '', tipo = '' } = {}) {
    const qs = new URLSearchParams()
    if (q.trim()) qs.set('q', q.trim())
    if (tipo.trim()) qs.set('tipo', tipo.trim())
    const suffix = qs.toString() ? `?${qs.toString()}` : ''
    const data = await api.get(`/meds/search${suffix}`)
    return assertArrayOf(data, assertMedicamento, 'medicamentos')
  },

  /** @param {{ nombre: string, tipo: string, alt_nombre?: string | null }} payload */
  async create(payload) {
    const data = await api.post('/meds', payload)
    return assertMedicamento(data)
  }
}

export const lotesApi = {
  /** @param {number} medId */
  async listByMed(medId) {
    const data = await api.get(`/meds/${medId}/lotes`)
    return assertArrayOf(data, assertLote, 'lotes')
  },

  /** @param {{ medicamento_id: number, codigo: string, concentracion?: string | null, vencimiento?: string | null, cantidad: number }} payload */
  async create(payload) {
    const data = await api.post('/lotes', payload)
    return assertLote(data)
  },

  /** @param {number} [days] */
  async listVencimientos(days = 30) {
    const data = await api.get(`/lotes/vencimientos?days=${days}`)
    return assertVencimientosResponse(data)
  },

  /** @param {{ id: number, codigo_barras: string | null }} payload */
  async updateCodigoBarras({ id, codigo_barras }) {
    const data = await api.patch(`/lotes/${id}/codigo-barras`, { codigo_barras })
    return assertLote(data)
  },

  /** @param {string} code */
  async lookupByCode(code) {
    const qs = new URLSearchParams({ code: code.trim() })
    const data = await api.get(`/lotes/lookup?${qs.toString()}`)
    return assertLoteLookupResult(data)
  },

  /** @param {number} loteId */
  async listRegistros(loteId) {
    const data = await api.get(`/lotes/${loteId}/registros`)
    return assertArrayOf(data, assertRegistro, 'movimientos del lote')
  }
}

export const pedidosApi = {
  /** @param {{ dia?: string, estado?: string }} params */
  async list({ dia = '', estado = '' } = {}) {
    const qs = new URLSearchParams()
    if (dia.trim()) qs.set('dia', dia.trim())
    if (estado.trim()) qs.set('estado', estado.trim())
    const suffix = qs.toString() ? `?${qs.toString()}` : ''
    const data = await api.get(`/pedidos${suffix}`)
    return assertArrayOf(data, assertPedido, 'pedidos')
  },

  /** @param {{ items: Array<{ medicamento_id: number, lote_id: number, cantidad: number, fecha?: string }>, fecha?: string }} payload */
  async createBulk(payload) {
    const data = await api.post('/pedidos', payload)
    return assertArrayOf(data, assertPedido, 'pedidos')
  },

  /** @param {{ id: number, cantidad: number, expected_version: number }} payload */
  async updateCantidad({ id, cantidad, expected_version }) {
    const data = await api.patch(`/pedidos/${id}`, { cantidad, expected_version })
    return assertPedido(data)
  },

  /** @param {Array<{ id: number, expected_pedido_version: number, expected_lote_version: number, entrada: number, salida: number, nota?: string }>} movimientos */
  async acceptBulk(movimientos) {
    return api.post('/pedidos/aceptar', { movimientos })
  },

  /** @param {{ id: number, expected_version: number }} payload */
  async reject({ id, expected_version }) {
    const data = await api.post(`/pedidos/${id}/rechazar`, { expected_version })
    return assertPedido(data)
  }
}

export const registrosApi = {
  /** @param {{ limit?: number, offset?: number }} params */
  async list({ limit = 200, offset = 0 } = {}) {
    const qs = new URLSearchParams({ limit: String(limit), offset: String(offset) })
    const data = await api.get(`/registros?${qs.toString()}`)
    return assertArrayOf(data, assertRegistro, 'registros')
  },

  /** @param {{ medicamento_id: number, lote_id: number, expected_version: number, entrada: number, salida: number, nota?: string }} payload */
  async createDirectMovement(payload) {
    const data = await api.post('/registros/movimiento-directo', payload)
    return assertDirectMovementResult(data)
  },

  /** @param {{ id: number, nota: string }} payload */
  async updateNota({ id, nota }) {
    const data = await api.patch(`/registros/${id}/nota`, { nota })
    return assertRegistro(data)
  },

  /** @param {{ month?: string, months?: number, from?: string, to?: string }} params */
  async exportExcel({ month = '', months = 0, from = '', to = '' } = {}) {
    const qs = new URLSearchParams()
    if (month) qs.set('month', month)
    else if (from && to) {
      qs.set('from', from)
      qs.set('to', to)
    } else if (months > 0) {
      qs.set('months', String(months))
    }
    const suffix = qs.toString() ? `?${qs.toString()}` : ''
    return api.download(`/registros/export${suffix}`, {
      fallbackFilename: 'registros_farmacia.xlsx'
    })
  }
}

export const inventarioApi = {
  async exportExcel() {
    return api.download('/inventario/export', {
      fallbackFilename: 'inventario_farmacia.xlsx'
    })
  },

  async downloadBackup() {
    return api.download('/backup/db', {
      fallbackFilename: 'farmacia_backup.db'
    })
  }
}

export const auditApi = {
  /** @param {{ limit?: number, offset?: number }} [params] */
  async list({ limit = 200, offset = 0 } = {}) {
    const qs = new URLSearchParams({ limit: String(limit), offset: String(offset) })
    const data = await api.get(`/auditoria?${qs.toString()}`)
    return assertArrayOf(data, assertAuditEntry, 'historial de cambios')
  }
}
