import { useState } from 'react'
import BackupOutlinedIcon from '@mui/icons-material/BackupOutlined'
import DownloadOutlinedIcon from '@mui/icons-material/DownloadOutlined'
import Alert from '@mui/material/Alert'
import Box from '@mui/material/Box'
import Button from '@mui/material/Button'
import CircularProgress from '@mui/material/CircularProgress'
import Stack from '@mui/material/Stack'
import { inventarioApi } from '../../api/endpoints.js'
import { useUser } from '../../context/useUser.jsx'
import MedsTable from './MedsTable.jsx'

function triggerBrowserDownload(blob, filename) {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

function Inventario() {
  const { user, isManager } = useUser()
  const canExport = isManager()
  const isJefe = user?.cargo === 'jefe_almacen'

  const [exporting, setExporting] = useState(false)
  const [backingUp, setBackingUp] = useState(false)
  const [actionError, setActionError] = useState('')

  const handleExportExcel = async () => {
    setActionError('')
    setExporting(true)
    try {
      const { blob, filename } = await inventarioApi.exportExcel()
      triggerBrowserDownload(blob, filename)
    } catch (err) {
      setActionError(err?.message || 'No se pudo exportar el inventario a Excel.')
    } finally {
      setExporting(false)
    }
  }

  const handleDownloadBackup = async () => {
    setActionError('')
    setBackingUp(true)
    try {
      const { blob, filename } = await inventarioApi.downloadBackup()
      triggerBrowserDownload(blob, filename)
    } catch (err) {
      setActionError(err?.message || 'No se pudo descargar el respaldo de la base de datos.')
    } finally {
      setBackingUp(false)
    }
  }

  return (
    <Box sx={{ width: '100%' }}>
      <MedsTable />

      {canExport && (
        <Box
          sx={{
            mt: 2,
            display: 'flex',
            flexDirection: 'column',
            gap: 1.5,
            alignItems: { xs: 'stretch', sm: 'flex-end' }
          }}
        >
          {actionError && (
            <Alert severity='error' onClose={() => setActionError('')} sx={{ width: '100%' }}>
              {actionError}
            </Alert>
          )}
          <Stack
            direction={{ xs: 'column', sm: 'row' }}
            spacing={1.5}
            justifyContent='flex-end'
            sx={{ width: { xs: '100%', sm: 'auto' } }}
          >
            {isJefe && (
              <Button
                variant='outlined'
                color='inherit'
                startIcon={
                  backingUp ? <CircularProgress size={16} color='inherit' /> : <BackupOutlinedIcon />
                }
                onClick={handleDownloadBackup}
                disabled={backingUp || exporting}
                sx={{ px: 2.5, borderColor: '#d1d5db', color: 'text.secondary' }}
              >
                {backingUp ? 'Generando respaldo...' : 'Respaldo (.db)'}
              </Button>
            )}
            <Button
              variant='outlined'
              color='primary'
              startIcon={
                exporting ? <CircularProgress size={16} color='inherit' /> : <DownloadOutlinedIcon />
              }
              onClick={handleExportExcel}
              disabled={exporting || backingUp}
              sx={{ px: 2.5 }}
            >
              {exporting ? 'Generando Excel...' : 'Exportar a Excel'}
            </Button>
          </Stack>
        </Box>
      )}
    </Box>
  )
}

export default Inventario
