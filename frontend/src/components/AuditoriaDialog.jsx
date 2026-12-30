import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import CloseIcon from '@mui/icons-material/Close'
import ManageHistoryIcon from '@mui/icons-material/ManageHistory'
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
  Typography
} from '@mui/material'
import { DataGrid } from '@mui/x-data-grid'
import { auditApi } from '../api/endpoints.js'
import { useUser } from '../context/useUser.jsx'

const ACTION_META = {
  usuario_aprobado: { label: 'Usuario aprobado', color: 'success', group: 'usuarios' },
  solicitud_rechazada: { label: 'Solicitud rechazada', color: 'error', group: 'usuarios' },
  usuario_actualizado: { label: 'Usuario modificado', color: 'warning', group: 'usuarios' },
  password_reseteado: { label: 'Contraseña reseteada', color: 'warning', group: 'usuarios' },
  nota_editada: { label: 'Nota editada', color: 'info', group: 'ediciones' },
  codigo_barras_editado: { label: 'Cód. barras editado', color: 'info', group: 'ediciones' }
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

function AuditoriaDialog({ open, onClose }) {
  const { isManager } = useUser()
  const canView = isManager()

  const [search, setSearch] = useState('')
  const [groupFilter, setGroupFilter] = useState('todos')

  const { data: entries = [], isLoading, isError, error } = useQuery({
    queryKey: ['auditoria'],
    queryFn: () => auditApi.list({ limit: 300, offset: 0 }),
    enabled: open && canView
  })

  const filtered = useMemo(() => {
    const term = search.trim().toLowerCase()
    return entries.filter((item) => {
      if (groupFilter !== 'todos') {
        const meta = ACTION_META[item.accion]
        if (!meta || meta.group !== groupFilter) return false
      }
      if (!term) return true
      const hay = [
        item.actor_nombre,
        String(item.actor_ci),
        ACTION_META[item.accion]?.label || item.accion,
        item.detalle
      ]
        .join(' ')
        .toLowerCase()
      return hay.includes(term)
    })
  }, [entries, search, groupFilter])

  const columns = [
    {
      field: 'fecha',
      headerName: 'Fecha',
      minWidth: 145,
      flex: 0.9,
      valueFormatter: (value) => formatDateTime(value)
    },
    {
      field: 'actor_nombre',
      headerName: 'Responsable',
      minWidth: 150,
      flex: 0.95,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', flexDirection: 'column', justifyContent: 'center', lineHeight: 1.2, py: 0.5 }}>
          <Typography variant='body2' sx={{ fontWeight: 600 }} noWrap>
            {params.row.actor_nombre}
          </Typography>
          <Typography variant='caption' color='text.secondary' noWrap>
            {`CI: ${params.row.actor_ci}`}
          </Typography>
        </Box>
      )
    },
    {
      field: 'accion',
      headerName: 'Acción',
      minWidth: 155,
      flex: 0.9,
      renderCell: (params) => {
        const meta = ACTION_META[params.value] || { label: params.value, color: 'default' }
        return (
          <Chip
            size='small'
            label={meta.label}
            color={meta.color}
            variant='outlined'
            sx={{ fontWeight: 600, fontSize: '0.74rem' }}
          />
        )
      }
    },
    {
      field: 'detalle',
      headerName: 'Detalle',
      minWidth: 240,
      flex: 1.8,
      renderCell: (params) => (
        <Typography variant='body2' sx={{ whiteSpace: 'normal', lineHeight: 1.35, py: 0.75 }}>
          {params.value || '—'}
        </Typography>
      )
    }
  ]

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth='md'>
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
          <ManageHistoryIcon color='primary' />
          <span>Historial de cambios</span>
          <Chip size='small' label={filtered.length} sx={{ fontWeight: 700 }} />
        </Stack>
        <IconButton size='small' onClick={onClose} aria-label='Cerrar'>
          <CloseIcon fontSize='small' />
        </IconButton>
      </DialogTitle>

      <DialogContent dividers>
        <Stack spacing={2}>
          <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.5}>
            <TextField
              size='small'
              fullWidth
              placeholder='Buscar por responsable, cédula o detalle...'
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
            <FormControl size='small' sx={{ minWidth: 180 }}>
              <InputLabel id='audit-group-label'>Categoría</InputLabel>
              <Select
                labelId='audit-group-label'
                label='Categoría'
                value={groupFilter}
                onChange={(e) => setGroupFilter(e.target.value)}
              >
                <MenuItem value='todos'>Todas</MenuItem>
                <MenuItem value='usuarios'>Usuarios y accesos</MenuItem>
                <MenuItem value='ediciones'>Ediciones de registros/lotes</MenuItem>
              </Select>
            </FormControl>
          </Stack>

          {isError && (
            <Alert severity='error'>
              {error?.message || 'No se pudo cargar el historial de cambios.'}
            </Alert>
          )}

          {isLoading ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', py: 5 }}>
              <CircularProgress size={28} />
            </Box>
          ) : (
            <Box sx={{ width: '100%' }}>
              <DataGrid
                rows={filtered}
                columns={columns}
                autoHeight
                getRowHeight={() => 'auto'}
                disableRowSelectionOnClick
                pageSizeOptions={[10, 25, 50]}
                initialState={{
                  pagination: { paginationModel: { pageSize: 10 } }
                }}
                localeText={{
                  noRowsLabel: 'Aún no hay cambios administrativos registrados.'
                }}
                sx={{
                  border: '1px solid #e5e7eb',
                  '& .MuiDataGrid-columnHeaders': { bgcolor: '#f9fafb' },
                  '& .MuiDataGrid-cell': { alignItems: 'center' }
                }}
              />
            </Box>
          )}
        </Stack>
      </DialogContent>

      <DialogActions sx={{ px: 2.5, py: 1.5 }}>
        <Button variant='outlined' onClick={onClose}>
          Cerrar
        </Button>
      </DialogActions>
    </Dialog>
  )
}

export default AuditoriaDialog
