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
