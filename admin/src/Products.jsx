import { useCallback, useEffect, useState } from 'react'
import { api, pic, says, tk } from './api.js'

const CATS = [['saree', 'Saree'], ['dress', 'Dress'], ['jewellery', 'Jewellery'], ['cosmetics', 'Cosmetics']]
const BLANK = { id: '', en: '', bn: '', cat: 'saree', desc: '', descBn: '', origin: 'Bangladesh', fabric: '', fabricBn: '', art: { kind: 'saree', a: '#c81e63', b: '#e7b23c', c: '#ffe3a8', motif: 'buti' }, flags: ['new'], lead: 0, active: true, sizes: [{ label: 'Free size', price: '', was: 0, stock: '' }], images: [] }
const slug = s => s.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '').slice(0, 80)

// Turns any photo the browser can open (phone photos, WebP) into an upright JPG of a sensible size
async function shrink(file) {
  const b = await createImageBitmap(file, { imageOrientation: 'from-image' }), k = Math.min(1, 1600 / Math.max(b.width, b.height)), c = document.createElement('canvas')
  c.width = Math.round(b.width * k); c.height = Math.round(b.height * k)
  const g = c.getContext('2d'); g.fillStyle = '#fff'; g.fillRect(0, 0, c.width, c.height); g.drawImage(b, 0, 0, c.width, c.height)
  return new Promise((ok, no) => c.toBlob(x => (x ? ok(x) : no(new Error('photo'))), 'image/jpeg', 0.9))
}

function Editor({ start, me, close, reload }) {
  const fresh = !start.id, [p, setP] = useState(start), [msg, setMsg] = useState(''), [busy, setBusy] = useState(false)
  const set = (k, v) => setP(x => ({ ...x, [k]: v })), size = (i, k, v) => set('sizes', p.sizes.map((z, j) => (j === i ? { ...z, [k]: v } : z)))
  const save = async e => {
    e.preventDefault(); setBusy(true); setMsg('')
    const id = p.id || slug(p.en)
    try {
      await api('PUT', `/products/${id}${fresh ? '?new=1' : ''}`, { ...p, id, lead: +p.lead, sizes: p.sizes.map(z => ({ label: z.label, price: Math.round(+z.price), was: Math.round(+z.was || 0), stock: Math.round(+z.stock) })) })
      const list = await reload(); setMsg('Saved. It is live in the shop.'); if (fresh) close(list.find(x => x.id === id))
    } catch (x) { setMsg(says(x)) }
    setBusy(false)
  }
  const photos = async e => {
    const files = [...e.target.files]; e.target.value = ''; setBusy(true); setMsg('Uploading…')
    try { for (const f of files) await api('POST', '/images/' + p.id, await shrink(f).catch(() => { throw new Error('photo') })); set('images', (await reload()).find(x => x.id === p.id).images); setMsg('Photos added.') } catch (x) { setMsg(says(x)) }
    setBusy(false)
  }
  const drop = async m => { try { await api('DELETE', '/images/' + m); set('images', p.images.filter(x => x !== m)); reload() } catch (x) { setMsg(says(x)) } }
  const T = (k, n, more) => <label>{n}{more?.area ? <textarea rows="3" value={p[k]} onChange={e => set(k, e.target.value)} /> : <input value={p[k]} onChange={e => set(k, e.target.value)} required={more?.need} />}</label>
  return <form className="panel edit" onSubmit={save}><div className="head"><h1>{fresh ? 'New product' : p.en}</h1><button type="button" className="plain" onClick={() => close()}>Back to all products</button></div>
    <div className="cols two"><div>{T('en', 'Name in English', { need: 1 })}{T('bn', 'Name in Bangla', { need: 1 })}
      {fresh && <p><small>Web address: /p/{slug(p.en) || '…'}. It cannot change later.</small></p>}
      <div className="pair"><label>Kind<select value={p.cat} onChange={e => set('cat', e.target.value)}>{CATS.map(([k, n]) => <option key={k} value={k}>{n}</option>)}</select></label><label>Made in<select value={p.origin} onChange={e => set('origin', e.target.value)}>{['Bangladesh', 'India', 'Pakistan'].map(o => <option key={o}>{o}</option>)}</select></label></div>
      {T('desc', 'Description in English', { area: 1 })}{T('descBn', 'Description in Bangla', { area: 1 })}{T('fabric', 'Fabric, size or contents in English')}{T('fabricBn', 'Fabric, size or contents in Bangla')}</div>
      <div><fieldset><legend>Sizes, shades and prices</legend><div className="sizes"><b>Label</b><b>Price ৳</b><b>Old price ৳</b><b>Stock</b><span />{p.sizes.map((z, i) => [<input key={i + 'l'} aria-label="Label" value={z.label} onChange={e => size(i, 'label', e.target.value)} />, <input key={i + 'p'} aria-label="Price" type="number" min="1" value={z.price} onChange={e => size(i, 'price', e.target.value)} />, <input key={i + 'w'} aria-label="Old price" type="number" min="0" value={z.was} onChange={e => size(i, 'was', e.target.value)} />, <input key={i + 's'} aria-label="Stock" type="number" min="0" value={z.stock} onChange={e => size(i, 'stock', e.target.value)} />, <button key={i + 'x'} type="button" className="plain" aria-label={'Remove ' + z.label} disabled={p.sizes.length < 2 || i < p.sizes.length - 1} onClick={() => set('sizes', p.sizes.slice(0, -1))}>Remove</button>])}</div><button type="button" className="plain" onClick={() => set('sizes', [...p.sizes, { label: '', price: p.sizes.at(-1).price, was: 0, stock: '' }])}>Add a size or shade</button></fieldset>
        <p><small>Use an old price only if you really sold it at that price.</small></p>
        <fieldset className="row"><legend>Show under</legend>{[['new', 'New in'], ['bridal', 'Bridal'], ['festive', 'Festive']].map(([k, n]) => <label className="check" key={k}><input type="checkbox" checked={p.flags.includes(k)} onChange={e => set('flags', e.target.checked ? [...p.flags, k] : p.flags.filter(x => x !== k))} />{n}</label>)}<label className="check"><input type="checkbox" checked={p.active} onChange={e => set('active', e.target.checked)} />Visible in shop</label></fieldset>
        <label>Extra days to bring it in (0 if it is in your store)<input type="number" min="0" max="90" value={p.lead} onChange={e => set('lead', e.target.value)} /></label>
        {fresh ? <p>Save first, then add photos.</p> : <fieldset><legend>Photos</legend><div className="row">{p.images.map(m => <figure key={m}><img src={`/img/${m}-400.jpg`} alt="" /><button type="button" className="plain" onClick={() => drop(m)}>Remove</button></figure>)}</div><input id="photos" type="file" accept="image/*" multiple disabled={busy} onChange={photos} aria-label="Add photos" /><p><small>Use your own photos, upright, 4:5 shape. The first one is the cover.</small></p></fieldset>}
        <details><summary>Drawing used until you add a photo</summary><div className="pair"><label>Shape<select value={p.art.kind} onChange={e => set('art', { ...p.art, kind: e.target.value })}>{me.kinds.map(k => <option key={k}>{k}</option>)}</select></label><label>Pattern<select value={p.art.motif} onChange={e => set('art', { ...p.art, motif: e.target.value })}>{me.motifs.map(k => <option key={k}>{k}</option>)}</select></label></div><div className="row">{['a', 'b', 'c'].map((k, i) => <label key={k}>{['Main', 'Border', 'Pattern'][i]}<input type="color" value={p.art[k]} onChange={e => set('art', { ...p.art, [k]: e.target.value })} /></label>)}</div></details></div></div>
    <p role="status">{msg}</p><button className="btn" disabled={busy}>{fresh ? 'Create product' : 'Save product'}</button></form>
}

export default function Products({ me }) {
  const [all, setAll] = useState(null), [edit, setEdit] = useState(null), [q, setQ] = useState('')
  const load = useCallback(async () => { const l = await api('GET', '/products') || []; setAll(l); return l }, [])
  useEffect(() => { load().catch(() => setAll([])) }, [load])
  if (!all) return <p>Loading products…</p>
  if (edit) return <Editor key={edit.id || 'new'} start={edit} me={me} reload={load} close={next => setEdit(next || null)} />
  const list = all.filter(p => (p.en + p.bn + p.cat).toLowerCase().includes(q.toLowerCase()))
  return <><div className="head"><h1>{all.length} products</h1><div className="row"><label>Find<input value={q} onChange={e => setQ(e.target.value)} /></label><button className="btn" onClick={() => setEdit(BLANK)}>Add product</button></div></div>
    <div className="list">{list.map(p => <button key={p.id} className="panel prod" onClick={() => setEdit(p)}><img src={pic(p)} alt="" loading="lazy" /><span><b>{p.en}</b><br />{tk(Math.min(...p.sizes.map(z => z.price)))} · {p.sizes.reduce((s, z) => s + z.stock, 0)} in stock{!p.active && ' · hidden'}{!p.images.length && <><br /><small>Needs a real photo</small></>}</span></button>)}</div></>
}
