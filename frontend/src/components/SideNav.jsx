import { Link, useLocation, useNavigate } from 'react-router-dom'
import AddIcon from '@mui/icons-material/Add'
import AssignmentIcon from '@mui/icons-material/Assignment'
import AssignmentTurnedInIcon from '@mui/icons-material/AssignmentTurnedIn'
import EventBusyIcon from '@mui/icons-material/EventBusy'
import GroupOutlinedIcon from '@mui/icons-material/GroupOutlined'
import InventoryIcon from '@mui/icons-material/Inventory'
import LocalPharmacyIcon from '@mui/icons-material/LocalPharmacy'
import LogoutIcon from '@mui/icons-material/Logout'
import ManageHistoryIcon from '@mui/icons-material/ManageHistory'
import PersonOutlinedIcon from '@mui/icons-material/PersonOutlined'
import {
  Avatar,
  Badge,
  Box,
  Button,
  Divider,
  List,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  Typography
} from '@mui/material'
import { useAuthMutations } from '../Queries/authQuery.jsx'
import { useVencimientosQuery } from '../Queries/lotQuery.jsx'
import { useUI } from '../context/UI.jsx'
import { useUser } from '../context/useUser.jsx'
import { getRoleLabel } from '../utils/roles.js'

export const SIDEBAR_WIDTH = 248

const NAV_ITEMS = [
  { label: 'Inventario', to: '/inventario', icon: <InventoryIcon /> },
  { label: 'Pedidos', to: '/pedidos', icon: <AssignmentTurnedInIcon /> },
  { label: 'Registros', to: '/registros', icon: <AssignmentIcon /> },
  { label: 'Vencimientos', to: '/vencimientos', icon: <EventBusyIcon /> }
]

function SideNav() {
  const location = useLocation()
  const navigate = useNavigate()
  const { user, clearUser, isManager } = useUser()
  const { logout } = useAuthMutations()
  const { toggleMenu, closeMenu, closeRequests, openUsers, closeUsers, openAudit, closeAudit } = useUI()
  const { vencidos, porVencer } = useVencimientosQuery(30, Boolean(user))
  const alertTotal = vencidos.length + porVencer.length
  const hasExpired = vencidos.length > 0

  const canViewUsers = isManager()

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
    <Box
      component='aside'
      sx={{
        display: { xs: 'none', md: 'flex' },
        flexDirection: 'column',
        width: SIDEBAR_WIDTH,
        flexShrink: 0,
        height: '100vh',
        bgcolor: 'background.paper',
        borderRight: '1px solid #e5e7eb'
      }}
    >
      {/* Brand */}
      <Box
        sx={{
          display: 'flex',
          alignItems: 'center',
          gap: 1.5,
          px: 2.5,
          height: 64,
          borderBottom: '1px solid #e5e7eb'
        }}
      >
        <Box
          sx={{
            width: 36,
            height: 36,
            borderRadius: 2,
            bgcolor: 'primary.main',
            color: '#fff',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            flexShrink: 0
          }}
        >
          <LocalPharmacyIcon fontSize='small' />
        </Box>
        <Box sx={{ minWidth: 0 }}>
          <Typography variant='subtitle1' sx={{ fontWeight: 700, lineHeight: 1.2 }} noWrap>
            Farmacia HLO
          </Typography>
          <Typography variant='caption' color='text.secondary' noWrap>
            Control de inventario
          </Typography>
        </Box>
      </Box>

      {/* Primary action: all authenticated warehouse roles can create orders */}
      <Box sx={{ px: 2, pt: 2 }}>
        <Button
          fullWidth
          variant='contained'
          startIcon={<AddIcon />}
          onClick={toggleMenu}
          sx={{ py: 1 }}
        >
          Nuevo pedido
        </Button>
      </Box>

      {/* Navigation items */}
      <List sx={{ px: 1.5, py: 1.5, flexGrow: 1, display: 'flex', flexDirection: 'column', gap: 0.5 }}>
        {NAV_ITEMS.map((item) => {
          const active = location.pathname === item.to
          return (
            <ListItemButton
              key={item.to}
              component={Link}
              to={item.to}
              selected={active}
              sx={{
                flexGrow: 0,
                borderRadius: 2,
                py: 0.9,
                px: 1.5,
                '&.Mui-selected': {
                  bgcolor: 'primary.light',
                  color: 'primary.dark',
                  '& .MuiListItemIcon-root': {
                    color: 'primary.main'
                  },
                  '&:hover': {
                    bgcolor: '#d6eafd'
                  }
                }
              }}
            >
              <ListItemIcon sx={{ minWidth: 36, color: 'text.secondary' }}>
                {item.to === '/vencimientos' && alertTotal > 0 ? (
                  <Badge
                    badgeContent={alertTotal}
                    color={hasExpired ? 'error' : 'warning'}
                    max={99}
                  >
                    {item.icon}
                  </Badge>
                ) : (
                  item.icon
                )}
              </ListItemIcon>
              <ListItemText
                primary={item.label}
                primaryTypographyProps={{
                  fontWeight: active ? 600 : 500,
                  fontSize: '0.92rem'
                }}
              />
            </ListItemButton>
          )
        })}

        {canViewUsers && (
          <>
            <ListItemButton
              onClick={openUsers}
              sx={{
                flexGrow: 0,
                borderRadius: 2,
                py: 0.9,
                px: 1.5
              }}
            >
              <ListItemIcon sx={{ minWidth: 36, color: 'text.secondary' }}>
                <GroupOutlinedIcon />
              </ListItemIcon>
              <ListItemText
                primary='Personal'
                primaryTypographyProps={{
                  fontWeight: 500,
                  fontSize: '0.92rem'
                }}
              />
            </ListItemButton>

            <ListItemButton
              onClick={openAudit}
              sx={{
                flexGrow: 0,
                borderRadius: 2,
                py: 0.9,
                px: 1.5
              }}
            >
              <ListItemIcon sx={{ minWidth: 36, color: 'text.secondary' }}>
                <ManageHistoryIcon />
              </ListItemIcon>
              <ListItemText
                primary='Historial de cambios'
                primaryTypographyProps={{
                  fontWeight: 500,
                  fontSize: '0.92rem'
                }}
              />
            </ListItemButton>
          </>
        )}
      </List>

      <Divider />

      {/* User profile & logout */}
      <Box sx={{ p: 2, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
        {user && (
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.25 }}>
            <Avatar sx={{ width: 36, height: 36, bgcolor: 'primary.light', color: 'primary.dark' }}>
              <PersonOutlinedIcon fontSize='small' />
            </Avatar>
            <Box sx={{ minWidth: 0 }}>
              <Typography variant='body2' sx={{ fontWeight: 600, lineHeight: 1.25 }} noWrap>
                {user.nombre}
              </Typography>
              <Typography variant='caption' color='text.secondary' noWrap>
                {getRoleLabel(user.cargo)}
              </Typography>
            </Box>
          </Box>
        )}
        <Button
          fullWidth
          variant='outlined'
          color='inherit'
          size='small'
          startIcon={<LogoutIcon fontSize='small' />}
          onClick={handleLogout}
          disabled={logout.isPending}
          sx={{
            borderColor: '#d1d5db',
            color: 'text.secondary',
            '&:hover': {
              borderColor: 'error.main',
              color: 'error.main',
              bgcolor: '#fef2f2'
            }
          }}
        >
          Cerrar sesión
        </Button>
      </Box>
    </Box>
  )
}

export default SideNav
