import { useEffect } from 'react'
import { Badge, BottomNavigation, BottomNavigationAction, Paper } from '@mui/material'
import AssignmentIcon from '@mui/icons-material/Assignment'
import AssignmentTurnedInIcon from '@mui/icons-material/AssignmentTurnedIn'
import EventBusyIcon from '@mui/icons-material/EventBusy'
import InventoryIcon from '@mui/icons-material/Inventory'
import { Link, useLocation } from 'react-router-dom'
import { useVencimientosQuery } from '../Queries/lotQuery.jsx'
import useNavigationStore from '../context/useNavigationStore.jsx'

function BotNav() {
  const { activeTab, setActiveTab } = useNavigationStore()
  const location = useLocation()
  const { vencidos, porVencer } = useVencimientosQuery(30, true)
  const alertTotal = vencidos.length + porVencer.length

  useEffect(() => {
    const path = location.pathname
    if (path === '/inventario') setActiveTab(0)
    else if (path === '/pedidos') setActiveTab(1)
    else if (path === '/registros') setActiveTab(2)
    else if (path === '/vencimientos') setActiveTab(3)
  }, [location.pathname, setActiveTab])

  return (
    <Paper
      sx={{
        position: 'fixed',
        bottom: 0,
        left: 0,
        right: 0,
        display: { xs: 'block', md: 'none' },
        zIndex: 1000
      }}
      elevation={3}
    >
      <BottomNavigation
        showLabels
        value={activeTab}
        onChange={(_, newValue) => setActiveTab(newValue)}
      >
        <BottomNavigationAction
          label='Inventario'
          icon={<InventoryIcon />}
          component={Link}
          to='/inventario'
        />
        <BottomNavigationAction
          label='Pedidos'
          icon={<AssignmentTurnedInIcon />}
          component={Link}
          to='/pedidos'
        />
        <BottomNavigationAction
          label='Registros'
          icon={<AssignmentIcon />}
          component={Link}
          to='/registros'
        />
        <BottomNavigationAction
          label='Vencen'
          icon={
            <Badge
              badgeContent={alertTotal}
              color={vencidos.length > 0 ? 'error' : 'warning'}
              max={99}
            >
              <EventBusyIcon />
            </Badge>
          }
          component={Link}
          to='/vencimientos'
        />
      </BottomNavigation>
    </Paper>
  )
}

export default BotNav
