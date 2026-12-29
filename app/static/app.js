// The shop works from plain pages. This file adds the bag, search hints, saved items, checkout and live tracking.
{
const $ = id => document.getElementById(id), bn = document.documentElement.lang.startsWith('bn'), t = (en, b) => (bn ? b : en)
const num = n => n.toLocaleString(bn ? 'bn-BD' : 'en-IN'), tk = n => '৳' + num(n), path = p => (bn ? '/bn' : '') + p
const calm = matchMedia('(prefers-reduced-motion: reduce)').matches
const load = (k, d) => { try { return JSON.parse(localStorage.getItem('sm.' + k)) ?? d } catch { return d } }
const save = (k, v) => { try { localStorage.setItem('sm.' + k, JSON.stringify(v)) } catch { /* private mode */ } }
// el builds elements from text only, so a product name can never turn into code
const el = (tag, props = {}, ...kids) => { const e = document.createElement(tag); for (const [k, v] of Object.entries(props)) k in e ? (e[k] = v) : e.setAttribute(k, v); e.append(...kids.filter(k => k != null)); return e }
const post = async (url, body) => {
  let r
  try { r = await fetch(url, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }) } catch { throw new Error('network') }
  const d = await r.json().catch(() => ({ error: 'server' }))
  if (!r.ok) throw new Error(d.error || 'server')
  return d
}
let bag = load('bag', {}), seq = 0, coupon = ''
const items = () => Object.entries(bag).map(([k, qty]) => ({ id: k.split('|')[0], size: +k.split('|')[1], qty }))
const toast = m => { const x = $('toast'); x.textContent = m; x.classList.add('show'); clearTimeout(toast.h); toast.h = setTimeout(() => x.classList.remove('show'), 3500) }
const count = () => { $('count').textContent = num(Object.values(bag).reduce((a, b) => a + b, 0)) }
const setQty = (k, q) => { if (q > 0) bag[k] = Math.min(10, q); else delete bag[k]; save('bag', bag); count(); refresh() }

const itemRow = l => {
  const k = `${l.id}|${l.size}`
  return el('div', { className: 'item' }, el('img', { src: l.img, alt: '', width: 60, height: 75 }),
    el('div', {}, el('b', {}, l.name), el('br'), el('span', { className: 'soft' }, `${l.label} · ${tk(l.price * l.qty)}`), l.stock < l.qty ? el('span', { className: 'err' }, l.stock ? t(`Only ${l.stock} left`, `আর মাত্র ${num(l.stock)}টি আছে`) : t('Sold out', 'শেষ')) : null),
    el('div', { className: 'step' }, el('button', { type: 'button', ariaLabel: t('One less', 'একটি কম'), onclick: () => setQty(k, bag[k] - 1) }, '−'), el('span', {}, num(l.qty)), el('button', { type: 'button', ariaLabel: t('One more', 'আরও একটি'), onclick: () => (l.qty >= l.stock ? toast(t('That is all we have', 'এর বেশি নেই')) : setQty(k, bag[k] + 1)) }, '+')))
}
const line = (a, b, c = 'line') => el('p', { className: c }, el('span', {}, a), el('span', {}, b))
const sums = q => [line(t('Products', 'পণ্য'), tk(q.sub)), q.off ? line(t('Coupon', 'কুপন'), '−' + tk(q.off)) : null, line(t('Delivery', 'ডেলিভারি'), q.ship === null ? t('Choose a district', 'জেলা বাছুন') : q.ship ? tk(q.ship) : t('Free', 'ফ্রি')), line(t('Total', 'মোট'), tk(q.total), 'line total')].filter(Boolean)

async function refresh() { // the server works out every price
  const mine = ++seq, form = $('checkout')
  if (!$('bag').open && !form) return
  const d = await post('/api/quote', { items: items(), district: $('district')?.value || '', coupon, lang: bn ? 'bn' : 'en' }).catch(() => null)
  if (mine !== seq) return
  if (!d) return toast(t('Could not reach the shop. Try again.', 'দোকানের সাথে যোগাযোগ হচ্ছে না।'))
  if (d.lines.length !== Object.keys(bag).length) { bag = Object.fromEntries(d.lines.map(l => [`${l.id}|${l.size}`, l.qty])); save('bag', bag); count() }
  const focus = document.activeElement?.ariaLabel
  if ($('bag').open) {
    const left = d.quote.free - d.quote.sub, bar = el('i'); bar.style.width = Math.min(100, d.quote.sub / d.quote.free * 100) + '%'
    $('bag').replaceChildren(el('div', { className: 'sheet' }, el('div', { className: 'line' }, el('h2', {}, t('Your bag', 'আপনার ব্যাগ')), el('button', { className: 'plain', type: 'button', onclick: () => $('bag').close() }, t('Close', 'বন্ধ'))),
      el('div', { className: 'list' }, ...(d.lines.length ? d.lines.map(itemRow) : [el('p', {}, t('Nothing here yet.', 'এখনও কিছু নেই।')), el('a', { className: 'btn', href: path('/shop') }, t('Start shopping', 'কেনাকাটা শুরু করুন'))])),
      d.lines.length ? el('div', { className: 'panel' }, el('p', {}, left > 0 ? t(`${tk(left)} more for free delivery`, `আর ${tk(left)} হলে ডেলিভারি ফ্রি`) : t('Your delivery is free', 'আপনার ডেলিভারি ফ্রি')), el('div', { className: 'meter' }, bar), ...sums(d.quote), el('a', { className: 'btn', href: path('/checkout') }, t('Go to checkout', 'চেকআউটে যান'))) : null))
    if (focus) [...$('bag').querySelectorAll('button')].find(b => b.ariaLabel === focus)?.focus()
  }
  if (form) {
    form.hidden = !d.lines.length; $('empty').hidden = !!d.lines.length
    $('lines').replaceChildren(...d.lines.map(itemRow)); $('sums').replaceChildren(...sums(d.quote))
    const c = d.quote.coupon
    $('codemsg').textContent = c === 'ok' ? t('Coupon added.', 'কুপন যোগ হয়েছে।') : c === 'min' ? t(`This code needs ${tk(d.quote.min)} of products.`, `এই কোডের জন্য ${tk(d.quote.min)} পণ্য লাগবে।`) : c === 'invalid' ? t('That code is not valid.', 'কোডটি সঠিক নয়।') : ''
  }
}
count(); refresh()
$('open').onclick = () => { $('bag').showModal(); refresh() }
$('bag').onclick = e => { if (e.target === $('bag')) $('bag').close() }

// ---- saved items ----
let saved = load('saved', [])
const hearts = () => document.querySelectorAll('[data-save]').forEach(b => b.setAttribute('aria-pressed', saved.includes(b.dataset.save)))
document.addEventListener('click', e => { const b = e.target.closest('[data-save]'); if (!b) return; const id = b.dataset.save, on = saved.includes(id); saved = on ? saved.filter(x => x !== id) : [...saved, id]; save('saved', saved); hearts(); showSaved(); toast(on ? t('Removed from saved', 'পছন্দ থেকে সরানো হয়েছে') : t('Saved', 'পছন্দে রাখা হয়েছে')) })
const showSaved = () => { // /shop#saved shows only the saved ones
  if (!$('grid')) return
  const on = location.hash === '#saved'; let n = 0
  for (const c of $('grid').children) { c.hidden = on && !saved.includes(c.querySelector('[data-save]').dataset.save); n += !c.hidden }
  if (on) { document.querySelector('#list h1').textContent = t('Saved items', 'পছন্দের পণ্য'); document.querySelector('#list .head .soft').textContent = n ? num(n) + ' ' + t('products', 'টি পণ্য') : t('Tap the heart on a product to keep it here.', 'পণ্যের হার্টে চাপ দিলে এখানে থাকবে।'); $('filters').hidden = true }
}
hearts(); showSaved(); addEventListener('hashchange', () => (location.hash === '#saved' ? showSaved() : location.reload()))

// ---- search hints ----
{ const q = $('q'), box = $('sug'); let h, on = -1, n = 0
  const hide = () => { box.hidden = true; on = -1 }
  q.addEventListener('input', () => { clearTimeout(h); const v = q.value.trim(), mine = ++n; if (v.length < 2) return hide()
    h = setTimeout(async () => { const r = await fetch(`/api/suggest?lang=${bn ? 'bn' : 'en'}&q=${encodeURIComponent(v)}`).then(r => (r.ok ? r.json() : null)).catch(() => null); if (!r || mine !== n) return; on = -1
      box.replaceChildren(...(r.length ? r.map(x => el('a', { href: x.url }, el('img', { src: x.img, alt: '' }), el('span', {}, x.name, el('br'), el('span', { className: 'soft' }, x.price)))) : [el('p', {}, t('No match. Try a shorter word.', 'মেলেনি। ছোট শব্দে খুঁজুন।'))])); box.hidden = false }, 160) })
  q.addEventListener('keydown', e => { const a = [...box.querySelectorAll('a')]; if (e.key === 'Escape') hide(); else if (a.length && !box.hidden && /^Arrow(Up|Down)$/.test(e.key)) { e.preventDefault(); on = (on + (e.key === 'ArrowDown' ? 1 : -1) + a.length) % a.length; a.forEach((x, i) => x.classList.toggle('on', i === on)) } else if (e.key === 'Enter' && a[on]) { e.preventDefault(); location.href = a[on].href } })
  document.addEventListener('click', e => { if (!e.target.closest('.find')) hide() }) }
document.querySelectorAll('.cats a').forEach(a => { if (a.pathname === location.pathname && a.search === location.search) a.setAttribute('aria-current', 'page') })
$('filters')?.addEventListener('change', e => { for (const x of e.currentTarget.elements) if (!x.value) x.disabled = true; e.currentTarget.requestSubmit() })
// the product picture grows into the next page
document.addEventListener('click', e => { const p = e.target.closest('.card>a')?.querySelector('img'); if (p) p.style.viewTransitionName = 'shot' })
document.querySelector('.shots img')?.style.setProperty('view-transition-name', 'shot')
addEventListener('pageshow', () => { count(); document.querySelectorAll('.card img').forEach(i => (i.style.viewTransitionName = '')) })

// ---- product page ----
const box = $('product')
if (box) {
  const form = $('add'), all = [...form.querySelectorAll('[name=size]')], open = all.filter(r => !r.disabled), pic = box.querySelector('.shots img')
  const show = () => { const r = form.querySelector(':checked'); if (!r) return; $('price').replaceChildren(r.dataset.price, ...(r.dataset.was ? [' ', el('s', {}, r.dataset.was)] : [])); const s = +r.dataset.stock; $('left').textContent = s <= 3 ? t(`Only ${s} left`, `আর মাত্র ${num(s)}টি আছে`) : '' }
  if (open.length === 1) open[0].checked = true
  show(); form.addEventListener('change', show)
  const add = () => { const r = form.querySelector(':checked'); if (!r) { $('left').textContent = t('Choose a size or shade first.', 'আগে সাইজ বা শেড বাছুন।'); open[0]?.focus(); return false }
    const k = `${box.dataset.id}|${r.value}`; if ((bag[k] || 0) >= Math.min(10, +r.dataset.stock)) { toast(t('That is all we have', 'এর বেশি নেই')); return true }
    bag[k] = (bag[k] || 0) + 1; save('bag', bag); count(); return true }
  form.addEventListener('submit', e => { e.preventDefault(); if (!add()) return; toast(t('In your bag', 'ব্যাগে রাখা হয়েছে')); const b = $('open'); b.classList.remove('pop'); void b.offsetWidth; b.classList.add('pop')
    if (!calm) { const a = pic.getBoundingClientRect(), z = b.getBoundingClientRect(), f = el('img', { src: pic.src, className: 'fly', alt: '' }); document.body.append(f); f.animate([{ left: a.left + a.width / 2 - 45 + 'px', top: a.top + a.height / 2 - 56 + 'px' }, { left: z.left - 20 + 'px', top: z.top - 30 + 'px', transform: 'scale(.2) rotate(20deg)', opacity: .5 }], { duration: 700, easing: 'cubic-bezier(.5,-.2,.7,1)' }).onfinish = () => f.remove() } })
  $('now').onclick = () => { if (add()) location.href = path('/checkout') }
  box.querySelectorAll('[data-shot]').forEach(b => (b.onclick = () => { const s = box.querySelector('.shots'); s.scrollTo({ left: s.clientWidth * b.dataset.shot, behavior: calm ? 'auto' : 'smooth' }) }))
}

// ---- checkout ----
const says = c => ({ name: t('Enter the full name for the parcel.', 'পার্সেলের জন্য পুরো নাম দিন।'), phone: t('Enter 11 digits starting with 01.', '০১ দিয়ে শুরু ১১ সংখ্যার নম্বর দিন।'), district: t('Choose a district.', 'জেলা বাছুন।'), address: t('Add house, road, area and thana.', 'বাসা, রোড, এলাকা ও থানা লিখুন।'), slow: t('Too many tries. Wait a minute.', 'অনেকবার চেষ্টা হয়েছে। এক মিনিট পরে দিন।'), many: t('Too many orders from this number today. Please try later.', 'এই নম্বর থেকে অনেক অর্ডার এসেছে। পরে চেষ্টা করুন।'), network: t('No connection. Your order is not confirmed yet. Press again.', 'ইন্টারনেট নেই। অর্ডার এখনও নিশ্চিত হয়নি। আবার চাপুন।'), notfound: t('No order matches that number and mobile.', 'এই নম্বর ও মোবাইলে কোনো অর্ডার নেই।') }[c] || (c.startsWith('stock:') ? t('Someone just bought the last one. Change the quantity.', 'শেষটি এইমাত্র বিক্রি হয়েছে। পরিমাণ কমান।') : t('Something went wrong. Try again.', 'সমস্যা হয়েছে। আবার চেষ্টা করুন।')))
const form = $('checkout')
if (form) {
  const key = [...crypto.getRandomValues(new Uint8Array(16))].map(b => b.toString(16).padStart(2, '0')).join(''), fields = ['name', 'phone', 'district', 'address', 'note'], old = load('form', {})
  for (const f of fields) if (old[f]) $(f).value = old[f]
  const mark = (f, on) => { $('e-' + f).textContent = on ? says(f) : ''; $(f).setAttribute('aria-invalid', !!on) }
  form.addEventListener('input', e => { save('form', Object.fromEntries(fields.map(f => [f, $(f).value]))); if ($('e-' + e.target.id)) mark(e.target.id, false) })
  $('district').addEventListener('change', refresh)
  $('apply').onclick = () => { coupon = $('code').value.trim(); refresh() }
  refresh()
  form.addEventListener('submit', async e => { e.preventDefault(); $('e-all').textContent = ''
    const digits = $('phone').value.replace(/[০-৯]/g, c => '০১২৩৪৫৬৭৮৯'.indexOf(c)).replace(/\D/g, '').replace(/^88(?=01)/, '')
    const bad = { name: $('name').value.trim().length < 3, phone: !/^01[3-9]\d{8}$/.test(digits), district: !$('district').value, address: $('address').value.trim().length < 10 }
    for (const f in bad) mark(f, bad[f])
    const first = Object.keys(bad).find(f => bad[f]); if (first) return $(first).focus()
    $('place').disabled = true
    try { const d = await post('/api/order', { items: items(), coupon, key, website: form.elements.website.value, ...Object.fromEntries(fields.map(f => [f, $(f).value])) }); bag = {}; save('bag', bag); location.href = path(d.url) }
    catch (x) { if (bad[x.message] !== undefined) { mark(x.message, true); $(x.message).focus() } else $('e-all').textContent = says(x.message); refresh(); $('place').disabled = false } })
}
$('track')?.addEventListener('submit', async e => { e.preventDefault(); try { location.href = path((await post('/api/track', { id: $('t-id').value, phone: $('t-phone').value })).url) } catch (x) { $('t-err').textContent = says(x.message) } })

// ---- live tracking: fetch the same page again and swap the part that changes ----
if ($('live')) setInterval(async () => { if (document.hidden) return; const r = await fetch(location.href).catch(() => null); if (!r?.ok) return; const n = new DOMParser().parseFromString(await r.text(), 'text/html').getElementById('live'); if (n && n.textContent !== $('live').textContent) $('live').replaceWith(document.importNode(n, true)) }, $('live').dataset.poll * 1000)
}
