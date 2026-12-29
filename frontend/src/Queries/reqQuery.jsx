import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { pedidosApi } from '../api/endpoints.js'

export const useReqQuery = (filters) => {
  const queryClient = useQueryClient()

  const query = useQuery({
    queryKey: ['pedidos', filters ?? {}],
    queryFn: () => pedidosApi.list(filters)
  })

  const createBulk = useMutation({
    mutationFn: (payload) => pedidosApi.createBulk(payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['pedidos'] })
    }
  })

  const updateCantidad = useMutation({
    mutationFn: (payload) => pedidosApi.updateCantidad(payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['pedidos'] })
    }
  })

  const acceptBulk = useMutation({
    mutationFn: (movimientos) => pedidosApi.acceptBulk(movimientos),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['pedidos'] })
      queryClient.invalidateQueries({ queryKey: ['lotes'] })
      queryClient.invalidateQueries({ queryKey: ['registros'] })
    }
  })

  const rejectPedido = useMutation({
    mutationFn: (payload) => pedidosApi.reject(payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['pedidos'] })
    }
  })

  return {
    data: query.data ?? [],
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    mutate: createBulk.mutate,
    mutateAsync: createBulk.mutateAsync,
    isNewReqError: createBulk.isError,
    newReqError: createBulk.error,
    isPending: createBulk.isPending,
    isSuccess: createBulk.isSuccess,
    updateCantidad,
    acceptBulk,
    rejectPedido
  }
}
