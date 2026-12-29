// Shopper pages: home, shop, product, saved, checkout and tracking.
import { useEffect, useRef, useState } from 'react'
import { AnimatePresence, motion, useMotionValue, useReducedMotion, useSpring, useTransform } from 'motion/react'
import { api } from './api.js'
import { Art } from './Art.jsx'
import { CATS, DISTRICTS, FLAGS, STEPS, go, useSaved, useShop } from './shop.jsx'
import { Grid, Heart, Item, Price, Reveal, Sizes, Stepper, Sums, useQuote } from './ui.jsx'

const SHELF = ['mustard-honey', 'mustard-oil', 'turmeric', 'cow-ghee', 'date-patali', 'chinigura', 'mango-pickle', 'almonds']

function Pot({ p, i, mx }) {
  const { add, name, t } = useShop(), ref = useRef(null)
  const x = useTransform(mx, v => v * (i % 4 - 1.5) * 9) // each jar slides a little differently
  return (
    <motion.button style={{ x }} initial="rest" animate="rest" whileHover="hover" whileTap={{ scale: 0.92 }} aria-label={`${t('Add', 'যোগ করুন')} ${name(p)}`} onClick={() => add(p.id + '|0', ref.current)}>
      <span>{name(p)}</span>
      <motion.div ref={ref} initial={{ y: -320, rotate: i % 2 ? 24 : -24, opacity: 0 }} animate={{ y: 0, rotate: 0, opacity: 1 }} transition={{ type: 'spring', stiffness: 170, damping: 13, delay: 0.15 + i * 0.09 }}><Art p={p} /></motion.div>
    </motion.button>
  )
}

export function Home() {
  const { t, num, byId, products, lines } = useShop(), still = useReducedMotion()
  const raw = useMotionValue(0), mx = useSpring(raw, { stiffness: 80, damping: 15 })
  const mix = [...new Map(lines.map(l => [l.p.id, l.p])).values()], shelf = SHELF.map(i => byId.get(i)).filter(Boolean)
  const offers = products.filter(p => p.sizes.some(z => z.was)).slice(0, 4)
  return <>
    <section className="hero" onPointerMove={e => !still && e.pointerType === 'mouse' && raw.set(e.clientX / innerWidth * 2 - 1)}>
      <div className="wrap">
        <div><motion.h1 initial={{ y: 30, opacity: 0 }} animate={{ y: 0, opacity: 1 }}>{t('Fill your kitchen shelf', 'রান্নাঘরের তাক ভরে নিন')}</motion.h1>
          <motion.p initial={{ y: 30, opacity: 0 }} animate={{ y: 0, opacity: 1 }} transition={{ delay: 0.1 }}>{t('Honey, ghee, spices and rice in the size you need. Tap anything on the shelf and it lands in your basket.', 'মধু, ঘি, মসলা আর চাল, আপনার দরকারি মাপে। তাকের যেকোনো পণ্যে চাপ দিলেই ঝুড়িতে চলে যাবে।')}</motion.p>
          <div className="row"><motion.a className="btn" href="#shop" whileHover={{ scale: 1.06 }} whileTap={{ scale: 0.95 }}>{t('See everything', 'সব পণ্য দেখুন')}</motion.a><a className="plain" href="#track">{t('Track an order', 'অর্ডার খুঁজুন')}</a></div></div>
        <div className="shelf">{shelf.map((p, i) => <Pot key={p.id} p={p} i={i} mx={mx} />)}</div>
      </div>
      <svg className="wave" viewBox="0 0 1200 60" preserveAspectRatio="none" aria-hidden="true"><motion.path fill="var(--bg)" animate={still ? undefined : { d: ['M0 30Q300 0 600 30T1200 30V60H0z', 'M0 30Q300 60 600 30T1200 30V60H0z', 'M0 30Q300 0 600 30T1200 30V60H0z'] }} d="M0 30Q300 0 600 30T1200 30V60H0z" transition={{ duration: 9, repeat: Infinity, ease: 'easeInOut' }} /></svg>
    </section>
    <section className="wrap"><Reveal><h2>{t('What are you cooking with?', 'কী দিয়ে রান্না করবেন?')}</h2></Reveal>
      <div className="cats">{Object.entries(CATS).map(([k, n], i) => { const p = products.find(x => x.cat === k); return p && <Reveal key={k} delay={i * 0.04}><motion.a href={'#shop-' + k} initial="rest" animate="rest" whileHover="hover"><Art p={p} /><b>{t(...n)}</b></motion.a></Reveal> })}</div></section>
    <section className="wrap flush"><Reveal><h2>{t('Popular picks', 'জনপ্রিয় পণ্য')}</h2></Reveal><Grid list={products.filter(p => p.flags.includes('popular')).slice(0, 8)} /></section>
    <section className="mix"><div className="wrap"><Reveal><h2>{t('Mix four, save 5%', 'চারটি মেশান, ৫% বাঁচান')}</h2><p>{t('Put any four different items in your basket and the discount applies by itself.', 'ঝুড়িতে যেকোনো চারটি আলাদা পণ্য রাখলে ছাড় নিজে থেকেই যোগ হবে।')}</p></Reveal>
      <div className="slots">{[0, 1, 2, 3].map(i => <div key={i}><AnimatePresence mode="wait">{mix[i] ? <motion.div key={mix[i].id} initial={{ y: -90, rotate: 20, opacity: 0 }} whileInView={{ y: 0, rotate: 0, opacity: 1 }} exit={{ scale: 0 }} transition={{ type: 'spring', stiffness: 200, damping: 12 }}><Art p={mix[i]} /></motion.div> : <span key="n">{num(i + 1)}</span>}</AnimatePresence></div>)}</div></div></section>
    {offers.length > 0 && <section className="wrap"><Reveal><h2>{t('Lower prices now', 'এখন কম দামে')}</h2></Reveal><Grid list={offers} /></section>}
  </>
}

export function Shop({ cat, query, clear }) {
  const { t, num, products, name } = useShop()
  const [sort, setSort] = useState('best'), [flag, setFlag] = useState(''), [show, setShow] = useState(12), [hits, setHits] = useState(null)
  useEffect(() => { setHits(null); setShow(12); if (!query) return; let live = true; api.search(query).then(h => live && setHits(h)).catch(() => live && setHits([])); return () => { live = false } }, [query, cat])
  const from = p => Math.min(...p.sizes.map(z => z.price)), save = p => Math.max(...p.sizes.map(z => (z.was ? 1 - z.price / z.was : 0)))
  const list = products.filter(p => (query ? hits?.includes(p.id) : !cat || p.cat === cat) && (!flag || (flag === 'offer' ? save(p) > 0 : p.flags.includes(flag))))
    .sort({ best: (a, b) => (query && hits ? hits.indexOf(a.id) - hits.indexOf(b.id) : 0), low: (a, b) => from(a) - from(b), high: (a, b) => from(b) - from(a), save: (a, b) => save(b) - save(a), az: (a, b) => name(a).localeCompare(name(b)) }[sort])
  const Tab = ({ k, n }) => <a href={k ? '#shop-' + k : '#shop'} aria-current={!query && (cat || '') === k ? 'page' : undefined} onClick={clear}>{!query && (cat || '') === k && <motion.i layoutId="tab" />}<span>{n}</span></a>
  return <section className="wrap">
    <nav className="tabs" aria-label={t('Kinds', 'ধরন')}><Tab k="" n={t('Everything', 'সব')} />{Object.entries(CATS).map(([k, n]) => <Tab key={k} k={k} n={t(...n)} />)}</nav>
    <div className="row between"><div><h1>{query ? `“${query}”` : cat ? t(...CATS[cat]) : t('Everything', 'সব পণ্য')}</h1><p className="soft">{num(list.length)} {t(list.length === 1 ? 'item' : 'items', 'টি পণ্য')}</p></div>
      <div className="row"><label>{t('Show', 'দেখান')}<select id="flag" value={flag} onChange={e => setFlag(e.target.value)}><option value="">{t('All', 'সব')}</option><option value="offer">{t('On offer', 'ছাড়')}</option>{Object.entries(FLAGS).map(([k, n]) => <option key={k} value={k}>{t(...n)}</option>)}</select></label>
        <label>{t('Sort by', 'সাজান')}<select id="sort" value={sort} onChange={e => setSort(e.target.value)}><option value="best">{t('Best match', 'সেরা মিল')}</option><option value="low">{t('Low price first', 'কম দাম আগে')}</option><option value="high">{t('High price first', 'বেশি দাম আগে')}</option><option value="save">{t('Biggest saving', 'বেশি ছাড়')}</option><option value="az">{t('Name', 'নাম')}</option></select></label></div></div>
    <Grid list={list.slice(0, show)} />
    {!list.length && (!query || hits) && <div className="panel"><h3>{t('Nothing matches that', 'কিছু মেলেনি')}</h3><p>{t('Try a shorter word or another filter.', 'ছোট শব্দ বা অন্য ফিল্টার দিয়ে দেখুন।')}</p></div>}
    {list.length > show && <p className="center"><button className="btn alt" onClick={() => setShow(show + 12)}>{t('Show more', 'আরও দেখুন')} ({num(list.length - show)})</button></p>}
  </section>
}

export function Product({ id }) {
  const { t, num, byId, name } = useShop(), p = byId.get(id), [i, set] = useState(0), [rel, setRel] = useState([]), art = useRef(null)
  useEffect(() => { let live = true; set(0); setRel([]); api.related(id).then(r => live && setRel(r)).catch(() => {}); return () => { live = false } }, [id])
  if (!p) return <section className="wrap"><h1>{t('That product is not here', 'পণ্যটি পাওয়া যায়নি')}</h1><p><a href="#shop">{t('Browse the shop', 'দোকান দেখুন')}</a></p></section>
  const z = p.sizes[i] || p.sizes[0], related = rel.map(r => byId.get(r)).filter(Boolean)
  return <><section className="wrap"><p><a href={'#shop-' + p.cat}>← {t(...CATS[p.cat])}</a></p><div className="two">
    <motion.div className="stage" initial="rest" animate="rest" whileHover="hover"><motion.div key={id + i} ref={art} initial={{ scale: 0.6, rotate: -12 }} animate={{ scale: 0.8 + i * 0.1, rotate: 0 }} transition={{ type: 'spring', stiffness: 180, damping: 12 }}><Art p={p} /></motion.div></motion.div>
    <div className="stack"><div className="row between nowrap"><h1>{name(p)}</h1><Heart id={id} /></div><p>{p.desc}</p><Sizes p={p} i={i} set={set} /><Price z={z} />
      {z.stock > 0 && z.stock <= 8 && <p className="err">{t(`Only ${z.stock} left`, `আর মাত্র ${num(z.stock)}টি আছে`)}</p>}
      <div className="row"><Stepper k={`${id}|${i}`} from={art} big /></div><div className="panel"><p>{t('Delivery is ৳60 in Dhaka and ৳120 elsewhere. Free from ৳2,500. Pay when it arrives.', 'ডেলিভারি ঢাকায় ৳৬০, অন্য জেলায় ৳১২০। ৳২,৫০০ থেকে ফ্রি। পণ্য হাতে পেয়ে টাকা দিন।')}</p></div></div></div></section>
    {related.length > 0 && <section className="wrap flush"><h2>{t('Goes well with', 'সাথে মানাবে')}</h2><Grid list={related} /></section>}</>
}

export function Saved() {
  const { t, saved, byId } = useShop(), list = saved.map(i => byId.get(i)).filter(Boolean)
  return <section className="wrap"><h1>{t('Saved items', 'সংরক্ষিত পণ্য')}</h1>{list.length ? <Grid list={list} /> : <p>{t('Tap the heart on any product to keep it here.', 'যেকোনো পণ্যের হার্টে চাপ দিলে এখানে থাকবে।')}</p>}</section>
}

const newKey = () => Array.from(crypto.getRandomValues(new Uint8Array(16)), b => b.toString(16).padStart(2, '0')).join('')
export function Checkout() {
  const { t, tk, lines, items, name, byId, clear, setMine, reload } = useShop()
  const [f, setF] = useSaved('form', { name: '', phone: '', address: '', district: '', note: '' })
  const [code, setCode] = useState(''), [coupon, setCoupon] = useState(''), [bad, setBad] = useState({}), [busy, setBusy] = useState(false), key = useRef(newKey())
  const q = useQuote(f.district, coupon)
  if (!lines.length) return <section className="wrap"><h1>{t('Your basket is empty', 'আপনার ঝুড়ি খালি')}</h1><p><a className="btn" href="#shop">{t('Browse the shop', 'দোকান দেখুন')}</a></p></section>
  const says = c => c.startsWith('stock:') ? t(`Not enough ${byId.get(c.slice(6))?.en} in stock. Lower the quantity.`, `${byId.get(c.slice(6))?.bn} যথেষ্ট স্টকে নেই। পরিমাণ কমান।`)
    : { name: t('Enter the name for the parcel.', 'পার্সেলের জন্য নাম দিন।'), phone: t('Enter 11 digits starting with 01.', '০১ দিয়ে শুরু ১১ সংখ্যার নম্বর দিন।'), district: t('Choose a district.', 'জেলা বাছুন।'), address: t('Add the house, road and area.', 'বাসা, রোড ও এলাকা লিখুন।'), slow: t('Too many tries. Wait a minute.', 'অনেকবার চেষ্টা হয়েছে। এক মিনিট পরে দিন।'), network: t('No connection. Your order was not confirmed. Try again.', 'ইন্টারনেট নেই। অর্ডার নিশ্চিত হয়নি। আবার চেষ্টা করুন।') }[c] || t('Something went wrong. Try again.', 'সমস্যা হয়েছে। আবার চেষ্টা করুন।')
  const send = async e => {
    e.preventDefault()
    const d = f.phone.replace(/[০-৯]/g, c => '০১২৩৪৫৬৭৮৯'.indexOf(c)).replace(/\D/g, '').replace(/^88(?=01)/, ''), b = {}
    if (f.name.trim().length < 2) b.name = 1
    if (!/^01[3-9]\d{8}$/.test(d)) b.phone = 1
    if (!f.district) b.district = 1
    if (f.address.trim().length < 6) b.address = 1
    setBad(b)
    const first = Object.keys(b)[0]
    if (first) return document.getElementById('c-' + first).focus()
    setBusy(true)
    try {
      const { id } = await api.order({ ...f, items, coupon, key: key.current })
      setMine(m => [{ id, phone: d }, ...m].slice(0, 10)); setF({ ...f, note: '' }); clear(); reload(); go('track-' + id)
    } catch (err) { ['name', 'phone', 'district', 'address'].includes(err.message) ? setBad({ [err.message]: 1 }) : setBad({ all: err.message }); reload() }
    setBusy(false)
  }
  const set = k => e => { setF({ ...f, [k]: e.target.value }); setBad({ ...bad, [k]: 0 }) }
  const field = (k, label, more) => <label>{label}<input id={'c-' + k} value={f[k]} onChange={set(k)} aria-invalid={!!bad[k]} {...more} />{bad[k] ? <motion.span className="err" initial={{ x: -8 }} animate={{ x: [-8, 8, -4, 0] }}>{says(k)}</motion.span> : null}</label>
  return <section className="wrap"><h1>{t('Checkout', 'চেকআউট')}</h1>{api.demo && <p className="soft">{t('Demo: the order stays in this browser and nothing is delivered.', 'ডেমো: অর্ডার এই ব্রাউজারেই থাকে, কিছু পাঠানো হয় না।')}</p>}
    <form className="two" onSubmit={send} noValidate>
      <div className="panel"><h2>{t('Where should it go?', 'কোথায় পাঠাব?')}</h2>{field('name', t('Full name', 'পুরো নাম'), { autoComplete: 'name', maxLength: 80 })}{field('phone', t('Mobile number', 'মোবাইল নম্বর'), { inputMode: 'tel', placeholder: '01XXXXXXXXX', autoComplete: 'tel' })}
        <label>{t('District', 'জেলা')}<select id="c-district" value={f.district} onChange={set('district')}><option value="">{t('Choose', 'বাছুন')}</option>{DISTRICTS.map(d => <option key={d}>{d}</option>)}</select>{bad.district ? <span className="err">{says('district')}</span> : null}</label>
        {field('address', t('House, road and area', 'বাসা, রোড ও এলাকা'), { autoComplete: 'street-address', maxLength: 300 })}{field('note', t('Note for the rider (optional)', 'রাইডারের জন্য নোট (ঐচ্ছিক)'), { maxLength: 200 })}
        <p><b>{t('Payment: cash on delivery', 'পেমেন্ট: ক্যাশ অন ডেলিভারি')}</b></p></div>
      <div className="panel"><h2>{t('Your order', 'আপনার অর্ডার')}</h2><AnimatePresence mode="popLayout">{lines.map(l => <Item key={l.key} l={l} />)}</AnimatePresence>
        <div className="row nowrap"><input id="code" aria-label={t('Coupon code', 'কুপন কোড')} placeholder={t('Coupon code', 'কুপন কোড')} value={code} onChange={e => setCode(e.target.value)} /><button type="button" className="btn alt" onClick={() => setCoupon(code.trim())}>{t('Apply', 'দিন')}</button></div>
        <p className="soft" role="status">{q?.coupon === 'ok' ? t('Coupon applied.', 'কুপন যোগ হয়েছে।') : q?.coupon === 'invalid' ? t('That code isn’t valid.', 'কোডটি সঠিক নয়।') : q?.coupon === 'min' ? t(`This code needs ${tk(q.couponMin)} of items.`, `এই কোডের জন্য ${tk(q.couponMin)} পণ্য লাগবে।`) : t('Try HELLO50, SPICE10 or SHIPFREE.', 'HELLO50, SPICE10 বা SHIPFREE দিয়ে দেখুন।')}</p>
        <Sums q={q} />{bad.all && <p className="err" role="alert">{says(bad.all)}</p>}<motion.button className="btn" whileTap={{ scale: 0.97 }} disabled={busy || !q}>{busy ? t('Sending…', 'পাঠানো হচ্ছে…') : t('Place order', 'অর্ডার দিন')}</motion.button></div>
    </form></section>
}

export function Road({ step }) { // the rider moves along the road as the order moves forward
  const { t } = useShop(), at = Math.max(0, step) * 25
  return <div className="road"><div className="lane"><motion.i initial={{ width: 0 }} animate={{ width: at + '%' }} transition={{ duration: 1.2 }} />
    <motion.svg viewBox="0 0 70 50" initial={{ left: '0%' }} animate={{ left: at + '%', y: [0, -3, 0] }} transition={{ left: { duration: 1.2 }, y: { duration: 0.5, repeat: 3 } }} aria-hidden="true"><rect x="2" y="8" width="26" height="22" rx="4" fill="#f6cf3d" /><path d="M10 34h34l8-20h6" stroke="var(--ink)" strokeWidth="5" fill="none" strokeLinecap="round" /><circle cx="40" cy="8" r="6" fill="#b98a5c" /><path d="M39 15l-5 16h10" stroke="#d2447c" strokeWidth="6" fill="none" strokeLinecap="round" /><circle cx="14" cy="40" r="8" fill="var(--ink)" /><circle cx="56" cy="40" r="8" fill="var(--ink)" /></motion.svg></div>
    <ol>{STEPS.map((s, i) => <li key={i} className={i <= step ? 'done' : ''} aria-current={i === step ? 'step' : undefined}>{t(...s)}</li>)}</ol></div>
}

export function Track({ id: start }) {
  const { t, tk, num, mine } = useShop(), known = mine.find(m => m.id === start)
  const [id, setId] = useState(start || ''), [phone, setPhone] = useState(known?.phone || ''), [o, setO] = useState(null), [err, setErr] = useState('')
  const find = async (i, p) => { setErr(''); try { setO(await api.track(i, p)) } catch (e) { setO(null); setErr(e.message) } }
  useEffect(() => { if (!known) return; setId(known.id); setPhone(known.phone); find(known.id, known.phone); const h = setInterval(() => find(known.id, known.phone), 20000); return () => clearInterval(h) }, [start])
  return <section className="wrap"><h1>{known && o?.step === 0 ? t('Thank you, we have your order', 'ধন্যবাদ, অর্ডার পেয়েছি') : t('Track an order', 'অর্ডার খুঁজুন')}</h1>
    <form className="row find-order" onSubmit={e => { e.preventDefault(); find(id, phone) }}><label>{t('Order number', 'অর্ডার নম্বর')}<input id="t-id" value={id} onChange={e => setId(e.target.value)} placeholder="KL…" required /></label><label>{t('Mobile number', 'মোবাইল নম্বর')}<input id="t-phone" value={phone} onChange={e => setPhone(e.target.value)} inputMode="tel" required /></label><button className="btn">{t('Find', 'খুঁজুন')}</button></form>
    {err && <p className="err" role="alert">{err === 'notfound' ? t('No order matches that number and mobile.', 'এই নম্বর ও মোবাইলে কোনো অর্ডার নেই।') : t('Could not check right now. Try again.', 'এখন দেখা যাচ্ছে না। আবার চেষ্টা করুন।')}</p>}
    {o && <motion.div className="panel" initial={{ y: 30, opacity: 0 }} animate={{ y: 0, opacity: 1 }}><h2>{o.id}</h2>{o.step < 0 ? <p className="err">{t('This order was cancelled.', 'অর্ডারটি বাতিল হয়েছে।')}</p> : <Road step={o.step} />}{o.lines.map((l, i) => <div className="line" key={i}><span>{l.name} × {num(l.qty)}</span><span>{tk(l.qty * l.price)}</span></div>)}<div className="line total"><span>{t('Total to pay', 'মোট দেবেন')}</span><span>{tk(o.total)}</span></div></motion.div>}
    {mine.length > 0 && <><h3 className="gap">{t('Orders from this device', 'এই ডিভাইসের অর্ডার')}</h3><div className="row">{mine.map(m => <a className="chip" key={m.id} href={'#track-' + m.id}>{m.id}</a>)}</div></>}
  </section>
}
