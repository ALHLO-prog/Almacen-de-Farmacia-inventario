import { useEffect } from 'react'
import { BottomNavigation, BottomNavigationAction, Paper } from '@mui/material'
import { Assignment, AssignmentTurnedIn, Inventory } from '@mui/icons-material'
import { Link, useLocation } from 'react-router-dom'
import useNavigationStore from '../context/useNavigationStore.jsx'

function BotNav() {
  const { activeTab, setActiveTab } = useNavigationStore()
  const location = useLocation()

  useEffect(() => {
    const path = location.pathname
    if (path === '/inventario') setActiveTab(0)
    else if (path === '/pedidos') setActiveTab(1)
    else if (path === '/registros') setActiveTab(2)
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
          icon={<Inventory />}
          component={Link}
          to='/inventario'
        />
        <BottomNavigationAction
          label='Pedidos'
          icon={<AssignmentTurnedIn />}
          component={Link}
          to='/pedidos'
        />
        <BottomNavigationAction
          label='Registros'
          icon={<Assignment />}
          component={Link}
          to='/registros'
        />
      </BottomNavigation>
    </Paper>
  )
}

export default BotNav
