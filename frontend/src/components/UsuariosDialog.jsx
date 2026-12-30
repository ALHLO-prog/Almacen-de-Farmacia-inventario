import { useState } from 'react'
import CloseIcon from '@mui/icons-material/Close'
import GroupOutlinedIcon from '@mui/icons-material/GroupOutlined'
import LockResetIcon from '@mui/icons-material/LockReset'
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
import { useUsersQuery } from '../Queries/userQuery.jsx'
import { useUser } from '../context/useUser.jsx'
import { getRoleLabel } from '../utils/roles.js'

function UsuariosDialog({ open, onClose }) {
  const { user: currentUser, isManager } = useUser()
  const isJefe = currentUser?.cargo === 'jefe_almacen'
  const canViewUsers = isManager()

  const { data: usuarios, isLoading, isError, error, updateUser, resetPassword } = useUsersQuery(
    open && canViewUsers
  )
  const [busyCI, setBusyCI] = useState(null)
  const [confirmResetUser, setConfirmResetUser] = useState(null)
  const [feedback, setFeedback] = useState(null) // { severity, message }

  const handleRoleChange = async (target, newCargo) => {
    if (target.cargo === newCargo) return
    setFeedback(null)
    setBusyCI(target.ci)
    try {
      await updateUser.mutateAsync({ ci: target.ci, cargo: newCargo })
      setFeedback({ severity: 'success', message: `Cargo actualizado para ${target.nombre}.` })
    } catch (err) {
      setFeedback({ severity: 'error', message: err?.message || 'No se pudo cambiar el cargo.' })
    } finally {
      setBusyCI(null)
    }
  }

  const handleToggleActive = async (target) => {
    setFeedback(null)
    setBusyCI(target.ci)
    try {
      await updateUser.mutateAsync({ ci: target.ci, activo: !target.activo })
      setFeedback({
        severity: 'success',
        message: target.activo
          ? `${target.nombre} ha sido deshabilitado y sus sesiones fueron cerradas.`
          : `${target.nombre} ha sido reactivado.`
      })
    } catch (err) {
      setFeedback({ severity: 'error', message: err?.message || 'No se pudo actualizar el estado.' })
    } finally {
      setBusyCI(null)
    }
  }

  const handleConfirmReset = async () => {
    if (!confirmResetUser) return
    const target = confirmResetUser
    setFeedback(null)
    setBusyCI(target.ci)
    try {
      const res = await resetPassword.mutateAsync(target.ci)
      setFeedback({ severity: 'success', message: res.mensaje })
      setConfirmResetUser(null)
    } catch (err) {
      setFeedback({
        severity: 'error',
        message: err?.message || 'No se pudo resetear la contraseña.'
      })
      setConfirmResetUser(null)
    } finally {
      setBusyCI(null)
    }
  }

  const handleClose = () => {
    setFeedback(null)
    setConfirmResetUser(null)
    onClose()
  }

  return (
    <>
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
            <GroupOutlinedIcon color='primary' />
            <span>Personal del almacén</span>
            <Chip size='small' label={usuarios.length} sx={{ fontWeight: 700 }} />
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
                {error?.message || 'Error al cargar la lista de personal.'}
              </Alert>
            )}

            {isLoading ? (
              <Box sx={{ display: 'flex', justifyContent: 'center', py: 4 }}>
                <CircularProgress size={28} />
              </Box>
            ) : usuarios.length === 0 ? (
              <Box sx={{ textAlign: 'center', py: 4 }}>
                <Typography variant='body2' color='text.secondary'>
                  No hay usuarios registrados.
                </Typography>
              </Box>
            ) : (
              <Paper variant='outlined' sx={{ overflow: 'hidden' }}>
                {usuarios.map((u, idx) => {
                  const isRowBusy =
                    busyCI === u.ci && (updateUser.isPending || resetPassword.isPending)
                  const isSelf = currentUser?.ci === u.ci

                  return (
                    <Box key={u.ci}>
                      {idx > 0 && <Divider />}
                      <Box sx={{ p: 2, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
                        <Stack
                          direction={{ xs: 'column', sm: 'row' }}
                          spacing={1}
                          justifyContent='space-between'
                          alignItems={{ xs: 'flex-start', sm: 'center' }}
                        >
                          <Box sx={{ minWidth: 0 }}>
                            <Stack direction='row' spacing={1} alignItems='center'>
                              <Typography variant='subtitle2' sx={{ fontWeight: 700 }}>
                                {u.nombre}
                              </Typography>
                              {isSelf && <Chip size='small' label='Tú' color='primary' variant='outlined' />}
                              <Chip
                                size='small'
                                label={u.activo ? 'Activo' : 'Inactivo'}
                                color={u.activo ? 'success' : 'default'}
                                variant='outlined'
                              />
                            </Stack>
                            <Typography variant='caption' color='text.secondary'>
                              {`CI: ${u.ci}`}
                            </Typography>
                          </Box>

                          {isJefe ? (
                            <FormControl size='small' sx={{ minWidth: 155 }}>
                              <InputLabel id={`user-role-${u.ci}`}>Cargo</InputLabel>
                              <Select
                                labelId={`user-role-${u.ci}`}
                                label='Cargo'
                                value={u.cargo}
                                disabled={isRowBusy}
                                onChange={(e) => handleRoleChange(u, e.target.value)}
                              >
                                <MenuItem value='personal'>Personal</MenuItem>
                                <MenuItem value='asistente'>Asistente</MenuItem>
                                <MenuItem value='jefe_almacen'>Jefe de almacén</MenuItem>
                              </Select>
                            </FormControl>
                          ) : (
                            <Chip
                              size='small'
                              label={getRoleLabel(u.cargo)}
                              variant='outlined'
                              sx={{ fontWeight: 600 }}
                            />
                          )}
                        </Stack>

                        {isJefe && (
                          <Stack direction='row' spacing={1} justifyContent='flex-end' flexWrap='wrap'>
                            {u.activo && (
                              <Button
                                size='small'
                                variant='outlined'
                                color='primary'
                                startIcon={<LockResetIcon fontSize='small' />}
                                disabled={isRowBusy}
                                onClick={() => setConfirmResetUser(u)}
                              >
                                Resetear contraseña
                              </Button>
                            )}
                            <Button
                              size='small'
                              variant='outlined'
                              color={u.activo ? 'error' : 'success'}
                              disabled={isRowBusy}
                              onClick={() => handleToggleActive(u)}
                            >
                              {u.activo ? 'Desactivar' : 'Reactivar'}
                            </Button>
                          </Stack>
                        )}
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

      <Dialog
        open={Boolean(confirmResetUser)}
        onClose={() => setConfirmResetUser(null)}
        fullWidth
        maxWidth='xs'
      >
        <DialogTitle sx={{ fontWeight: 700 }}>Resetear contraseña</DialogTitle>
        <DialogContent dividers>
          <Typography variant='body2'>
            {confirmResetUser
              ? `¿Deseas resetear la contraseña de ${confirmResetUser.nombre} (CI: ${confirmResetUser.ci})?`
              : ''}
          </Typography>
          <Typography variant='caption' color='text.secondary' sx={{ display: 'block', mt: 1 }}>
            Sus sesiones activas se cerrarán de inmediato y deberá crear una contraseña nueva al ingresar con su cédula.
          </Typography>
        </DialogContent>
        <DialogActions sx={{ justifyContent: 'space-between', px: 2.5, py: 2 }}>
          <Button
            variant='contained'
            color='primary'
            onClick={handleConfirmReset}
            disabled={resetPassword.isPending}
          >
            {resetPassword.isPending ? 'Reseteando...' : 'Sí, resetear'}
          </Button>
          <Button
            variant='outlined'
            color='error'
            onClick={() => setConfirmResetUser(null)}
            disabled={resetPassword.isPending}
          >
            Cancelar
          </Button>
        </DialogActions>
      </Dialog>
    </>
  )
}

export default UsuariosDialog
