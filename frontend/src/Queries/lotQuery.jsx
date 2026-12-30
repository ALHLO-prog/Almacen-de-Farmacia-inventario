import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { lotesApi } from '../api/endpoints.js'

export const useLoteQuery = (medId) => {
  const queryClient = useQueryClient()

  const query = useQuery({
    queryKey: ['lotes', medId],
    queryFn: () => lotesApi.listByMed(medId),
    enabled: Boolean(medId)
  })

  const mutation = useMutation({
    mutationFn: (newLoteData) => lotesApi.create(newLoteData),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['lotes', medId] })
      queryClient.invalidateQueries({ queryKey: ['vencimientos'] })
      queryClient.invalidateQueries({ queryKey: ['registros'] })
    }
  })

  return {
    data: query.data ?? [],
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    mutate: mutation.mutate,
    mutateAsync: mutation.mutateAsync,
    isNewLoteError: mutation.isError,
    newLoteError: mutation.error,
    isPending: mutation.isPending,
    resetNewLote: mutation.reset
  }
}

export const useVencimientosQuery = (days = 30, enabled = true) => {
  const query = useQuery({
    queryKey: ['vencimientos', days],
    queryFn: () => lotesApi.listVencimientos(days),
    enabled
  })

  return {
    vencidos: query.data?.vencidos ?? [],
    porVencer: query.data?.por_vencer ?? [],
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error
  }
}
