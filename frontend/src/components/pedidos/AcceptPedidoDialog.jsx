import { useMemo, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import CheckCircleOutlinedIcon from '@mui/icons-material/CheckCircleOutlined'
import WarningAmberIcon from '@mui/icons-material/WarningAmber'
import {
  Alert,
  Box,
  Button,
  Chip,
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

function AcceptPedidoDialog({ pedidos, open, onClose, acceptBulk, onAccepted }) {
  const queryClient = useQueryClient()
  const [nota, setNota] = useState('')
  const [formError, setFormError] = useState('')

  // Compute aggregate outgoing quantity per lote so multiple lines sharing a lote cannot exceed stock.
  const loteSummary = useMemo(() => {
    const map = new Map()
    for (const p of pedidos) {
      const current = map.get(p.lote_id) || {
        lote_id: p.lote_id,
        codigo_lote: p.codigo_lote,
        nombre_medicamento: p.nombre_medicamento,
        stock_actual: p.stock_actual,
        total_salida: 0,
        items: 0
      }
      current.total_salida += p.cantidad
      current.items += 1
      map.set(p.lote_id, current)
    }
    return Array.from(map.values()).map((entry) => ({
      ...entry,
      stock_resultante: entry.stock_actual - entry.total_salida
    }))
  }, [pedidos])

  const insufficientLotes = loteSummary.filter((l) => l.stock_resultante < 0)
  const hasInsufficientStock = insufficientLotes.length > 0

  const handleClose = () => {
    setNota('')
    setFormError('')
    onClose()
  }

  const handleConfirm = async () => {
    setFormError('')
    if (pedidos.length === 0 || hasInsufficientStock) return

    const trimmedNota = nota.trim()
    const movimientos = pedidos.map((p) => ({
      id: p.id,
      expected_pedido_version: p.version,
      expected_lote_version: p.lote_version,
      entrada: 0,
      salida: p.cantidad,
      nota: trimmedNota
    }))

    try {
      await acceptBulk.mutateAsync(movimientos)
      const count = pedidos.length
      setNota('')
      onAccepted?.(
        count === 1
          ? 'Pedido aceptado. Stock actualizado y salida registrada.'
          : `${count} pedidos aceptados. Stock actualizado y salidas registradas.`
      )
      onClose()
    } catch (err) {
      if (err?.status === 409) {
        queryClient.invalidateQueries({ queryKey: ['pedidos'] })
        queryClient.invalidateQueries({ queryKey: ['lotes'] })
      }
      setFormError(err?.message || 'No se pudo aceptar el pedido.')
    }
  }

  return (
    <Dialog open={open} onClose={handleClose} fullWidth maxWidth='sm'>
      <DialogTitle sx={{ fontWeight: 700, display: 'flex', alignItems: 'center', gap: 1 }}>
        <CheckCircleOutlinedIcon color='primary' />
        {`Aceptar pedido (${pedidos.length})`}
      </DialogTitle>
      <DialogContent dividers>
        <Stack spacing={2}>
          {formError && <Alert severity='error'>{formError}</Alert>}

          {hasInsufficientStock ? (
            <Alert severity='error' icon={<WarningAmberIcon fontSize='small' />}>
              Hay lotes sin stock suficiente para completar este pedido. Ajusta la cantidad con el botón de editar antes de aceptar.
            </Alert>
          ) : (
            <Typography variant='body2' color='text.secondary'>
              Se descontarán las siguientes cantidades de cada lote y se generará automáticamente el registro de salida.
            </Typography>
          )}

          <Paper variant='outlined' sx={{ overflow: 'hidden' }}>
            {loteSummary.map((item, idx) => {
              const invalid = item.stock_resultante < 0
              return (
                <Box key={item.lote_id}>
                  {idx > 0 && <Divider />}
                  <Stack
                    direction={{ xs: 'column', sm: 'row' }}
                    spacing={1}
                    alignItems={{ xs: 'flex-start', sm: 'center' }}
                    justifyContent='space-between'
                    sx={{ px: 2, py: 1.25 }}
                  >
                    <Box sx={{ minWidth: 0 }}>
                      <Typography variant='body2' sx={{ fontWeight: 600 }}>
                        {item.nombre_medicamento}
                      </Typography>
                      <Typography variant='caption' color='text.secondary'>
                        {`Lote ${item.codigo_lote}${item.items > 1 ? ` · ${item.items} líneas` : ''}`}
                      </Typography>
                    </Box>
                    <Stack direction='row' spacing={1} alignItems='center' sx={{ flexShrink: 0 }}>
                      <Chip
                        size='small'
                        label={`-${item.total_salida}`}
                        color={invalid ? 'error' : 'primary'}
                        variant='outlined'
                        sx={{ fontWeight: 700 }}
                      />
                      <Typography
                        variant='body2'
                        sx={{
                          fontWeight: 600,
                          color: invalid ? 'error.main' : 'text.primary'
                        }}
                      >
                        {`${item.stock_actual} → ${item.stock_resultante}`}
                      </Typography>
                    </Stack>
                  </Stack>
                </Box>
              )
            })}
          </Paper>

          <TextField
            label='Nota de salida (opcional)'
            placeholder='Ej. Entrega a farmacia turno mañana'
            fullWidth
            multiline
            maxRows={3}
            slotProps={{ htmlInput: { maxLength: 500 } }}
            helperText='Si la dejas vacía, se registrará como "Salida por pedido #ID".'
            value={nota}
            onChange={(e) => setNota(e.target.value)}
          />
        </Stack>
      </DialogContent>
      <DialogActions sx={{ justifyContent: 'space-between', px: 2.5, py: 2 }}>
        <Button
          variant='contained'
          color='success'
          startIcon={<CheckCircleOutlinedIcon />}
          onClick={handleConfirm}
          disabled={acceptBulk.isPending || hasInsufficientStock || pedidos.length === 0}
        >
          {acceptBulk.isPending ? 'Procesando...' : 'Confirmar y descontar'}
        </Button>
        <Button
          variant='outlined'
          color='error'
          onClick={handleClose}
          disabled={acceptBulk.isPending}
        >
          Cancelar
        </Button>
      </DialogActions>
    </Dialog>
  )
}

export default AcceptPedidoDialog
