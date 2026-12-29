// A pretend backend for the demo page. It follows the same rules as the Go and Python
// services and keeps its data in this browser. The real shop never loads this file.
import seed from './products.json'

const load = (k, d) => { try { return JSON.parse(localStorage.getItem('kolshi2.' + k)) ?? d } catch { return d } }
const save = (k, v) => { try { localStorage.setItem('kolshi2.' + k, JSON.stringify(v)) } catch { /* private mode */ } }
const wait = v => new Promise(r => setTimeout(() => r(structuredClone(v)), 120))
const fail = code => { throw new Error(code) }

const products = structuredClone(seed)
for (const [k, [price, stock]] of Object.entries(load('sizes', {}))) {
  const [id, i] = k.split('|'), z = products.find(p => p.id === id)?.sizes[i]
  if (z) Object.assign(z, { price, stock })
}
const find = id => products.find(p => p.id === id)
const line = ([id, size, qty]) => ({ id, size, qty, name: `${find(id).en} ${find(id).sizes[size].label}`, price: find(id).sizes[size].price })
const sample = (n, name, district, step, ago, items) => {
  const lines = items.map(line), sub = lines.reduce((s, l) => s + l.qty * l.price, 0)
  return { id: 'KLSAMPLE' + n, name, phone: '0170000000' + n, district, address: 'Sample address', note: '', step, at: new Date(Date.now() - ago * 864e5).toISOString(), lines, total: sub + (sub >= 2500 ? 0 : district === 'Dhaka' ? 60 : 120) }
}
let orders = load('orders', null) || [
  sample(1, 'Sample shopper A', 'Dhaka', 0, 0, [['mustard-honey', 1, 2], ['cow-ghee', 1, 1]]),
  sample(2, 'Sample shopper B', 'Sylhet', 1, 1, [['chinigura', 1, 1], ['cow-ghee', 0, 2], ['beef-masala', 1, 1]]),
  sample(3, 'Sample shopper C', 'Khulna', 3, 3, [['date-patali', 1, 2], ['liquid-gur', 0, 1]]),
  sample(4, 'Sample shopper D', 'Dhaka', 4, 6, [['ajwa', 1, 1], ['almonds', 1, 1], ['mustard-honey', 1, 1]]),
  sample(5, 'Sample shopper E', 'Bogura', 4, 9, [['mustard-oil', 2, 1], ['turmeric', 1, 2]]),
]
const keep = () => { save('orders', orders); save('sizes', Object.fromEntries(products.flatMap(p => p.sizes.map((z, i) => [`${p.id}|${i}`, [z.price, z.stock]])))) }

const words = s => s.normalize('NFC').toLowerCase().split(/[^\p{L}\p{M}\p{N}]+/u).filter(Boolean)
const distance = (a, b) => { let p = [...Array(b.length + 1).keys()]; for (let i = 1; i <= a.length; i++) { const q = [i]; for (let j = 1; j <= b.length; j++) q[j] = Math.min(p[j] + 1, q[j - 1] + 1, p[j - 1] + (a[i - 1] !== b[j - 1])); p = q } return p[b.length] }
const terms = new Map(products.map(p => [p.id, words([p.en, p.bn, p.cat, ...p.tags].join(' '))]))
const digits = s => { const d = s.replace(/[০-৯]/g, c => '০১২৩৪৫৬৭৮৯'.indexOf(c)).replace(/\D/g, ''); return d.length === 13 ? d.replace(/^88/, '') : d }

function price({ items, district, coupon }) {
  const L = items.map(i => ({ ...i, p: find(i.id), sum: i.qty * find(i.id).sizes[i.size].price }))
  const sub = L.reduce((s, l) => s + l.sum, 0), mix = new Set(items.map(i => i.id)).size >= 4 ? Math.round(sub * .05) : 0
  const rules = { HELLO50: [500, 50], SPICE10: [300, Math.round(L.filter(l => l.p.cat === 'spice').reduce((s, l) => s + l.sum, 0) * .1)], SHIPFREE: [800, 0] }
  const code = (coupon || '').trim().toUpperCase(), rule = Object.hasOwn(rules, code) && rules[code]
  const state = !code ? '' : !rule ? 'invalid' : sub < rule[0] ? 'min' : 'ok', off = state === 'ok' ? Math.min(rule[1], sub - mix) : 0
  const ship = sub >= 2500 || (state === 'ok' && code === 'SHIPFREE') ? 0 : district ? (district === 'Dhaka' ? 60 : 120) : null
  return { sub, mix, off, ship, total: sub - mix - off + (ship || 0), coupon: state, couponMin: state === 'min' ? rule[0] : 0 }
}

export default {
  demo: true,
  products: () => wait(products),
  search: q => {
    const score = new Map(products.map(p => [p.id, 0]))
    for (const w of words(q)) for (const id of [...score.keys()]) {
      const t = terms.get(id)
      let s = t.includes(w) ? 9 : t.some(x => x.startsWith(w)) ? 6 : 0
      if (!s && w.length > 2) { const d = Math.min(...t.map(x => Math.min(distance(w, x), distance(w, x.slice(0, w.length))))); if (d <= (w.length > 5 ? 2 : 1)) s = 4 - d }
      s ? score.set(id, score.get(id) + s) : score.delete(id)
    }
    return wait([...score].sort((a, b) => b[1] - a[1]).map(x => x[0]))
  },
  related: id => {
    const me = find(id), sim = o => { const both = o.tags.filter(t => me.tags.includes(t)).length; return both / (o.tags.length + me.tags.length - both) + (o.cat === me.cat ? .3 : 0) }
    return wait(me ? products.filter(o => o !== me).sort((a, b) => sim(b) - sim(a)).slice(0, 4).map(o => o.id) : [])
  },
  quote: async b => wait(price(b)),
  order: async b => {
    if (!/^01[3-9]\d{8}$/.test(digits(b.phone))) fail('phone')
    const again = orders.find(o => o.key === b.key)
    if (again) return wait({ id: again.id })
    for (const i of b.items) if (find(i.id).sizes[i.size].stock < i.qty) fail('stock:' + i.id)
    const q = price(b), lines = b.items.map(i => line([i.id, i.size, i.qty]))
    for (const i of b.items) find(i.id).sizes[i.size].stock -= i.qty
    const id = 'KL' + Math.random().toString(36).slice(2, 8).toUpperCase().padEnd(6, 'X')
    orders.unshift({ id, key: b.key, name: b.name, phone: digits(b.phone), district: b.district, address: b.address, note: b.note, step: 0, at: new Date().toISOString(), lines, total: q.total })
    keep()
    return wait({ id })
  },
  track: async (id, phone) => wait(orders.find(o => o.id === id.trim().toUpperCase() && o.phone === digits(phone)) || fail('notfound')),
  login: async () => {},
  logout: () => {},
  orders: () => wait(orders),
  setStep: async (id, step) => {
    const o = orders.find(x => x.id === id)
    if (!(step === -1 ? o.step >= 0 && o.step < 3 : o.step >= 0 && step === o.step + 1 && step < 5)) fail('step')
    if (step === -1) for (const l of o.lines) find(l.id).sizes[l.size].stock += l.qty
    o.step = step; keep(); return wait(true)
  },
  setSize: async (id, i, price, stock) => {
    if (!(price >= 1 && stock >= 0)) fail('number')
    const z = find(id).sizes[i]; Object.assign(z, { price, stock, was: z.was > price ? z.was : 0 }); keep(); return wait(true)
  },
  insights: async () => {
    const days = Array(14).fill(0), sold = {}, pairs = {}
    for (const o of orders.filter(o => o.step >= 0)) {
      const ago = Math.floor((new Date().setHours(23, 59, 59, 999) - new Date(o.at)) / 864e5)
      if (ago < 14) for (const l of o.lines) { days[13 - ago] += l.qty * l.price; sold[`${l.id}|${l.size}`] = (sold[`${l.id}|${l.size}`] || 0) + l.qty }
      const ids = [...new Set(o.lines.map(l => l.id))].sort()
      ids.forEach((a, i) => ids.slice(i + 1).forEach(b => { pairs[a + '|' + b] = (pairs[a + '|' + b] || 0) + 1 }))
    }
    const low = products.flatMap(p => p.sizes.map((z, size) => { const r = (sold[`${p.id}|${size}`] || 0) / 14; return { id: p.id, size, stock: z.stock, daysLeft: r ? Math.round(z.stock / r) : null } })).filter(x => x.stock <= 8 || (x.daysLeft !== null && x.daysLeft <= 10)).sort((a, b) => (a.daysLeft ?? 1e9) - (b.daysLeft ?? 1e9) || a.stock - b.stock).slice(0, 12)
    return wait({ days, low, pairs: Object.entries(pairs).filter(x => x[1] > 1).sort((a, b) => b[1] - a[1]).slice(0, 5).map(([k, n]) => ({ a: k.split('|')[0], b: k.split('|')[1], n })) })
  },
}
