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
  const d = await post('/api/quote', { items: items(), district: document.querySelector('#checkout [name=district]')?.value || '', coupon, lang: bn ? 'bn' : 'en' }).catch(() => null)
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

const put = k => { bag[k] = Math.min(10, (bag[k] || 0) + 1); save('bag', bag); count(); toast(t('In your bag', 'ব্যাগে রাখা হয়েছে')) }
const fly = pic => { const b = $('open'); b.classList.remove('pop'); void b.offsetWidth; b.classList.add('pop'); if (calm) return
  const a = pic.getBoundingClientRect(), z = b.getBoundingClientRect(), f = el('img', { src: pic.src, className: 'fly', alt: '' }); document.body.append(f)
  f.animate([{ left: a.left + a.width / 2 - 45 + 'px', top: a.top + a.height / 2 - 56 + 'px' }, { left: z.left - 20 + 'px', top: z.top - 30 + 'px', transform: 'scale(.2) rotate(20deg)', opacity: .5 }], { duration: 700, easing: 'cubic-bezier(.5,-.2,.7,1)' }).onfinish = () => f.remove() }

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
  const buy = $('add'), all = [...buy.querySelectorAll('[name=size]')], open = all.filter(r => !r.disabled), pic = box.querySelector('.shots img')
  const update = () => { const r = buy.querySelector(':checked'); if (!r) return; $('price').replaceChildren(r.dataset.price, ...(r.dataset.was ? [' ', el('s', {}, r.dataset.was)] : [])); const s = +r.dataset.stock; $('left').textContent = s <= 3 ? t(`Only ${s} left`, `আর মাত্র ${num(s)}টি আছে`) : '' }
  if (open.length === 1) open[0].checked = true
  update(); buy.addEventListener('change', update)
  const add = () => { const r = buy.querySelector(':checked'); if (!r) { $('left').textContent = t('Choose a size or shade first.', 'আগে সাইজ বা শেড বাছুন।'); open[0]?.focus(); return false }
    const k = `${box.dataset.id}|${r.value}`; if ((bag[k] || 0) >= Math.min(10, +r.dataset.stock)) { toast(t('That is all we have', 'এর বেশি নেই')); return true }
    bag[k] = (bag[k] || 0) + 1; save('bag', bag); count(); return true }
  buy.addEventListener('submit', e => { e.preventDefault(); if (add()) { toast(t('In your bag', 'ব্যাগে রাখা হয়েছে')); fly(pic) } })
  $('now').onclick = () => { if (add()) location.href = path('/checkout') }
  box.querySelectorAll('[data-shot]').forEach(b => (b.onclick = () => { const s = box.querySelector('.shots'); s.scrollTo({ left: s.clientWidth * b.dataset.shot, behavior: calm ? 'auto' : 'smooth' }) }))
}

// ---- words for every answer the shop can give ----
const says = c => ({ name: t('Enter the full name.', 'পুরো নাম দিন।'), phone: t('Enter 11 digits starting with 01.', '০১ দিয়ে শুরু ১১ সংখ্যার নম্বর দিন।'), altPhone: t('Enter 11 digits, or leave it empty.', '১১ সংখ্যা দিন, অথবা খালি রাখুন।'), email: t('That email address does not look right.', 'ইমেইল ঠিকানাটি সঠিক নয়।'), password: t('Use 8 characters or more.', 'অন্তত ৮ অক্ষর দিন।'), oldpass: t('The current password is wrong.', 'এখনকার পাসওয়ার্ড ভুল।'), agree: t('Tick the box to agree first.', 'আগে সম্মতির ঘরে টিক দিন।'), label: t('Give the address a short name.', 'ঠিকানার একটি নাম দিন।'), full: t('You can save 10 addresses. Remove one first.', '১০টির বেশি ঠিকানা রাখা যায় না।'),
  district: t('Choose a district.', 'জেলা বাছুন।'), thana: t('Add the thana or upazila.', 'থানা বা উপজেলা লিখুন।'), address: t('Add house, road and area.', 'বাসা, রোড ও এলাকা লিখুন।'), landmark: t('Make the landmark shorter.', 'আরও ছোট করে লিখুন।'), postcode: t('A postcode has 4 digits.', 'পোস্টকোড ৪ সংখ্যার।'), pay: t('Choose how you will pay.', 'কীভাবে টাকা দেবেন বাছুন।'),
  signin: t('The number, email or password is wrong.', 'নম্বর, ইমেইল বা পাসওয়ার্ড ভুল।'), blocked: t('This account is closed. Please contact the shop.', 'অ্যাকাউন্টটি বন্ধ আছে। দোকানে যোগাযোগ করুন।'), badcode: t('That code is wrong. Check the SMS.', 'কোডটি ভুল। SMS দেখে নিন।'), oldcode: t('That code no longer works. Ask for a new one.', 'কোডটির সময় শেষ। নতুন কোড নিন।'), codes: t('Too many codes for this number. Try again in 15 minutes.', 'অনেকবার কোড নেওয়া হয়েছে। ১৫ মিনিট পরে চেষ্টা করুন।'), smsoff: t('SMS is not ready yet. Please try later.', 'SMS এখনও চালু হয়নি। পরে চেষ্টা করুন।'), smsfail: t('The SMS could not be sent. Try again.', 'SMS পাঠানো যায়নি। আবার চেষ্টা করুন।'), hasphone: t('This number already has an account. Please sign in.', 'এই নম্বরে অ্যাকাউন্ট আছে। সাইন ইন করুন।'), hasemail: t('Another account uses this email. Use a different one.', 'এই ইমেইলে অন্য অ্যাকাউন্ট আছে।'),
  trx: t('Copy the transaction ID exactly, 6 characters or more.', 'Transaction ID হুবহু লিখুন, অন্তত ৬ অক্ষর।'), sender: t('Add the number or account you sent from.', 'যেখান থেকে পাঠিয়েছেন লিখুন।'), amount: t('Add the amount you sent.', 'কত টাকা পাঠিয়েছেন লিখুন।'), trxused: t('That transaction ID was already used.', 'এই transaction ID আগে ব্যবহার হয়েছে।'), paydone: t('This order does not need a payment now.', 'এই অর্ডারে এখন পেমেন্ট লাগবে না।'), toolate: t('It is too late to cancel here. Please contact the shop.', 'এখন আর বাতিল করা যাবে না। দোকানে যোগাযোগ করুন।'),
  slow: t('Too many tries. Wait a minute.', 'অনেকবার চেষ্টা হয়েছে। এক মিনিট পরে দিন।'), many: t('Too many orders in one hour. Please try later.', 'এক ঘণ্টায় অনেক অর্ডার হয়েছে। পরে চেষ্টা করুন।'), network: t('No connection. Nothing was sent. Try again.', 'ইন্টারনেট নেই। কিছু পাঠানো হয়নি। আবার চেষ্টা করুন।'), notfound: t('No order matches that number and mobile.', 'এই নম্বর ও মোবাইলে কোনো অর্ডার নেই।') }[c] || (c.startsWith('stock:') ? t('Someone just bought the last one. Change the quantity.', 'শেষটি এইমাত্র বিক্রি হয়েছে। পরিমাণ কমান।') : t('Something went wrong. Try again.', 'সমস্যা হয়েছে। আবার চেষ্টা করুন।')))
const next = () => { const n = new URLSearchParams(location.search).get('next') || ''; return /^\/(?![/\\])[\w\-/|]*$/.test(n) ? n : path('/account') } // never leaves this site
document.querySelectorAll('[data-keep]').forEach(a => (a.search = location.search))
const values = f => Object.fromEntries([...f.elements].filter(x => x.name && (x.type !== 'radio' || x.checked)).map(x => [x.name, x.type === 'checkbox' ? x.checked : x.type === 'number' ? Math.round(+x.value) : x.value]))
const show = (f, code) => { // the message goes next to the field it is about
  f.querySelectorAll('.why').forEach(x => x.remove()); f.querySelectorAll('[aria-invalid]').forEach(x => x.removeAttribute('aria-invalid'))
  const all = [...f.querySelectorAll('.err')].at(-1), x = { oldpass: 'old', trxused: 'trx', hasemail: 'email', badcode: 'code' }[code] || code, field = f.elements[x] || (code === 'oldpass' && f.elements.password)
  if (all) all.textContent = ''
  if (!code) return
  if (field?.closest) { field.setAttribute('aria-invalid', 'true'); field.closest('label').append(el('span', { className: 'err why' }, says(code))); field.focus() } else if (all) all.textContent = says(code)
}
document.addEventListener('submit', async e => {
  const f = e.target, to = f.dataset.post
  if (!to) return
  e.preventDefault()
  const b = f.querySelector('button.btn,button:not([type])')
  if (f.dataset.sure && !f.sure) { f.sure = true; b.textContent = f.dataset.sure; return }
  show(f); b.disabled = true
  try {
    const d = await post(to, values(f)), then = f.dataset.then
    if (then === 'next') return location.assign(next())
    if (then === 'url') return location.assign(path(d.url))
    if (then === 'reload') return location.reload()
    if (then === 'saved') { toast(t('Saved', 'সেভ হয়েছে')); f.querySelectorAll('[type=password]').forEach(x => (x.value = '')) }
    if (then === 'code') {
      const o = f.parentElement.querySelector('.otp'), again = o.querySelector('[data-again]'); f.hidden = true; o.hidden = false; o.elements.ref.value = d.ref; o.elements.code.value = ''; show(o)
      o.querySelector('.sent').replaceChildren(t('Sent to ', 'পাঠানো হয়েছে ') + values(f).phone, ...(d.test ? [el('span', { className: 'test' }, t('Test mode, no SMS was sent. Your code: ', 'টেস্ট মোড, SMS যায়নি। আপনার কোড: '), el('b', {}, d.test))] : []))
      o.elements.code.focus(); let s = 60; clearInterval(o.h)
      const tick = () => { again.disabled = s > 0; again.textContent = s > 0 ? t(`New code in ${s} s`, `নতুন কোড ${num(s)} সেকেন্ড পরে`) : t('Send a new code', 'নতুন কোড পাঠান'); if (s-- <= 0) clearInterval(o.h) }
      tick(); o.h = setInterval(tick, 1000); again.onclick = () => f.requestSubmit()
    }
  } catch (x) { if (x.message === 'login') return location.assign(path('/login') + '?next=' + location.pathname); const back = f.classList.contains('otp') && x.message === 'hasemail'; if (back) { f.hidden = true; const first = f.parentElement.querySelector('[data-then=code]'); first.hidden = false; show(first, 'hasemail') } else show(f, x.message) }
  b.disabled = false
})
document.addEventListener('input', e => { const l = e.target.closest?.('label'); l?.querySelector('.why')?.remove(); e.target.removeAttribute?.('aria-invalid') })
document.addEventListener('click', async e => {
  const c = e.target.closest('[data-copy]'), q = e.target.closest('[data-add]'), r = e.target.closest('[data-again-order]')
  if (c) navigator.clipboard?.writeText(c.dataset.copy).then(() => toast(t('Copied', 'কপি হয়েছে')), () => toast(c.dataset.copy))
  if (q) { put(q.dataset.add); fly(q.closest('.card').querySelector('img')) }
  if (r) { for (const x of r.dataset.againOrder.split(',')) { const [id, size, n] = x.split('|'); bag[`${id}|${size}`] = Math.min(10, +n) } save('bag', bag); count(); $('bag').showModal(); refresh() }
  if (e.target.id === 'print') print()
  if (e.target.id === 'signout') { await post('/api/logout', {}).catch(() => {}); location.assign(path('/')) }
})

// ---- checkout ----
const form = $('checkout')
if (form) {
  const key = [...crypto.getRandomValues(new Uint8Array(16))].map(b => b.toString(16).padStart(2, '0')).join(''), F = form.elements, keepers = ['name', 'phone', 'altPhone', 'place', 'district', 'thana', 'address', 'landmark', 'postcode', 'note'], old = load('form', {})
  for (const k of keepers) if (old[k]) F[k].value = old[k]
  form.addEventListener('input', () => save('form', Object.fromEntries(keepers.map(k => [k, F[k].value]))))
  $('saved')?.addEventListener('click', e => { const b = e.target.closest('.chip'); if (!b) return; for (const k in b.dataset) if (F[k]) F[k].value = b.dataset[k]; document.querySelectorAll('#saved .chip').forEach(x => x.setAttribute('aria-pressed', x === b)); show(form); refresh() })
  F.district.addEventListener('change', refresh); $('gift').onchange = () => { $('giftbox').hidden = !$('gift').checked }
  $('apply').onclick = () => { coupon = $('code').value.trim(); refresh() }
  refresh()
  form.addEventListener('submit', async e => { e.preventDefault(); show(form); const v = values(form), b = $('place'); b.disabled = true
    try {
      if (!v.pay) throw new Error('pay')
      const d = await post('/api/order', { ...v, items: items(), coupon, key })
      if ($('keep').checked) await post('/api/account/address', { ...v, label: v.place === 'office' ? t('Office', 'অফিস') : t('Home', 'বাসা') }).catch(() => {})
      bag = {}; save('bag', bag); location.assign(path(d.url))
    } catch (x) { if (x.message === 'login') return location.assign(path('/login') + '?next=' + path('/checkout')); show(form, x.message); refresh(); b.disabled = false } })
}

// ---- make your look ----
const reels = [...document.querySelectorAll('.reel')]
if (reels.length) {
  const at = r => Math.round(r.scrollLeft / r.clientWidth), pick = r => r.children[Math.min(at(r), r.children.length - 1)]
  const turn = (r, i) => { const n = r.children.length; r.scrollTo({ left: ((i % n + n) % n) * r.clientWidth, behavior: calm ? 'auto' : 'smooth' }) }
  let shown = 0, h
  const total = () => { const to = reels.reduce((s, r) => s + +pick(r).dataset.price, 0), from = shown, t0 = performance.now(); shown = to; reels.forEach(r => [...r.children].forEach(f => f.classList.toggle('on', f === pick(r)))); cancelAnimationFrame(h)
    const step = now => { const k = calm ? 1 : Math.min(1, (now - t0) / 450); $('looktotal').textContent = tk(Math.round(from + (to - from) * (1 - (1 - k) ** 3))); if (k < 1) h = requestAnimationFrame(step) }; h = requestAnimationFrame(step) }
  reels.forEach(r => { let w; r.addEventListener('scroll', () => { clearTimeout(w); w = setTimeout(total, 90) }, { passive: true }); r.parentElement.querySelectorAll('[data-turn]').forEach(b => (b.onclick = () => turn(r, at(r) + +b.dataset.turn))); r.addEventListener('keydown', e => { const d = { ArrowRight: 1, ArrowLeft: -1 }[e.key]; if (d) { e.preventDefault(); turn(r, at(r) + d) } }) })
  total(); $('shuffle').onclick = () => reels.forEach((r, i) => setTimeout(() => turn(r, at(r) + 1 + Math.floor(Math.random() * (r.children.length - 1))), i * 130))
  $('lookadd').onclick = () => { reels.forEach(r => { put(pick(r).dataset.key); fly(pick(r).querySelector('img')) }) }
}

// ---- cards lean towards the pointer ----
if (!calm && matchMedia('(hover: hover)').matches) {
  document.addEventListener('pointermove', e => { const c = e.target.closest?.('.pic,.door'); if (!c) return; const b = c.getBoundingClientRect(), x = (e.clientX - b.left) / b.width - .5, y = (e.clientY - b.top) / b.height - .5; c.style.transform = `perspective(800px) rotateX(${-y * 9}deg) rotateY(${x * 11}deg)`; c.style.setProperty('--x', x * 100 + 50 + '%'); c.style.setProperty('--y', y * 100 + 50 + '%') }, { passive: true })
  document.addEventListener('pointerout', e => { const c = e.target.closest?.('.pic,.door'); if (c && !c.contains(e.relatedTarget)) c.style.transform = '' })
}

// ---- live tracking: fetch the same page again and swap the part that changes ----
if ($('live')) setInterval(async () => { if (document.hidden) return; const r = await fetch(location.href).catch(() => null); if (!r?.ok) return; const n = new DOMParser().parseFromString(await r.text(), 'text/html').getElementById('live'); if (n && n.textContent !== $('live').textContent) $('live').replaceWith(document.importNode(n, true)) }, $('live').dataset.poll * 1000)
}
