import { useState } from 'react'
import { Link } from 'react-router-dom'
import LocalPharmacyIcon from '@mui/icons-material/LocalPharmacy'
import Alert from '@mui/material/Alert'
import Box from '@mui/material/Box'
import Button from '@mui/material/Button'
import CircularProgress from '@mui/material/CircularProgress'
import Paper from '@mui/material/Paper'
import TextField from '@mui/material/TextField'
import Typography from '@mui/material/Typography'
import { useAuthMutations } from '../../Queries/authQuery.jsx'

function SignUp() {
  const { requestAccount } = useAuthMutations()
  const [nombre, setNombre] = useState('')
  const [ci, setCi] = useState('')
  const [errorMsg, setErrorMsg] = useState('')
  const [successMsg, setSuccessMsg] = useState('')

  const handleSubmit = async (e) => {
    e.preventDefault()
    setErrorMsg('')
    setSuccessMsg('')

    const trimmedName = nombre.trim()
    const cleanedCI = ci.trim()
    if (!trimmedName) {
      setErrorMsg('Ingresa tu nombre y apellido.')
      return
    }
    if (!/^\d+$/.test(cleanedCI) || Number(cleanedCI) <= 0) {
      setErrorMsg('Ingresa una cédula válida (solo números).')
      return
    }

    try {
      const res = await requestAccount.mutateAsync({
        nombre: trimmedName,
        ci: Number(cleanedCI)
      })
      setSuccessMsg(res.mensaje)
      setNombre('')
      setCi('')
    } catch (err) {
      setErrorMsg(err?.message || 'No se pudo enviar la solicitud.')
    }
  }

  return (
    <Box
      sx={{
        display: 'flex',
        flexDirection: 'column',
        alignItems: 'center',
        justifyContent: 'center',
        minHeight: '100%',
        width: '100%',
        px: 1.5,
        py: 3
      }}
    >
      <Paper
        elevation={0}
        variant='outlined'
        sx={{
          width: '100%',
          maxWidth: 420,
          p: { xs: 3, sm: 4 },
          borderRadius: 3,
          boxShadow: { xs: 'none', sm: '0 4px 20px rgba(0, 0, 0, 0.05)' }
        }}
      >
        <Box sx={{ display: 'flex', flexDirection: 'column', alignItems: 'center', mb: 3 }}>
          <Box
            sx={{
              width: 48,
              height: 48,
              borderRadius: 2.5,
              bgcolor: 'primary.light',
              color: 'primary.main',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              mb: 1.5
            }}
          >
            <LocalPharmacyIcon />
          </Box>
          <Typography variant='h5' sx={{ fontWeight: 700, mb: 0.5 }}>
            Solicitar Registro
          </Typography>
          <Typography variant='body2' color='text.secondary' sx={{ textAlign: 'center' }}>
            Un jefe de almacén o asistente aprobará tu acceso. Crearás tu contraseña en el primer inicio de sesión.
          </Typography>
        </Box>

        {errorMsg && (
          <Alert severity='error' sx={{ mb: 2 }}>
            {errorMsg}
          </Alert>
        )}
        {successMsg && (
          <Alert severity='success' sx={{ mb: 2 }}>
            {successMsg}
          </Alert>
        )}

        <Box component='form' onSubmit={handleSubmit} sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
          <TextField
            type='text'
            id='nombre'
            label='Nombre y Apellido'
            name='nombre'
            value={nombre}
            onChange={(e) => setNombre(e.target.value)}
            required
            fullWidth
          />
          <TextField
            type='text'
            inputMode='numeric'
            id='ci'
            label='Cédula de Identidad'
            name='ci'
            value={ci}
            onChange={(e) => setCi(e.target.value)}
            required
            fullWidth
          />
          <Button type='submit' variant='contained' color='primary' size='large' disabled={requestAccount.isPending}>
            {requestAccount.isPending ? <CircularProgress size={22} color='inherit' /> : 'Enviar solicitud'}
          </Button>
          <Button component={Link} to='/iniciasesion' variant='text' size='small'>
            ¿Ya tienes acceso? Iniciar sesión
          </Button>
        </Box>
      </Paper>
    </Box>
  )
}

export default SignUp
