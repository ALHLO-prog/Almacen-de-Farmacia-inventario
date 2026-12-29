export const ROLE_LABELS = {
  jefe_almacen: 'Jefe de almacén',
  asistente: 'Asistente',
  personal: 'Personal'
}

export function getRoleLabel(cargo) {
  return ROLE_LABELS[cargo] || cargo || 'Personal'
}
