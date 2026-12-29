import { useState } from 'react'
import DownloadOutlinedIcon from '@mui/icons-material/DownloadOutlined'
import Alert from '@mui/material/Alert'
import Box from '@mui/material/Box'
import Button from '@mui/material/Button'
import CircularProgress from '@mui/material/CircularProgress'
import { inventarioApi } from '../../api/endpoints.js'
import { useUser } from '../../context/useUser.jsx'
import MedsTable from './MedsTable.jsx'

function Inventario() {
  const { isManager } = useUser()
  const canExport = isManager()

  const [exporting, setExporting] = useState(false)
  const [exportError, setExportError] = useState('')

  const handleExportExcel = async () => {
    setExportError('')
    setExporting(true)
    try {
      const { blob, filename } = await inventarioApi.exportExcel()
      const url = URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = url
      link.download = filename
      document.body.appendChild(link)
      link.click()
      link.remove()
      URL.revokeObjectURL(url)
    } catch (err) {
      setExportError(err?.message || 'No se pudo exportar el inventario a Excel.')
    } finally {
      setExporting(false)
    }
  }

  return (
    <Box sx={{ width: '100%' }}>
      <MedsTable />

      {canExport && (
        <Box sx={{ mt: 2, display: 'flex', flexDirection: 'column', gap: 1.5, alignItems: { xs: 'stretch', sm: 'flex-end' } }}>
          {exportError && (
            <Alert severity='error' onClose={() => setExportError('')} sx={{ width: '100%' }}>
              {exportError}
            </Alert>
          )}
          <Button
            variant='outlined'
            color='primary'
            startIcon={
              exporting ? <CircularProgress size={16} color='inherit' /> : <DownloadOutlinedIcon />
            }
            onClick={handleExportExcel}
            disabled={exporting}
            sx={{ px: 2.5 }}
          >
            {exporting ? 'Generando Excel...' : 'Exportar a Excel'}
          </Button>
        </Box>
      )}
    </Box>
  )
}

export default Inventario
