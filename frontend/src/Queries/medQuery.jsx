import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { medsApi } from '../api/endpoints.js'

export const useMedQuery = () => {
  const queryClient = useQueryClient()

  const query = useQuery({
    queryKey: ['medicamentos'],
    queryFn: () => medsApi.list()
  })

  const mutation = useMutation({
    mutationFn: (newMedData) => medsApi.create(newMedData),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['medicamentos'] })
    }
  })

  return {
    data: query.data ?? [],
    isLoading: query.isLoading,
    isMedError: query.isError,
    medError: query.error,
    mutate: mutation.mutate,
    mutateAsync: mutation.mutateAsync,
    isNewMedError: mutation.isError,
    newMedError: mutation.error,
    isPending: mutation.isPending,
    resetNewMed: mutation.reset
  }
}
