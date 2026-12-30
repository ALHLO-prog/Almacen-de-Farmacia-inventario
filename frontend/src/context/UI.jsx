import { create } from 'zustand'

function formatDate(value) {
  if (!value) return ''
  const date = typeof value === 'string' ? new Date(value) : value
  if (!(date instanceof Date) || Number.isNaN(date.getTime())) {
    return ''
  }
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

export const useUI = create((set) => ({
  menuOpen: false,
  toggleMenu: () => set((state) => ({ menuOpen: !state.menuOpen })),
  closeMenu: () => set({ menuOpen: false }),
  requestsOpen: false,
  openRequests: () => set({ requestsOpen: true }),
  closeRequests: () => set({ requestsOpen: false }),
  toggleRequests: () => set((state) => ({ requestsOpen: !state.requestsOpen })),
  usersOpen: false,
  openUsers: () => set({ usersOpen: true }),
  closeUsers: () => set({ usersOpen: false }),
  auditOpen: false,
  openAudit: () => set({ auditOpen: true }),
  closeAudit: () => set({ auditOpen: false }),
  pedidoData: {
    items: [],
    fecha: formatDate(new Date())
  },
  resetPedido: () =>
    set({
      pedidoData: {
        items: [],
        fecha: formatDate(new Date())
      },
      menuPedido: []
    }),
  addPedidoItem: (itemPayload, displayItem) =>
    set((state) => ({
      pedidoData: {
        ...state.pedidoData,
        items: [...state.pedidoData.items, itemPayload]
      },
      menuPedido: [...state.menuPedido, displayItem]
    })),
  removePedidoItem: (index) =>
    set((state) => ({
      pedidoData: {
        ...state.pedidoData,
        items: state.pedidoData.items.filter((_, i) => i !== index)
      },
      menuPedido: state.menuPedido.filter((_, i) => i !== index)
    })),
  menuPedido: [],
  formatDate
}))
