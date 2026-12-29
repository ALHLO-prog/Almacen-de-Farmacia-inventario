import { useEffect, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import WarningAmberIcon from '@mui/icons-material/WarningAmber'
import {
  Alert,
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  Paper,
  Stack,
  TextField,
  Typography
} from '@mui/material'

function EditPedidoDialog({ pedido, open, onClose, updateCantidad, onSaved }) {
  const queryClient = useQueryClient()
  const [cantidad, setCantidad] = useState('')
  const [formError, setFormError] = useState('')

  useEffect(() => {
    if (pedido && open) {
      setCantidad(String(pedido.cantidad))
      setFormError('')
    }
  }, [pedido, open])

  const stockActual = pedido?.stock_actual ?? 0
  const parsedQty = Number(cantidad)
  const exceedsStock = Number.isInteger(parsedQty) && parsedQty > stockActual

  const handleClose = () => {
    setFormError('')
    onClose()
  }

  const handleUseStock = () => {
    if (stockActual > 0) {
      setCantidad(String(stockActual))
      setFormError('')
    }
  }

  const handleSave = async (e) => {
    e?.preventDefault()
    setFormError('')
    if (!pedido) return

    if (cantidad === '' || !Number.isInteger(parsedQty) || parsedQty <= 0) {
      setFormError('Ingresa una cantidad entera mayor a cero.')
      return
    }
    if (parsedQty === pedido.cantidad) {
      handleClose()
      return
    }

    try {
      await updateCantidad.mutateAsync({
        id: pedido.id,
        cantidad: parsedQty,
        expected_version: pedido.version
      })
      onSaved?.(`Cantidad actualizada a ${parsedQty} para ${pedido.nombre_medicamento}.`)
      handleClose()
    } catch (err) {
      if (err?.status === 409) {
        queryClient.invalidateQueries({ queryKey: ['pedidos'] })
      }
      setFormError(err?.message || 'No se pudo actualizar la cantidad del pedido.')
    }
  }

  return (
    <Dialog open={open} onClose={handleClose} fullWidth maxWidth='xs'>
      <DialogTitle sx={{ fontWeight: 700 }}>Editar cantidad del pedido</DialogTitle>
      <Box component='form' onSubmit={handleSave}>
        <DialogContent dividers>
          <Stack spacing={2}>
            {formError && <Alert severity='error'>{formError}</Alert>}

            {pedido && (
              <Paper variant='outlined' sx={{ overflow: 'hidden' }}>
                <Stack direction='row' justifyContent='space-between' sx={{ px: 2, py: 1.25 }}>
                  <Typography variant='body2' color='text.secondary'>
                    Medicamento
                  </Typography>
                  <Typography variant='body2' sx={{ fontWeight: 600 }}>
                    {pedido.nombre_medicamento}
                  </Typography>
                </Stack>
                <Divider />
                <Stack direction='row' justifyContent='space-between' sx={{ px: 2, py: 1.25 }}>
                  <Typography variant='body2' color='text.secondary'>
                    Lote
                  </Typography>
                  <Typography variant='body2' sx={{ fontWeight: 600 }}>
                    {pedido.codigo_lote}
                  </Typography>
                </Stack>
                <Divider />
                <Stack direction='row' justifyContent='space-between' sx={{ px: 2, py: 1.25 }}>
                  <Typography variant='body2' color='text.secondary'>
                    Stock disponible
                  </Typography>
                  <Typography
                    variant='body2'
                    sx={{
                      fontWeight: 700,
                      color: stockActual === 0 ? 'error.main' : 'text.primary'
                    }}
                  >
                    {stockActual}
                  </Typography>
                </Stack>
              </Paper>
            )}

            {stockActual === 0 && (
              <Alert severity='error' icon={<WarningAmberIcon fontSize='small' />}>
                Este lote se quedó sin stock (0 disponible). No se podrá aceptar hasta reponer stock o rechazar el pedido.
              </Alert>
            )}

            {stockActual > 0 && exceedsStock && (
              <Alert
                severity='warning'
                action={
                  <Button color='inherit' size='small' onClick={handleUseStock}>
                    Usar {stockActual}
                  </Button>
                }
              >
                La cantidad supera el stock disponible ({stockActual}).
              </Alert>
            )}

            <TextField
              autoFocus
              required
              fullWidth
              label='Cantidad a llevar a farmacia'
              type='number'
              slotProps={{ htmlInput: { min: 1, step: 1 } }}
              value={cantidad}
              onChange={(e) => {
                setCantidad(e.target.value)
                setFormError('')
              }}
            />
          </Stack>
        </DialogContent>
        <DialogActions sx={{ justifyContent: 'space-between', px: 2.5, py: 2 }}>
          <Button type='submit' variant='contained' disabled={updateCantidad.isPending}>
            {updateCantidad.isPending ? 'Guardando...' : 'Guardar'}
          </Button>
          <Button
            type='button'
            variant='outlined'
            color='error'
            onClick={handleClose}
            disabled={updateCantidad.isPending}
          >
            Cancelar
          </Button>
        </DialogActions>
      </Box>
    </Dialog>
  )
}

export default EditPedidoDialog
