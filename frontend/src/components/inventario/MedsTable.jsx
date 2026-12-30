import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import AddIcon from '@mui/icons-material/Add'
import EditOutlinedIcon from '@mui/icons-material/EditOutlined'
import HistoryIcon from '@mui/icons-material/History'
import QrCodeScannerIcon from '@mui/icons-material/QrCodeScanner'
import TuneIcon from '@mui/icons-material/Tune'
import {
  Alert,
  Box,
  Button,
  Card,
  Chip,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  FormControl,
  FormHelperText,
  IconButton,
  InputAdornment,
  InputLabel,
  MenuItem,
  Paper,
  Select,
  Snackbar,
  Stack,
  TextField,
  ToggleButton,
  ToggleButtonGroup,
  Tooltip,
  Typography,
  useMediaQuery,
  useTheme
} from '@mui/material'
import { DataGrid } from '@mui/x-data-grid'
import { DatePicker } from '@mui/x-date-pickers'
import { lotesApi, registrosApi } from '../../api/endpoints.js'
import { useLoteQuery } from '../../Queries/lotQuery.jsx'
import { useMedQuery } from '../../Queries/medQuery.jsx'
import BarcodeScannerDialog from './BarcodeScannerDialog.jsx'

const PRESENTACIONES = [
  'Tableta',
  'Ampolla',
  'Jarabe',
  'Crema',
  'Cápsula',
  'Suspensión',
  'Gota',
  'Solución'
]

const AJUSTE_MOTIVOS = [
  'Conteo físico',
  'Rotura',
  'Merma',
  'Devolución',
  'Error de registro'
]

function formatVencimiento(raw) {
  if (!raw) return 'Sin fecha'
  const parts = String(raw).slice(0, 10).split('-')
  if (parts.length !== 3) return String(raw)
  return `${parts[2]}/${parts[1]}/${parts[0]}`
}

function formatDateTime(raw) {
  if (!raw) return '—'
  const d = new Date(raw)
  if (Number.isNaN(d.getTime())) return String(raw)
  return d.toLocaleString('es-VE', {
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit'
  })
}

function getExpiryStatus(raw) {
  if (!raw) return null
  const datePart = String(raw).slice(0, 10)
  const parts = datePart.split('-').map(Number)
  if (parts.length !== 3 || parts.some(Number.isNaN)) return null

  const expiry = new Date(parts[0], parts[1] - 1, parts[2])
  const today = new Date()
  today.setHours(0, 0, 0, 0)
  const diffDays = Math.ceil((expiry.getTime() - today.getTime()) / (1000 * 60 * 60 * 24))

  if (diffDays < 0) return { label: 'Vencido', color: 'error' }
  if (diffDays <= 30) return { label: `${diffDays}d`, color: 'error' }
  if (diffDays <= 90) return { label: `${diffDays}d`, color: 'warning' }
  return null
}

function CustomToolbar({ buscarMed, setBuscarMed, onOpenScanner, isMobile }) {
  return (
    <Box sx={{ flexGrow: 1, maxWidth: { xs: '100%', sm: 440 }, display: 'flex', gap: 1 }}>
      <TextField
        fullWidth
        size='small'
        variant='outlined'
        placeholder='Buscar medicamento o nombre alternativo...'
        value={buscarMed}
        onChange={(e) => setBuscarMed(e.target.value)}
      />
      {isMobile && (
        <Tooltip title='Escanear código de barras con cámara'>
          <IconButton
            color='primary'
            onClick={onOpenScanner}
            aria-label='Escanear código de barras'
            sx={{
              border: '1px solid #d1d5db',
              borderRadius: 1.5,
              flexShrink: 0
            }}
          >
            <QrCodeScannerIcon fontSize='small' />
          </IconButton>
        </Tooltip>
      )}
    </Box>
  )
}

function MedsTable() {
  const theme = useTheme()
  const isDesktop = useMediaQuery(theme.breakpoints.up('md'))
  const isMobile = !isDesktop

  const {
    data: meds,
    isLoading: medIsLoading,
    isMedError,
    medError,
    mutateAsync: createNewMed,
    isPending: isCreatingMed
  } = useMedQuery()

  const [openLotesDialog, setOpenLotesDialog] = useState(false)
  const [selectedRow, setSelectedRow] = useState(null)
  const [initialLoteId, setInitialLoteId] = useState(null)
  const [openMed, setOpenMed] = useState(false)
  const [buscarMed, setBuscarMed] = useState('')
  const [scannerOpen, setScannerOpen] = useState(false)
  const [lookupFeedback, setLookupFeedback] = useState(null) // { severity, message }

  const handleRowClick = (params) => {
    setSelectedRow(params.row)
    setInitialLoteId(null)
    setOpenLotesDialog(true)
  }

  const handleBarcodeLookup = async (code) => {
    try {
      const result = await lotesApi.lookupByCode(code)
      setSelectedRow(result.medicamento)
      setInitialLoteId(result.lote.id)
      setOpenLotesDialog(true)
    } catch (err) {
      setLookupFeedback({
        severity: 'warning',
        message: err?.message || `No se encontró ningún lote con el código "${code}".`
      })
    }
  }

  const term = buscarMed.trim().toLowerCase()
  const filasFiltradas = Array.isArray(meds)
    ? meds.filter((fila) => {
        if (!term) return true
        const matchNombre = fila.nombre?.toLowerCase().includes(term)
        const matchAlt = fila.alt_nombre?.toLowerCase().includes(term)
        return Boolean(matchNombre || matchAlt)
      })
    : []

  const columns = [
    {
      field: 'nombre',
      headerName: 'Medicamento',
      minWidth: 160,
      flex: 1.5,
      resizable: false,
      editable: false,
      disableColumnMenu: true
    },
    {
      field: 'alt_nombre',
      headerName: 'Nombre alternativo',
      minWidth: 160,
      flex: 1.2,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      valueFormatter: (value) => value || '—'
    },
    {
      field: 'tipo',
      headerName: 'Tipo',
      minWidth: 120,
      flex: 0.8,
      resizable: false,
      editable: false,
      valueOptions: PRESENTACIONES,
      type: 'singleSelect',
      renderCell: (params) => (
        <Chip label={params.value} size='small' variant='outlined' color='primary' />
      )
    }
  ]

  return (
    <>
      <Paper
        variant='outlined'
        sx={{
          width: '100%',
          overflow: 'hidden',
          bgcolor: 'background.paper'
        }}
      >
        <Stack
          direction={{ xs: 'column-reverse', sm: 'row' }}
          spacing={1.5}
          alignItems={{ xs: 'stretch', sm: 'center' }}
          justifyContent='space-between'
          sx={{
            p: { xs: 1.5, sm: 2 },
            borderBottom: '1px solid #e5e7eb'
          }}
        >
          <Stack direction='row' spacing={1.5} alignItems='center' sx={{ flexGrow: 1 }}>
            <CustomToolbar
              buscarMed={buscarMed}
              setBuscarMed={setBuscarMed}
              onOpenScanner={() => setScannerOpen(true)}
              isMobile={isMobile}
            />
            <Chip
              label={`${filasFiltradas.length} ${filasFiltradas.length === 1 ? 'ítem' : 'ítems'}`}
              size='small'
              sx={{ display: { xs: 'none', sm: 'inline-flex' }, fontWeight: 600 }}
            />
          </Stack>
          <Button
            variant='contained'
            size='small'
            startIcon={<AddIcon />}
            onClick={() => setOpenMed(true)}
            sx={{ py: { xs: 1, sm: 0.85 }, px: 2, flexShrink: 0 }}
          >
            Agregar medicamento
          </Button>
        </Stack>

        {isMedError && (
          <Alert severity='error' sx={{ m: 2, mb: 0 }}>
            {medError?.message || 'Error al cargar los medicamentos.'}
          </Alert>
        )}

        <Box sx={{ width: '100%' }}>
          <DataGrid
            columns={columns}
            rows={filasFiltradas}
            loading={medIsLoading}
            columnVisibilityModel={{
              alt_nombre: isDesktop
            }}
            pagination
            initialState={{
              sorting: {
                sortModel: [{ field: 'nombre', sort: 'asc' }]
              },
              pagination: {
                paginationModel: { pageSize: isDesktop ? 15 : 10, page: 0 }
              }
            }}
            pageSizeOptions={[10, 15, 25, 50]}
            onRowClick={handleRowClick}
            localeText={{
              noRowsLabel: 'No hay medicamentos registrados'
            }}
            sx={{
              border: 0,
              cursor: 'pointer',
              '& .MuiDataGrid-columnHeaders': {
                bgcolor: '#f9fafb'
              },
              '& .MuiDataGrid-row:hover': {
                bgcolor: '#f0f7ff'
              }
            }}
          />
        </Box>
      </Paper>

      <CreateMedDialog
        open={openMed}
        onClose={() => setOpenMed(false)}
        createNewMed={createNewMed}
        isPending={isCreatingMed}
      />
      <LoteDialog
        selectedRow={selectedRow}
        initialLoteId={initialLoteId}
        open={openLotesDialog}
        onClose={() => {
          setOpenLotesDialog(false)
          setInitialLoteId(null)
        }}
      />
      <BarcodeScannerDialog
        open={scannerOpen}
        onClose={() => setScannerOpen(false)}
        onDetected={handleBarcodeLookup}
        title='Buscar lote por código de barras'
      />
      <Snackbar
        open={Boolean(lookupFeedback)}
        autoHideDuration={4500}
        onClose={() => setLookupFeedback(null)}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'center' }}
      >
        <Alert
          onClose={() => setLookupFeedback(null)}
          severity={lookupFeedback?.severity || 'info'}
          variant='filled'
          sx={{ width: '100%' }}
        >
          {lookupFeedback?.message}
        </Alert>
      </Snackbar>
    </>
  )
}

function LoteDialog({ selectedRow, initialLoteId, open, onClose }) {
  const theme = useTheme()
  const isDesktop = useMediaQuery(theme.breakpoints.up('md'))

  const {
    data: lotes,
    isLoading,
    isError,
    error,
    mutateAsync: createNewLote,
    isPending: isCreatingLote
  } = useLoteQuery(selectedRow?.id)

  const [openLoteForm, setOpenLoteForm] = useState(false)
  const [openLoteMenu, setOpenLoteMenu] = useState(false)
  const [selectedLoteId, setSelectedLoteId] = useState(null)

  useEffect(() => {
    if (open && initialLoteId) {
      setSelectedLoteId(initialLoteId)
      setOpenLoteMenu(true)
    }
  }, [open, initialLoteId])

  const activeLote = lotes.find((l) => l.id === selectedLoteId) ?? null
  const totalStock = lotes.reduce((sum, l) => sum + (l.cantidad || 0), 0)

  const handleRowLotesClick = (params) => {
    setSelectedLoteId(params.row.id)
    setOpenLoteMenu(true)
  }

  const columnsLotes = [
    {
      field: 'codigo',
      headerName: 'Lote',
      minWidth: 100,
      flex: 0.9,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      sortable: false
    },
    {
      field: 'codigo_barras',
      headerName: 'Cód. barras',
      minWidth: 125,
      flex: 1,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      sortable: false,
      valueFormatter: (value) => value || '—'
    },
    {
      field: 'vencimiento',
      headerName: 'F.V',
      minWidth: 145,
      flex: 1.2,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      sortable: false,
      renderCell: (params) => {
        const formatted = formatVencimiento(params.value)
        const expiry = getExpiryStatus(params.value)
        return (
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, height: '100%' }}>
            <Typography
              variant='body2'
              sx={{
                color: expiry?.color === 'error' ? 'error.main' : 'text.primary',
                fontWeight: expiry ? 600 : 400
              }}
            >
              {formatted}
            </Typography>
            {expiry && (
              <Chip
                size='small'
                label={expiry.label}
                color={expiry.color}
                variant='outlined'
                sx={{ height: 20, fontSize: '0.7rem', fontWeight: 700 }}
              />
            )}
          </Box>
        )
      }
    },
    {
      field: 'concentracion',
      headerName: 'Concentración',
      minWidth: 105,
      flex: 0.9,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      sortable: false,
      valueFormatter: (value) => value || '—'
    },
    {
      field: 'cantidad',
      headerName: 'Cantidad',
      minWidth: 85,
      flex: 0.7,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      sortable: false,
      renderCell: (params) => (
        <Typography
          variant='body2'
          sx={{
            display: 'flex',
            alignItems: 'center',
            height: '100%',
            fontWeight: 700,
            color: params.value === 0 ? 'error.main' : 'text.primary'
          }}
        >
          {params.value}
        </Typography>
      )
    }
  ]

  return (
    <>
      <Dialog open={open} onClose={onClose} fullWidth maxWidth={isDesktop ? 'md' : 'xs'}>
        <DialogTitle sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1 }}>
          <Box sx={{ minWidth: 0 }}>
            <Typography variant='h6' sx={{ fontWeight: 700 }} noWrap>
              {selectedRow ? selectedRow.nombre : 'Lotes'}
            </Typography>
            {selectedRow && (
              <Typography variant='caption' color='text.secondary'>
                {`${selectedRow.tipo} · Stock total: ${totalStock}`}
              </Typography>
            )}
          </Box>
          <Chip label={`${lotes.length} ${lotes.length === 1 ? 'lote' : 'lotes'}`} size='small' />
        </DialogTitle>
        <DialogContent dividers sx={{ p: { xs: 1, sm: 2 } }}>
          {isError && (
            <Alert severity='error' sx={{ mb: 1.5 }}>
              {error?.message || 'Error al cargar los lotes.'}
            </Alert>
          )}
          {selectedRow && (
            <DataGrid
              columns={columnsLotes}
              rows={lotes}
              loading={isLoading}
              columnVisibilityModel={{
                codigo_barras: isDesktop
              }}
              hideFooterPagination
              hideFooter
              onRowClick={handleRowLotesClick}
              localeText={{
                noRowsLabel: 'Sin lotes registrados para este medicamento'
              }}
              sx={{
                border: 0,
                cursor: 'pointer',
                '& .MuiDataGrid-columnHeaders': { bgcolor: '#f9fafb' },
                '& .MuiDataGrid-row:hover': { bgcolor: '#f0f7ff' }
              }}
            />
          )}
        </DialogContent>
        <DialogActions sx={{ justifyContent: 'space-between', px: 2.5, py: 2 }}>
          <Button variant='contained' startIcon={<AddIcon />} onClick={() => setOpenLoteForm(true)}>
            Agregar lote
          </Button>
          <Button variant='outlined' onClick={onClose} color='error'>
            Cerrar
          </Button>
        </DialogActions>
      </Dialog>

      <CreateLote
        selectedRow={selectedRow}
        open={openLoteForm}
        onClose={() => setOpenLoteForm(false)}
        createNewLote={createNewLote}
        isPending={isCreatingLote}
      />
      <ViewLote
        selectedRow={selectedRow}
        lotesRow={activeLote}
        open={openLoteMenu}
        onClose={() => setOpenLoteMenu(false)}
      />
    </>
  )
}

function CreateLote({ selectedRow, open, onClose, createNewLote, isPending }) {
  const theme = useTheme()
  const isMobile = useMediaQuery(theme.breakpoints.down('md'))

  const [codigo, setCodigo] = useState('')
  const [codigoBarras, setCodigoBarras] = useState('')
  const [scannerOpen, setScannerOpen] = useState(false)
  const [cantidad, setCantidad] = useState('')
  const [vencimiento, setVencimiento] = useState(null)
  const [concValor, setConcValor] = useState('')
  const [concUnidad, setConcUnidad] = useState('')
  const [concVolumen, setConcVolumen] = useState('')
  const [formError, setFormError] = useState('')

  const resetForm = () => {
    setCodigo('')
    setCodigoBarras('')
    setCantidad('')
    setVencimiento(null)
    setConcValor('')
    setConcUnidad('')
    setConcVolumen('')
    setFormError('')
  }

  const handleClose = () => {
    resetForm()
    onClose()
  }

  const handleSubmit = async () => {
    setFormError('')
    const trimmedCodigo = codigo.trim()
    const trimmedBarcode = codigoBarras.trim()
    const parsedQty = Number(cantidad)

    if (!selectedRow?.id) {
      setFormError('No hay un medicamento seleccionado.')
      return
    }
    if (!trimmedCodigo) {
      setFormError('El código del lote es obligatorio.')
      return
    }
    if (cantidad === '' || !Number.isInteger(parsedQty) || parsedQty < 0) {
      setFormError('Ingresa una cantidad entera igual o mayor a cero.')
      return
    }

    let concentracion = null
    if (concValor.trim() && concUnidad) {
      concentracion =
        concVolumen.trim() && Number(concVolumen) > 0
          ? `${concValor.trim()}${concUnidad}/${concVolumen.trim()}ml`
          : `${concValor.trim()}${concUnidad}`
    }

    const payload = {
      medicamento_id: selectedRow.id,
      codigo: trimmedCodigo.toUpperCase(),
      codigo_barras: trimmedBarcode || null,
      cantidad: parsedQty,
      vencimiento: vencimiento && vencimiento.isValid() ? vencimiento.format('YYYY-MM-DD') : null,
      concentracion
    }

    try {
      await createNewLote(payload)
      handleClose()
    } catch (err) {
      setFormError(err?.message || 'No se pudo registrar el lote.')
    }
  }

  return (
    <>
      <Dialog open={open} onClose={handleClose} fullWidth maxWidth='xs'>
        <DialogTitle sx={{ fontWeight: 700 }}>Agregar lote</DialogTitle>
        <DialogContent dividers>
          <Stack spacing={2} sx={{ pt: 0.5 }}>
            {formError && <Alert severity='error'>{formError}</Alert>}
            <TextField
              required
              label='Código de lote'
              variant='outlined'
              fullWidth
              value={codigo}
              onChange={(e) => setCodigo(e.target.value)}
            />
            <TextField
              label='Código de barras (opcional)'
              variant='outlined'
              fullWidth
              value={codigoBarras}
              onChange={(e) => setCodigoBarras(e.target.value)}
              slotProps={{
                input: isMobile
                  ? {
                      endAdornment: (
                        <InputAdornment position='end'>
                          <IconButton
                            edge='end'
                            color='primary'
                            onClick={() => setScannerOpen(true)}
                            aria-label='Escanear código de barras'
                          >
                            <QrCodeScannerIcon fontSize='small' />
                          </IconButton>
                        </InputAdornment>
                      )
                    }
                  : undefined
              }}
            />
            <DatePicker
              value={vencimiento}
              onChange={(date) => setVencimiento(date)}
              label='Fecha de vencimiento'
              slotProps={{ textField: { fullWidth: true } }}
            />
            <TextField
              required
              label='Cantidad inicial'
              variant='outlined'
              fullWidth
              type='number'
              slotProps={{ htmlInput: { min: 0, step: 1 } }}
              value={cantidad}
              onChange={(e) => setCantidad(e.target.value)}
            />
            <Stack direction='row' spacing={1.5}>
              <FormControl sx={{ flex: 1 }}>
                <TextField
                  variant='outlined'
                  fullWidth
                  type='number'
                  value={concValor}
                  onChange={(e) => setConcValor(e.target.value)}
                />
                <FormHelperText>Valor</FormHelperText>
              </FormControl>
              <FormControl sx={{ flex: 1 }}>
                <InputLabel id='unidad-label'>Unidad</InputLabel>
                <Select
                  labelId='unidad-label'
                  value={concUnidad}
                  label='Unidad'
                  onChange={(e) => setConcUnidad(e.target.value)}
                >
                  <MenuItem value='mg'>mg</MenuItem>
                  <MenuItem value='gr'>gr</MenuItem>
                  <MenuItem value='%'>%</MenuItem>
                  <MenuItem value='UI'>UI</MenuItem>
                  <MenuItem value='mEq'>mEq</MenuItem>
                </Select>
              </FormControl>
              <FormControl sx={{ flex: 1 }}>
                <TextField
                  variant='outlined'
                  fullWidth
                  type='number'
                  value={concVolumen}
                  onChange={(e) => setConcVolumen(e.target.value)}
                  slotProps={{
                    input: {
                      endAdornment: <InputAdornment position='end'>ml</InputAdornment>
                    }
                  }}
                />
                <FormHelperText>Volumen</FormHelperText>
              </FormControl>
            </Stack>
          </Stack>
        </DialogContent>
        <DialogActions sx={{ justifyContent: 'space-between', px: 2.5, py: 2 }}>
          <Button variant='contained' onClick={handleSubmit} disabled={isPending}>
            {isPending ? 'Creando...' : 'Crear'}
          </Button>
          <Button variant='outlined' onClick={handleClose} color='error' disabled={isPending}>
            Cerrar
          </Button>
        </DialogActions>
      </Dialog>

      <BarcodeScannerDialog
        open={scannerOpen}
        onClose={() => setScannerOpen(false)}
        onDetected={(code) => setCodigoBarras(code)}
        title='Escanear código de barras'
      />
    </>
  )
}

function LoteHistoryDialog({ selectedRow, lotesRow, open, onClose }) {
  const { data: movimientos = [], isLoading, isError, error } = useQuery({
    queryKey: ['lote-registros', lotesRow?.id],
    queryFn: () => lotesApi.listRegistros(lotesRow.id),
    enabled: Boolean(open && lotesRow?.id)
  })

  const columns = [
    {
      field: 'fecha',
      headerName: 'Fecha',
      minWidth: 145,
      flex: 1,
      valueFormatter: (value) => formatDateTime(value)
    },
    {
      field: 'entrada',
      headerName: 'Entrada',
      width: 85,
      align: 'right',
      headerAlign: 'right',
      renderCell: (params) => (
        <Typography
          variant='body2'
          sx={{
            fontWeight: params.value > 0 ? 700 : 400,
            color: params.value > 0 ? 'success.main' : 'text.disabled'
          }}
        >
          {params.value > 0 ? `+${params.value}` : '0'}
        </Typography>
      )
    },
    {
      field: 'salida',
      headerName: 'Salida',
      width: 85,
      align: 'right',
      headerAlign: 'right',
      renderCell: (params) => (
        <Typography
          variant='body2'
          sx={{
            fontWeight: params.value > 0 ? 700 : 400,
            color: params.value > 0 ? 'error.main' : 'text.disabled'
          }}
        >
          {params.value > 0 ? `-${params.value}` : '0'}
        </Typography>
      )
    },
    {
      field: 'nombre_usuario',
      headerName: 'Responsable',
      minWidth: 130,
      flex: 0.9
    },
    {
      field: 'nota',
      headerName: 'Nota',
      minWidth: 180,
      flex: 1.4,
      valueFormatter: (value) => value || '—'
    }
  ]

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth='md'>
      <DialogTitle sx={{ fontWeight: 700 }}>
        {`Movimientos del lote ${lotesRow?.codigo ?? ''}`}
        {selectedRow && (
          <Typography variant='caption' color='text.secondary' sx={{ display: 'block' }}>
            {`${selectedRow.nombre}${lotesRow?.concentracion ? ` · ${lotesRow.concentracion}` : ''}`}
          </Typography>
        )}
      </DialogTitle>
      <DialogContent dividers sx={{ p: { xs: 1, sm: 2 } }}>
        {isError && (
          <Alert severity='error' sx={{ mb: 1.5 }}>
            {error?.message || 'No se pudo cargar el historial del lote.'}
          </Alert>
        )}
        {isLoading ? (
          <Box sx={{ display: 'flex', justifyContent: 'center', py: 4 }}>
            <CircularProgress size={28} />
          </Box>
        ) : (
          <DataGrid
            rows={movimientos}
            columns={columns}
            autoHeight
            disableRowSelectionOnClick
            pageSizeOptions={[10, 25, 50]}
            initialState={{
              pagination: { paginationModel: { pageSize: 10 } }
            }}
            localeText={{
              noRowsLabel: 'No hay movimientos registrados para este lote.'
            }}
            sx={{
              border: 0,
              '& .MuiDataGrid-columnHeaders': { bgcolor: '#f9fafb' }
            }}
          />
        )}
      </DialogContent>
      <DialogActions sx={{ px: 2.5, py: 1.5 }}>
        <Button variant='outlined' onClick={onClose}>
          Cerrar
        </Button>
      </DialogActions>
    </Dialog>
  )
}

function ViewLote({ selectedRow, lotesRow, open, onClose }) {
  const theme = useTheme()
  const isMobile = useMediaQuery(theme.breakpoints.down('md'))
  const queryClient = useQueryClient()

  const [mode, setMode] = useState('movimiento') // 'movimiento' | 'ajuste'
  const [entrada, setEntrada] = useState('')
  const [salida, setSalida] = useState('')
  const [nota, setNota] = useState('')

  // Physical adjustment state
  const [conteoReal, setConteoReal] = useState('')
  const [motivoAjuste, setMotivoAjuste] = useState('')

  // Barcode inline edit state
  const [editingBarcode, setEditingBarcode] = useState(false)
  const [barcodeInput, setBarcodeInput] = useState('')
  const [scannerOpen, setScannerOpen] = useState(false)

  // Lote history dialog state
  const [historyOpen, setHistoryOpen] = useState(false)

  const [formError, setFormError] = useState('')
  const [barcodeFeedback, setBarcodeFeedback] = useState('')

  const mutation = useMutation({
    mutationFn: (payload) => registrosApi.createDirectMovement(payload),
    onSuccess: (result) => {
      queryClient.invalidateQueries({ queryKey: ['lotes', result.lote.medicamento_id] })
      queryClient.invalidateQueries({ queryKey: ['vencimientos'] })
      queryClient.invalidateQueries({ queryKey: ['registros'] })
      queryClient.invalidateQueries({ queryKey: ['lote-registros', result.lote.id] })
    }
  })

  const barcodeMutation = useMutation({
    mutationFn: (payload) => lotesApi.updateCodigoBarras(payload),
    onSuccess: (updated) => {
      queryClient.invalidateQueries({ queryKey: ['lotes', updated.medicamento_id] })
      setEditingBarcode(false)
      setBarcodeFeedback(
        updated.codigo_barras
          ? `Código de barras guardado: ${updated.codigo_barras}`
          : 'Código de barras eliminado.'
      )
    },
    onError: (err) => {
      setFormError(err?.message || 'No se pudo guardar el código de barras.')
    }
  })

  const resetForm = () => {
    setMode('movimiento')
    setEntrada('')
    setSalida('')
    setNota('')
    setConteoReal('')
    setMotivoAjuste('')
    setEditingBarcode(false)
    setBarcodeInput('')
    setFormError('')
    setBarcodeFeedback('')
  }

  const handleClose = () => {
    resetForm()
    onClose()
  }

  const startBarcodeEdit = () => {
    setBarcodeInput(lotesRow?.codigo_barras || '')
    setEditingBarcode(true)
    setFormError('')
    setBarcodeFeedback('')
  }

  const handleSaveBarcode = () => {
    if (!lotesRow) return
    setFormError('')
    barcodeMutation.mutate({
      id: lotesRow.id,
      codigo_barras: barcodeInput.trim() || null
    })
  }

  const currentQty = lotesRow?.cantidad ?? 0
  const parsedConteo = conteoReal === '' ? null : Number(conteoReal)
  const ajusteDelta =
    parsedConteo !== null && Number.isInteger(parsedConteo) && parsedConteo >= 0
      ? parsedConteo - currentQty
      : null

  const handleModify = async () => {
    setFormError('')
    if (!selectedRow || !lotesRow) return

    if (mode === 'ajuste') {
      if (parsedConteo === null || !Number.isInteger(parsedConteo) || parsedConteo < 0) {
        setFormError('Ingresa la cantidad real contada (número entero mayor o igual a cero).')
        return
      }
      if (ajusteDelta === 0) {
        setFormError('La cantidad contada coincide con el stock actual; no hay ajuste que registrar.')
        return
      }
      const trimmedMotivo = motivoAjuste.trim()
      if (!trimmedMotivo) {
        setFormError('El motivo del ajuste físico es obligatorio.')
        return
      }

      const inQty = ajusteDelta > 0 ? ajusteDelta : 0
      const outQty = ajusteDelta < 0 ? Math.abs(ajusteDelta) : 0
      const ajusteNota = `[Ajuste físico] ${trimmedMotivo} (stock: ${currentQty} → ${parsedConteo})`

      try {
        await mutation.mutateAsync({
          medicamento_id: selectedRow.id,
          lote_id: lotesRow.id,
          expected_version: lotesRow.version,
          entrada: inQty,
          salida: outQty,
          nota: ajusteNota
        })
        handleClose()
      } catch (err) {
        if (err?.status === 409) {
          queryClient.invalidateQueries({ queryKey: ['lotes', selectedRow.id] })
        }
        setFormError(err?.message || 'No se pudo registrar el ajuste físico.')
      }
      return
    }

    const inQty = entrada === '' ? 0 : Number(entrada)
    const outQty = salida === '' ? 0 : Number(salida)
    if (!Number.isInteger(inQty) || !Number.isInteger(outQty) || inQty < 0 || outQty < 0) {
      setFormError('Entrada y salida deben ser números enteros mayores o iguales a cero.')
      return
    }
    if (inQty === 0 && outQty === 0) {
      setFormError('Indica una cantidad de entrada o de salida.')
      return
    }

    try {
      await mutation.mutateAsync({
        medicamento_id: selectedRow.id,
        lote_id: lotesRow.id,
        expected_version: lotesRow.version,
        entrada: inQty,
        salida: outQty,
        nota: nota.trim()
      })
      handleClose()
    } catch (err) {
      if (err?.status === 409) {
        queryClient.invalidateQueries({ queryKey: ['lotes', selectedRow.id] })
      }
      setFormError(err?.message || 'No se pudo actualizar el stock del lote.')
    }
  }

  return (
    <>
      <Dialog open={open} onClose={handleClose} fullWidth maxWidth='xs'>
        <DialogTitle sx={{ fontWeight: 700 }}>{`${selectedRow?.nombre ?? ''} - ${lotesRow?.codigo ?? ''}`}</DialogTitle>
        <DialogContent dividers>
          {formError && (
            <Alert severity='error' sx={{ mb: 2 }}>
              {formError}
            </Alert>
          )}
          {barcodeFeedback && (
            <Alert severity='success' sx={{ mb: 2 }} onClose={() => setBarcodeFeedback('')}>
              {barcodeFeedback}
            </Alert>
          )}

          <Card variant='outlined' sx={{ width: '100%' }}>
            <Box sx={{ py: 1.25, px: 2 }}>
              <Stack direction='row' sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
                <Typography variant='body2' color='text.secondary'>Cantidad actual</Typography>
                <Typography variant='body1' sx={{ fontWeight: 700 }}>
                  {currentQty}
                </Typography>
              </Stack>
            </Box>
            <Divider />
            <Box sx={{ py: 1.25, px: 2 }}>
              <Stack direction='row' sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
                <Typography variant='body2' color='text.secondary'>Concentración</Typography>
                <Typography variant='body2' sx={{ fontWeight: 500 }}>{lotesRow?.concentracion || 'N/A'}</Typography>
              </Stack>
            </Box>
            <Divider />
            <Box sx={{ py: 1.25, px: 2 }}>
              <Stack direction='row' sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
                <Typography variant='body2' color='text.secondary'>Fecha de vencimiento</Typography>
                <Typography variant='body2' sx={{ fontWeight: 500 }}>{formatVencimiento(lotesRow?.vencimiento)}</Typography>
              </Stack>
            </Box>
            <Divider />
            <Box sx={{ py: 1.25, px: 2 }}>
              {editingBarcode ? (
                <Stack spacing={1}>
                  <TextField
                    size='small'
                    label='Código de barras'
                    fullWidth
                    value={barcodeInput}
                    onChange={(e) => setBarcodeInput(e.target.value)}
                    slotProps={{
                      input: isMobile
                        ? {
                            endAdornment: (
                              <InputAdornment position='end'>
                                <IconButton
                                  edge='end'
                                  color='primary'
                                  onClick={() => setScannerOpen(true)}
                                  aria-label='Escanear código de barras'
                                >
                                  <QrCodeScannerIcon fontSize='small' />
                                </IconButton>
                              </InputAdornment>
                            )
                          }
                        : undefined
                    }}
                  />
                  <Stack direction='row' spacing={1} justifyContent='flex-end'>
                    <Button
                      size='small'
                      variant='outlined'
                      color='inherit'
                      onClick={() => setEditingBarcode(false)}
                      disabled={barcodeMutation.isPending}
                    >
                      Cancelar
                    </Button>
                    <Button
                      size='small'
                      variant='contained'
                      onClick={handleSaveBarcode}
                      disabled={barcodeMutation.isPending}
                    >
                      {barcodeMutation.isPending ? 'Guardando...' : 'Guardar'}
                    </Button>
                  </Stack>
                </Stack>
              ) : (
                <Stack direction='row' sx={{ justifyContent: 'space-between', alignItems: 'center', gap: 1 }}>
                  <Typography variant='body2' color='text.secondary'>Código de barras</Typography>
                  <Stack direction='row' spacing={0.75} alignItems='center'>
                    <Typography variant='body2' sx={{ fontWeight: 500 }}>
                      {lotesRow?.codigo_barras || 'Sin asignar'}
                    </Typography>
                    <Button
                      size='small'
                      variant='text'
                      startIcon={
                        lotesRow?.codigo_barras ? (
                          <EditOutlinedIcon fontSize='small' />
                        ) : (
                          <QrCodeScannerIcon fontSize='small' />
                        )
                      }
                      onClick={startBarcodeEdit}
                      sx={{ minWidth: 'auto', px: 1 }}
                    >
                      {lotesRow?.codigo_barras ? 'Editar' : 'Agregar'}
                    </Button>
                  </Stack>
                </Stack>
              )}
            </Box>
          </Card>

          <Stack direction='row' spacing={1} sx={{ mt: 1.5 }} justifyContent='space-between' alignItems='center'>
            <Button
              size='small'
              variant='outlined'
              startIcon={<HistoryIcon fontSize='small' />}
              onClick={() => setHistoryOpen(true)}
            >
              Ver movimientos
            </Button>

            <ToggleButtonGroup
              size='small'
              exclusive
              value={mode}
              onChange={(_, next) => {
                if (next) {
                  setMode(next)
                  setFormError('')
                }
              }}
            >
              <ToggleButton value='movimiento'>Entrada / Salida</ToggleButton>
              <ToggleButton value='ajuste'>
                <TuneIcon fontSize='small' sx={{ mr: 0.5 }} />
                Ajuste físico
              </ToggleButton>
            </ToggleButtonGroup>
          </Stack>

          {mode === 'movimiento' ? (
            <Stack spacing={2} sx={{ mt: 2 }}>
              <Box sx={{ display: 'flex', gap: 2 }}>
                <TextField
                  label='Entrada'
                  type='number'
                  fullWidth
                  slotProps={{ htmlInput: { min: 0, step: 1 } }}
                  value={entrada}
                  onChange={(e) => setEntrada(e.target.value)}
                />
                <TextField
                  label='Salida'
                  type='number'
                  fullWidth
                  slotProps={{ htmlInput: { min: 0, step: 1 } }}
                  value={salida}
                  onChange={(e) => setSalida(e.target.value)}
                />
              </Box>
              <TextField
                label='Nota del movimiento (opcional)'
                fullWidth
                multiline
                maxRows={3}
                slotProps={{ htmlInput: { maxLength: 500 } }}
                value={nota}
                onChange={(e) => setNota(e.target.value)}
              />
            </Stack>
          ) : (
            <Stack spacing={1.5} sx={{ mt: 2 }}>
              <TextField
                required
                label='Cantidad real contada en estantería'
                type='number'
                fullWidth
                slotProps={{ htmlInput: { min: 0, step: 1 } }}
                value={conteoReal}
                onChange={(e) => setConteoReal(e.target.value)}
                helperText={`Stock actual en sistema: ${currentQty}`}
              />
              {ajusteDelta !== null && (
                <Alert severity={ajusteDelta === 0 ? 'info' : ajusteDelta > 0 ? 'success' : 'warning'} sx={{ py: 0.25 }}>
                  {ajusteDelta === 0
                    ? 'Sin diferencia respecto al sistema.'
                    : ajusteDelta > 0
                      ? `Se registrará una entrada por ajuste de +${ajusteDelta} unidades.`
                      : `Se registrará una salida por ajuste de ${ajusteDelta} unidades.`}
                </Alert>
              )}
              <Stack direction='row' spacing={0.75} flexWrap='wrap' useFlexGap>
                {AJUSTE_MOTIVOS.map((m) => (
                  <Chip
                    key={m}
                    label={m}
                    size='small'
                    clickable
                    color={motivoAjuste === m ? 'primary' : 'default'}
                    variant={motivoAjuste === m ? 'filled' : 'outlined'}
                    onClick={() => setMotivoAjuste(m)}
                  />
                ))}
              </Stack>
              <TextField
                required
                label='Motivo del ajuste'
                fullWidth
                size='small'
                slotProps={{ htmlInput: { maxLength: 400 } }}
                value={motivoAjuste}
                onChange={(e) => setMotivoAjuste(e.target.value)}
              />
            </Stack>
          )}
        </DialogContent>
        <DialogActions sx={{ justifyContent: 'space-between', px: 2.5, py: 2 }}>
          <Button variant='contained' color='primary' onClick={handleModify} disabled={mutation.isPending}>
            {mutation.isPending
              ? 'Guardando...'
              : mode === 'ajuste'
                ? 'Registrar ajuste'
                : 'Modificar'}
          </Button>
          <Button variant='outlined' color='error' onClick={handleClose} disabled={mutation.isPending}>
            Cerrar
          </Button>
        </DialogActions>
      </Dialog>

      <LoteHistoryDialog
        selectedRow={selectedRow}
        lotesRow={lotesRow}
        open={historyOpen}
        onClose={() => setHistoryOpen(false)}
      />
      <BarcodeScannerDialog
        open={scannerOpen}
        onClose={() => setScannerOpen(false)}
        onDetected={(code) => setBarcodeInput(code)}
        title='Escanear código de barras'
      />
    </>
  )
}

function CreateMedDialog({ open, onClose, createNewMed, isPending }) {
  const [nombre, setNombre] = useState('')
  const [altNombre, setAltNombre] = useState('')
  const [tipo, setTipo] = useState('')
  const [formError, setFormError] = useState('')

  const handleClose = () => {
    setNombre('')
    setAltNombre('')
    setTipo('')
    setFormError('')
    onClose()
  }

  const handleSubmit = async () => {
    setFormError('')
    const trimmedNombre = nombre.trim()
    if (!trimmedNombre || !tipo) {
      setFormError('Nombre y presentación son obligatorios.')
      return
    }
    const capitalizedNombre = trimmedNombre[0].toUpperCase() + trimmedNombre.slice(1)
    const trimmedAlt = altNombre.trim()

    try {
      await createNewMed({
        nombre: capitalizedNombre,
        alt_nombre: trimmedAlt ? trimmedAlt : null,
        tipo
      })
      handleClose()
    } catch (err) {
      setFormError(err?.message || 'No se pudo crear el medicamento.')
    }
  }

  return (
    <Dialog open={open} onClose={handleClose} fullWidth maxWidth='xs'>
      <DialogTitle sx={{ fontWeight: 700 }}>Agregar medicamento</DialogTitle>
      <DialogContent dividers>
        <Stack spacing={2} sx={{ pt: 0.5 }}>
          {formError && <Alert severity='error'>{formError}</Alert>}
          <TextField
            fullWidth
            label='Nombre'
            variant='outlined'
            value={nombre}
            onChange={(e) => setNombre(e.target.value)}
          />
          <TextField
            fullWidth
            label='Nombre alternativo / comercial (opcional)'
            variant='outlined'
            value={altNombre}
            onChange={(e) => setAltNombre(e.target.value)}
          />
          <FormControl fullWidth>
            <InputLabel id='label-med'>Presentación</InputLabel>
            <Select
              labelId='label-med'
              id='selec-med'
              variant='outlined'
              value={tipo}
              onChange={(e) => setTipo(e.target.value)}
              label='Presentación'
            >
              {PRESENTACIONES.map((item) => (
                <MenuItem key={item} value={item}>
                  {item}
                </MenuItem>
              ))}
            </Select>
          </FormControl>
        </Stack>
      </DialogContent>
      <DialogActions sx={{ justifyContent: 'space-between', px: 2.5, py: 2 }}>
        <Button variant='contained' onClick={handleSubmit} disabled={isPending}>
          {isPending ? 'Creando...' : 'Crear'}
        </Button>
        <Button variant='outlined' onClick={handleClose} color='error' disabled={isPending}>
          Cerrar
        </Button>
      </DialogActions>
    </Dialog>
  )
}

export default MedsTable
