import { useState } from 'react'
import CloseIcon from '@mui/icons-material/Close'
import DownloadOutlinedIcon from '@mui/icons-material/DownloadOutlined'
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
  FormControl,
  IconButton,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  TextField,
  ToggleButton,
  ToggleButtonGroup,
  Typography
} from '@mui/material'
import { registrosApi } from '../../api/endpoints.js'

const MONTH_OPTIONS = [
  { value: '01', label: 'Enero' },
  { value: '02', label: 'Febrero' },
  { value: '03', label: 'Marzo' },
  { value: '04', label: 'Abril' },
  { value: '05', label: 'Mayo' },
  { value: '06', label: 'Junio' },
  { value: '07', label: 'Julio' },
  { value: '08', label: 'Agosto' },
  { value: '09', label: 'Septiembre' },
  { value: '10', label: 'Octubre' },
  { value: '11', label: 'Noviembre' },
  { value: '12', label: 'Diciembre' }
]

const QUICK_MONTHS = [1, 2, 3, 6, 12]

function getCurrentYearMonth() {
  const now = new Date()
  return {
    year: now.getFullYear(),
    month: String(now.getMonth() + 1).padStart(2, '0')
  }
}

function getYearOptions(currentYear) {
  const years = []
  for (let y = currentYear; y >= currentYear - 5; y -= 1) {
    years.push(y)
  }
  return years
}

function ExportRegistrosDialog({ open, onClose }) {
  const current = getCurrentYearMonth()
  const yearOptions = getYearOptions(current.year)

  const [mode, setMode] = useState('single') // 'single' | 'last_n' | 'range'
  const [singleMonth, setSingleMonth] = useState(current.month)
  const [singleYear, setSingleYear] = useState(current.year)

  const [lastN, setLastN] = useState('3')

  const [fromMonth, setFromMonth] = useState(current.month)
  const [fromYear, setFromYear] = useState(current.year)
  const [toMonth, setToMonth] = useState(current.month)
  const [toYear, setToYear] = useState(current.year)

  const [exporting, setExporting] = useState(false)
  const [errorMsg, setErrorMsg] = useState('')

  const handleClose = () => {
    if (exporting) return
    setErrorMsg('')
    onClose()
  }

  const handleDownload = async () => {
    setErrorMsg('')
    let params = {}

    if (mode === 'single') {
      params = { month: `${singleYear}-${singleMonth}` }
    } else if (mode === 'last_n') {
      const n = Number(lastN)
      if (!Number.isInteger(n) || n < 1 || n > 24) {
        setErrorMsg('Indica una cantidad entera de meses entre 1 y 24.')
        return
      }
      params = { months: n }
    } else {
      const fromKey = `${fromYear}-${fromMonth}`
      const toKey = `${toYear}-${toMonth}`
      if (toKey < fromKey) {
        setErrorMsg('El mes final no puede ser anterior al mes inicial.')
        return
      }
      params = { from: fromKey, to: toKey }
    }

    setExporting(true)
    try {
      const { blob, filename } = await registrosApi.exportExcel(params)
      const url = URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = url
      link.download = filename
      document.body.appendChild(link)
      link.click()
      link.remove()
      URL.revokeObjectURL(url)
      onClose()
    } catch (err) {
      setErrorMsg(err?.message || 'No se pudo exportar los registros a Excel.')
    } finally {
      setExporting(false)
    }
  }

  return (
    <Dialog open={open} onClose={handleClose} fullWidth maxWidth='xs'>
      <DialogTitle
        sx={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          fontWeight: 700
        }}
      >
        <span>Exportar registros a Excel</span>
        <IconButton size='small' onClick={handleClose} aria-label='Cerrar' disabled={exporting}>
          <CloseIcon fontSize='small' />
        </IconButton>
      </DialogTitle>

      <DialogContent dividers>
        <Stack spacing={2.5}>
          {errorMsg && <Alert severity='error'>{errorMsg}</Alert>}

          <Typography variant='body2' color='text.secondary'>
            Cada mes se exporta en su propia pestaña, agrupado por medicamento (tipo, concentración y totales) con cada movimiento de lote como sub-rama.
          </Typography>

          <ToggleButtonGroup
            exclusive
            fullWidth
            size='small'
            color='primary'
            value={mode}
            onChange={(_, val) => {
              if (val) {
                setMode(val)
                setErrorMsg('')
              }
            }}
          >
            <ToggleButton value='single'>Un mes</ToggleButton>
            <ToggleButton value='last_n'>Últimos meses</ToggleButton>
            <ToggleButton value='range'>Rango</ToggleButton>
          </ToggleButtonGroup>

          {mode === 'single' && (
            <Stack direction='row' spacing={1.5}>
              <FormControl fullWidth size='small'>
                <InputLabel id='exp-single-month'>Mes</InputLabel>
                <Select
                  labelId='exp-single-month'
                  label='Mes'
                  value={singleMonth}
                  onChange={(e) => setSingleMonth(e.target.value)}
                >
                  {MONTH_OPTIONS.map((m) => (
                    <MenuItem key={m.value} value={m.value}>
                      {m.label}
                    </MenuItem>
                  ))}
                </Select>
              </FormControl>
              <FormControl size='small' sx={{ minWidth: 110 }}>
                <InputLabel id='exp-single-year'>Año</InputLabel>
                <Select
                  labelId='exp-single-year'
                  label='Año'
                  value={singleYear}
                  onChange={(e) => setSingleYear(Number(e.target.value))}
                >
                  {yearOptions.map((y) => (
                    <MenuItem key={y} value={y}>
                      {y}
                    </MenuItem>
                  ))}
                </Select>
              </FormControl>
            </Stack>
          )}

          {mode === 'last_n' && (
            <Stack spacing={1.5}>
              <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1 }}>
                {QUICK_MONTHS.map((n) => (
                  <Chip
                    key={n}
                    label={n === 1 ? '1 mes (actual)' : `${n} meses`}
                    color={Number(lastN) === n ? 'primary' : 'default'}
                    variant={Number(lastN) === n ? 'filled' : 'outlined'}
                    onClick={() => {
                      setLastN(String(n))
                      setErrorMsg('')
                    }}
                    clickable
                  />
                ))}
              </Box>
              <TextField
                size='small'
                type='number'
                label='Cantidad de meses (1 a 24)'
                slotProps={{ htmlInput: { min: 1, max: 24, step: 1 } }}
                value={lastN}
                onChange={(e) => {
                  setLastN(e.target.value)
                  setErrorMsg('')
                }}
                helperText='Incluye el mes actual hacia atrás.'
              />
            </Stack>
          )}

          {mode === 'range' && (
            <Stack spacing={1.5}>
              <Typography variant='caption' color='text.secondary' sx={{ fontWeight: 600 }}>
                Desde
              </Typography>
              <Stack direction='row' spacing={1.5}>
                <FormControl fullWidth size='small'>
                  <InputLabel id='exp-from-month'>Mes</InputLabel>
                  <Select
                    labelId='exp-from-month'
                    label='Mes'
                    value={fromMonth}
                    onChange={(e) => setFromMonth(e.target.value)}
                  >
                    {MONTH_OPTIONS.map((m) => (
                      <MenuItem key={m.value} value={m.value}>
                        {m.label}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
                <FormControl size='small' sx={{ minWidth: 110 }}>
                  <InputLabel id='exp-from-year'>Año</InputLabel>
                  <Select
                    labelId='exp-from-year'
                    label='Año'
                    value={fromYear}
                    onChange={(e) => setFromYear(Number(e.target.value))}
                  >
                    {yearOptions.map((y) => (
                      <MenuItem key={y} value={y}>
                        {y}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Stack>

              <Typography variant='caption' color='text.secondary' sx={{ fontWeight: 600 }}>
                Hasta
              </Typography>
              <Stack direction='row' spacing={1.5}>
                <FormControl fullWidth size='small'>
                  <InputLabel id='exp-to-month'>Mes</InputLabel>
                  <Select
                    labelId='exp-to-month'
                    label='Mes'
                    value={toMonth}
                    onChange={(e) => setToMonth(e.target.value)}
                  >
                    {MONTH_OPTIONS.map((m) => (
                      <MenuItem key={m.value} value={m.value}>
                        {m.label}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
                <FormControl size='small' sx={{ minWidth: 110 }}>
                  <InputLabel id='exp-to-year'>Año</InputLabel>
                  <Select
                    labelId='exp-to-year'
                    label='Año'
                    value={toYear}
                    onChange={(e) => setToYear(Number(e.target.value))}
                  >
                    {yearOptions.map((y) => (
                      <MenuItem key={y} value={y}>
                        {y}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Stack>
            </Stack>
          )}
        </Stack>
      </DialogContent>

      <DialogActions sx={{ justifyContent: 'space-between', px: 2.5, py: 2 }}>
        <Button
          variant='contained'
          startIcon={
            exporting ? <CircularProgress size={16} color='inherit' /> : <DownloadOutlinedIcon />
          }
          onClick={handleDownload}
          disabled={exporting}
        >
          {exporting ? 'Generando...' : 'Descargar Excel'}
        </Button>
        <Button variant='outlined' color='error' onClick={handleClose} disabled={exporting}>
          Cancelar
        </Button>
      </DialogActions>
    </Dialog>
  )
}

export default ExportRegistrosDialog
