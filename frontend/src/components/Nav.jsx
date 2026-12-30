import { useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import AccountCircleIcon from '@mui/icons-material/AccountCircle'
import AddIcon from '@mui/icons-material/Add'
import CloseIcon from '@mui/icons-material/Close'
import DeleteOutlineIcon from '@mui/icons-material/DeleteOutlined'
import GroupOutlinedIcon from '@mui/icons-material/GroupOutlined'
import LogoutIcon from '@mui/icons-material/Logout'
import ManageHistoryIcon from '@mui/icons-material/ManageHistory'
import NotificationsOutlinedIcon from '@mui/icons-material/NotificationsOutlined'
import {
  Alert,
  AppBar,
  Autocomplete,
  Badge,
  Box,
  Button,
  Chip,
  Divider,
  Drawer,
  FormControl,
  IconButton,
  InputLabel,
  List,
  ListItem,
  ListItemText,
  MenuItem,
  Select,
  TextField,
  Toolbar,
  Tooltip,
  Typography,
  useMediaQuery,
  useTheme
} from '@mui/material'
import AuditoriaDialog from './AuditoriaDialog.jsx'
import SolicitudesDialog from './SolicitudesDialog.jsx'
import UsuariosDialog from './UsuariosDialog.jsx'
import { useAuthMutations, useRequestsQuery } from '../Queries/authQuery.jsx'
import { useLoteQuery } from '../Queries/lotQuery.jsx'
import { useMedQuery } from '../Queries/medQuery.jsx'
import { useReqQuery } from '../Queries/reqQuery.jsx'
import { useUI } from '../context/UI.jsx'
import { useUser } from '../context/useUser.jsx'

const ROUTE_TITLES = {
  '/inventario': 'Inventario de medicamentos',
  '/pedidos': 'Pedidos',
  '/vencimientos': 'Control de vencimientos',
  '/registros': 'Registros de movimientos'
}

function isLoteExpired(rawVencimiento) {
  if (!rawVencimiento) return false
  const datePart = String(rawVencimiento).trim().slice(0, 10)
  const parts = datePart.split('-').map(Number)
  if (parts.length !== 3 || parts.some(Number.isNaN)) return false
  const expiry = new Date(parts[0], parts[1] - 1, parts[2])
  const today = new Date()
  today.setHours(0, 0, 0, 0)
  return expiry.getTime() < today.getTime()
}

function OrderDrawer({ open, onClose }) {
  const theme = useTheme()
  const isDesktop = useMediaQuery(theme.breakpoints.up('md'))

  const [selectedMed, setSelectedMed] = useState(null)
  const [selectedLoteId, setSelectedLoteId] = useState('')
  const [cantidad, setCantidad] = useState('')
  const [localError, setLocalError] = useState('')

  const { data: medData } = useMedQuery()
  const { data: loteData } = useLoteQuery(selectedMed?.id)
  const { mutateAsync: createReq, isPending } = useReqQuery()
  const { pedidoData, menuPedido, addPedidoItem, removePedidoItem, resetPedido } = useUI()

  const getReservedForLote = (loteId) =>
    pedidoData.items
      .filter((item) => item.lote_id === loteId)
      .reduce((sum, item) => sum + (Number(item.cantidad) || 0), 0)

  // Only show non-expired lotes that still have available stock (accounting for items already added to the draft).
  const lotesWithStock = loteData
    .map((lote) => ({
      ...lote,
      disponible: Math.max(0, lote.cantidad - getReservedForLote(lote.id)),
      vencido: isLoteExpired(lote.vencimiento)
    }))
    .filter((lote) => lote.disponible > 0)

  const expiredHiddenCount = lotesWithStock.filter((lote) => lote.vencido).length
  const availableLotes = lotesWithStock.filter((lote) => !lote.vencido)

  const selectedLote = availableLotes.find((l) => l.id === Number(selectedLoteId)) ?? null
  const medWithoutStock = Boolean(selectedMed) && availableLotes.length === 0

  const agregarAlPedido = () => {
    setLocalError('')
    const parsedQty = Number(cantidad)
    if (!selectedMed || !selectedLoteId) {
      setLocalError('Selecciona un medicamento y un lote con stock disponible.')
      return
    }
    if (!Number.isInteger(parsedQty) || parsedQty <= 0) {
      setLocalError('Ingresa una cantidad entera mayor a cero.')
      return
    }

    if (!selectedLote) {
      setLocalError('El lote seleccionado ya no tiene stock disponible.')
      return
    }
    if (parsedQty > selectedLote.disponible) {
      setLocalError(
        `No puedes agregar ${parsedQty} unidades. Stock disponible para el lote ${selectedLote.codigo}: ${selectedLote.disponible}.`
      )
      return
    }

    addPedidoItem(
      {
        medicamento_id: selectedMed.id,
        lote_id: selectedLote.id,
        cantidad: parsedQty
      },
      {
        nombre: selectedMed.nombre,
        lote: selectedLote.codigo,
        concentracion: selectedLote.concentracion?.trim() || '',
        cantidad: parsedQty
      }
    )

    setSelectedMed(null)
    setSelectedLoteId('')
    setCantidad('')
  }

  const submitOrder = async () => {
    setLocalError('')
    if (pedidoData.items.length === 0) {
      setLocalError('Agrega al menos un medicamento al pedido.')
      return
    }
    try {
      await createReq(pedidoData)
      resetPedido()
      onClose()
    } catch (err) {
      setLocalError(err?.message || 'No se pudo guardar el pedido.')
    }
  }

  return (
    <Drawer
      anchor={isDesktop ? 'right' : 'left'}
      open={open}
      onClose={onClose}
      PaperProps={{
        sx: {
          width: { xs: '100vw', sm: 420 },
          height: '100vh',
          maxWidth: '100%'
        }
      }}
    >
      <Box sx={{ height: '100%', width: '100%', flexDirection: 'column', display: 'flex' }}>
        <Box
          sx={{
            px: 2.5,
            py: 2,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            borderBottom: '1px solid #e5e7eb'
          }}
        >
          <Typography variant='h6' sx={{ fontWeight: 600 }}>
            Nuevo pedido
          </Typography>
          <IconButton size='small' onClick={onClose} aria-label='Cerrar'>
            <CloseIcon fontSize='small' />
          </IconButton>
        </Box>

        <Box sx={{ p: 2.5, flexShrink: 0, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          {localError && <Alert severity='error'>{localError}</Alert>}
          <Alert severity='info' sx={{ py: 0.5 }}>
            Solo se muestran lotes vigentes con stock disponible y no puedes superar la cantidad en almacén.
          </Alert>
          <Autocomplete
            options={medData}
            getOptionLabel={(option) => option?.nombre ?? ''}
            isOptionEqualToValue={(option, value) => option.id === value.id}
            value={selectedMed}
            onChange={(_, newValue) => {
              setSelectedMed(newValue)
              setSelectedLoteId('')
              setCantidad('')
              setLocalError('')
            }}
            renderInput={(params) => <TextField {...params} size='small' label='Medicamento' />}
          />
          <FormControl fullWidth size='small' disabled={!selectedMed || medWithoutStock}>
            <InputLabel id='lote-label'>Lote</InputLabel>
            <Select
              labelId='lote-label'
              value={selectedLote ? selectedLote.id : ''}
              onChange={(e) => {
                setSelectedLoteId(e.target.value)
                setLocalError('')
              }}
              label='Lote'
              renderValue={(value) => {
                const chosen = availableLotes.find((l) => l.id === value)
                if (!chosen) return ''
                const conc = chosen.concentracion?.trim()
                const base = conc
                  ? `${chosen.codigo} · ${conc} (disponible: ${chosen.disponible})`
                  : `${chosen.codigo} (disponible: ${chosen.disponible})`
                return chosen.ultimo_salida ? `${base} — Lote que está saliendo` : base
              }}
            >
              {availableLotes.map((lote) => {
                const conc = lote.concentracion?.trim()
                return (
                  <MenuItem key={lote.id} value={lote.id}>
                    <Box
                      sx={{
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'space-between',
                        gap: 1,
                        width: '100%',
                        flexWrap: 'wrap'
                      }}
                    >
                      <Typography variant='body2' component='span'>
                        {conc
                          ? `${lote.codigo} · ${conc} (disponible: ${lote.disponible})`
                          : `${lote.codigo} (disponible: ${lote.disponible})`}
                      </Typography>
                      {lote.ultimo_salida && (
                        <Chip
                          label='Lote que está saliendo'
                          size='small'
                          color='warning'
                          sx={{ height: 22, fontSize: '0.72rem', fontWeight: 600 }}
                        />
                      )}
                    </Box>
                  </MenuItem>
                )
              })}
            </Select>
          </FormControl>
          {expiredHiddenCount > 0 && (
            <Alert severity='error' sx={{ py: 0.5 }}>
              {expiredHiddenCount === 1
                ? 'Se ocultó 1 lote vencido de este medicamento. Revísalo en la pestaña Vencimientos.'
                : `Se ocultaron ${expiredHiddenCount} lotes vencidos de este medicamento. Revísalos en la pestaña Vencimientos.`}
            </Alert>
          )}
          {medWithoutStock && (
            <Alert severity='warning' sx={{ py: 0.5 }}>
              {expiredHiddenCount > 0
                ? 'Este medicamento no tiene lotes vigentes con stock disponible.'
                : 'Este medicamento no tiene lotes con stock disponible para agregar al pedido.'}
            </Alert>
          )}
          <Box sx={{ display: 'flex', gap: 1.5 }}>
            <TextField
              size='small'
              label='Cantidad'
              type='number'
              fullWidth
              disabled={!selectedLote}
              slotProps={{
                htmlInput: {
                  min: 1,
                  max: selectedLote?.disponible,
                  step: 1
                }
              }}
              helperText={selectedLote ? `Máx. disponible: ${selectedLote.disponible}` : ''}
              value={cantidad}
              onChange={(e) => {
                setCantidad(e.target.value)
                setLocalError('')
              }}
            />
            <Button
              variant='outlined'
              onClick={agregarAlPedido}
              disabled={!selectedLote}
              sx={{ px: 3, flexShrink: 0, alignSelf: 'flex-start', height: 40 }}
            >
              Agregar
            </Button>
          </Box>
        </Box>

        <Divider />

        <Box sx={{ flexGrow: 1, overflowY: 'auto', position: 'relative' }}>
          {pedidoData.items.length > 0 ? (
            <>
              <Box
                sx={{
                  display: 'flex',
                  justifyContent: 'space-between',
                  px: 2.5,
                  py: 1,
                  position: 'sticky',
                  top: 0,
                  backgroundColor: '#f9fafb',
                  borderBottom: '1px solid #e5e7eb',
                  zIndex: 1
                }}
              >
                <Typography variant='caption' sx={{ fontWeight: 700, textTransform: 'uppercase', color: 'text.secondary' }}>
                  Medicamento / Lote
                </Typography>
                <Typography variant='caption' sx={{ fontWeight: 700, textTransform: 'uppercase', color: 'text.secondary', pr: 5 }}>
                  Cant.
                </Typography>
              </Box>
              <List disablePadding>
                {pedidoData.items.map((_, i) => (
                  <ListItem
                    key={`${menuPedido[i]?.lote}-${i}`}
                    secondaryAction={
                      <IconButton edge='end' aria-label='Quitar' onClick={() => removePedidoItem(i)}>
                        <DeleteOutlineIcon fontSize='small' />
                      </IconButton>
                    }
                    sx={{ px: 2.5, py: 1, borderBottom: '1px solid #f3f4f6' }}
                  >
                    <ListItemText
                      primary={menuPedido[i]?.nombre}
                      secondary={
                        menuPedido[i]?.concentracion
                          ? `Lote ${menuPedido[i]?.lote} · ${menuPedido[i]?.concentracion}`
                          : `Lote ${menuPedido[i]?.lote}`
                      }
                    />
                    <Typography sx={{ fontWeight: 700, pr: 2 }}>
                      {menuPedido[i]?.cantidad}
                    </Typography>
                  </ListItem>
                ))}
              </List>
            </>
          ) : (
            <Box
              sx={{
                width: '100%',
                height: '100%',
                display: 'flex',
                justifyContent: 'center',
                alignItems: 'center',
                p: 3
              }}
            >
              <Typography variant='body2' color='text.secondary' sx={{ textAlign: 'center' }}>
                No hay medicamentos en el pedido
              </Typography>
            </Box>
          )}
        </Box>

        <Box
          sx={{
            flexShrink: 0,
            display: 'flex',
            flexDirection: 'column',
            gap: 1,
            p: 2.5,
            borderTop: '1px solid #e5e7eb',
            bgcolor: 'background.paper'
          }}
        >
          <Button fullWidth variant='contained' onClick={submitOrder} disabled={isPending}>
            {isPending ? 'Guardando...' : `Guardar pedido (${pedidoData.items.length})`}
          </Button>
          <Button fullWidth variant='outlined' color='error' onClick={onClose} disabled={isPending}>
            Cerrar
          </Button>
        </Box>
      </Box>
    </Drawer>
  )
}

function Nav() {
  const location = useLocation()
  const navigate = useNavigate()
  const { user, isAuthenticated, clearUser, isManager } = useUser()
  const { logout } = useAuthMutations()
  const {
    menuOpen,
    toggleMenu,
    closeMenu,
    requestsOpen,
    openRequests,
    closeRequests,
    usersOpen,
    openUsers,
    closeUsers,
    auditOpen,
    openAudit,
    closeAudit
  } = useUI()

  const canCreateOrders = isAuthenticated
  const canManageRequests = isAuthenticated && isManager()
  const canViewUsers = isAuthenticated && isManager()
  const { data: pendingRequests } = useRequestsQuery(canManageRequests)
  const pendingCount = pendingRequests.length
  const desktopTitle = ROUTE_TITLES[location.pathname] || 'Farmacia HLO'

  const handleLogout = async () => {
    try {
      await logout.mutateAsync()
    } finally {
      closeMenu()
      closeRequests()
      closeUsers()
      closeAudit()
      clearUser()
      navigate('/iniciasesion', { replace: true })
    }
  }

  return (
    <>
      <AppBar
        position='static'
        sx={{
          bgcolor: { xs: 'primary.main', md: isAuthenticated ? 'background.paper' : 'primary.main' },
          color: { xs: '#fff', md: isAuthenticated ? 'text.primary' : '#fff' }
        }}
      >
        <Toolbar
          sx={{
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
            minHeight: { xs: 56, md: 64 },
            px: { xs: 2, md: 3 }
          }}
        >
          {isAuthenticated && user ? (
            <>
              {/* Mobile header: user name */}
              <Button
                color='inherit'
                startIcon={<AccountCircleIcon />}
                sx={{ display: { xs: 'inline-flex', md: 'none' } }}
              >
                {user.nombre}
              </Button>
              {/* Desktop header: active section title */}
              <Typography
                variant='h6'
                sx={{ display: { xs: 'none', md: 'block' }, fontWeight: 700 }}
              >
                {desktopTitle}
              </Typography>
            </>
          ) : (
            <Typography variant='h6' sx={{ fontWeight: 700 }}>
              Inventario de Farmacia HLO
            </Typography>
          )}

          {/* Mobile action icons (desktop sidebar hosts nav/profile/logout/CTA) */}
          <Box sx={{ display: { xs: 'flex', md: 'none' }, alignItems: 'center', gap: 0.5 }}>
            {canViewUsers && (
              <>
                <IconButton color='inherit' aria-label='Personal' onClick={openUsers}>
                  <GroupOutlinedIcon />
                </IconButton>
                <IconButton color='inherit' aria-label='Historial de cambios' onClick={openAudit}>
                  <ManageHistoryIcon />
                </IconButton>
              </>
            )}
            {canManageRequests && (
              <IconButton color='inherit' aria-label='Solicitudes de registro' onClick={openRequests}>
                <Badge badgeContent={pendingCount} color='warning' max={99}>
                  <NotificationsOutlinedIcon />
                </Badge>
              </IconButton>
            )}
            {canCreateOrders && (
              <IconButton color='inherit' aria-label='Nuevo pedido' onClick={toggleMenu}>
                <AddIcon />
              </IconButton>
            )}
            {isAuthenticated && (
              <IconButton
                color='inherit'
                aria-label='Cerrar sesión'
                onClick={handleLogout}
                disabled={logout.isPending}
              >
                <LogoutIcon />
              </IconButton>
            )}
          </Box>

          {/* Desktop actions inside header */}
          {canCreateOrders && (
            <Box sx={{ display: { xs: 'none', md: 'flex' }, alignItems: 'center', gap: 1 }}>
              {canManageRequests && (
                <Tooltip title='Solicitudes de registro'>
                  <Button
                    variant='outlined'
                    size='small'
                    color={pendingCount > 0 ? 'warning' : 'inherit'}
                    startIcon={
                      <Badge badgeContent={pendingCount} color='warning' max={99}>
                        <NotificationsOutlinedIcon fontSize='small' />
                      </Badge>
                    }
                    onClick={openRequests}
                    sx={pendingCount === 0 ? { borderColor: '#d1d5db', color: 'text.secondary' } : undefined}
                  >
                    Solicitudes
                  </Button>
                </Tooltip>
              )}
              <Button
                variant='outlined'
                size='small'
                startIcon={<AddIcon />}
                onClick={toggleMenu}
              >
                Nuevo pedido
              </Button>
            </Box>
          )}
        </Toolbar>
      </AppBar>

      {canCreateOrders && <OrderDrawer open={menuOpen} onClose={closeMenu} />}
      {canManageRequests && <SolicitudesDialog open={requestsOpen} onClose={closeRequests} />}
      {canViewUsers && <UsuariosDialog open={usersOpen} onClose={closeUsers} />}
      {canViewUsers && <AuditoriaDialog open={auditOpen} onClose={closeAudit} />}
    </>
  )
}

export default Nav
