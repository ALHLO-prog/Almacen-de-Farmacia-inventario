import Box from '@mui/material/Box'
import { DataGrid } from '@mui/x-data-grid'

function CompletadoTabla({ data, isLoading }) {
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
      minWidth: 100,
      flex: 0.9,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      sortable: false
    },
    {
      field: 'cantidad',
      headerName: 'Cantidad',
      minWidth: 90,
      flex: 0.6,
      resizable: false,
      editable: false,
      disableColumnMenu: true,
      sortable: false
    },
    {
      field: 'fecha',
      headerName: 'Fecha',
      minWidth: 105,
      flex: 0.8,
      resizable: false,
      editable: false,
      disableColumnMenu: true
    }
  ]

  return (
    <Box sx={{ width: '100%' }}>
      <DataGrid
        columns={columns}
        rows={Array.isArray(data) ? data : []}
        loading={isLoading}
        hideFooterPagination
        pagination={false}
        hideFooter
        localeText={{
          noRowsLabel: 'No hay pedidos completados'
        }}
        sx={{
          border: 0,
          minHeight: 160,
          '& .MuiDataGrid-columnHeaders': { bgcolor: '#f9fafb' }
        }}
      />
    </Box>
  )
}

export default CompletadoTabla
