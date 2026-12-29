// Shop owner's panel: orders, prices and stock, and advice from the Python service.
import { useCallback, useEffect, useState } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import { api } from './api.js'
import { STEPS, useShop } from './shop.jsx'

const NEXT = [['Confirm', 'নিশ্চিত করুন'], ['Mark packed', 'প্যাক হয়েছে'], ['Give to rider', 'রাইডারকে দিন'], ['Mark delivered', 'পৌঁছে গেছে']]

function Row({ p, z, i, done }) {
  const { t, name } = useShop(), [price, setPrice] = useState(z.price), [stock, setStock] = useState(z.stock), [state, setState] = useState('')
  useEffect(() => { setPrice(z.price); setStock(z.stock) }, [z.price, z.stock])
  const dirty = +price !== z.price || +stock !== z.stock
  const save = async () => { try { await api.setSize(p.id, i, Math.round(+price), Math.round(+stock)); setState('ok'); done() } catch { setState('bad') } }
  return <tr><td><b>{name(p)}</b><br /><span className="soft">{z.label}</span></td><td><input id={`p-${p.id}-${i}`} type="number" min="1" aria-label={t('Price', 'দাম')} value={price} onChange={e => setPrice(e.target.value)} /></td><td><input id={`s-${p.id}-${i}`} type="number" min="0" aria-label={t('Stock', 'স্টক')} value={stock} onChange={e => setStock(e.target.value)} /></td><td><button className="btn alt" disabled={!dirty} onClick={save}>{t('Save', 'সেভ')}</button>{state === 'bad' && <span className="err">{t('Check the numbers', 'সংখ্যা দেখুন')}</span>}</td></tr>
}

export default function Admin() {
  const { t, tk, num, name, products, byId, reload } = useShop()
  const [inside, setInside] = useState(false), [pw, setPw] = useState(''), [err, setErr] = useState(''), [tab, setTab] = useState('orders'), [orders, setOrders] = useState([]), [ins, setIns] = useState(null), [ask, setAsk] = useState('')
  const refresh = useCallback(async () => {
    try { setOrders(await api.orders()); setErr('') } catch (e) { if (e.message === 'login') setInside(false); setErr(e.message) }
    api.insights().then(setIns).catch(() => setIns(null))
  }, [])
  useEffect(() => { if (!inside) return; refresh(); const h = setInterval(refresh, 15000); return () => clearInterval(h) }, [inside, refresh])
  const login = async e => { e.preventDefault(); try { await api.login(pw); setPw(''); setErr(''); setInside(true) } catch (x) { setErr(x.message) } }
  const move = async (id, step) => { setAsk(''); try { await api.setStep(id, step) } catch (e) { setErr(e.message) } refresh(); reload() }

  if (!inside) return <section className="wrap"><form className="panel login" onSubmit={login}><h1>{t('Shop admin', 'দোকান পরিচালনা')}</h1>{api.demo ? <p>{t('Demo: no password needed. The real shop asks for one.', 'ডেমোতে পাসওয়ার্ড লাগে না। আসল দোকানে লাগবে।')}</p> : <label>{t('Password', 'পাসওয়ার্ড')}<input id="pw" type="password" autoComplete="current-password" value={pw} onChange={e => setPw(e.target.value)} /></label>}{err && <p className="err" role="alert">{err === 'password' ? t('Wrong password.', 'ভুল পাসওয়ার্ড।') : err === 'slow' ? t('Too many tries. Wait a minute.', 'এক মিনিট পরে চেষ্টা করুন।') : t('Please sign in again.', 'আবার সাইন ইন করুন।')}</p>}<button className="btn">{t('Open admin', 'অ্যাডমিন খুলুন')}</button></form></section>

  const live = orders.filter(o => o.step >= 0 && o.step < 4), top = Math.max(1, ...(ins?.days || [1])), day = i => { const d = new Date(); d.setDate(d.getDate() - 13 + i); return d.toLocaleDateString(t('en-GB', 'bn-BD'), { day: 'numeric', month: 'short' }) }
  return <section className="wrap admin"><div className="row between"><h1>{t('Shop admin', 'দোকান পরিচালনা')}</h1><button className="plain" onClick={() => { api.logout(); setInside(false) }}>{t('Sign out', 'সাইন আউট')}</button></div>
    {api.demo && <p className="soft">{t('Sample orders and sales. Orders you place in this demo appear here too.', 'নমুনা অর্ডার ও বিক্রি। এই ডেমোতে দেওয়া অর্ডারও এখানে আসবে।')}</p>}
    <div className="tabs" role="tablist">{[['orders', t('Orders', 'অর্ডার')], ['stock', t('Prices and stock', 'দাম ও স্টক')], ['advice', t('Sales advice', 'বিক্রির পরামর্শ')]].map(([k, n]) => <button key={k} role="tab" aria-selected={tab === k} onClick={() => setTab(k)}>{tab === k && <motion.i layoutId="atab" />}<span>{n}</span></button>)}</div>
    {err && <p className="err" role="alert">{t('That did not work. The list has been refreshed.', 'কাজটি হয়নি। তালিকা আবার আনা হয়েছে।')}</p>}
    {tab === 'orders' && <><p className="lead">{num(live.length)} {t('orders to finish', 'টি অর্ডার বাকি')}</p><div className="stack"><AnimatePresence>{orders.map(o => <motion.article key={o.id} layout className="panel order" initial={{ opacity: 0, y: 20 }} animate={{ opacity: 1, y: 0 }}>
      <div><h3>{o.id}</h3><p>{o.name}, {o.phone}</p><p className="soft">{o.address}, {o.district}</p>{o.note && <p>{t('Note', 'নোট')}: {o.note}</p>}</div>
      <div>{o.lines.map((l, i) => <p key={i}>{l.name} × {num(l.qty)}</p>)}<b>{tk(o.total)}</b></div>
      <div className="stack tight"><b>{o.step < 0 ? t('Cancelled', 'বাতিল') : t(...STEPS[o.step])}</b>{o.step >= 0 && o.step < 4 && <button className="btn" onClick={() => move(o.id, o.step + 1)}>{t(...NEXT[o.step])}</button>}{o.step >= 0 && o.step < 3 && (ask === o.id ? <div className="row"><button className="btn danger" onClick={() => move(o.id, -1)}>{t('Yes, cancel', 'হ্যাঁ, বাতিল')}</button><button className="plain" onClick={() => setAsk('')}>{t('Keep', 'রাখুন')}</button></div> : <button className="plain" onClick={() => setAsk(o.id)}>{t('Cancel order', 'অর্ডার বাতিল')}</button>)}</div>
    </motion.article>)}</AnimatePresence>{!orders.length && <p>{t('No orders yet.', 'এখনও অর্ডার নেই।')}</p>}</div></>}
    {tab === 'stock' && <table><thead><tr><th>{t('Product', 'পণ্য')}</th><th>{t('Price ৳', 'দাম ৳')}</th><th>{t('Stock', 'স্টক')}</th><th></th></tr></thead><tbody>{products.flatMap(p => p.sizes.map((z, i) => <Row key={p.id + i} p={p} z={z} i={i} done={reload} />))}</tbody></table>}
    {tab === 'advice' && (ins ? <div className="stack"><div className="panel"><h2>{tk(ins.days.reduce((a, b) => a + b, 0))} {t('sold in 14 days', '১৪ দিনে বিক্রি')}</h2><div className="days">{ins.days.map((v, i) => <div key={i} title={`${day(i)}: ${tk(v)}`}><motion.i initial={{ height: 0 }} animate={{ height: `${v / top * 100}%` }} transition={{ delay: i * 0.04 }} /></div>)}</div><div className="line soft"><span>{day(0)}</span><span>{t('Best day', 'সেরা দিন')}: {tk(top)}</span><span>{day(13)}</span></div></div>
      <div className="two"><div className="panel"><h2>{t('Buy more soon', 'শিগগির কিনতে হবে')}</h2>{ins.low.map(l => { const p = byId.get(l.id); return p && <div className="line" key={l.id + l.size}><span>{name(p)} {p.sizes[l.size].label}</span><b>{l.daysLeft !== null ? t(`about ${l.daysLeft} days left`, `আনুমানিক ${num(l.daysLeft)} দিন`) : t(`${l.stock} in stock`, `${num(l.stock)}টি আছে`)}</b></div> })}{!ins.low.length && <p>{t('Stock looks fine.', 'স্টক ঠিক আছে।')}</p>}</div>
        <div className="panel"><h2>{t('Often bought together', 'একসাথে বেশি কেনা হয়')}</h2>{ins.pairs.map(x => byId.get(x.a) && byId.get(x.b) && <div className="line" key={x.a + x.b}><span>{name(byId.get(x.a))} + {name(byId.get(x.b))}</span><b>{num(x.n)}</b></div>)}{!ins.pairs.length && <p>{t('Not enough orders yet to see a pattern.', 'প্যাটার্ন দেখার মতো অর্ডার এখনও নেই।')}</p>}</div></div></div> : <p>{t('The Python service is not answering. Orders still work.', 'Python সার্ভিস সাড়া দিচ্ছে না। অর্ডার ঠিকই চলবে।')}</p>)}
  </section>
}
