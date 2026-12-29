import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import LocalPharmacyIcon from '@mui/icons-material/LocalPharmacy'
import Alert from '@mui/material/Alert'
import Box from '@mui/material/Box'
import Button from '@mui/material/Button'
import CircularProgress from '@mui/material/CircularProgress'
import Paper from '@mui/material/Paper'
import TextField from '@mui/material/TextField'
import Typography from '@mui/material/Typography'
import { useAuthMutations } from '../../Queries/authQuery.jsx'
import { useUser } from '../../context/useUser.jsx'

function SignIn() {
  const navigate = useNavigate()
  const { setUser } = useUser()
  const { loginStart, setupPassword, login } = useAuthMutations()

  const [step, setStep] = useState('ci') // 'ci' | 'setup' | 'password'
  const [ci, setCi] = useState('')
  const [password, setPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [errorMsg, setErrorMsg] = useState('')

  const isBusy = loginStart.isPending || setupPassword.isPending || login.isPending

  const parseCI = () => {
    const cleaned = ci.trim()
    if (!/^\d+$/.test(cleaned)) return null
    const parsed = Number(cleaned)
    return Number.isSafeInteger(parsed) && parsed > 0 ? parsed : null
  }

  const handleCheckCI = async (e) => {
    e.preventDefault()
    setErrorMsg('')
    const ciNumber = parseCI()
    if (!ciNumber) {
      setErrorMsg('Ingresa una cédula válida (solo números).')
      return
    }

    try {
      const result = await loginStart.mutateAsync(ciNumber)
      setPassword('')
      setConfirmPassword('')
      setStep(result.status === 'needs_password_setup' ? 'setup' : 'password')
    } catch (err) {
      setErrorMsg(err?.message || 'No se pudo verificar la cédula.')
    }
  }

  const handleSetupPassword = async (e) => {
    e.preventDefault()
    setErrorMsg('')
    const ciNumber = parseCI()
    if (!ciNumber) {
      setStep('ci')
      return
    }
    if (password.length < 8) {
      setErrorMsg('La contraseña debe tener al menos 8 caracteres.')
      return
    }
    if (password !== confirmPassword) {
      setErrorMsg('Las contraseñas no coinciden.')
      return
    }

    try {
      const usuario = await setupPassword.mutateAsync({ ci: ciNumber, password })
      setUser(usuario)
      navigate('/inventario', { replace: true })
    } catch (err) {
      setErrorMsg(err?.message || 'No se pudo crear la contraseña.')
    }
  }

  const handleLogin = async (e) => {
    e.preventDefault()
    setErrorMsg('')
    const ciNumber = parseCI()
    if (!ciNumber) {
      setStep('ci')
      return
    }
    if (!password) {
      setErrorMsg('Ingresa tu contraseña.')
      return
    }

    try {
      const usuario = await login.mutateAsync({ ci: ciNumber, password })
      setUser(usuario)
      navigate('/inventario', { replace: true })
    } catch (err) {
      setErrorMsg(err?.message || 'No se pudo iniciar sesión.')
    }
  }

  const resetToCI = () => {
    setStep('ci')
    setPassword('')
    setConfirmPassword('')
    setErrorMsg('')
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
            Iniciar Sesión
          </Typography>
          <Typography variant='body2' color='text.secondary' sx={{ textAlign: 'center' }}>
            {step === 'ci' && 'Ingresa tu cédula de identidad para continuar.'}
            {step === 'setup' && 'Tu cuenta fue aprobada. Crea una contraseña para tu primer ingreso.'}
            {step === 'password' && `Cédula: ${ci}`}
          </Typography>
        </Box>

        {errorMsg && (
          <Alert severity='error' sx={{ mb: 2.5 }}>
            {errorMsg}
          </Alert>
        )}

        {step === 'ci' && (
          <Box component='form' onSubmit={handleCheckCI} sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField
              type='text'
              inputMode='numeric'
              id='ci'
              label='Cédula de Identidad'
              name='ci'
              value={ci}
              onChange={(e) => setCi(e.target.value)}
              autoFocus
              required
              fullWidth
            />
            <Button type='submit' variant='contained' color='primary' size='large' disabled={isBusy}>
              {isBusy ? <CircularProgress size={22} color='inherit' /> : 'Continuar'}
            </Button>
            <Button component={Link} to='/registrate' variant='text' size='small'>
              ¿No tienes cuenta? Solicitar registro
            </Button>
          </Box>
        )}

        {step === 'setup' && (
          <Box component='form' onSubmit={handleSetupPassword} sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField
              type='password'
              id='new-password'
              label='Nueva contraseña (mín. 8 caracteres)'
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoFocus
              required
              fullWidth
            />
            <TextField
              type='password'
              id='confirm-password'
              label='Confirmar contraseña'
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              required
              fullWidth
            />
            <Button type='submit' variant='contained' color='primary' size='large' disabled={isBusy}>
              {isBusy ? <CircularProgress size={22} color='inherit' /> : 'Guardar y entrar'}
            </Button>
            <Button type='button' variant='text' size='small' onClick={resetToCI} disabled={isBusy}>
              Cambiar cédula
            </Button>
          </Box>
        )}

        {step === 'password' && (
          <Box component='form' onSubmit={handleLogin} sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField
              type='password'
              id='password'
              label='Contraseña'
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoFocus
              required
              fullWidth
            />
            <Button type='submit' variant='contained' color='primary' size='large' disabled={isBusy}>
              {isBusy ? <CircularProgress size={22} color='inherit' /> : 'Entrar'}
            </Button>
            <Button type='button' variant='text' size='small' onClick={resetToCI} disabled={isBusy}>
              Cambiar cédula
            </Button>
          </Box>
        )}
      </Paper>
    </Box>
  )
}

export default SignIn
