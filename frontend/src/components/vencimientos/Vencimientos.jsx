import { useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import DeleteSweepOutlinedIcon from '@mui/icons-material/DeleteSweepOutlined'
import EventBusyIcon from '@mui/icons-material/EventBusy'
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
  Paper,
  Snackbar,
  Stack,
  TextField,
  Tooltip,
  Typography
} from '@mui/material'
import { DataGrid } from '@mui/x-data-grid'
import { registrosApi } from '../../api/endpoints.js'
import { useVencimientosQuery } from '../../Queries/lotQuery.jsx'

function formatFecha(raw) {
  if (!raw) return 'Sin fecha'
  const parts = String(raw).trim().slice(0, 10).split('-')
  if (parts.length !== 3) return String(raw)
  return `${parts[2]}/${parts[1]}/${parts[0]}`
}

function formatDiasLabel(dias) {
  if (dias < 0) {
    const abs = Math.abs(dias)
    return abs === 1 ? 'Venció hace 1 día' : `Venció hace ${abs} días`
  }
  if (dias === 0) return 'Vence hoy'
  if (dias === 1) return 'En 1 día'
  return `En ${dias} días`
}

function Vencimientos() {
  const queryClient = useQueryClient()
  const { vencidos, porVencer, isLoading, isError, error } = useVencimientosQuery(30, true)

  const [search, setSearch] = useState('')
  const [writeOffTarget, setWriteOffTarget] = useState(null)
  const [writeOffNote, setWriteOffNote] = useState('Baja por vencimiento')
  const [writeOffError, setWriteOffError] = useState('')
  const [successMsg, setSuccessMsg] = useState('')

  const writeOffMutation = useMutation({
    mutationFn: (payload) => registrosApi.createDirectMovement(payload),
    onSuccess: (_, variables) => {
      queryClient.invalidateQueries({ queryKey: ['vencimientos'] })
      queryClient.invalidateQueries({ queryKey: ['lotes', variables.medicamento_id] })
      queryClient.invalidateQueries({ queryKey: ['registros'] })
    }
  })

  const term = search.trim().toLowerCase()
  const filterRows = (rows) => {
    if (!term) return rows
    return rows.filter((row) => {
      const hay = [
        row.medicamento_nombre,
        row.tipo,
        row.concentracion || '',
        row.codigo
      ]
        .join(' ')
        .toLowerCase()
      return hay.includes(term)
    })
  }

  const vencidosFiltrados = useMemo(() => filterRows(vencidos), [vencidos, term])
  const porVencerFiltrados = useMemo(() => filterRows(porVencer), [porVencer, term])

  const openWriteOffDialog = (row) => {
    setWriteOffTarget(row)
    setWriteOffNote('Baja por vencimiento')
    setWriteOffError('')
  }

  const handleConfirmWriteOff = async () => {
    if (!writeOffTarget) return
    setWriteOffError('')
    try {
      await writeOffMutation.mutateAsync({
        medicamento_id: writeOffTarget.medicamento_id,
        lote_id: writeOffTarget.lote_id,
        expected_version: writeOffTarget.version,
        entrada: 0,
        salida: writeOffTarget.cantidad,
        nota: writeOffNote.trim() || 'Baja por vencimiento'
      })
      setSuccessMsg(
        `Lote ${writeOffTarget.codigo} (${writeOffTarget.medicamento_nombre}) dado de baja (${writeOffTarget.cantidad} unidades).`
      )
      setWriteOffTarget(null)
    } catch (err) {
      setWriteOffError(err?.message || 'No se pudo registrar la baja por vencimiento.')
    }
  }

  const sharedColumns = [
    {
      field: 'medicamento_nombre',
      headerName: 'Medicamento',
      flex: 1.4,
      minWidth: 170,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', flexDirection: 'column', justifyContent: 'center', lineHeight: 1.25, py: 0.5 }}>
          <Typography variant='body2' sx={{ fontWeight: 600 }} noWrap>
            {params.row.medicamento_nombre}
          </Typography>
          <Typography variant='caption' color='text.secondary' noWrap>
            {params.row.concentracion
              ? `${params.row.tipo} · ${params.row.concentracion}`
              : params.row.tipo}
          </Typography>
        </Box>
      )
    },
    {
      field: 'codigo',
      headerName: 'Lote',
      flex: 0.85,
      minWidth: 110
    },
    {
      field: 'cantidad',
      headerName: 'Stock',
      width: 85,
      align: 'right',
      headerAlign: 'right',
      renderCell: (params) => (
        <Typography variant='body2' sx={{ fontWeight: 700 }}>
          {params.value}
        </Typography>
      )
    }
  ]

  const vencidosColumns = [
    ...sharedColumns,
    {
      field: 'vencimiento',
      headerName: 'Vencimiento',
      flex: 1,
      minWidth: 155,
      renderCell: (params) => (
        <Stack direction='row' spacing={1} alignItems='center'>
          <Typography variant='body2'>{formatFecha(params.row.vencimiento)}</Typography>
          <Chip
            size='small'
            color='error'
            label={formatDiasLabel(params.row.dias_restantes)}
            sx={{ height: 22, fontSize: '0.72rem', fontWeight: 600 }}
          />
        </Stack>
      )
    },
    {
      field: 'acciones',
      headerName: 'Acción',
      width: 135,
      sortable: false,
      filterable: false,
      align: 'right',
      headerAlign: 'right',
      renderCell: (params) => (
        <Tooltip title='Retirar todo el stock vencido y registrar la baja'>
          <Button
            size='small'
            variant='outlined'
            color='error'
            startIcon={<DeleteSweepOutlinedIcon fontSize='small' />}
            onClick={() => openWriteOffDialog(params.row)}
          >
            Dar de baja
          </Button>
        </Tooltip>
      )
    }
  ]

  const porVencerColumns = [
    ...sharedColumns,
    {
      field: 'vencimiento',
      headerName: 'Vencimiento',
      flex: 1,
      minWidth: 165,
      renderCell: (params) => (
        <Stack direction='row' spacing={1} alignItems='center'>
          <Typography variant='body2'>{formatFecha(params.row.vencimiento)}</Typography>
          <Chip
            size='small'
            color={params.row.dias_restantes <= 7 ? 'error' : 'warning'}
            label={formatDiasLabel(params.row.dias_restantes)}
            sx={{ height: 22, fontSize: '0.72rem', fontWeight: 600 }}
          />
        </Stack>
      )
    }
  ]

  return (
    <Box sx={{ width: '100%', display: 'flex', flexDirection: 'column', gap: 2.5 }}>
      {isError && (
        <Alert severity='error'>
          {error?.message || 'Error al cargar los vencimientos.'}
        </Alert>
      )}

      <Stack
        direction={{ xs: 'column', sm: 'row' }}
        spacing={1.5}
        alignItems={{ xs: 'stretch', sm: 'center' }}
        justifyContent='space-between'
      >
        <TextField
          size='small'
          placeholder='Filtrar por medicamento, concentración o código de lote...'
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          sx={{ width: { xs: '100%', sm: 380 }, bgcolor: 'background.paper' }}
        />
        <Typography variant='caption' color='text.secondary'>
          Solo se muestran lotes con stock disponible mayor a 0. Los lotes vencidos no se pueden agregar a pedidos.
        </Typography>
      </Stack>

      {/* Tabla 1: Vencidos */}
      <Paper variant='outlined' sx={{ overflow: 'hidden', bgcolor: 'background.paper' }}>
        <Stack
          direction='row'
          spacing={1}
          alignItems='center'
          justifyContent='space-between'
          sx={{
            px: 2,
            py: 1.5,
            borderBottom: '1px solid #e5e7eb',
            bgcolor: vencidos.length > 0 ? '#fef2f2' : 'background.paper'
          }}
        >
          <Stack direction='row' spacing={1} alignItems='center'>
            <EventBusyIcon color='error' fontSize='small' />
            <Typography variant='subtitle1' sx={{ fontWeight: 700, color: 'error.dark' }}>
              Lotes vencidos
            </Typography>
            <Chip
              label={vencidosFiltrados.length}
              size='small'
              color={vencidosFiltrados.length > 0 ? 'error' : 'default'}
              sx={{ fontWeight: 700 }}
            />
          </Stack>
          <Typography variant='caption' color='text.secondary' sx={{ display: { xs: 'none', sm: 'block' } }}>
            Bloqueados para pedidos hasta dar de baja
          </Typography>
        </Stack>

        <Box sx={{ width: '100%' }}>
          <DataGrid
            rows={vencidosFiltrados}
            columns={vencidosColumns}
            getRowId={(row) => row.lote_id}
            loading={isLoading}
            autoHeight
            disableRowSelectionOnClick
            pageSizeOptions={[10, 25, 50]}
            initialState={{
              pagination: { paginationModel: { pageSize: 10 } }
            }}
            localeText={{
              noRowsLabel: 'No hay lotes vencidos con stock en almacén.'
            }}
            sx={{
              border: 0,
              '& .MuiDataGrid-columnHeaders': {
                backgroundColor: '#f9fafb'
              }
            }}
          />
        </Box>
      </Paper>

      {/* Tabla 2: Por vencer en <= 30 días */}
      <Paper variant='outlined' sx={{ overflow: 'hidden', bgcolor: 'background.paper' }}>
        <Stack
          direction='row'
          spacing={1}
          alignItems='center'
          justifyContent='space-between'
          sx={{
            px: 2,
            py: 1.5,
            borderBottom: '1px solid #e5e7eb',
            bgcolor: porVencer.length > 0 ? '#fffbeb' : 'background.paper'
          }}
        >
          <Stack direction='row' spacing={1} alignItems='center'>
            <WarningAmberIcon color='warning' fontSize='small' />
            <Typography variant='subtitle1' sx={{ fontWeight: 700, color: '#92400e' }}>
              Por vencer (próximos 30 días)
            </Typography>
            <Chip
              label={porVencerFiltrados.length}
              size='small'
              color={porVencerFiltrados.length > 0 ? 'warning' : 'default'}
              sx={{ fontWeight: 700 }}
            />
          </Stack>
          <Typography variant='caption' color='text.secondary' sx={{ display: { xs: 'none', sm: 'block' } }}>
            Priorizar despacho o redistribución
          </Typography>
        </Stack>

        <Box sx={{ width: '100%' }}>
          <DataGrid
            rows={porVencerFiltrados}
            columns={porVencerColumns}
            getRowId={(row) => row.lote_id}
            loading={isLoading}
            autoHeight
            disableRowSelectionOnClick
            pageSizeOptions={[10, 25, 50]}
            initialState={{
              pagination: { paginationModel: { pageSize: 10 } }
            }}
            localeText={{
              noRowsLabel: 'No hay lotes próximos a vencer en los próximos 30 días.'
            }}
            sx={{
              border: 0,
              '& .MuiDataGrid-columnHeaders': {
                backgroundColor: '#f9fafb'
              }
            }}
          />
        </Box>
      </Paper>

      {/* Dialog de confirmación: Dar de baja por vencimiento */}
      <Dialog
        open={Boolean(writeOffTarget)}
        onClose={() => !writeOffMutation.isPending && setWriteOffTarget(null)}
        fullWidth
        maxWidth='xs'
      >
        <DialogTitle sx={{ fontWeight: 700 }}>Dar de baja lote vencido</DialogTitle>
        <DialogContent dividers>
          {writeOffError && (
            <Alert severity='error' sx={{ mb: 2 }}>
              {writeOffError}
            </Alert>
          )}
          {writeOffTarget && (
            <Stack spacing={1.5}>
              <Typography variant='body2'>
                Se retirarán <strong>{writeOffTarget.cantidad} unidades</strong> del lote{' '}
                <strong>{writeOffTarget.codigo}</strong> de{' '}
                <strong>{writeOffTarget.medicamento_nombre}</strong>
                {writeOffTarget.concentracion ? ` (${writeOffTarget.concentracion})` : ''}, dejando
                su stock en <strong>0</strong>.
              </Typography>
              <TextField
                size='small'
                label='Nota del registro'
                fullWidth
                value={writeOffNote}
                onChange={(e) => setWriteOffNote(e.target.value)}
              />
            </Stack>
          )}
        </DialogContent>
        <DialogActions sx={{ justifyContent: 'space-between', px: 2.5, py: 2 }}>
          <Button
            variant='contained'
            color='error'
            onClick={handleConfirmWriteOff}
            disabled={writeOffMutation.isPending}
          >
            {writeOffMutation.isPending ? 'Registrando...' : 'Confirmar baja'}
          </Button>
          <Button
            variant='outlined'
            onClick={() => setWriteOffTarget(null)}
            disabled={writeOffMutation.isPending}
          >
            Cancelar
          </Button>
        </DialogActions>
      </Dialog>

      <Snackbar
        open={Boolean(successMsg)}
        autoHideDuration={4500}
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

export default Vencimientos
