import { useEffect, useRef } from 'react'
import { useQueryClient } from '@tanstack/react-query'

const EVENT_QUERY_KEYS = {
  'meds.updated': [['medicamentos']],
  'lotes.updated': [['lotes'], ['vencimientos']],
  'pedidos.updated': [['pedidos'], ['vencimientos']],
  'registros.updated': [['registros'], ['vencimientos']],
  'usuarios.updated': [['usuarios']],
  'solicitudes.updated': [['solicitudes']],
  'solicitud.created': [['solicitudes']],
  'audit.updated': [['auditoria']]
}

/**
 * Subscribes to server-sent events from /api/events and invalidates matching React Query caches.
 * @param {boolean} enabled
 * @param {(eventName: string, payload: any) => void} [onEvent]
 */
export function useRealtimeEvents(enabled, onEvent) {
  const queryClient = useQueryClient()
  const onEventRef = useRef(onEvent)

  useEffect(() => {
    onEventRef.current = onEvent
  }, [onEvent])

  useEffect(() => {
    if (!enabled) return undefined

    const source = new EventSource('/api/events', { withCredentials: true })

    const listeners = Object.entries(EVENT_QUERY_KEYS).map(([eventName, keys]) => {
      const handler = (e) => {
        keys.forEach((queryKey) => {
          queryClient.invalidateQueries({ queryKey })
        })
        if (onEventRef.current) {
          let payload = null
          try {
            payload = e?.data ? JSON.parse(e.data) : null
          } catch {
            payload = null
          }
          onEventRef.current(eventName, payload)
        }
      }
      source.addEventListener(eventName, handler)
      return [eventName, handler]
    })

    return () => {
      listeners.forEach(([eventName, handler]) => {
        source.removeEventListener(eventName, handler)
      })
      source.close()
    }
  }, [enabled, queryClient])
}
