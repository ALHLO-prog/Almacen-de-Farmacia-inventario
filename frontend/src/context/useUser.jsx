import { create } from 'zustand'

export const useUser = create((set, get) => ({
  user: null,
  isAuthenticated: false,
  isLoading: true,

  setUser: (newUser) =>
    set({
      user: newUser,
      isAuthenticated: Boolean(newUser),
      isLoading: false
    }),

  clearUser: () =>
    set({
      user: null,
      isAuthenticated: false,
      isLoading: false
    }),

  isManager: () => {
    const cargo = get().user?.cargo
    return cargo === 'jefe_almacen' || cargo === 'asistente'
  }
}))
