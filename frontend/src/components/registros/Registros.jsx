import {
  Alert,
  Box,
  Chip,
  Paper,
  Stack,
  Typography,
  useMediaQuery,
  useTheme
} from '@mui/material'
import { DataGrid } from '@mui/x-data-grid'
import { useRegQuery } from '../../Queries/regQuery.jsx'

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

function Registros() {
  const theme = useTheme()
  const isDesktop = useMediaQuery(theme.breakpoints.up('md'))
  const { data, isLoading, isError, error } = useRegQuery()

  const rows = Array.isArray(data) ? data : []

  const columns = [
    {
      field: 'medicamento_nombre',
      headerName: 'Medicamento',
      minWidth: 150,
      flex: 1.2,
      resizable: false,
      editable: false,
      disableColumnMenu: true
    },
    {
      field: 'codigo_lote',
      headerName: 'Lote',
      minWidth: 110,
      flex: 0.8,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      sortable: false
    },
    {
      field: 'cantidad',
      headerName: 'Movimiento',
      minWidth: 100,
      flex: 0.7,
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
      minWidth: 145,
      flex: 1,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      valueFormatter: (value) => formatFechaHora(value)
    },
    {
      field: 'nombre_usuario',
      headerName: 'Responsable',
      minWidth: 140,
      flex: 1,
      resizable: false,
      editable: false,
      disableColumnMenu: true
    },
    {
      field: 'nota',
      headerName: 'Nota',
      minWidth: 180,
      flex: 1.5,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      valueFormatter: (value) => value || '—'
    }
  ]

  return (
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
          label={`${rows.length} ${rows.length === 1 ? 'registro' : 'registros'}`}
          size='small'
          sx={{ fontWeight: 600 }}
        />
      </Stack>

      {isError && (
        <Alert severity='error' sx={{ m: 2, mb: 0 }}>
          {error?.message || 'Error al cargar los registros.'}
        </Alert>
      )}

      <Box sx={{ width: '100%' }}>
        <DataGrid
          columns={columns}
          rows={rows}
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
            noRowsLabel: 'Aún no hay movimientos registrados'
          }}
          sx={{
            border: 0,
            '& .MuiDataGrid-columnHeaders': { bgcolor: '#f9fafb' }
          }}
        />
      </Box>
    </Paper>
  )
}

export default Registros
