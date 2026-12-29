import { useCallback, useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { api, says, setOnLogout } from './api.js'
import Orders from './Orders.jsx'
import Products from './Products.jsx'
import { Advice, Coupons, Safety, Stores } from './Others.jsx'
import { Customers, Payments } from './Payments.jsx'
import './style.css'

function Login({ done }) {
  const [pw, setPw] = useState(''), [code, setCode] = useState(''), [ask, setAsk] = useState(false), [err, setErr] = useState(''), [busy, setBusy] = useState(false)
  const go = async e => {
    e.preventDefault(); setBusy(true); setErr('')
    try { await api('POST', '/login', { password: pw, code }); done() } catch (x) { if (x.message === 'code') setAsk(true); else setErr(says(x)) }
    setBusy(false)
  }
  return <form className="login panel" onSubmit={go}><h1>Shajmaya admin</h1>
    <label>Password<input id="pw" type="password" autoComplete="current-password" value={pw} onChange={e => setPw(e.target.value)} required /></label>
    {ask && <label>6-digit code from your authenticator app<input id="code" inputMode="numeric" autoComplete="one-time-code" maxLength="6" value={code} onChange={e => setCode(e.target.value)} autoFocus /></label>}
    {err && <p className="err" role="alert">{err}</p>}<button className="btn" disabled={busy}>{busy ? 'Checking…' : 'Sign in'}</button></form>
}

const TABS = [['orders', 'Orders'], ['payments', 'Payments'], ['customers', 'Customers'], ['products', 'Products'], ['coupons', 'Coupons'], ['stores', 'Warehouses'], ['advice', 'Sales advice'], ['safety', 'Safety']]
function App() {
  const [me, setMe] = useState(undefined), [tab, setTab] = useState('orders'), [due, setDue] = useState(0)
  const load = useCallback(() => api('GET', '/me').then(setMe).catch(() => setMe(null)), [])
  useEffect(() => { setOnLogout(() => setMe(null)); load() }, [load])
  useEffect(() => { // how many payments wait for a check
    if (!me) return
    const look = () => api('GET', '/payments').then(l => setDue(l.filter(o => o.payStatus === 'review').length)).catch(() => {})
    look(); const h = setInterval(look, 30000); return () => clearInterval(h)
  }, [me, tab])
  if (me === undefined) return <p className="wait">Loading…</p>
  if (!me) return <Login done={load} />
  return <>
    <header><b>Shajmaya admin</b><nav>{TABS.map(([k, n]) => <button key={k} aria-current={tab === k ? 'page' : undefined} onClick={() => setTab(k)}>{n}{k === 'payments' && due > 0 && <em>{due}</em>}{k === 'safety' && !me.twoStep && <i title="Two-step sign-in is off" />}</button>)}</nav><span><a href="/" target="_blank" rel="noreferrer">View shop</a><button onClick={() => api('POST', '/logout', {}).finally(() => setMe(null))}>Sign out</button></span></header>
    <main>{!me.twoStep && tab !== 'safety' && <p className="warn">Two-step sign-in is off. Anyone who learns the password can open this page. <button className="plain" onClick={() => setTab('safety')}>Turn it on</button></p>}
      {tab === 'orders' && <Orders couriers={me.couriers} />}{!me.sms && <p className="warn">No SMS account is set, so {me.local ? 'codes show on the page for testing' : 'new customers cannot register'}. Add SMS_API_KEY to the .env file.</p>}{tab === 'payments' && <Payments changed={setDue} />}{tab === 'customers' && <Customers />}{tab === 'products' && <Products me={me} />}{tab === 'coupons' && <Coupons />}{tab === 'stores' && <Stores />}{tab === 'advice' && <Advice />}{tab === 'safety' && <Safety me={me} reload={load} />}</main></>
}
createRoot(document.getElementById('root')).render(<App />)
