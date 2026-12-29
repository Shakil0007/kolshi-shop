// The moving silk on the front page: a sheet of cloth drawn with WebGL, lit from the side.
// It ripples under the pointer and changes colour with the dye buttons. Without WebGL the woven drawing stays.
{
const box = document.getElementById('silk'), canvas = box?.querySelector('canvas'), dye = document.getElementById('dye')
const calm = matchMedia('(prefers-reduced-motion: reduce)').matches
const gl = canvas?.getContext('webgl', { antialias: true, alpha: false, powerPreference: 'low-power' })
const VS = `attribute vec2 p; uniform float t, asp; uniform vec3 m; varying vec2 uv; varying vec3 nor; varying float dep;
float h(vec2 q){ float a = q.x*asp;
  float z = .075*sin(a*3.1+q.y*1.7+t*.9) + .045*sin(a*6.3-q.y*3.2+t*1.35) + .022*sin(a*13.+q.y*5.-t*1.9);
  z *= .55+.45*q.x; float d = distance(vec2(a,q.y), vec2(m.x*asp,m.y)); return z + m.z*.09*sin(d*17.-t*7.)*exp(-d*3.4); }
void main(){ float e=.006; float z=h(p); nor = normalize(vec3(h(p-vec2(e/asp,0.))-h(p+vec2(e/asp,0.)), h(p-vec2(0.,e))-h(p+vec2(0.,e)), 2.*e));
  uv=p; dep=z; gl_Position=vec4((p.x*2.-1.)*1.09+z*.32, (p.y*2.-1.)*1.09+z*.55, 0., 1.); }`
const FS = `precision highp float; varying vec2 uv; varying vec3 nor; varying float dep; uniform vec3 col; uniform float asp; uniform sampler2D tex;
void main(){ vec3 n=normalize(nor), l=normalize(vec3(-.55,.5,.72)); float d=max(dot(n,l),0.);
  float s=pow(max(dot(reflect(-l,n),vec3(0.,0.,1.)),0.),16.);
  vec2 q=vec2(uv.x*asp,uv.y)*4.6; float gold=texture2D(tex,q).a;
  float edge=smoothstep(.075,.08,uv.y)*(1.-smoothstep(.17,.175,uv.y)); gold=max(gold*(1.-edge), edge*(.35+.65*texture2D(tex,q*2.3).a));
  float weave=.965+.035*sin(uv.x*asp*900.)*sin(uv.y*900.);
  vec3 base=mix(col, vec3(.98,.78,.36), gold*.88); vec3 c=base*(.30+.92*d)*weave + vec3(1.,.93,.86)*s*(.26+.5*gold); c*=.86+dep*2.1; gl_FragColor=vec4(c,1.); }`
if (gl) {
  const make = (type, src) => { const s = gl.createShader(type); gl.shaderSource(s, src); gl.compileShader(s); return s }
  const pr = gl.createProgram(); gl.attachShader(pr, make(gl.VERTEX_SHADER, VS)); gl.attachShader(pr, make(gl.FRAGMENT_SHADER, FS)); gl.linkProgram(pr)
  if (gl.getProgramParameter(pr, gl.LINK_STATUS)) {
    gl.useProgram(pr)
    // the cloth: a grid of points
    const X = 130, Y = 80, pts = [], idx = []
    for (let y = 0; y <= Y; y++) for (let x = 0; x <= X; x++) pts.push(x / X, y / Y)
    for (let y = 0; y < Y; y++) for (let x = 0; x < X; x++) { const a = y * (X + 1) + x; idx.push(a, a + 1, a + X + 1, a + 1, a + X + 2, a + X + 1) }
    gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer()); gl.bufferData(gl.ARRAY_BUFFER, new Float32Array(pts), gl.STATIC_DRAW)
    gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER, gl.createBuffer()); gl.bufferData(gl.ELEMENT_ARRAY_BUFFER, new Uint16Array(idx), gl.STATIC_DRAW)
    const P = gl.getAttribLocation(pr, 'p'); gl.enableVertexAttribArray(P); gl.vertexAttribPointer(P, 2, gl.FLOAT, false, 0, 0)
    // the woven motif, drawn once as stepped blocks like a real loom makes
    const c = document.createElement('canvas'); c.width = c.height = 256; const g = c.getContext('2d'); g.fillStyle = '#fff'
    const buti = (cx, cy, u) => { for (let r = -4; r <= 4; r++) { const w = 5 - Math.abs(r); for (let k = -w; k <= w; k++) if (!(Math.abs(r) + Math.abs(k) === 2) && !(r === 0 && Math.abs(k) === 5 && u < 5)) g.fillRect(cx + k * u - u / 2, cy + r * u - u / 2, u - .6, u - .6) } }
    buti(64, 64, 9); buti(192, 192, 9); buti(192, 64, 2.6); buti(64, 192, 2.6)
    gl.bindTexture(gl.TEXTURE_2D, gl.createTexture()); gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, c); gl.generateMipmap(gl.TEXTURE_2D); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR)
    const U = n => gl.getUniformLocation(pr, n), ut = U('t'), um = U('m'), uc = U('col'), ua = U('asp')
    const rgb = h => [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255)
    let now = rgb('#c4175c'), want = now, mx = .6, my = .5, force = 0, seen = true, last = 0, time = 4
    const size = () => { const d = Math.min(devicePixelRatio || 1, 1.5); canvas.width = box.clientWidth * d; canvas.height = box.clientHeight * d; gl.viewport(0, 0, canvas.width, canvas.height); gl.uniform1f(ua, canvas.width / Math.max(1, canvas.height)); if (calm) frame(0) }
    const frame = at => {
      const dt = Math.min(.05, (at - last) / 1000 || 0); last = at; time += dt; force *= Math.pow(.25, dt); now = now.map((v, i) => v + (want[i] - v) * (calm ? 1 : Math.min(1, dt * 3)))
      gl.uniform1f(ut, time); gl.uniform3f(um, mx, my, force); gl.uniform3fv(uc, now); gl.drawElements(gl.TRIANGLES, idx.length, gl.UNSIGNED_SHORT, 0)
      if (seen && !calm && !document.hidden) requestAnimationFrame(frame); else run = false
    }
    let run = true
    const start = () => { if (!run && !calm) { run = true; last = performance.now(); requestAnimationFrame(frame) } }
    new ResizeObserver(size).observe(box); size(); requestAnimationFrame(frame); box.classList.add('live'); dye.hidden = false
    new IntersectionObserver(e => { seen = e[0].isIntersecting; if (seen) start() }).observe(box); document.addEventListener('visibilitychange', start)
    box.parentElement.addEventListener('pointermove', e => { const b = box.getBoundingClientRect(); mx = (e.clientX - b.left) / b.width; my = 1 - (e.clientY - b.top) / b.height; force = Math.min(1, force + .06) })
    dye.addEventListener('change', e => { want = rgb(e.target.value); force = 1; if (calm) frame(0) })
    canvas.addEventListener('webglcontextlost', () => { box.classList.remove('live'); dye.hidden = true; seen = false })
  }
}
}
