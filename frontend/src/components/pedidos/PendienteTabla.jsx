import DeleteOutlineIcon from '@mui/icons-material/DeleteOutlined'
import EditOutlinedIcon from '@mui/icons-material/EditOutlined'
import WarningAmberIcon from '@mui/icons-material/WarningAmber'
import {
  Box,
  Chip,
  IconButton,
  Tooltip,
  Typography,
  useMediaQuery,
  useTheme
} from '@mui/material'
import { DataGrid } from '@mui/x-data-grid'

function PendienteTabla({
  data,
  isLoading,
  selectionModel,
  onSelectionModelChange,
  onEditPedido,
  onRejectPedido,
  canReject = false
}) {
  const theme = useTheme()
  const isDesktop = useMediaQuery(theme.breakpoints.up('md'))
  const rows = Array.isArray(data) ? data : []

  const columns = [
    {
      field: 'nombre_medicamento',
      headerName: 'Medicamento',
      minWidth: 140,
      flex: 1.3,
      resizable: false,
      editable: false,
      disableColumnMenu: true
    },
    {
      field: 'codigo_lote',
      headerName: 'Lote',
      minWidth: 95,
      flex: 0.85,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      sortable: false
    },
    {
      field: 'stock_actual',
      headerName: 'Stock',
      minWidth: 80,
      flex: 0.65,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      sortable: false,
      renderCell: (params) => {
        const stock = params.value ?? 0
        const insufficient = params.row.cantidad > stock
        return (
          <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
            <Chip
              size='small'
              label={stock}
              color={insufficient ? 'error' : 'default'}
              variant={insufficient ? 'filled' : 'outlined'}
              sx={{ fontWeight: 700, minWidth: 42 }}
            />
          </Box>
        )
      }
    },
    {
      field: 'cantidad',
      headerName: 'Cantidad',
      minWidth: 95,
      flex: 0.75,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      sortable: false,
      renderCell: (params) => {
        const insufficient = params.value > (params.row.stock_actual ?? 0)
        return (
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5, height: '100%' }}>
            <Typography
              variant='body2'
              sx={{
                fontWeight: 700,
                color: insufficient ? 'error.main' : 'text.primary'
              }}
            >
              {params.value}
            </Typography>
            {insufficient && (
              <Tooltip title={`Supera el stock disponible (${params.row.stock_actual ?? 0})`}>
                <WarningAmberIcon color='error' sx={{ fontSize: 16 }} />
              </Tooltip>
            )}
          </Box>
        )
      }
    },
    {
      field: 'fecha',
      headerName: 'Fecha',
      minWidth: 100,
      flex: 0.8,
      resizable: false,
      editable: false,
      disableColumnMenu: true
    },
    {
      field: 'acciones',
      headerName: '',
      width: canReject ? 92 : 56,
      sortable: false,
      filterable: false,
      resizable: false,
      disableColumnMenu: true,
      align: 'center',
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'center', height: '100%' }}>
          <Tooltip title='Editar cantidad'>
            <IconButton
              size='small'
              color='primary'
              aria-label='Editar cantidad'
              onClick={(e) => {
                e.stopPropagation()
                onEditPedido?.(params.row)
              }}
            >
              <EditOutlinedIcon fontSize='small' />
            </IconButton>
          </Tooltip>
          {canReject && (
            <Tooltip title='Rechazar pedido'>
              <IconButton
                size='small'
                color='error'
                aria-label='Rechazar pedido'
                onClick={(e) => {
                  e.stopPropagation()
                  onRejectPedido?.(params.row)
                }}
              >
                <DeleteOutlineIcon fontSize='small' />
              </IconButton>
            </Tooltip>
          )}
        </Box>
      )
    }
  ]

  return (
    <Box sx={{ width: '100%' }}>
      <DataGrid
        columns={columns}
        rows={rows}
        loading={isLoading}
        checkboxSelection
        disableRowSelectionOnClick
        rowSelectionModel={selectionModel}
        onRowSelectionModelChange={onSelectionModelChange}
        columnVisibilityModel={{
          fecha: isDesktop
        }}
        hideFooterPagination
        pagination={false}
        hideFooter
        localeText={{
          noRowsLabel: 'No hay pedidos pendientes'
        }}
        sx={{
          border: 0,
          minHeight: 160,
          '& .MuiDataGrid-columnHeaders': { bgcolor: '#f9fafb' },
          '& .MuiDataGrid-row:hover': { bgcolor: '#f0f7ff' }
        }}
      />
    </Box>
  )
}

export default PendienteTabla
