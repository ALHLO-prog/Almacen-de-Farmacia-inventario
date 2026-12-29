import { useState } from 'react'
import CheckIcon from '@mui/icons-material/Check'
import CloseIcon from '@mui/icons-material/Close'
import DeleteOutlineIcon from '@mui/icons-material/DeleteOutlined'
import HowToRegOutlinedIcon from '@mui/icons-material/HowToRegOutlined'
import {
  Alert,
  Box,
  Button,
  Chip,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  FormControl,
  IconButton,
  InputLabel,
  MenuItem,
  Paper,
  Select,
  Stack,
  Typography
} from '@mui/material'
import { useRequestsQuery } from '../Queries/authQuery.jsx'
import { useUser } from '../context/useUser.jsx'

function formatFecha(iso) {
  if (!iso) return ''
  const parsed = new Date(iso)
  if (Number.isNaN(parsed.getTime())) return String(iso)
  return parsed.toLocaleString('es-ES', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit'
  })
}

function SolicitudesDialog({ open, onClose }) {
  const { user, isManager } = useUser()
  const canManage = isManager()
  const isJefe = user?.cargo === 'jefe_almacen'

  const { data: solicitudes, isLoading, isError, error, approve, reject } = useRequestsQuery(canManage)
  const [roleByCI, setRoleByCI] = useState({})
  const [activeCI, setActiveCI] = useState(null)
  const [feedback, setFeedback] = useState(null) // { severity, message }

  const getRoleFor = (ci) => roleByCI[ci] || 'personal'

  const handleRoleChange = (ci, cargo) => {
    setRoleByCI((prev) => ({ ...prev, [ci]: cargo }))
  }

  const handleApprove = async (sol) => {
    setFeedback(null)
    setActiveCI(sol.ci)
    try {
      await approve.mutateAsync({ ci: sol.ci, cargo: getRoleFor(sol.ci) })
      setFeedback({
        severity: 'success',
        message: `Solicitud aprobada para ${sol.nombre}. Creará su contraseña en su primer ingreso.`
      })
    } catch (err) {
      setFeedback({
        severity: 'error',
        message: err?.message || 'No se pudo aprobar la solicitud.'
      })
    } finally {
      setActiveCI(null)
    }
  }

  const handleReject = async (sol) => {
    setFeedback(null)
    setActiveCI(sol.ci)
    try {
      await reject.mutateAsync(sol.ci)
      setFeedback({
        severity: 'info',
        message: `Solicitud de ${sol.nombre} rechazada.`
      })
    } catch (err) {
      setFeedback({
        severity: 'error',
        message: err?.message || 'No se pudo rechazar la solicitud.'
      })
    } finally {
      setActiveCI(null)
    }
  }

  const handleClose = () => {
    setFeedback(null)
    onClose()
  }

  return (
    <Dialog open={open} onClose={handleClose} fullWidth maxWidth='sm'>
      <DialogTitle
        sx={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: 1,
          fontWeight: 700
        }}
      >
        <Stack direction='row' spacing={1} alignItems='center'>
          <HowToRegOutlinedIcon color='primary' />
          <span>Solicitudes de registro</span>
          <Chip
            size='small'
            label={solicitudes.length}
            color={solicitudes.length > 0 ? 'warning' : 'default'}
            sx={{ fontWeight: 700 }}
          />
        </Stack>
        <IconButton size='small' onClick={handleClose} aria-label='Cerrar'>
          <CloseIcon fontSize='small' />
        </IconButton>
      </DialogTitle>

      <DialogContent dividers>
        <Stack spacing={2}>
          {feedback && (
            <Alert severity={feedback.severity} onClose={() => setFeedback(null)}>
              {feedback.message}
            </Alert>
          )}
          {isError && (
            <Alert severity='error'>
              {error?.message || 'Error al cargar las solicitudes.'}
            </Alert>
          )}

          {isLoading ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', py: 4 }}>
              <CircularProgress size={28} />
            </Box>
          ) : solicitudes.length === 0 ? (
            <Box sx={{ textAlign: 'center', py: 4 }}>
              <Typography variant='body2' color='text.secondary'>
                No hay solicitudes pendientes en este momento.
              </Typography>
            </Box>
          ) : (
            <Paper variant='outlined' sx={{ overflow: 'hidden' }}>
              {solicitudes.map((sol, idx) => {
                const isRowBusy = activeCI === sol.ci && (approve.isPending || reject.isPending)
                return (
                  <Box key={sol.id}>
                    {idx > 0 && <Divider />}
                    <Box sx={{ p: 2, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
                      <Stack
                        direction={{ xs: 'column', sm: 'row' }}
                        spacing={1}
                        justifyContent='space-between'
                        alignItems={{ xs: 'flex-start', sm: 'center' }}
                      >
                        <Box sx={{ minWidth: 0 }}>
                          <Typography variant='subtitle2' sx={{ fontWeight: 700 }}>
                            {sol.nombre}
                          </Typography>
                          <Typography variant='caption' color='text.secondary'>
                            {`CI: ${sol.ci} · ${formatFecha(sol.created_at)}`}
                          </Typography>
                        </Box>
                        <FormControl size='small' sx={{ minWidth: 155 }}>
                          <InputLabel id={`cargo-${sol.ci}`}>Cargo</InputLabel>
                          <Select
                            labelId={`cargo-${sol.ci}`}
                            label='Cargo'
                            value={getRoleFor(sol.ci)}
                            onChange={(e) => handleRoleChange(sol.ci, e.target.value)}
                            disabled={isRowBusy}
                          >
                            <MenuItem value='personal'>Personal</MenuItem>
                            <MenuItem value='asistente'>Asistente</MenuItem>
                            {isJefe && <MenuItem value='jefe_almacen'>Jefe de almacén</MenuItem>}
                          </Select>
                        </FormControl>
                      </Stack>

                      <Stack direction='row' spacing={1} justifyContent='flex-end'>
                        <Button
                          size='small'
                          variant='contained'
                          color='success'
                          startIcon={<CheckIcon fontSize='small' />}
                          disabled={isRowBusy}
                          onClick={() => handleApprove(sol)}
                        >
                          Aceptar
                        </Button>
                        <Button
                          size='small'
                          variant='outlined'
                          color='error'
                          startIcon={<DeleteOutlineIcon fontSize='small' />}
                          disabled={isRowBusy}
                          onClick={() => handleReject(sol)}
                        >
                          Rechazar
                        </Button>
                      </Stack>
                    </Box>
                  </Box>
                )
              })}
            </Paper>
          )}
        </Stack>
      </DialogContent>

      <DialogActions sx={{ px: 2.5, py: 1.5 }}>
        <Button variant='outlined' onClick={handleClose}>
          Cerrar
        </Button>
      </DialogActions>
    </Dialog>
  )
}

export default SolicitudesDialog
