// Small building blocks used on every page.
import { useEffect, useRef, useState } from 'react'
import { AnimatePresence, motion, useSpring, useTransform } from 'motion/react'
import { api } from './api.js'
import { Art } from './Art.jsx'
import { FLAGS, go, useShop } from './shop.jsx'

export const Reveal = ({ children, delay = 0, ...p }) => <motion.div initial={{ y: 36, opacity: 0 }} whileInView={{ y: 0, opacity: 1 }} viewport={{ once: true, margin: '-40px' }} transition={{ type: 'spring', stiffness: 120, damping: 18, delay }} {...p}>{children}</motion.div>

export function Money({ n }) { // the number rolls to its new value
  const { lang } = useShop(), s = useSpring(n, { stiffness: 160, damping: 24 })
  useEffect(() => { s.set(n) }, [n, s])
  return <motion.span>{useTransform(s, v => '৳' + Math.round(v).toLocaleString(lang === 'bn' ? 'bn-BD' : 'en-IN'))}</motion.span>
}

export function Stepper({ k, from, big }) {
  const { lines, change, add, t, num, byId } = useShop(), qty = lines.find(l => l.key === k)?.qty || 0
  const [id, i] = k.split('|')
  if (!byId.get(id).sizes[i].stock && !qty) return <span className="soft">{t('Sold out', 'শেষ')}</span>
  return qty ? (
    <motion.div className="step" initial={{ scale: 0.8 }} animate={{ scale: 1 }}>
      <button aria-label={t('One less', 'একটি কম')} onClick={() => change(k, -1)}>−</button>
      <motion.span key={qty} initial={{ y: -10, opacity: 0 }} animate={{ y: 0, opacity: 1 }}>{num(qty)}</motion.span>
      <button aria-label={t('One more', 'আরও একটি')} onClick={() => add(k, from?.current)}>+</button>
    </motion.div>
  ) : <motion.button className="btn" whileTap={{ scale: 0.9 }} onClick={() => add(k, from?.current)}>{big ? t('Add to basket', 'ঝুড়িতে রাখুন') : t('Add', 'যোগ করুন')}</motion.button>
}

export const Sizes = ({ p, i, set }) => <div className="sizes">{p.sizes.map((z, j) => <button key={j} aria-pressed={i === j} onClick={() => set(j)}>{z.label}</button>)}</div>
export const Price = ({ z }) => { const { tk } = useShop(); return <span className="price">{tk(z.price)}{z.was > 0 && <s>{tk(z.was)}</s>}</span> }
export const Heart = ({ id }) => {
  const { saved, toggle, t } = useShop(), on = saved.includes(id)
  return <motion.button className="heart" aria-pressed={on} aria-label={t('Save', 'সংরক্ষণ')} whileTap={{ scale: 0.6 }} animate={{ scale: on ? [1, 1.5, 1] : 1 }} onClick={() => toggle(id)}>{on ? '♥' : '♡'}</motion.button>
}

export function Card({ p }) {
  const { t, name } = useShop(), [i, set] = useState(0), art = useRef(null)
  const flag = p.sizes.some(z => z.was) ? ['On offer', 'ছাড়'] : FLAGS[p.flags[0]]
  return (
    <motion.article className="card" layout initial="rest" animate="rest" whileHover="hover" exit={{ scale: 0.7, opacity: 0 }}>
      <a href={'#p-' + p.id}><span ref={art} className="frame"><Art p={p} /></span><h3>{name(p)}</h3></a>
      {flag && <span className="tag">{t(...flag)}</span>}<Heart id={p.id} />
      <div className="stack tight"><Sizes p={p} i={i} set={set} /><div className="row between"><Price z={p.sizes[i]} /><Stepper k={`${p.id}|${i}`} from={art} /></div></div>
    </motion.article>
  )
}
export const Grid = ({ list }) => <motion.div className="grid" layout><AnimatePresence mode="popLayout">{list.map(p => <Card key={p.id} p={p} />)}</AnimatePresence></motion.div>

// The server is the only place that works out the total.
export function useQuote(district = '', coupon = '') {
  const { items, products } = useShop(), [q, set] = useState(null), body = JSON.stringify({ items, district, coupon })
  useEffect(() => {
    if (!JSON.parse(body).items.length) return set(null)
    let live = true
    const h = setTimeout(() => api.quote(JSON.parse(body)).then(x => live && set(x)).catch(() => live && set(null)), 150)
    return () => { live = false; clearTimeout(h) }
  }, [body, products])
  return q
}
export function Sums({ q }) {
  const { t, tk } = useShop()
  if (!q) return <p className="soft">{t('Working out the total…', 'মোট হিসাব হচ্ছে…')}</p>
  return <div>
    <div className="line"><span>{t('Items', 'পণ্য')}</span><Money n={q.sub} /></div>
    <AnimatePresence>
      {q.mix > 0 && <motion.div key="m" className="line good" initial={{ height: 0, opacity: 0 }} animate={{ height: 'auto', opacity: 1 }} exit={{ height: 0, opacity: 0 }}><span>{t('Mixed basket, 5% off', 'মিশ্র ঝুড়ি, ৫% ছাড়')}</span><span>−{tk(q.mix)}</span></motion.div>}
      {q.off > 0 && <motion.div key="o" className="line good" initial={{ height: 0, opacity: 0 }} animate={{ height: 'auto', opacity: 1 }} exit={{ height: 0, opacity: 0 }}><span>{t('Coupon', 'কুপন')}</span><span>−{tk(q.off)}</span></motion.div>}
    </AnimatePresence>
    <div className="line"><span>{t('Delivery', 'ডেলিভারি')}</span><span>{q.ship === null ? t('Choose a district', 'জেলা বাছুন') : q.ship ? tk(q.ship) : t('Free', 'ফ্রি')}</span></div>
    <div className="line total"><span>{t('Total', 'মোট')}</span><Money n={q.total} /></div>
  </div>
}
export function Item({ l }) {
  const { name, tk } = useShop()
  return <motion.div className="it" layout initial={{ x: 60, opacity: 0 }} animate={{ x: 0, opacity: 1 }} exit={{ x: 60, opacity: 0 }}><Art p={l.p} /><div><b>{name(l.p)}</b><div className="soft">{l.z.label} · {tk(l.z.price * l.qty)}</div></div><Stepper k={l.key} /></motion.div>
}

export function Drawer() {
  const { open, setOpen, lines, t, tk } = useShop(), q = useQuote(), left = 2500 - (q?.sub || 0), box = useRef(null)
  useEffect(() => {
    if (!open) return
    const before = document.activeElement
    box.current?.focus()
    const key = e => {
      if (e.key === 'Escape') setOpen(false)
      if (e.key === 'Tab') { const f = [...box.current.querySelectorAll('button')]; if (e.shiftKey ? document.activeElement === f[0] || document.activeElement === box.current : document.activeElement === f.at(-1)) { e.preventDefault(); (e.shiftKey ? f.at(-1) : f[0]).focus() } }
    }
    addEventListener('keydown', key)
    return () => { removeEventListener('keydown', key); before?.focus?.() }
  }, [open, setOpen])
  return <AnimatePresence>{open && <>
    <motion.div className="veil" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} onClick={() => setOpen(false)} />
    <motion.div className="drawer" role="dialog" aria-modal="true" aria-label={t('Basket', 'ঝুড়ি')} tabIndex={-1} ref={box} initial={{ x: '100%' }} animate={{ x: 0 }} exit={{ x: '100%' }} transition={{ type: 'spring', stiffness: 260, damping: 30 }}>
      <div className="row between"><h2>{t('Basket', 'ঝুড়ি')}</h2><button className="plain" onClick={() => setOpen(false)}>{t('Close', 'বন্ধ')}</button></div>
      <div className="items"><AnimatePresence mode="popLayout">{lines.map(l => <Item key={l.key} l={l} />)}</AnimatePresence>{!lines.length && <p>{t('Nothing here yet.', 'এখনও কিছু নেই।')}</p>}</div>
      {lines.length > 0 && <div className="stack tight">
        {q && <><p>{left > 0 ? t(`${tk(left)} more for free delivery`, `আর ${tk(left)} হলে ডেলিভারি ফ্রি`) : t('Delivery is free', 'ডেলিভারি ফ্রি')}</p><div className="bar"><motion.i animate={{ width: Math.min(100, q.sub / 25) + '%' }} /></div></>}
        <Sums q={q} /><button className="btn" onClick={() => { setOpen(false); go('checkout') }}>{t('Go to checkout', 'চেকআউটে যান')}</button>
      </div>}
    </motion.div></>}
  </AnimatePresence>
}
