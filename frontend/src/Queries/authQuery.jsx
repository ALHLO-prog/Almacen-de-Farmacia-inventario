import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { authApi } from '../api/endpoints.js'

export const useAuthMutations = () => {
  const queryClient = useQueryClient()

  const requestAccount = useMutation({
    mutationFn: (payload) => authApi.requestAccount(payload)
  })

  const loginStart = useMutation({
    mutationFn: (ci) => authApi.loginStart(ci)
  })

  const setupPassword = useMutation({
    mutationFn: (payload) => authApi.setupPassword(payload),
    onSuccess: (usuario) => {
      queryClient.setQueryData(['auth', 'me'], usuario)
    }
  })

  const login = useMutation({
    mutationFn: (payload) => authApi.login(payload),
    onSuccess: (usuario) => {
      queryClient.setQueryData(['auth', 'me'], usuario)
    }
  })

  const logout = useMutation({
    mutationFn: () => authApi.logout(),
    onSettled: () => {
      queryClient.clear()
    }
  })

  return {
    requestAccount,
    loginStart,
    setupPassword,
    login,
    logout
  }
}

export const useRequestsQuery = (enabled = true) => {
  const queryClient = useQueryClient()

  const query = useQuery({
    queryKey: ['solicitudes'],
    queryFn: () => authApi.listRequests(),
    enabled
  })

  const approve = useMutation({
    mutationFn: (payload) => authApi.approveRequest(payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['solicitudes'] })
      queryClient.invalidateQueries({ queryKey: ['usuarios'] })
    }
  })

  const reject = useMutation({
    mutationFn: (ci) => authApi.rejectRequest(ci),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['solicitudes'] })
    }
  })

  return {
    data: query.data ?? [],
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    approve,
    reject
  }
}
