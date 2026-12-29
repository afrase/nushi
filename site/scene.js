// Orbit paths are in the horizon artwork's 1440 × 900 coordinates, measured
// out from the centre and up from the window. Only the sky is repainted.
(() => {
  const canvas = document.querySelector('.sky canvas');
  const ctx = canvas.getContext('2d');
  if (!ctx) return;

  // Quadratic arcs. Each goes from outside the page towards the horizon.
  // The bright bodies on opposite sides pass one another at different rates.
  const orbits = [
    { side: -1, start: 432, bend: [594, 161], end: [214, 61], size: 7, period: 46, phase: .35, tint: '#ffae57' },
    { side: -1, start: 157, bend: [566, 91], end: [256, 65], size: 3, period: -32, phase: .56, tint: '#e9efff' },
    { side: 1, start: 278, bend: [599, 131], end: [176, 62], size: 5, period: -43, phase: .56, tint: '#ffc47e' },
    { side: 1, start: 523, bend: [474, 214], end: [379, 57], size: 3, period: 34, phase: .33, tint: '#e9efff' },
  ];
  const stars = [
    [-426, 409, 3], [509, 333, 4], [-646, 140, 2], [-547, 195, 5], [586, 82, 3],
    [403, 149, 3], [-339, 125, 2], [667, 445, 2], [-621, 307, 2], [353, 394, 2],
  ];
  const reduce = matchMedia('(prefers-reduced-motion: reduce)');
  const pause = document.querySelector('.pause');
  const hero = document.querySelector('.intro');
  let width = 0, height = 0, visible = false, paused = false, frame = 0, last = 0, time = 0;
  let x = 0, y = 0, aimX = 0, aimY = 0;

  // The corona is softer and wider than the disc. A few stars diffract.
  function glow(r, tint, rays = false) {
    // Keep lights round when the sky is shorter or narrower than the artwork.
    const scale = Math.max(.66, Math.min(width / 1440, 1.15));
    ctx.scale(scale * 1440 / width, scale * 900 / height);
    const halo = ctx.createRadialGradient(0, 0, 0, 0, 0, r * 6);
    halo.addColorStop(0, '#fff');
    halo.addColorStop(.1, tint);
    halo.addColorStop(.18, tint + '66');
    halo.addColorStop(.4, tint + '24');
    halo.addColorStop(1, tint + '00');
    ctx.fillStyle = halo;
    ctx.fillRect(-r * 6, -r * 6, r * 12, r * 12);
    if (!rays) return;
    ctx.fillStyle = '#fff';
    ctx.beginPath();
    for (let i = 0; i < 4; i++) {
      ctx.lineTo(r * 2, 0);
      ctx.lineTo(.5, .5);
      ctx.rotate(Math.PI / 2);
    }
    ctx.fill();
  }

  function orbit({ side, start, bend, end, size, period, phase, tint }) {
    const [cx, cy] = bend, [ex, ey] = end;
    ctx.save();
    ctx.scale(side, -1);
    const line = ctx.createLinearGradient(ex, ey, 720, start);
    line.addColorStop(0, tint + '00');
    line.addColorStop(.53, tint + '50');
    line.addColorStop(1, tint + '1a');
    ctx.strokeStyle = line;
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.moveTo(790, start);
    ctx.quadraticCurveTo(cx, cy, ex, ey);
    ctx.stroke();

    // Two bodies on each orbit so one is usually in view. Ease them out
    // before they meet the text. Short wakes follow the actual curve.
    for (let i = 0; i < 2; i++) {
      const t = (phase + time / period + i / 2) % 1;
      const p = t < 0 ? t + 1 : t;
      const position = (a, b, c, q) => a * (1 - q) ** 2 + 2 * b * q * (1 - q) + c * q * q;
      const px = position(790, cx, ex, p), py = position(start, cy, ey, p);
      if (px > 780 || px < 280) continue;
      ctx.save();
      ctx.globalAlpha = Math.min(1, (1 - p) * 6);
      const r = i ? size * .48 : size;
      const tail = p - Math.sign(period) * .16;
      const tx = position(790, cx, ex, tail), ty = position(start, cy, ey, tail);
      const trail = ctx.createLinearGradient(tx, ty, px, py);
      trail.addColorStop(0, tint + '00');
      trail.addColorStop(1, tint + 'cc');
      ctx.strokeStyle = trail;
      ctx.beginPath();
      ctx.moveTo(tx, ty);
      const mid = (tail + p) / 2;
      ctx.quadraticCurveTo(2 * position(790, cx, ex, mid) - (tx + px) / 2,
        2 * position(start, cy, ey, mid) - (ty + py) / 2, px, py);
      ctx.stroke();
      ctx.translate(px, py);
      glow(r, tint);
      ctx.restore();
    }
    ctx.restore();
  }

  function draw() {
    if (!width || !height) return;
    ctx.clearRect(0, 0, width, height);
    ctx.save();
    ctx.translate(width / 2, height * 580 / 900);
    ctx.scale(width / 1440, height / 900);
    ctx.translate(x, y);
    for (const [sx, sy, radius] of stars) {
      ctx.save();
      ctx.translate(sx + x, -sy + y);
      ctx.globalAlpha = .53 + .33 * Math.sin(time * 1.4 + sx);
      glow(radius, '#ffe1ba', true);
      ctx.restore();
    }
    for (const path of orbits) orbit(path);
    ctx.restore();
  }

  function tick(now) {
    // At orbital speed the largest light travels less than a pixel per frame at 30 Hz.
    frame = requestAnimationFrame(tick);
    if (last && now - last < 30) return;
    const dt = Math.min(.05, last ? (now - last) / 1000 : 0);
    last = now;
    time += dt;
    const k = 1 - Math.exp(-dt * 5);
    x += (aimX - x) * k;
    y += (aimY - y) * k;
    draw();
  }

  function sync() {
    cancelAnimationFrame(frame);
    last = 0;
    pause.hidden = reduce.matches;
    if (reduce.matches) { x = y = 0; draw(); }
    else if (!paused && visible && !document.hidden) frame = requestAnimationFrame(tick);
  }
  pause.addEventListener('click', () => {
    paused = !paused;
    pause.setAttribute('aria-label', paused ? 'Play animation' : 'Pause animation');
    pause.classList.toggle('paused', paused);
    sync();
  });
  hero.addEventListener('pointermove', (event) => {
    if (event.pointerType !== 'mouse') return;
    aimX = (event.clientX / innerWidth - .5) * 24;
    aimY = (event.clientY / innerHeight - .5) * 22;
  });
  hero.addEventListener('pointerleave', () => { aimX = aimY = 0; });
  new ResizeObserver(([entry]) => {
    ({ width, height } = entry.contentRect);
    const ratio = Math.min(devicePixelRatio, 2, 2560 / width);
    canvas.width = width * ratio;
    canvas.height = height * ratio;
    ctx.setTransform(ratio, 0, 0, ratio, 0, 0);
    draw();
  }).observe(canvas);
  new IntersectionObserver(([entry]) => { visible = entry.isIntersecting; sync(); }).observe(hero);
  document.addEventListener('visibilitychange', sync);
  reduce.addEventListener('change', sync);
})();
