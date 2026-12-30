import { useCallback, useEffect, useState } from 'react'
import { Navigate, Route, Routes } from 'react-router-dom'
import Alert from '@mui/material/Alert'
import Box from '@mui/material/Box'
import Button from '@mui/material/Button'
import CircularProgress from '@mui/material/CircularProgress'
import Snackbar from '@mui/material/Snackbar'
import './App.css'
import { setUnauthorizedHandler } from './api/client.js'
import { authApi } from './api/endpoints.js'
import BotNav from './components/BotNav.jsx'
import Nav from './components/Nav.jsx'
import SideNav from './components/SideNav.jsx'
import Inventario from './components/inventario/Inventory.jsx'
import SignIn from './components/log/signin.jsx'
import SignUp from './components/log/signup.jsx'
import Pedidos from './components/pedidos/Pedidos.jsx'
import Registros from './components/registros/Registros.jsx'
import Vencimientos from './components/vencimientos/Vencimientos.jsx'
import { useUI } from './context/UI.jsx'
import { useUser } from './context/useUser.jsx'
import { useRealtimeEvents } from './hooks/useRealtimeEvents.js'

function App() {
  const { isAuthenticated, isLoading, setUser, clearUser, isManager } = useUser()
  const { openRequests } = useUI()
  const [requestToast, setRequestToast] = useState('')

  useEffect(() => {
    let active = true
    setUnauthorizedHandler(() => {
      clearUser()
    })

    authApi
      .me()
      .then((usuario) => {
        if (active) setUser(usuario)
      })
      .catch(() => {
        if (active) clearUser()
      })

    return () => {
      active = false
      setUnauthorizedHandler(null)
    }
  }, [setUser, clearUser])

  const handleRealtimeEvent = useCallback(
    (eventName, payload) => {
      if (eventName === 'solicitud.created' && isManager()) {
        setRequestToast(
          payload?.message || 'Tienes una nueva solicitud de registro pendiente.'
        )
      }
    },
    [isManager]
  )

  useRealtimeEvents(isAuthenticated, handleRealtimeEvent)

  if (isLoading) {
    return (
      <Box
        sx={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          height: '100vh',
          width: '100vw',
          bgcolor: 'background.default'
        }}
      >
        <CircularProgress />
      </Box>
    )
  }

  return (
    <Box
      sx={{
        display: 'flex',
        height: '100vh',
        width: '100vw',
        overflow: 'hidden',
        bgcolor: 'background.default'
      }}
    >
      {isAuthenticated && <SideNav />}

      <Box
        sx={{
          display: 'flex',
          flexDirection: 'column',
          flexGrow: 1,
          minWidth: 0,
          height: '100vh',
          overflow: 'hidden'
        }}
      >
        <header style={{ flex: '0 0 auto' }}>
          <Nav />
        </header>

        <Box
          component='main'
          sx={{
            flexGrow: 1,
            overflowY: 'auto',
            px: { xs: 1, sm: 2, md: 3 },
            pt: { xs: 1.5, md: 3 },
            pb: isAuthenticated ? { xs: 10, md: 4 } : 3
          }}
        >
          <Box
            sx={{
              width: '100%',
              maxWidth: isAuthenticated ? 1280 : '100%',
              height: isAuthenticated ? 'auto' : '100%',
              mx: 'auto'
            }}
          >
            <Routes>
              <Route
                index
                element={<Navigate to={isAuthenticated ? '/inventario' : '/iniciasesion'} replace />}
              />
              <Route
                path='/registrate'
                element={isAuthenticated ? <Navigate to='/inventario' replace /> : <SignUp />}
              />
              <Route
                path='/iniciasesion'
                element={isAuthenticated ? <Navigate to='/inventario' replace /> : <SignIn />}
              />
              <Route
                path='/inventario'
                element={isAuthenticated ? <Inventario /> : <Navigate to='/iniciasesion' replace />}
              />
              <Route
                path='/pedidos'
                element={isAuthenticated ? <Pedidos /> : <Navigate to='/iniciasesion' replace />}
              />
              <Route
                path='/vencimientos'
                element={isAuthenticated ? <Vencimientos /> : <Navigate to='/iniciasesion' replace />}
              />
              <Route
                path='/registros'
                element={isAuthenticated ? <Registros /> : <Navigate to='/iniciasesion' replace />}
              />
              <Route
                path='*'
                element={<Navigate to={isAuthenticated ? '/inventario' : '/iniciasesion'} replace />}
              />
            </Routes>
          </Box>
        </Box>

        {isAuthenticated && <BotNav />}

        <Snackbar
          open={Boolean(requestToast)}
          autoHideDuration={8000}
          onClose={() => setRequestToast('')}
          anchorOrigin={{ vertical: 'top', horizontal: 'right' }}
        >
          <Alert
            severity='info'
            variant='filled'
            onClose={() => setRequestToast('')}
            action={
              <Button
                color='inherit'
                size='small'
                onClick={() => {
                  setRequestToast('')
                  openRequests()
                }}
                sx={{ fontWeight: 700 }}
              >
                Ver
              </Button>
            }
            sx={{ width: '100%' }}
          >
            {requestToast}
          </Alert>
        </Snackbar>
      </Box>
    </Box>
  )
}

export default App
