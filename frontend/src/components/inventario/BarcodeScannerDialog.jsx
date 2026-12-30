import { useEffect, useRef, useState } from 'react'
import { BrowserMultiFormatReader } from '@zxing/browser'
import { BarcodeFormat, DecodeHintType } from '@zxing/library'
import CloseIcon from '@mui/icons-material/Close'
import FlashlightOffIcon from '@mui/icons-material/FlashlightOff'
import FlashlightOnIcon from '@mui/icons-material/FlashlightOn'
import QrCodeScannerIcon from '@mui/icons-material/QrCodeScanner'
import {
  Alert,
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  IconButton,
  Stack,
  TextField,
  Typography
} from '@mui/material'

const NATIVE_FORMATS = [
  'ean_13',
  'ean_8',
  'code_128',
  'code_39',
  'upc_a',
  'upc_e',
  'itf',
  'qr_code'
]

const ZXING_FORMATS = [
  BarcodeFormat.EAN_13,
  BarcodeFormat.EAN_8,
  BarcodeFormat.CODE_128,
  BarcodeFormat.CODE_39,
  BarcodeFormat.UPC_A,
  BarcodeFormat.UPC_E,
  BarcodeFormat.ITF,
  BarcodeFormat.QR_CODE
]

function BarcodeScannerDialog({ open, onClose, onDetected, title = 'Escanear código de barras' }) {
  const [videoEl, setVideoEl] = useState(null)
  const streamRef = useRef(null)
  const rafRef = useRef(null)
  const zxingControlsRef = useRef(null)
  const [cameraError, setCameraError] = useState('')
  const [cameraReady, setCameraReady] = useState(false)
  const [torchOn, setTorchOn] = useState(false)
  const [torchNotice, setTorchNotice] = useState('')
  const [manualCode, setManualCode] = useState('')

  useEffect(() => {
    if (!open || !videoEl) return undefined

    let cancelled = false
    setCameraError('')
    setCameraReady(false)
    setTorchOn(false)
    setTorchNotice('')
    setManualCode('')

    const stopCamera = () => {
      if (rafRef.current) {
        cancelAnimationFrame(rafRef.current)
        rafRef.current = null
      }
      if (zxingControlsRef.current) {
        try {
          zxingControlsRef.current.stop()
        } catch {
          // ignore
        }
        zxingControlsRef.current = null
      }
      if (streamRef.current) {
        streamRef.current.getTracks().forEach((track) => track.stop())
        streamRef.current = null
      }
      if (videoEl) {
        videoEl.srcObject = null
      }
    }

    const handleCode = (raw) => {
      const value = String(raw || '').trim()
      if (!value || cancelled) return
      cancelled = true
      if (navigator.vibrate) {
        try {
          navigator.vibrate(60)
        } catch {
          // ignore
        }
      }
      stopCamera()
      onDetected(value)
      onClose()
    }

    const startCamera = async () => {
      if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
        setCameraError(
          'El navegador bloqueó la cámara porque estás en HTTP. Entra por https:// (con el certificado instalado) o escribe el código abajo.'
        )
        return
      }

      try {
        // Request HD 1080p rear camera so thin 1D pharmacy barcodes stay sharp on iOS/Android.
        const stream = await navigator.mediaDevices.getUserMedia({
          video: {
            facingMode: { ideal: 'environment' },
            width: { ideal: 1920, min: 1280 },
            height: { ideal: 1080, min: 720 }
          },
          audio: false
        })
        if (cancelled) {
          stream.getTracks().forEach((t) => t.stop())
          return
        }

        // Apply continuous autofocus if supported.
        const [videoTrack] = stream.getVideoTracks()
        if (videoTrack && typeof videoTrack.getCapabilities === 'function') {
          try {
            const caps = videoTrack.getCapabilities()
            if (Array.isArray(caps.focusMode) && caps.focusMode.includes('continuous')) {
              await videoTrack.applyConstraints({ advanced: [{ focusMode: 'continuous' }] })
            }
          } catch {
            // Optional camera constraints; ignore if unsupported
          }
        }

        streamRef.current = stream
        videoEl.setAttribute('playsinline', 'true')
        videoEl.setAttribute('webkit-playsinline', 'true')
        videoEl.muted = true
        videoEl.srcObject = stream
        await videoEl.play()
        setCameraReady(true)

        // Native BarcodeDetector (Android Chrome / Edge)
        if (typeof window.BarcodeDetector !== 'undefined') {
          const detector = new window.BarcodeDetector({ formats: NATIVE_FORMATS })
          let lastCheck = 0

          const scanFrame = async (timestamp) => {
            if (cancelled) return
            if (videoEl.readyState >= 2 && timestamp - lastCheck > 120) {
              lastCheck = timestamp
              try {
                const codes = await detector.detect(videoEl)
                if (codes && codes.length > 0 && codes[0].rawValue) {
                  handleCode(codes[0].rawValue)
                  return
                }
              } catch {
                // Ignore transient frame decode errors
              }
            }
            rafRef.current = requestAnimationFrame(scanFrame)
          }

          rafRef.current = requestAnimationFrame(scanFrame)
          return
        }

        // Optimized ZXing decoder for iPhone (Safari & Chrome iOS):
        // TRY_HARDER + restricted pharmacy barcode formats + fast 100ms scan cadence.
        const hints = new Map()
        hints.set(DecodeHintType.TRY_HARDER, true)
        hints.set(DecodeHintType.POSSIBLE_FORMATS, ZXING_FORMATS)

        const reader = new BrowserMultiFormatReader(hints, {
          delayBetweenScanAttempts: 100,
          delayBetweenScanSuccess: 300
        })
        const controls = await reader.decodeFromStream(stream, videoEl, (result) => {
          if (result && typeof result.getText === 'function') {
            handleCode(result.getText())
          }
        })
        if (cancelled) {
          controls.stop()
          return
        }
        zxingControlsRef.current = controls
      } catch (err) {
        if (!cancelled) {
          setCameraError(
            err?.name === 'NotAllowedError'
              ? 'Permiso de cámara denegado. Habilítalo en Ajustes del navegador o escribe el código abajo.'
              : 'No se pudo iniciar la cámara trasera. Verifica que entraste por https:// o escribe el código abajo.'
          )
        }
      }
    }

    startCamera()

    return () => {
      cancelled = true
      stopCamera()
    }
  }, [open, videoEl, onClose, onDetected])

  const toggleTorch = async () => {
    setTorchNotice('')
    const track = streamRef.current?.getVideoTracks?.()[0]
    if (!track) return
    const next = !torchOn
    try {
      const caps = typeof track.getCapabilities === 'function' ? track.getCapabilities() : null
      if (caps && 'torch' in caps && !caps.torch) {
        setTorchNotice(
          'Este navegador no expone control de linterna web. Si necesitas luz, enciéndela desde el Centro de Control.'
        )
        return
      }
      try {
        await track.applyConstraints({ advanced: [{ torch: next }] })
      } catch {
        await track.applyConstraints({ torch: next })
      }
      setTorchOn(next)
    } catch {
      setTorchNotice(
        'Este navegador no permite activar la linterna desde la web (limitación de iOS/dispositivo). Puedes encenderla desde el Centro de Control.'
      )
    }
  }

  const handleManualSubmit = () => {
    const cleaned = manualCode.trim()
    if (!cleaned) return
    onDetected(cleaned)
    onClose()
  }

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth='xs'>
      <DialogTitle sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', fontWeight: 700 }}>
        <Stack direction='row' spacing={1} alignItems='center'>
          <QrCodeScannerIcon color='primary' />
          <span>{title}</span>
        </Stack>
        <IconButton size='small' onClick={onClose} aria-label='Cerrar'>
          <CloseIcon fontSize='small' />
        </IconButton>
      </DialogTitle>
      <DialogContent dividers>
        <Stack spacing={2}>
          {cameraError ? (
            <Alert severity='warning'>{cameraError}</Alert>
          ) : (
            <Box
              sx={{
                position: 'relative',
                width: '100%',
                aspectRatio: '4 / 3',
                bgcolor: '#111827',
                borderRadius: 2,
                overflow: 'hidden',
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center'
              }}
            >
              <video
                ref={setVideoEl}
                autoPlay
                playsInline
                muted
                style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
              />
              {cameraReady && (
                <Box
                  sx={{
                    position: 'absolute',
                    width: '88%',
                    height: '36%',
                    border: '2px solid rgba(59, 130, 246, 0.95)',
                    borderRadius: 2,
                    boxShadow: '0 0 0 9999px rgba(0, 0, 0, 0.35)',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    pointerEvents: 'none'
                  }}
                >
                  <Box
                    sx={{
                      width: '92%',
                      height: '2px',
                      bgcolor: 'rgba(239, 68, 68, 0.75)'
                    }}
                  />
                </Box>
              )}
              {!cameraReady && (
                <Typography variant='caption' sx={{ color: '#e5e7eb', position: 'absolute' }}>
                  Iniciando cámara trasera HD...
                </Typography>
              )}
            </Box>
          )}

          <Stack direction='row' justifyContent='space-between' alignItems='center' spacing={1}>
            <Typography variant='caption' color='text.secondary'>
              Mantén el envase a unos 15–20 cm de distancia y bien iluminado.
            </Typography>
            {cameraReady && (
              <Button
                size='small'
                variant={torchOn ? 'contained' : 'outlined'}
                color={torchOn ? 'warning' : 'primary'}
                startIcon={
                  torchOn ? (
                    <FlashlightOffIcon fontSize='small' />
                  ) : (
                    <FlashlightOnIcon fontSize='small' />
                  )
                }
                onClick={toggleTorch}
                sx={{ flexShrink: 0 }}
              >
                {torchOn ? 'Apagar luz' : 'Linterna'}
              </Button>
            )}
          </Stack>

          {torchNotice && (
            <Alert severity='info' sx={{ py: 0.25 }}>
              {torchNotice}
            </Alert>
          )}

          <Stack direction='row' spacing={1}>
            <TextField
              size='small'
              fullWidth
              label='Código manual'
              value={manualCode}
              onChange={(e) => setManualCode(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') handleManualSubmit()
              }}
            />
            <Button
              variant='contained'
              onClick={handleManualSubmit}
              disabled={!manualCode.trim()}
              sx={{ flexShrink: 0 }}
            >
              Usar
            </Button>
          </Stack>
        </Stack>
      </DialogContent>
      <DialogActions sx={{ px: 2.5, py: 1.5 }}>
        <Button variant='outlined' color='error' onClick={onClose}>
          Cerrar
        </Button>
      </DialogActions>
    </Dialog>
  )
}

export default BarcodeScannerDialog
