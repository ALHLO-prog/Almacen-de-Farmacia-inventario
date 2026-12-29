import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { registrosApi } from '../api/endpoints.js'

export const useRegQuery = (params) => {
  const queryClient = useQueryClient()

  const query = useQuery({
    queryKey: ['registros', params ?? {}],
    queryFn: () => registrosApi.list(params)
  })

  const directMovement = useMutation({
    mutationFn: (payload) => registrosApi.createDirectMovement(payload),
    onSuccess: (result) => {
      queryClient.invalidateQueries({ queryKey: ['lotes', result.lote.medicamento_id] })
      queryClient.invalidateQueries({ queryKey: ['registros'] })
    }
  })

  const updateNota = useMutation({
    mutationFn: (payload) => registrosApi.updateNota(payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['registros'] })
    }
  })

  return {
    data: query.data ?? [],
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    directMovement,
    updateNota
  }
}
