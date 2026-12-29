let onLogout = () => {}
export const setOnLogout = f => { onLogout = f }
export async function api(method, path, body) {
  let r
  const raw = body instanceof Blob
  try { r = await fetch('/admin/api' + path, { method, headers: body && !raw ? { 'Content-Type': 'application/json' } : {}, body: raw ? body : body && JSON.stringify(body) }) } catch { throw new Error('network') }
  const d = await r.json().catch(() => ({ error: 'server' }))
  if (!r.ok) { if (d.error === 'login') onLogout(); throw new Error(d.error || 'server') }
  return d
}
const WORDS = { unpaid: 'This order is prepaid. Approve its payment first.', reviewfirst: 'A payment is waiting for a check. Approve or reject it first.', reviewed: 'This payment was already checked.', reason: 'Write a short reason, so the buyer knows what to fix.', payacc: 'Add a name and a number for the account.', password: 'Wrong password.', badcode: 'That code did not match. Wait for the next one.', slow: 'Too many tries. Wait one minute.', network: 'No connection to the shop.', id: 'The web name can use only small letters, numbers and hyphens.', taken: 'Another product already has that web name.', name: 'Add both the English and the Bangla name.', text: 'One of the text boxes is empty or too long.', sizes: 'Check the sizes: each needs a label, a price above 0 and a stock number.', art: 'Colours must look like #c81e63.', photo: 'Use a clear JPG or PNG, at least 200 pixels wide.', photos: 'A product can hold 8 photos.', big: 'That photo is too large.', coupon: 'Check the code (3 to 20 letters or numbers), value and date.', link: 'Use a tracking link from Pathao, Uber, Daraz, Steadfast or RedX that starts with https.', phone: 'The rider’s mobile needs 11 digits starting with 01.', dates: 'The last date must be on or after the first.', step: 'The order cannot move to that step.', booked: 'Already booked, or the order is not confirmed yet.', courier: 'The courier did not accept the booking. Check the address and your courier account.', short: 'Use at least 12 characters.', brain: 'The advice service is not answering. Orders still work.' }
export const says = e => WORDS[e.message] || 'Something went wrong. Try again.'
export const tk = n => '৳' + n.toLocaleString('en-IN')
export const day = d => new Date(d).toLocaleString('en-GB', { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit', hour12: true, timeZone: 'Asia/Dhaka' })
export const pic = p => p.images.length ? `/img/${p.images[0]}-400.jpg` : p.active ? `/art/${p.id}.svg` : '/static/icon.svg'
export const PAY = { cod: 'Cash on delivery', unpaid: 'Not paid yet', review: 'Check payment', paid: 'Paid', rejected: 'Payment rejected', refunded: 'Refunded' }
