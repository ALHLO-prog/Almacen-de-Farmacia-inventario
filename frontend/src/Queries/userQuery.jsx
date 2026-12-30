import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { usuariosApi } from '../api/endpoints.js'

export const useUsersQuery = (enabled = true) => {
  const queryClient = useQueryClient()

  const query = useQuery({
    queryKey: ['usuarios'],
    queryFn: () => usuariosApi.list(),
    enabled
  })

  const updateUser = useMutation({
    mutationFn: (payload) => usuariosApi.update(payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['usuarios'] })
    }
  })

  const resetPassword = useMutation({
    mutationFn: (ci) => usuariosApi.resetPassword(ci),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['usuarios'] })
    }
  })

  return {
    data: query.data ?? [],
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    updateUser,
    resetPassword
  }
}
