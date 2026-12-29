const API_BASE = '/api'
const DEFAULT_TIMEOUT_MS = 15000

/** @type {(() => void) | null} */
let unauthorizedHandler = null

/**
 * Registers a callback invoked whenever an API request returns 401
 * (unless the caller passes `{ skipAuthHandler: true }`).
 * @param {(() => void) | null} handler
 */
export function setUnauthorizedHandler(handler) {
  unauthorizedHandler = handler
}

export class ApiError extends Error {
  /**
   * @param {string} message
   * @param {number} status
   * @param {string} code
   */
  constructor(message, status, code = 'API_ERROR') {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

/**
 * Executes an HTTP request against the Go backend using cookie credentials.
 * @param {string} path Relative path under /api (e.g. '/meds')
 * @param {RequestInit & { timeoutMs?: number, skipAuthHandler?: boolean }} [options]
 * @returns {Promise<any>}
 */
export async function apiRequest(path, options = {}) {
  const {
    timeoutMs = DEFAULT_TIMEOUT_MS,
    skipAuthHandler = false,
    headers: customHeaders,
    body,
    ...rest
  } = options

  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), timeoutMs)

  const headers = new Headers(customHeaders)
  if (body !== undefined && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }

  let response
  try {
    response = await fetch(`${API_BASE}${path}`, {
      ...rest,
      headers,
      credentials: 'include',
      signal: controller.signal,
      body: body !== undefined && typeof body !== 'string' ? JSON.stringify(body) : body
    })
  } catch (err) {
    if (err?.name === 'AbortError') {
      throw new ApiError('La solicitud tardó demasiado. Verifica tu conexión.', 0, 'TIMEOUT')
    }
    throw new ApiError('No se pudo conectar con el servidor.', 0, 'NETWORK_ERROR')
  } finally {
    clearTimeout(timer)
  }

  if (response.status === 204) {
    return null
  }

  const contentType = response.headers.get('Content-Type') || ''
  const isJson = contentType.includes('application/json')
  const payload = isJson ? await response.json().catch(() => null) : null

  if (!response.ok) {
    const code = payload?.error?.code || 'API_ERROR'
    const message =
      payload?.error?.message ||
      payload?.mensaje ||
      `Error del servidor (${response.status}).`

    if (response.status === 401 && !skipAuthHandler && unauthorizedHandler) {
      unauthorizedHandler()
    }
    throw new ApiError(message, response.status, code)
  }

  return payload
}

/**
 * Downloads a binary file from the Go backend using cookie credentials.
 * @param {string} path Relative path under /api (e.g. '/inventario/export')
 * @param {{ timeoutMs?: number, fallbackFilename?: string }} [options]
 * @returns {Promise<{ blob: Blob, filename: string }>}
 */
export async function apiDownload(path, options = {}) {
  const { timeoutMs = 30000, fallbackFilename = 'archivo.xlsx' } = options

  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), timeoutMs)

  let response
  try {
    response = await fetch(`${API_BASE}${path}`, {
      method: 'GET',
      credentials: 'include',
      signal: controller.signal
    })
  } catch (err) {
    if (err?.name === 'AbortError') {
      throw new ApiError('La descarga tardó demasiado. Verifica tu conexión.', 0, 'TIMEOUT')
    }
    throw new ApiError('No se pudo conectar con el servidor.', 0, 'NETWORK_ERROR')
  } finally {
    clearTimeout(timer)
  }

  if (!response.ok) {
    const contentType = response.headers.get('Content-Type') || ''
    const payload = contentType.includes('application/json')
      ? await response.json().catch(() => null)
      : null
    const code = payload?.error?.code || 'API_ERROR'
    const message =
      payload?.error?.message ||
      payload?.mensaje ||
      `Error al descargar el archivo (${response.status}).`

    if (response.status === 401 && unauthorizedHandler) {
      unauthorizedHandler()
    }
    throw new ApiError(message, response.status, code)
  }

  const disposition = response.headers.get('Content-Disposition') || ''
  const match = disposition.match(/filename="?([^";]+)"?/i)
  const filename = match?.[1]?.trim() || fallbackFilename
  const blob = await response.blob()
  return { blob, filename }
}

export const api = {
  get: (path, options) => apiRequest(path, { ...options, method: 'GET' }),
  post: (path, body, options) => apiRequest(path, { ...options, method: 'POST', body }),
  patch: (path, body, options) => apiRequest(path, { ...options, method: 'PATCH', body }),
  delete: (path, options) => apiRequest(path, { ...options, method: 'DELETE' }),
  download: (path, options) => apiDownload(path, options)
}
