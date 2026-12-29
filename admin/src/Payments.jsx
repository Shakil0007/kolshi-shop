import { useCallback, useEffect, useState } from 'react'
import { PAY, api, day, says, tk } from './api.js'

const KINDS = [['bkash', 'bKash'], ['nagad', 'Nagad'], ['rocket', 'Rocket (DBBL)'], ['dbbl', 'Dutch-Bangla Bank'], ['bank', 'Other bank']]
const NEW = { id: 0, kind: 'bkash', title: 'bKash', number: '', holder: '', note: 'Use Send Money', active: true }

function Check({ o, done }) {
  const p = o.payments.find(x => x.status === 'review'), [note, setNote] = useState(''), [no, setNo] = useState(false), [msg, setMsg] = useState(''), [busy, setBusy] = useState(false)
  if (!p) return null
  const go = async ok => { setBusy(true); setMsg(''); try { await api('POST', '/payments/' + p.id, { ok, note: ok ? '' : note }); done() } catch (e) { setMsg(says(e)); setBusy(false) } }
  const same = p.amount === o.total
  return <article className="panel due"><div className="cols two"><div><h2>{p.title}, {day(p.at)}</h2><p className="trx">{p.trx} <button className="plain" onClick={() => navigator.clipboard.writeText(p.trx).then(() => setMsg('Copied.'), () => {})}>Copy</button></p>
    <dl><dt>Sent from</dt><dd>{p.sender}</dd><dt>Buyer says</dt><dd className={same ? 'ok' : 'err'}>{tk(p.amount)}</dd><dt>Order total</dt><dd>{tk(o.total)}</dd></dl>{!same && <p className="err">The amounts are different by {tk(Math.abs(p.amount - o.total))}.</p>}</div>
    <div><p>{o.id}, {o.name}, <a href={'tel:' + o.phone}>{o.phone}</a></p><p>{o.lines.map(l => `${l.name} × ${l.qty}`).join('; ')}</p><p>Open your {p.title} statement. Approve only if this transaction ID is there with the same amount.</p>
      {no ? <><label>Reason the buyer will read<input value={note} maxLength="200" placeholder="This transaction ID is not in our statement" onChange={e => setNote(e.target.value)} /></label><div className="row"><button className="btn danger" disabled={busy} onClick={() => go(false)}>Reject payment</button><button className="plain" onClick={() => setNo(false)}>Back</button></div></> : <div className="row"><button className="btn" disabled={busy} onClick={() => go(true)}>It matches, confirm the order</button><button className="plain" onClick={() => setNo(true)}>It does not match</button></div>}<p role="status">{msg}</p></div></div></article>
}

export function Payments({ changed }) {
  const [all, setAll] = useState(null), [acc, setAcc] = useState({ accounts: [], cod: true }), [f, setF] = useState(null), [msg, setMsg] = useState('')
  const load = useCallback(() => { api('GET', '/payments').then(l => { setAll(l); changed(l.filter(o => o.payStatus === 'review').length) }).catch(e => setMsg(says(e))); api('GET', '/pay-accounts').then(setAcc).catch(e => setMsg(says(e))) }, [changed])
  useEffect(() => { load(); const h = setInterval(load, 30000); return () => clearInterval(h) }, [load])
  const save = async x => { try { await api('PUT', '/pay-accounts/' + x.id, x); setF(null); setMsg('Saved.'); load() } catch (e) { setMsg(says(e)) } }
  const kind = e => { const t = KINDS.find(k => k[0] === e.target.value)[1]; setF({ ...f, kind: e.target.value, title: KINDS.some(k => k[1] === f.title) || !f.title ? t : f.title }) }
  if (!all) return <p>{msg || 'Loading payments…'}</p>
  const wait = all.filter(o => o.payStatus === 'review'), past = all.flatMap(o => o.payments.filter(p => p.status !== 'review').map(p => ({ ...p, o })))
  return <><h1>{wait.length ? `${wait.length} payment${wait.length > 1 ? 's' : ''} to check` : 'No payments to check'}</h1>{wait.map(o => <Check key={o.payments[0].id} o={o} done={load} />)}
    <div className="head"><h2>Where buyers send money</h2><button className="btn alt" onClick={() => setF(NEW)}>Add account</button></div>
    {f && <form className="panel" onSubmit={e => { e.preventDefault(); save(f) }}><div className="fields"><label>Kind<select value={f.kind} onChange={kind}>{KINDS.map(([k, n]) => <option key={k} value={k}>{n}</option>)}</select></label><label>Name buyers see<input value={f.title} maxLength="60" required onChange={e => setF({ ...f, title: e.target.value })} /></label><label>Number or account<input value={f.number} maxLength="40" required onChange={e => setF({ ...f, number: e.target.value })} /></label><label>Account holder<input value={f.holder} maxLength="80" onChange={e => setF({ ...f, holder: e.target.value })} /></label><label>Instructions (branch, routing, Send Money or Payment)<input value={f.note} maxLength="200" onChange={e => setF({ ...f, note: e.target.value })} /></label></div><p><b>Check the number twice.</b> Buyers will send real money to it.</p><div className="row"><button className="btn">Save account</button><button type="button" className="plain" onClick={() => setF(null)}>Cancel</button></div></form>}
    <p role="status">{msg}</p>
    <div className="panel line"><span><b>Cash on delivery</b><br />{acc.cod ? 'Buyers can choose it.' : 'Off. Buyers must pay first.'}</span><button className="btn alt" onClick={() => api('PUT', '/cod', { on: !acc.cod }).then(load).catch(e => setMsg(says(e)))}>{acc.cod ? 'Turn off' : 'Turn on'}</button></div>
    {acc.accounts.map(p => <div className="panel line" key={p.id}><span><b>{p.title}</b> {p.number}<br />{[p.holder, p.note].filter(Boolean).join(', ')}{!p.active && ' (hidden)'}</span><span className="row"><button className="plain" onClick={() => setF(p)}>Edit</button><button className="btn alt" onClick={() => save({ ...p, active: !p.active })}>{p.active ? 'Hide' : 'Show'}</button></span></div>)}
    {past.length > 0 && <div className="panel"><h2>Checked payments</h2><div className="scroll"><table><thead><tr><th>When</th><th>Transaction ID</th><th>Amount</th><th>Order</th><th>Result</th></tr></thead><tbody>{past.map(p => <tr key={p.id}><td>{day(p.at)}</td><td>{p.title} {p.trx}</td><td>{tk(p.amount)}</td><td>{p.o.id}</td><td>{PAY[p.status]}{p.note && <><br /><small>{p.note}</small></>}</td></tr>)}</tbody></table></div></div>}</>
}

export function Customers() {
  const [all, setAll] = useState(null), [q, setQ] = useState(''), [msg, setMsg] = useState('')
  const load = useCallback(() => api('GET', '/customers').then(setAll).catch(e => setMsg(says(e))), [])
  useEffect(() => { load() }, [load])
  if (!all) return <p>{msg || 'Loading customers…'}</p>
  const list = all.filter(c => (c.name + c.phone + c.email).toLowerCase().includes(q.trim().toLowerCase()))
  return <><div className="head"><h1>{all.length} customers</h1><label>Find<input value={q} placeholder="Name, mobile or email" onChange={e => setQ(e.target.value)} /></label></div><p>{msg}</p><div className="panel"><div className="scroll"><table><thead><tr><th>Customer</th><th>Contact</th><th>Orders</th><th>Received</th><th>Joined</th><th /></tr></thead><tbody>{list.map(c => <tr key={c.id}><td><b>{c.name}</b>{c.blocked && <><br /><span className="err">Blocked</span></>}</td><td><a href={'tel:' + c.phone}>{c.phone}</a><br />{c.email}</td><td>{c.orders}</td><td>{tk(c.spent)}</td><td>{day(c.at)}</td><td><button className="plain" onClick={() => api('POST', `/customers/${c.id}/block`, { on: !c.blocked }).then(load).catch(e => setMsg(says(e)))}>{c.blocked ? 'Unblock' : 'Block'}</button></td></tr>)}</tbody></table></div></div></>
}
