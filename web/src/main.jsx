import { useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { AnimatePresence, MotionConfig, motion, useAnimationControls } from 'motion/react'
import { api } from './api.js'
import { Art } from './Art.jsx'
import Admin from './Admin.jsx'
import { Checkout, Home, Product, Saved, Shop, Track } from './pages.jsx'
import { CATS, ShopProvider, go, useShop } from './shop.jsx'
import { Drawer } from './ui.jsx'
import './style.css'

const hash = () => { try { return decodeURIComponent(location.hash.slice(1)) || 'home' } catch { return 'home' } }

function Search({ onSearch }) {
  const { t, tk, byId, name } = useShop(), [q, setQ] = useState(''), [hits, setHits] = useState(null), [sel, setSel] = useState(-1)
  useEffect(() => { // wait 180 ms after the last key before asking the server
    setSel(-1)
    if (!q.trim()) return setHits(null)
    let live = true
    const h = setTimeout(() => api.search(q).then(r => live && setHits(r.slice(0, 6).map(i => byId.get(i)).filter(Boolean))).catch(() => live && setHits(null)), 180)
    return () => { live = false; clearTimeout(h) }
  }, [q, byId])
  const done = () => { setQ(''); setHits(null) }
  const key = e => {
    if (e.key === 'Escape') setHits(null)
    if (hits?.length && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) { e.preventDefault(); setSel((sel + (e.key === 'ArrowDown' ? 1 : -1) + hits.length) % hits.length) }
    if (e.key === 'Enter' && q.trim()) { hits?.[sel] ? go('p-' + hits[sel].id) : onSearch(q.trim()); done() }
  }
  return <div className="find" onBlur={e => !e.currentTarget.contains(e.relatedTarget) && setHits(null)}><input id="q" type="search" role="combobox" aria-expanded={!!hits} aria-controls="sug" autoComplete="off" aria-label={t('Search', 'খুঁজুন')} placeholder={t('Search honey, ghee, masala', 'মধু, ঘি, মসলা খুঁজুন')} value={q} onChange={e => setQ(e.target.value)} onKeyDown={key} />
    <AnimatePresence>{hits && <motion.div id="sug" initial={{ y: -8, opacity: 0 }} animate={{ y: 0, opacity: 1 }} exit={{ opacity: 0 }}>{hits.map((p, i) => <a key={p.id} className={i === sel ? 'on' : ''} href={'#p-' + p.id} onClick={done}><Art p={p} /><span>{name(p)}<br /><span className="soft">{t('from', 'শুরু')} {tk(Math.min(...p.sizes.map(z => z.price)))}</span></span></a>)}{!hits.length && <p>{t('No match. Try a shorter word.', 'মেলেনি। ছোট শব্দে খুঁজুন।')}</p>}</motion.div>}</AnimatePresence></div>
}

function App() {
  const { t, num, lang, setLang, products, error, reload, basket, count, setOpen } = useShop()
  const [r, setR] = useState(hash), [query, setQuery] = useState(''), bump = useAnimationControls(), before = useRef(count), main = useRef(null)
  useEffect(() => { const f = () => { const h = hash(); setR(h); if (!h.startsWith('shop')) setQuery(''); scrollTo(0, 0); main.current?.focus({ preventScroll: true }) }; addEventListener('hashchange', f); return () => removeEventListener('hashchange', f) }, [])
  useEffect(() => { if (count > before.current) bump.start({ scale: [1, 1.35, 1], rotate: [0, -10, 8, 0], transition: { delay: 0.6, duration: 0.4 } }); before.current = count }, [count, bump])
  const cat = r.startsWith('shop-') && r.slice(5) in CATS ? r.slice(5) : ''
  const page = !products ? <section className="wrap center">{error ? <><h1>{t('The shop is not answering', 'দোকান সাড়া দিচ্ছে না')}</h1><p><button className="btn" onClick={reload}>{t('Try again', 'আবার চেষ্টা করুন')}</button></p></> : <motion.div className="pot" animate={{ rotate: [-8, 8, -8] }} transition={{ repeat: Infinity, duration: 1.2 }}><Logo /></motion.div>}</section>
    : r.startsWith('p-') ? <Product id={r.slice(2)} /> : r.startsWith('shop') ? <Shop cat={cat} query={query} clear={() => setQuery('')} /> : r.startsWith('track') ? <Track key={r} id={r.slice(6)} /> : r === 'saved' ? <Saved /> : r === 'checkout' ? <Checkout /> : r === 'admin' ? <Admin /> : <Home />
  const links = <><a href="#shop" onClick={() => setQuery('')}>{t('Shop', 'দোকান')}</a><a href="#saved">{t('Saved', 'সংরক্ষিত')}</a><a href="#track">{t('Track', 'ট্র্যাক')}</a></>
  return <>
    <header><div className="wrap"><a className="logo" href="#home"><Logo />{t('Kolshi', 'কলসি')}</a>{products && <Search onSearch={q => { setQuery(q); go('shop') }} />}
      <div className="tools"><button lang={lang === 'bn' ? 'en' : 'bn'} onClick={() => setLang(lang === 'bn' ? 'en' : 'bn')}>{lang === 'bn' ? 'English' : 'বাংলা'}</button><span className="big">{links}</span><motion.button ref={basket} animate={bump} onClick={() => setOpen(true)}>{t('Basket', 'ঝুড়ি')} <b>{num(count)}</b></motion.button></div></div></header>
    <main ref={main} tabIndex={-1}><AnimatePresence mode="wait"><motion.div key={(r.startsWith('shop') ? 'shop' : r) + !products} initial={{ opacity: 0, y: 16 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -10 }} transition={{ duration: 0.2 }}>{page}</motion.div></AnimatePresence></main>
    <footer><div className="wrap"><div><b className="logo"><Logo />{t('Kolshi', 'কলসি')}</b>{api.demo && <p>{t('Demo store with sample products and prices.', 'নমুনা পণ্য ও দামের ডেমো দোকান।')}</p>}</div><div>{links}</div><div><p>{t('Delivery: ৳60 in Dhaka, ৳120 elsewhere, free from ৳2,500.', 'ডেলিভারি: ঢাকায় ৳৬০, অন্য জেলায় ৳১২০, ৳২,৫০০ থেকে ফ্রি।')}</p><a href="#admin">{t('Shop admin', 'দোকান পরিচালনা')}</a></div></div></footer>
    <nav className="dock" aria-label={t('Quick links', 'দ্রুত লিংক')}><a href="#home">{t('Home', 'হোম')}</a>{links}</nav><Drawer />
  </>
}
const Logo = () => <svg width="34" height="38" viewBox="0 0 34 38" aria-hidden="true"><path d="M9 2h16l-3 7q11 5 11 15T17 37T1 24T12 9z" fill="#f6cf3d" /><path d="M4 21q13 7 26 0" stroke="#7a1644" strokeWidth="3" fill="none" /></svg>

createRoot(document.getElementById('root')).render(<MotionConfig reducedMotion="user"><ShopProvider><App /></ShopProvider></MotionConfig>)
