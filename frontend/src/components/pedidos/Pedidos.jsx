import { useMemo, useState } from 'react'
import CheckCircleOutlinedIcon from '@mui/icons-material/CheckCircleOutlined'
import Alert from '@mui/material/Alert'
import Box from '@mui/material/Box'
import Button from '@mui/material/Button'
import Chip from '@mui/material/Chip'
import Dialog from '@mui/material/Dialog'
import DialogActions from '@mui/material/DialogActions'
import DialogContent from '@mui/material/DialogContent'
import DialogTitle from '@mui/material/DialogTitle'
import Paper from '@mui/material/Paper'
import Snackbar from '@mui/material/Snackbar'
import Stack from '@mui/material/Stack'
import Typography from '@mui/material/Typography'
import AcceptPedidoDialog from './AcceptPedidoDialog.jsx'
import CompletadoTabla from './CompletadoTabla.jsx'
import EditPedidoDialog from './EditPedidoDialog.jsx'
import PendienteTabla from './PendienteTabla.jsx'
import { useReqQuery } from '../../Queries/reqQuery.jsx'
import { useUser } from '../../context/useUser.jsx'

const EMPTY_SELECTION = { type: 'include', ids: new Set() }

function getSelectedRows(rows, selectionModel) {
  if (!selectionModel) return []
  if (selectionModel.type === 'exclude') {
    return rows.filter((row) => !selectionModel.ids.has(row.id))
  }
  return rows.filter((row) => selectionModel.ids.has(row.id))
}

function Pedidos() {
  const { isManager } = useUser()
  const canReject = isManager()
  const { data, isLoading, isError, error, updateCantidad, acceptBulk, rejectPedido } = useReqQuery()

  const [selectionModel, setSelectionModel] = useState(EMPTY_SELECTION)
  const [editingPedido, setEditingPedido] = useState(null)
  const [rejectingPedido, setRejectingPedido] = useState(null)
  const [rejectError, setRejectError] = useState('')
  const [acceptOpen, setAcceptOpen] = useState(false)
  const [successMsg, setSuccessMsg] = useState('')

  const pedidos = Array.isArray(data) ? data : []
  const pendientes = useMemo(
    () => pedidos.filter((pedido) => pedido.estado === 'pendiente'),
    [pedidos]
  )
  const completados = useMemo(
    () => pedidos.filter((pedido) => pedido.estado === 'completado'),
    [pedidos]
  )

  const selectedPedidos = useMemo(
    () => getSelectedRows(pendientes, selectionModel),
    [pendientes, selectionModel]
  )

  const handleAccepted = (msg) => {
    setSelectionModel(EMPTY_SELECTION)
    setSuccessMsg(msg)
  }

  const handleConfirmReject = async () => {
    if (!rejectingPedido) return
    setRejectError('')
    try {
      await rejectPedido.mutateAsync({
        id: rejectingPedido.id,
        expected_version: rejectingPedido.version
      })
      setSelectionModel(EMPTY_SELECTION)
      setSuccessMsg(`Pedido de ${rejectingPedido.nombre_medicamento} rechazado.`)
      setRejectingPedido(null)
    } catch (err) {
      setRejectError(err?.message || 'No se pudo rechazar el pedido.')
    }
  }

  return (
    <Box sx={{ width: '100%' }}>
      {isError && (
        <Alert severity='error' sx={{ mb: 2 }}>
          {error?.message || 'Error al cargar los pedidos.'}
        </Alert>
      )}

      <Box
        sx={{
          display: 'grid',
          gridTemplateColumns: { xs: '1fr', lg: '1.25fr 1fr' },
          gap: { xs: 2, md: 3 },
          alignItems: 'start'
        }}
      >
        <Paper variant='outlined' sx={{ overflow: 'hidden', bgcolor: 'background.paper' }}>
          <Stack
            direction={{ xs: 'column', sm: 'row' }}
            spacing={1}
            alignItems={{ xs: 'stretch', sm: 'center' }}
            justifyContent='space-between'
            sx={{ px: 2, py: 1.5, borderBottom: '1px solid #e5e7eb' }}
          >
            <Stack direction='row' spacing={1} alignItems='center'>
              <Typography variant='subtitle1' sx={{ fontWeight: 700 }}>
                Pendientes
              </Typography>
              <Chip
                label={pendientes.length}
                size='small'
                color={pendientes.length > 0 ? 'warning' : 'default'}
                sx={{ fontWeight: 700 }}
              />
            </Stack>
            <Button
              variant='contained'
              color='success'
              size='small'
              startIcon={<CheckCircleOutlinedIcon />}
              disabled={selectedPedidos.length === 0}
              onClick={() => setAcceptOpen(true)}
            >
              {selectedPedidos.length > 0
                ? `Aceptar pedido (${selectedPedidos.length})`
                : 'Aceptar pedido'}
            </Button>
          </Stack>
          <PendienteTabla
            data={pendientes}
            isLoading={isLoading}
            selectionModel={selectionModel}
            onSelectionModelChange={setSelectionModel}
            onEditPedido={(row) => setEditingPedido(row)}
            onRejectPedido={(row) => {
              setRejectError('')
              setRejectingPedido(row)
            }}
            canReject={canReject}
          />
        </Paper>

        <Paper variant='outlined' sx={{ overflow: 'hidden', bgcolor: 'background.paper' }}>
          <Stack
            direction='row'
            alignItems='center'
            justifyContent='space-between'
            sx={{ px: 2, py: 1.5, borderBottom: '1px solid #e5e7eb' }}
          >
            <Typography variant='subtitle1' sx={{ fontWeight: 700 }}>
              Completados
            </Typography>
            <Chip
              label={completados.length}
              size='small'
              color={completados.length > 0 ? 'success' : 'default'}
              sx={{ fontWeight: 700 }}
            />
          </Stack>
          <CompletadoTabla data={completados} isLoading={isLoading} />
        </Paper>
      </Box>

      <EditPedidoDialog
        pedido={editingPedido}
        open={Boolean(editingPedido)}
        onClose={() => setEditingPedido(null)}
        updateCantidad={updateCantidad}
        onSaved={(msg) => setSuccessMsg(msg)}
      />

      <AcceptPedidoDialog
        pedidos={selectedPedidos}
        open={acceptOpen}
        onClose={() => setAcceptOpen(false)}
        acceptBulk={acceptBulk}
        onAccepted={handleAccepted}
      />

      <Dialog
        open={Boolean(rejectingPedido)}
        onClose={() => setRejectingPedido(null)}
        fullWidth
        maxWidth='xs'
      >
        <DialogTitle sx={{ fontWeight: 700 }}>Rechazar pedido</DialogTitle>
        <DialogContent dividers>
          {rejectError && (
            <Alert severity='error' sx={{ mb: 2 }}>
              {rejectError}
            </Alert>
          )}
          <Typography variant='body2'>
            {rejectingPedido
              ? `¿Deseas rechazar el pedido de ${rejectingPedido.nombre_medicamento} (lote ${rejectingPedido.codigo_lote}, cantidad ${rejectingPedido.cantidad})?`
              : ''}
          </Typography>
          <Typography variant='caption' color='text.secondary' sx={{ display: 'block', mt: 1 }}>
            No se descontará nada del inventario.
          </Typography>
        </DialogContent>
        <DialogActions sx={{ justifyContent: 'space-between', px: 2.5, py: 2 }}>
          <Button
            variant='contained'
            color='error'
            onClick={handleConfirmReject}
            disabled={rejectPedido.isPending}
          >
            {rejectPedido.isPending ? 'Rechazando...' : 'Sí, rechazar'}
          </Button>
          <Button
            variant='outlined'
            onClick={() => setRejectingPedido(null)}
            disabled={rejectPedido.isPending}
          >
            Cancelar
          </Button>
        </DialogActions>
      </Dialog>

      <Snackbar
        open={Boolean(successMsg)}
        autoHideDuration={4000}
        onClose={() => setSuccessMsg('')}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'center' }}
      >
        <Alert
          onClose={() => setSuccessMsg('')}
          severity='success'
          variant='filled'
          sx={{ width: '100%' }}
        >
          {successMsg}
        </Alert>
      </Snackbar>
    </Box>
  )
}

export default Pedidos
