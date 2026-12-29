// Product drawing with a lid that pops open on hover. If a product has a photo (image), the photo is shown.
import { motion } from 'motion/react'

const lid = { rest: { y: 0, rotate: 0 }, hover: { y: -16, rotate: -9 } }
const spring = { type: 'spring', stiffness: 380, damping: 14 }
const BITS = [[42, -14], [52, -26], [60, -10], [69, -28], [79, -15]]
const SHAPES = {
  jar: (a, b) => [<><rect x="24" y="42" width="72" height="88" rx="16" fill={a} /><rect x="32" y="52" width="7" height="64" rx="3" fill="#fff" opacity=".35" /></>, <rect x="28" y="24" width="64" height="21" rx="6" fill={b} />],
  bottle: (a, b) => [<path d="M48 36h24v12c0 8 18 10 18 26v48a8 8 0 0 1-8 8H38a8 8 0 0 1-8-8V74c0-16 18-18 18-26z" fill={a} />, <rect x="46" y="20" width="28" height="18" rx="4" fill={b} />],
  bag: (a, b) => [<path d="M26 34h68l6 90q0 6-6 6H26q-6 0-6-6z" fill={a} />, <path d="M24 22h72v16H24z" fill={b} />],
  box: (a, b) => [<path d="M14 52h92v78H14z" fill={a} />, <path d="M14 53l12-22h68l12 22z" fill={b} />],
  tin: (a, b) => [<path d="M22 38v82c0 14 76 14 76 0V38z" fill={a} />, <><ellipse cx="60" cy="37" rx="39" ry="12" fill={b} /><ellipse cx="60" cy="35" rx="28" ry="7" fill="#fff" opacity=".25" /></>],
  sack: (a, b) => [<path d="M30 42q-20 46-8 84q38 10 76 0q12-38-8-84z" fill={a} />, <><path d="M34 20l10 22h32l10-22q-26 10-52 0z" fill={a} /><rect x="38" y="38" width="44" height="8" rx="4" fill={b} /></>],
}
export function Art({ p }) {
  if (p.image) return <img className="art" src={p.image} alt="" loading="lazy" />
  const [kind, a, b] = p.art, [body, top] = SHAPES[kind](a, b)
  return (
    <svg className="art" viewBox="0 0 120 140" aria-hidden="true">
      {BITS.map(([x, y], i) => <motion.circle key={i} cx={x} cy={50} r={4 + (i % 2) * 2} fill={a} stroke="#fff" strokeWidth="1" variants={{ rest: { y: 0, opacity: 0 }, hover: { y: y - 14, opacity: 1 } }} transition={{ ...spring, delay: i * 0.03 }} />)}
      {body}
      <rect x="37" y="76" width="46" height="36" rx="5" fill="#fff" /><path d="M60 81c9 7 9 19 0 26c-9-7-9-19 0-26" fill={a} />
      <motion.g variants={lid} transition={spring} style={{ transformBox: 'fill-box', originX: 0, originY: 1 }}>{top}</motion.g>
    </svg>
  )
}
