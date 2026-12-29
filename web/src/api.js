// The only file that talks to the server. Every page uses these functions.
const base = '/api'
let token = ''

async function call(method, path, body) {
  let res
  try {
    res = await fetch(base + path, {
      method,
      headers: { ...(body && { 'Content-Type': 'application/json' }), ...(token && { Authorization: 'Bearer ' + token }) },
      body: body && JSON.stringify(body),
    })
  } catch {
    throw new Error('network')
  }
  const data = await res.json().catch(() => ({ error: 'server' }))
  if (!res.ok) throw new Error(data.error || 'server')
  return data
}

const http = {
  demo: false,
  products: () => call('GET', '/products'),
  search: q => call('GET', '/search?q=' + encodeURIComponent(q)),
  related: id => call('GET', '/related/' + id),
  quote: body => call('POST', '/quote', body),
  order: body => call('POST', '/orders', body),
  track: (id, phone) => call('POST', '/track', { id, phone }),
  login: async password => { token = (await call('POST', '/admin/login', { password })).token },
  logout: () => { token = '' },
  orders: () => call('GET', '/admin/orders'),
  setStep: (id, step) => call('PATCH', '/admin/orders/' + id, { step }),
  setSize: (id, i, price, stock) => call('PATCH', `/admin/products/${id}/${i}`, { price, stock }),
  insights: () => call('GET', '/admin/insights'),
}

export const api = import.meta.env.MODE === 'demo' ? (await import('./demo/backend.js')).default : http
