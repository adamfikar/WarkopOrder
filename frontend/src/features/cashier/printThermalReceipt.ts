import type { OrderView, StoreSettings } from '@/shared/types/api';
import { formatDateTimeWIB, formatRupiah } from '@/shared/utils/format';

function escapeHtml(s: string): string {
  return s
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;');
}

export function printThermalReceipt(
  order: OrderView,
  store?: StoreSettings,
  paperWidth: '58mm' | '80mm' = '58mm',
) {
  const outletName = store?.outlet_name || 'WarkopOrder';
  const address = store?.address || '';
  const phone = store?.phone || '';
  const isPaid = order.payment_status === 'PAID';

  const itemsHtml = order.items
    .filter((i) => i.status !== 'CANCELLED')
    .map((item) => {
      const mods =
        item.modifiers.length > 0
          ? `<div class="sub">+ ${escapeHtml(item.modifiers.map((m) => m.option_name).join(', '))}</div>`
          : '';
      const note = item.item_note
        ? `<div class="sub">Note: ${escapeHtml(item.item_note)}</div>`
        : '';
      return `
        <div class="item">
          <div class="row">
            <span class="name">${item.quantity}x ${escapeHtml(item.menu_name)}</span>
            <span class="amt">${escapeHtml(formatRupiah(item.final_amount))}</span>
          </div>
          ${mods}
          ${note}
        </div>
      `;
    })
    .join('');

  const extrasHtml = [
    order.service_charge_amount > 0
      ? `<div class="row"><span>Service (${order.service_charge_percent}%)</span><span>${escapeHtml(formatRupiah(order.service_charge_amount))}</span></div>`
      : '',
    order.tax_amount > 0
      ? `<div class="row"><span>Pajak (${order.tax_rate_percent}%)</span><span>${escapeHtml(formatRupiah(order.tax_amount))}</span></div>`
      : '',
    order.packaging_fee_amount > 0
      ? `<div class="row"><span>Kemasan</span><span>${escapeHtml(formatRupiah(order.packaging_fee_amount))}</span></div>`
      : '',
  ].join('');

  const html = `<!doctype html>
<html lang="id">
<head>
  <meta charset="UTF-8" />
  <title>Struk ${escapeHtml(order.order_number)}</title>
  <style>
    @page {
      size: ${paperWidth} auto;
      margin: 2mm;
    }
    * { box-sizing: border-box; margin: 0; padding: 0; }
    body {
      width: ${paperWidth === '58mm' ? '54mm' : '74mm'};
      font-family: 'Courier New', Courier, monospace;
      font-size: ${paperWidth === '58mm' ? '11px' : '12px'};
      line-height: 1.35;
      color: #000;
      background: #fff;
    }
    .center { text-align: center; }
    .bold { font-weight: 700; }
    .title { font-size: ${paperWidth === '58mm' ? '14px' : '16px'}; font-weight: 700; }
    .muted { font-size: 10px; }
    .line { border-top: 1px dashed #000; margin: 6px 0; }
    .row { display: flex; justify-content: space-between; gap: 6px; }
    .name { flex: 1; }
    .amt { white-space: nowrap; }
    .item { margin-bottom: 4px; }
    .sub { font-size: 10px; padding-left: 10px; }
    .total { font-size: ${paperWidth === '58mm' ? '13px' : '15px'}; font-weight: 700; margin-top: 2px; }
    .badge {
      display: inline-block;
      border: 1px solid #000;
      padding: 1px 6px;
      margin-top: 4px;
      font-weight: 700;
      font-size: 10px;
    }
    .footer { margin-top: 10px; text-align: center; font-size: 10px; }
  </style>
</head>
<body>
  <div class="center">
    <div class="title">${escapeHtml(outletName)}</div>
    ${address ? `<div class="muted">${escapeHtml(address)}</div>` : ''}
    ${phone ? `<div class="muted">Telp: ${escapeHtml(phone)}</div>` : ''}
    <div class="badge">${isPaid ? 'STRUK LUNAS' : 'TAGIHAN / BELUM LUNAS'}</div>
  </div>

  <div class="line"></div>
  <div class="row"><span>No. Order</span><span class="bold">${escapeHtml(order.order_number)}</span></div>
  <div class="row"><span>Waktu</span><span>${escapeHtml(formatDateTimeWIB(order.created_at))}</span></div>
  <div class="row"><span>Layanan</span><span>${escapeHtml(order.table_name || 'Bungkus (Takeaway)')}</span></div>
  ${order.customer_name ? `<div class="row"><span>Pelanggan</span><span>${escapeHtml(order.customer_name)}</span></div>` : ''}
  <div class="row"><span>Bayar</span><span>${escapeHtml(order.payment_method)}</span></div>

  <div class="line"></div>
  ${itemsHtml}
  <div class="line"></div>

  <div class="row"><span>Subtotal</span><span>${escapeHtml(formatRupiah(order.subtotal_amount))}</span></div>
  ${extrasHtml}
  <div class="row total"><span>TOTAL</span><span>${escapeHtml(formatRupiah(order.total_amount))}</span></div>

  <div class="line"></div>
  <div class="footer">
    <div>Terima kasih sudah mampir!</div>
    <div>Powered by WarkopOrder</div>
  </div>
</body>
</html>`;

  // Print via hidden iframe so browser pop-up blockers never interfere
  const iframe = document.createElement('iframe');
  iframe.style.position = 'fixed';
  iframe.style.right = '0';
  iframe.style.bottom = '0';
  iframe.style.width = '0';
  iframe.style.height = '0';
  iframe.style.border = '0';
  document.body.appendChild(iframe);

  const doc = iframe.contentWindow?.document;
  if (!doc || !iframe.contentWindow) {
    document.body.removeChild(iframe);
    return;
  }

  doc.open();
  doc.write(html);
  doc.close();

  iframe.contentWindow.focus();
  window.setTimeout(() => {
    iframe.contentWindow?.print();
    window.setTimeout(() => {
      document.body.removeChild(iframe);
    }, 1500);
  }, 150);
}
