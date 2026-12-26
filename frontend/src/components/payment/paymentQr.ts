import QRCode from 'qrcode'

// Preserve the exact payment payload (including opaque app schemes). Use a
// whole number of pixels per module in both the PNG and the desktop preview.
export async function renderPaymentQr(canvas: HTMLCanvasElement, payload: string) {
  const scale = 12
  await QRCode.toCanvas(canvas, payload, {
    scale,
    margin: 4,
    errorCorrectionLevel: 'M',
    color: { dark: '#000000', light: '#ffffff' },
  })
  const modules = canvas.width / scale
  const size = modules * Math.max(1, Math.floor(320 / modules))
  canvas.style.width = `${size}px`
  canvas.style.height = 'auto'
  canvas.style.imageRendering = 'pixelated'
}
