import { useMemo, useState } from 'react'
import DownloadOutlinedIcon from '@mui/icons-material/DownloadOutlined'
import EditOutlinedIcon from '@mui/icons-material/EditOutlined'
import {
  Alert,
  Box,
  Button,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  IconButton,
  InputLabel,
  MenuItem,
  Paper,
  Select,
  Snackbar,
  Stack,
  TextField,
  Tooltip,
  Typography,
  useMediaQuery,
  useTheme
} from '@mui/material'
import { DataGrid } from '@mui/x-data-grid'
import ExportRegistrosDialog from './ExportRegistrosDialog.jsx'
import { useRegQuery } from '../../Queries/regQuery.jsx'
import { useUser } from '../../context/useUser.jsx'

function formatFechaHora(iso) {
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

function toLocalDateKey(iso) {
  if (!iso) return ''
  const parsed = new Date(iso)
  if (Number.isNaN(parsed.getTime())) return String(iso).slice(0, 10)
  const y = parsed.getFullYear()
  const m = String(parsed.getMonth() + 1).padStart(2, '0')
  const d = String(parsed.getDate()).padStart(2, '0')
  return `${y}-${m}-${d}`
}

function Registros() {
  const theme = useTheme()
  const isDesktop = useMediaQuery(theme.breakpoints.up('md'))
  const { isManager } = useUser()
  const canExport = isManager()
  const { data, isLoading, isError, error, updateNota } = useRegQuery()

  const [exportOpen, setExportOpen] = useState(false)

  const [search, setSearch] = useState('')
  const [tipoFiltro, setTipoFiltro] = useState('todos') // 'todos' | 'entrada' | 'salida'
  const [fechaDesde, setFechaDesde] = useState('')
  const [fechaHasta, setFechaHasta] = useState('')

  const [editingReg, setEditingReg] = useState(null)
  const [notaDraft, setNotaDraft] = useState('')
  const [notaError, setNotaError] = useState('')
  const [successMsg, setSuccessMsg] = useState('')

  const rows = Array.isArray(data) ? data : []

  const filteredRows = useMemo(() => {
    const term = search.trim().toLowerCase()
    return rows.filter((row) => {
      if (tipoFiltro === 'entrada' && !(row.entrada > 0 && row.salida === 0)) return false
      if (tipoFiltro === 'salida' && !(row.salida > 0 && row.entrada === 0)) return false

      if (fechaDesde || fechaHasta) {
        const key = toLocalDateKey(row.fecha)
        if (fechaDesde && key < fechaDesde) return false
        if (fechaHasta && key > fechaHasta) return false
      }

      if (!term) return true
      return (
        row.medicamento_nombre?.toLowerCase().includes(term) ||
        row.codigo_lote?.toLowerCase().includes(term) ||
        row.nombre_usuario?.toLowerCase().includes(term) ||
        row.nota?.toLowerCase().includes(term)
      )
    })
  }, [rows, search, tipoFiltro, fechaDesde, fechaHasta])

  const hasFilters = Boolean(search.trim() || tipoFiltro !== 'todos' || fechaDesde || fechaHasta)

  const clearFilters = () => {
    setSearch('')
    setTipoFiltro('todos')
    setFechaDesde('')
    setFechaHasta('')
  }

  const openEditNota = (row) => {
    setEditingReg(row)
    setNotaDraft(row.nota || '')
    setNotaError('')
  }

  const handleSaveNota = async (e) => {
    e?.preventDefault()
    if (!editingReg) return
    setNotaError('')
    try {
      await updateNota.mutateAsync({
        id: editingReg.id,
        nota: notaDraft.trim()
      })
      setEditingReg(null)
      setSuccessMsg('Nota actualizada.')
    } catch (err) {
      setNotaError(err?.message || 'No se pudo guardar la nota.')
    }
  }

  const columns = [
    {
      field: 'medicamento_nombre',
      headerName: 'Medicamento',
      minWidth: 145,
      flex: 1.2,
      resizable: false,
      editable: false,
      disableColumnMenu: true
    },
    {
      field: 'codigo_lote',
      headerName: 'Lote',
      minWidth: 100,
      flex: 0.75,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      sortable: false
    },
    {
      field: 'cantidad',
      headerName: 'Movimiento',
      minWidth: 95,
      flex: 0.65,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      sortable: false,
      renderCell: (params) => {
        const entrada = params.row.entrada || 0
        const salida = params.row.salida || 0
        const net = entrada - salida
        const label =
          entrada > 0 && salida === 0
            ? `+${entrada}`
            : salida > 0 && entrada === 0
              ? `-${salida}`
              : net > 0
                ? `+${net}`
                : String(net)
        const color =
          entrada > 0 && salida === 0
            ? 'success'
            : salida > 0 && entrada === 0
              ? 'error'
              : 'default'

        return (
          <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
            <Chip
              label={label}
              size='small'
              color={color}
              variant='outlined'
              sx={{ fontWeight: 700, minWidth: 52 }}
            />
          </Box>
        )
      }
    },
    {
      field: 'fecha',
      headerName: 'Fecha',
      minWidth: 140,
      flex: 0.95,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      valueFormatter: (value) => formatFechaHora(value)
    },
    {
      field: 'nombre_usuario',
      headerName: 'Responsable',
      minWidth: 135,
      flex: 0.95,
      resizable: false,
      editable: false,
      disableColumnMenu: true
    },
    {
      field: 'nota',
      headerName: 'Nota',
      minWidth: 170,
      flex: 1.4,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      valueFormatter: (value) => value || '—'
    },
    {
      field: 'acciones',
      headerName: '',
      width: 54,
      sortable: false,
      filterable: false,
      resizable: false,
      disableColumnMenu: true,
      align: 'center',
      renderCell: (params) => (
        <Tooltip title='Editar nota'>
          <IconButton
            size='small'
            color='primary'
            aria-label='Editar nota'
            onClick={(e) => {
              e.stopPropagation()
              openEditNota(params.row)
            }}
          >
            <EditOutlinedIcon fontSize='small' />
          </IconButton>
        </Tooltip>
      )
    }
  ]

  return (
    <>
      <Paper variant='outlined' sx={{ width: '100%', overflow: 'hidden', bgcolor: 'background.paper' }}>
        <Stack
          direction='row'
          alignItems='center'
          justifyContent='space-between'
          sx={{ px: 2, py: 1.5, borderBottom: '1px solid #e5e7eb' }}
        >
          <Typography variant='subtitle1' sx={{ fontWeight: 700 }}>
            Historial de movimientos
          </Typography>
          <Chip
            label={`${filteredRows.length} ${filteredRows.length === 1 ? 'registro' : 'registros'}`}
            size='small'
            sx={{ fontWeight: 600 }}
          />
        </Stack>

        {/* Quick filters bar */}
        <Stack
          direction={{ xs: 'column', md: 'row' }}
          spacing={1.25}
          alignItems={{ xs: 'stretch', md: 'center' }}
          sx={{ px: 2, py: 1.5, borderBottom: '1px solid #e5e7eb', bgcolor: '#fafafa' }}
        >
          <TextField
            size='small'
            placeholder='Buscar medicamento, lote, responsable o nota...'
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            sx={{ flexGrow: 1 }}
          />
          <FormControl size='small' sx={{ minWidth: 130 }}>
            <InputLabel id='reg-tipo-label'>Movimiento</InputLabel>
            <Select
              labelId='reg-tipo-label'
              label='Movimiento'
              value={tipoFiltro}
              onChange={(e) => setTipoFiltro(e.target.value)}
            >
              <MenuItem value='todos'>Todos</MenuItem>
              <MenuItem value='entrada'>Entradas (+)</MenuItem>
              <MenuItem value='salida'>Salidas (-)</MenuItem>
            </Select>
          </FormControl>
          <Stack direction='row' spacing={1}>
            <TextField
              size='small'
              type='date'
              label='Desde'
              slotProps={{ inputLabel: { shrink: true } }}
              value={fechaDesde}
              onChange={(e) => setFechaDesde(e.target.value)}
              sx={{ flex: 1, minWidth: 135 }}
            />
            <TextField
              size='small'
              type='date'
              label='Hasta'
              slotProps={{ inputLabel: { shrink: true } }}
              value={fechaHasta}
              onChange={(e) => setFechaHasta(e.target.value)}
              sx={{ flex: 1, minWidth: 135 }}
            />
          </Stack>
          {hasFilters && (
            <Button size='small' variant='text' onClick={clearFilters} sx={{ flexShrink: 0 }}>
              Limpiar
            </Button>
          )}
        </Stack>

        {isError && (
          <Alert severity='error' sx={{ m: 2, mb: 0 }}>
            {error?.message || 'Error al cargar los registros.'}
          </Alert>
        )}

        <Box sx={{ width: '100%' }}>
          <DataGrid
            columns={columns}
            rows={filteredRows}
            loading={isLoading}
            columnVisibilityModel={{
              nombre_usuario: isDesktop
            }}
            pageSizeOptions={[10, 15, 25, 50]}
            initialState={{
              pagination: {
                paginationModel: { pageSize: isDesktop ? 15 : 10, page: 0 }
              }
            }}
            localeText={{
              noRowsLabel: hasFilters
                ? 'No hay registros que coincidan con los filtros'
                : 'Aún no hay movimientos registrados'
            }}
            sx={{
              border: 0,
              '& .MuiDataGrid-columnHeaders': { bgcolor: '#f9fafb' }
            }}
          />
        </Box>
      </Paper>

      {canExport && (
        <Box sx={{ mt: 2, display: 'flex', justifyContent: { xs: 'stretch', sm: 'flex-end' } }}>
          <Button
            variant='outlined'
            color='primary'
            startIcon={<DownloadOutlinedIcon />}
            onClick={() => setExportOpen(true)}
            sx={{ px: 2.5, width: { xs: '100%', sm: 'auto' } }}
          >
            Exportar registros a Excel
          </Button>
        </Box>
      )}

      {canExport && (
        <ExportRegistrosDialog open={exportOpen} onClose={() => setExportOpen(false)} />
      )}

      <Dialog
        open={Boolean(editingReg)}
        onClose={() => setEditingReg(null)}
        fullWidth
        maxWidth='xs'
      >
        <DialogTitle sx={{ fontWeight: 700 }}>Editar nota del movimiento</DialogTitle>
        <Box component='form' onSubmit={handleSaveNota}>
          <DialogContent dividers>
            <Stack spacing={2}>
              {notaError && <Alert severity='error'>{notaError}</Alert>}
              {editingReg && (
                <Typography variant='body2' color='text.secondary'>
                  {`${editingReg.medicamento_nombre} · Lote ${editingReg.codigo_lote}`}
                </Typography>
              )}
              <TextField
                autoFocus
                fullWidth
                multiline
                minRows={2}
                maxRows={4}
                label='Nota'
                slotProps={{ htmlInput: { maxLength: 500 } }}
                helperText={`${notaDraft.length}/500`}
                value={notaDraft}
                onChange={(e) => setNotaDraft(e.target.value)}
              />
            </Stack>
          </DialogContent>
          <DialogActions sx={{ justifyContent: 'space-between', px: 2.5, py: 2 }}>
            <Button type='submit' variant='contained' disabled={updateNota.isPending}>
              {updateNota.isPending ? 'Guardando...' : 'Guardar'}
            </Button>
            <Button
              type='button'
              variant='outlined'
              color='error'
              onClick={() => setEditingReg(null)}
              disabled={updateNota.isPending}
            >
              Cancelar
            </Button>
          </DialogActions>
        </Box>
      </Dialog>

      <Snackbar
        open={Boolean(successMsg)}
        autoHideDuration={3500}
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
    </>
  )
}

export default Registros
