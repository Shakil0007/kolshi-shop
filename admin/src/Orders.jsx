import { useCallback, useEffect, useState } from 'react'
import { PAY, api, day, says, tk } from './api.js'

const NAME = { placed: 'New', confirmed: 'Confirmed', packed: 'Packed', shipped: 'With courier', hub: 'At courier hub', out: 'Out for delivery', delivered: 'Delivered', cancelled: 'Cancelled', returned: 'Returned' }
const NEXT = { placed: [['confirmed', 'Confirm order']], confirmed: [['packed', 'Mark packed']], packed: [['shipped', 'Handed to courier']], shipped: [['hub', 'Reached a hub'], ['out', 'Out for delivery']], hub: [['hub', 'Reached next hub'], ['out', 'Out for delivery']], out: [['delivered', 'Mark delivered'], ['out', 'New attempt']] }

function Order({ o, couriers, stores, done }) {
  const start = { warehouse: o.warehouseId, courier: o.courier, tracking: o.tracking, url: o.trackingUrl, rider: o.rider, phone: o.riderPhone, from: o.etaFrom.slice(0, 10), to: o.etaTo.slice(0, 10) }
  const [f, setF] = useState(start), [place, setPlace] = useState(''), [note, setNote] = useState(''), [msg, setMsg] = useState(''), [sure, setSure] = useState(''), [busy, setBusy] = useState(false)
  const act = async (fn, ok) => { setBusy(true); setMsg(''); try { await fn(); setMsg(ok); setSure(''); done() } catch (e) { setMsg(says(e)) } setBusy(false) }
  const move = s => act(async () => { await api('POST', `/orders/${o.id}/move`, { status: s, place, note }); setPlace(''); setNote('') }, 'Saved. The buyer sees it now.')
  const set = k => e => setF({ ...f, [k]: e.target.value })
  const auto = couriers.find(c => c.name === f.courier)?.auto, late = ['shipped', 'hub', 'out'].includes(o.status), wait = !['cod', 'paid'].includes(o.payStatus), open = NEXT[o.status], stop = late ? 'returned' : 'cancelled'
  const share = `Shajmaya order ${o.id}: ${location.origin}/o/${o.token}`
  return <article className="panel order"><div className="cols">
    <div><h2>{o.id} <span className={'state ' + o.status}>{NAME[o.status]}</span></h2><p>{day(o.at)}</p><p><b>{o.name}</b>, <a href={'tel:' + o.phone}>{o.phone}</a></p><p>{o.address}, {o.district} {o.extra.postcode}</p>{o.extra.landmark && <p>Near {o.extra.landmark}</p>}{o.extra.altPhone && <p>Second mobile <a href={'tel:' + o.extra.altPhone}>{o.extra.altPhone}</a></p>}{o.extra.slot && <p>{o.extra.place === 'office' ? 'Office' : 'Home'}, {o.extra.slot === 'any' ? 'any time' : o.extra.slot}</p>}{o.extra.gift && <p><b>Gift: leave the price out.</b> {o.extra.giftNote && `Card: “${o.extra.giftNote}”`}</p>}{o.email && <p><small>{o.email}</small></p>}{o.note && <p>Note: {o.note}</p>}
      <ul>{o.lines.map(l => <li key={l.id + l.size}>{l.name} × {l.qty}</li>)}</ul><p><b>{o.payStatus === 'cod' ? `Collect ${tk(o.total)}` : `${tk(o.total)}, ${PAY[o.payStatus].toLowerCase()}`}</b>{o.coupon && ` (coupon ${o.coupon})`}</p>
      <button className="plain" onClick={() => navigator.clipboard.writeText(share).then(() => setMsg('Tracking link copied. Send it only to this buyer.'), () => setMsg(share))}>Copy the buyer’s tracking link</button></div>
    <form onSubmit={e => { e.preventDefault(); act(() => api('PUT', `/orders/${o.id}/delivery`, { ...f, warehouse: +f.warehouse }), 'Delivery details saved.') }}><h3>Delivery</h3>
      <label>Warehouse<select value={f.warehouse} onChange={set('warehouse')}><option value="0">Choose</option>{stores.map(s => <option key={s.id} value={s.id}>{s.name}, {s.city}</option>)}</select></label>
      <label>Courier<select value={f.courier} onChange={set('courier')}><option value="">Choose</option>{couriers.map(c => <option key={c.name}>{c.name}</option>)}</select></label>
      {auto && !o.tracking && ['confirmed', 'packed'].includes(o.status) && <button type="button" className="btn alt" disabled={busy} onClick={() => act(() => api('POST', `/orders/${o.id}/book`, { courier: f.courier }), 'Booked. The tracking number is saved.')}>Book {f.courier} pickup</button>}
      <label>Tracking number<input value={f.tracking} maxLength="60" onChange={set('tracking')} /></label><label>Tracking link<input value={f.url} placeholder="https://" onChange={set('url')} /></label>
      <div className="pair"><label>Rider name<input value={f.rider} maxLength="60" onChange={set('rider')} /></label><label>Rider mobile<input value={f.phone} inputMode="tel" onChange={set('phone')} /></label></div>
      <div className="pair"><label>Arrives from<input type="date" value={f.from} onChange={set('from')} /></label><label>Arrives by<input type="date" value={f.to} onChange={set('to')} /></label></div>
      <button className="btn alt" disabled={busy || JSON.stringify(f) === JSON.stringify(start)}>Save delivery details</button></form>
    <div><h3>Move the parcel</h3>{open ? <><label>Place the buyer will see (optional)<input value={place} maxLength="100" placeholder="Pathao hub, Tejgaon" onChange={e => setPlace(e.target.value)} /></label><label>Message for the buyer (optional)<input value={note} maxLength="200" onChange={e => setNote(e.target.value)} /></label>
      <div className="row">{wait && o.status === 'placed' ? <p>{o.payStatus === 'review' ? 'Check the payment in the Payments tab. Approving it confirms this order.' : 'Waiting for the buyer to pay. Unpaid orders cancel by themselves after 24 hours.'}</p> : open.map(([s, n], i) => <button key={s + n} className={i ? 'btn alt' : 'btn'} disabled={busy} onClick={() => move(s)}>{n}</button>)}</div></> : <p>This order is finished.</p>}
      {(open || o.status === 'delivered') && (sure ? <div className="row"><button className="btn danger" disabled={busy} onClick={() => move(sure)}>Yes, {sure === 'returned' ? 'returned' : 'cancel it'}</button><button className="plain" onClick={() => setSure('')}>Keep</button></div> : <button className="plain" onClick={() => setSure(o.status === 'delivered' ? 'returned' : stop)}>{late || o.status === 'delivered' ? 'Mark returned' : 'Cancel order'}</button>)}
      {o.payStatus === 'paid' && ['cancelled', 'returned'].includes(o.status) && <button className="btn alt" disabled={busy} onClick={() => act(() => api('POST', `/orders/${o.id}/refunded`, {}), 'Refund recorded.')}>I sent the money back</button>}
      <p role="status">{msg}</p><ol className="log">{o.events.map((e, i) => <li key={i}><b>{NAME[e.status]}</b>{e.place && `, ${e.place}`}<br /><small>{day(e.at)}</small>{e.note && <><br />{e.note}</>}</li>)}</ol></div></div></article>
}

export default function Orders({ couriers }) {
  const [all, setAll] = useState(null), [stores, setStores] = useState([]), [show, setShow] = useState('open'), [q, setQ] = useState(''), [err, setErr] = useState('')
  const load = useCallback(() => api('GET', '/orders').then(o => { setAll(o); setErr('') }).catch(e => setErr(says(e))), [])
  useEffect(() => { load(); api('GET', '/warehouses').then(setStores).catch(() => {}); const h = setInterval(load, 30000); return () => clearInterval(h) }, [load])
  if (!all) return <p>{err || 'Loading orders…'}</p>
  const isOpen = o => !!NEXT[o.status], list = all.filter(o => (show === 'all' || (show === 'open' ? isOpen(o) : o.status === show)) && (o.id + o.name + o.phone + o.tracking).toLowerCase().includes(q.trim().toLowerCase()))
  return <><div className="head"><h1>{all.filter(isOpen).length} open orders</h1><div className="row"><label>Show<select value={show} onChange={e => setShow(e.target.value)}><option value="open">Open</option><option value="all">All</option>{Object.entries(NAME).map(([k, n]) => <option key={k} value={k}>{n}</option>)}</select></label><label>Find<input value={q} placeholder="Name, mobile or order number" onChange={e => setQ(e.target.value)} /></label></div></div>
    {err && <p className="err">{err}</p>}{list.map(o => <Order key={o.id + o.status + o.tracking + o.payStatus} o={o} couriers={couriers} stores={stores} done={load} />)}{!list.length && <p>No orders here.</p>}</>
}
