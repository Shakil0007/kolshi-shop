// Shared state: language, products, basket, saved items and the fly-to-basket effect.
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react'
import { AnimatePresence, motion, useReducedMotion } from 'motion/react'
import { api } from './api.js'
import { Art } from './Art.jsx'

export const CATS = { honey: ['Honey', 'মধু'], gur: ['Gur', 'গুড়'], oil: ['Oil and ghee', 'তেল ও ঘি'], dates: ['Dates', 'খেজুর'], spice: ['Spices', 'মসলা'], nuts: ['Nuts and seeds', 'বাদাম ও বীজ'], staple: ['Rice, dal, atta', 'চাল, ডাল, আটা'], drink: ['Tea and greens', 'চা ও পাতা'], pickle: ['Pickles', 'আচার'] }
export const FLAGS = { popular: ['Popular', 'জনপ্রিয়'], new: ['New', 'নতুন'], season: ['Pre-order', 'প্রি-অর্ডার'] }
export const STEPS = [['Order placed', 'অর্ডার হয়েছে'], ['Confirmed', 'নিশ্চিত হয়েছে'], ['Packed', 'প্যাক হয়েছে'], ['With the rider', 'রাইডারের কাছে'], ['Delivered', 'পৌঁছে গেছে']]
export const DISTRICTS = "Bagerhat,Bandarban,Barguna,Barishal,Bhola,Bogura,Brahmanbaria,Chandpur,Chapainawabganj,Chattogram,Chuadanga,Cox's Bazar,Cumilla,Dhaka,Dinajpur,Faridpur,Feni,Gaibandha,Gazipur,Gopalganj,Habiganj,Jamalpur,Jashore,Jhalokathi,Jhenaidah,Joypurhat,Khagrachhari,Khulna,Kishoreganj,Kurigram,Kushtia,Lakshmipur,Lalmonirhat,Madaripur,Magura,Manikganj,Meherpur,Moulvibazar,Munshiganj,Mymensingh,Naogaon,Narail,Narayanganj,Narsingdi,Natore,Netrokona,Nilphamari,Noakhali,Pabna,Panchagarh,Patuakhali,Pirojpur,Rajbari,Rajshahi,Rangamati,Rangpur,Satkhira,Shariatpur,Sherpur,Sirajganj,Sunamganj,Sylhet,Tangail,Thakurgaon".split(',')

const read = (k, d) => { try { return JSON.parse(localStorage.getItem('kolshi2.' + k)) ?? d } catch { return d } }
export function useSaved(key, initial) {
  const [v, set] = useState(() => read(key, initial))
  useEffect(() => { try { localStorage.setItem('kolshi2.' + key, JSON.stringify(v)) } catch { /* private mode */ } }, [key, v])
  return [v, set]
}
const Ctx = createContext()
export const useShop = () => useContext(Ctx)
export const go = h => { location.hash = h }

export function ShopProvider({ children }) {
  const [lang, setLang] = useSaved('lang', 'en')
  const [products, setProducts] = useState(null)
  const [error, setError] = useState(false)
  const [cart, setCart] = useSaved('cart', {})
  const [saved, setSaved] = useSaved('saved', [])
  const [mine, setMine] = useSaved('mine', [])
  const [open, setOpen] = useState(false)
  const [flying, setFlying] = useState([])
  const [note, setNote] = useState(null)
  const basket = useRef(null)
  const still = useReducedMotion()

  const reload = useCallback(() => api.products().then(p => { setProducts(p); setError(false) }).catch(() => setError(true)), [])
  useEffect(() => { reload() }, [reload])
  useEffect(() => { document.documentElement.lang = lang }, [lang])
  useEffect(() => { if (note) { const h = setTimeout(() => setNote(null), 4500); return () => clearTimeout(h) } }, [note])

  const value = useMemo(() => {
    const t = (en, bn) => (lang === 'bn' ? bn : en), num = n => n.toLocaleString(lang === 'bn' ? 'bn-BD' : 'en-IN')
    const byId = new Map((products || []).map(p => [p.id, p]))
    const lines = Object.entries(cart).map(([key, qty]) => { const [id, i] = key.split('|'), p = byId.get(id), z = p?.sizes[i]; return z && { key, p, z, i: +i, qty } }).filter(Boolean)
    const change = (key, d) => {
      const [id, i] = key.split('|'), stock = byId.get(id)?.sizes[i]?.stock ?? 0, before = cart
      const q = Math.min(20, stock, (cart[key] || 0) + d), next = { ...cart }
      if (q > 0) next[key] = q; else delete next[key]
      setCart(next)
      if (d < 0 && q <= 0) setNote({ text: t('Removed', 'সরানো হয়েছে'), undo: () => setCart(before) })
      return q > (cart[key] || 0)
    }
    return {
      t, num, tk: n => '৳' + num(n), lang, setLang, products, error, reload, byId, lines, change, saved, mine, setMine, open, setOpen, basket, note, setNote,
      count: lines.reduce((s, l) => s + l.qty, 0), items: lines.map(l => ({ id: l.p.id, size: l.i, qty: l.qty })),
      name: p => (lang === 'bn' ? p.bn : p.en), clear: () => setCart({}),
      toggle: id => setSaved(s => (s.includes(id) ? s.filter(x => x !== id) : [...s, id])),
      add(key, el) {
        if (!change(key, 1)) return setNote({ text: t('That is all we have in stock', 'এর বেশি স্টকে নেই') })
        const a = el?.getBoundingClientRect(), b = basket.current?.getBoundingClientRect()
        if (a && b && !still) setFlying(f => [...f, { k: Math.random(), p: byId.get(key.split('|')[0]), a, b }])
      },
    }
  }, [lang, products, error, cart, saved, mine, open, note, still, reload, setCart, setLang, setMine, setSaved])

  return (
    <Ctx.Provider value={value}>
      {children}
      {flying.map(({ k, p, a, b }) => (
        <motion.div key={k} className="fly" aria-hidden="true"
          initial={{ x: a.left + a.width / 2 - 40, y: a.top + a.height / 2 - 46, scale: 1.2, rotate: 0 }}
          animate={{ x: b.left + b.width / 2 - 40, y: [null, Math.min(a.top, b.top) - 30, b.top - 20], scale: [null, 1, 0.2], rotate: 380 }}
          transition={{ duration: 0.75, ease: 'easeInOut' }} onAnimationComplete={() => setFlying(f => f.filter(x => x.k !== k))}>
          <Art p={p} />
        </motion.div>
      ))}
      <AnimatePresence>
        {note && (
          <motion.div className="toast" role="status" initial={{ y: 60, opacity: 0 }} animate={{ y: 0, opacity: 1 }} exit={{ y: 60, opacity: 0 }}>
            {note.text}{note.undo && <button onClick={() => { note.undo(); setNote(null) }}>{value.t('Undo', 'ফেরান')}</button>}
          </motion.div>
        )}
      </AnimatePresence>
    </Ctx.Provider>
  )
}
