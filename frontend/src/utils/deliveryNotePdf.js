function escapeHtml(raw) {
  return String(raw ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

/**
 * Opens a clean print/PDF delivery note for completed orders.
 * Uses the browser's native Print -> Save as PDF dialog with zero heavy PDF library overhead.
 * @param {{ pedidos: Array<any>, responsable?: string, fechaLabel?: string }} options
 */
export function printDeliveryNote({ pedidos, responsable = '', fechaLabel = '' }) {
  if (!Array.isArray(pedidos) || pedidos.length === 0) return false

  const now = new Date()
  const generatedAt = now.toLocaleString('es-VE', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit'
  })

  const totalUnits = pedidos.reduce((sum, p) => sum + (Number(p.cantidad) || 0), 0)
  const rowsHtml = pedidos
    .map(
      (p, idx) => `
      <tr>
        <td class="num">${idx + 1}</td>
        <td>${escapeHtml(p.nombre_medicamento)}</td>
        <td>${escapeHtml(p.codigo_lote)}</td>
        <td class="num"><strong>${escapeHtml(p.cantidad)}</strong></td>
        <td>${escapeHtml(p.fecha || '')}</td>
      </tr>`
    )
    .join('')

  const html = `<!doctype html>
<html lang="es">
<head>
  <meta charset="utf-8" />
  <title>Nota de Entrega - Almacén de Farmacia HLO</title>
  <style>
    @page { size: letter; margin: 16mm; }
    * { box-sizing: border-box; }
    body {
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Arial, sans-serif;
      color: #111827;
      margin: 0;
      padding: 0;
      font-size: 13px;
      line-height: 1.4;
    }
    .header {
      display: flex;
      justify-content: space-between;
      align-items: flex-start;
      border-bottom: 2px solid #1976d2;
      padding-bottom: 10px;
      margin-bottom: 16px;
    }
    .header h1 {
      margin: 0 0 4px 0;
      font-size: 18px;
      color: #0d47a1;
    }
    .header p { margin: 0; color: #4b5563; font-size: 12px; }
    .meta {
      text-align: right;
      font-size: 12px;
      color: #374151;
    }
    .meta div { margin-bottom: 2px; }
    .notice {
      background: #f3f4f6;
      border: 1px solid #e5e7eb;
      border-radius: 6px;
      padding: 8px 12px;
      margin-bottom: 14px;
      font-size: 12px;
      color: #374151;
    }
    table {
      width: 100%;
      border-collapse: collapse;
      margin-bottom: 16px;
    }
    th, td {
      border: 1px solid #d1d5db;
      padding: 7px 9px;
      text-align: left;
    }
    th {
      background: #e3f2fd;
      color: #0d47a1;
      font-weight: 700;
      font-size: 12px;
      text-transform: uppercase;
    }
    td.num, th.num { text-align: right; width: 70px; }
    tfoot td {
      background: #f9fafb;
      font-weight: 700;
    }
    .signatures {
      display: flex;
      justify-content: space-between;
      gap: 32px;
      margin-top: 48px;
      page-break-inside: avoid;
    }
    .sig-box {
      flex: 1;
      text-align: center;
    }
    .sig-line {
      border-top: 1px solid #374151;
      padding-top: 6px;
      font-size: 12px;
      color: #374151;
    }
    .sig-sub {
      font-size: 11px;
      color: #6b7280;
      margin-top: 2px;
    }
    .print-bar {
      margin-top: 20px;
      text-align: right;
    }
    .print-bar button {
      background: #1976d2;
      color: #fff;
      border: 0;
      border-radius: 6px;
      padding: 8px 16px;
      font-size: 13px;
      font-weight: 600;
      cursor: pointer;
    }
    @media print {
      .print-bar { display: none; }
    }
  </style>
</head>
<body>
  <div class="header">
    <div>
      <h1>Almacén de Farmacia HLO</h1>
      <p>Nota de Entrega de Medicamentos (Formato provisional)</p>
    </div>
    <div class="meta">
      <div><strong>Emitido:</strong> ${escapeHtml(generatedAt)}</div>
      ${fechaLabel ? `<div><strong>Período:</strong> ${escapeHtml(fechaLabel)}</div>` : ''}
      ${responsable ? `<div><strong>Responsable:</strong> ${escapeHtml(responsable)}</div>` : ''}
    </div>
  </div>

  <div class="notice">
    Detalle de medicamentos despachados desde el Almacén hacia Farmacia.
  </div>

  <table>
    <thead>
      <tr>
        <th class="num">#</th>
        <th>Medicamento</th>
        <th>Lote</th>
        <th class="num">Cantidad</th>
        <th>Fecha</th>
      </tr>
    </thead>
    <tbody>
      ${rowsHtml}
    </tbody>
    <tfoot>
      <tr>
        <td colspan="3">TOTAL (${pedidos.length} ${pedidos.length === 1 ? 'ítem' : 'ítems'})</td>
        <td class="num">${totalUnits}</td>
        <td></td>
      </tr>
    </tfoot>
  </table>

  <div class="signatures">
    <div class="sig-box">
      <div class="sig-line">Entregado por (Almacén)</div>
      <div class="sig-sub">${escapeHtml(responsable || 'Nombre, firma y cédula')}</div>
    </div>
    <div class="sig-box">
      <div class="sig-line">Recibido por (Farmacia)</div>
      <div class="sig-sub">Nombre, firma y cédula</div>
    </div>
  </div>

  <div class="print-bar">
    <button onclick="window.print()">Imprimir / Guardar PDF</button>
  </div>
  <script>
    window.addEventListener('load', function () {
      setTimeout(function () { window.print(); }, 250);
    });
  </script>
</body>
</html>`

  const win = window.open('', '_blank', 'width=860,height=720')
  if (!win) {
    return false
  }
  win.document.open()
  win.document.write(html)
  win.document.close()
  return true
}
