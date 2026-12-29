// Nushi's two orbits, seen nearly edge-on at sunrise. The planets are real
// buttons; the canvas draws the light and dust on the same projected paths.
(() => {
  const sky = document.querySelector('.orrery');
  const canvas = document.querySelector('.stars');
  const ctx = canvas.getContext('2d');
  if (!ctx) return;
  const hero = sky.closest('.intro');
  const sun = sky.querySelector('.sun');
  const pause = hero.querySelector('.pause');
  const reduce = matchMedia('(prefers-reduced-motion: reduce)');
  const tau = Math.PI * 2;
  const clamp = (x, low, high) => Math.min(high, Math.max(low, x));
  const inner = { radius: .59, depth: .19, rate: 1.52, offset: .86 };
  const outer = { radius: 1, depth: .28, rate: 1, offset: Math.PI - .23 };
  let w = 0, h = 0, above = 0, radius = 0, scale = 1;
  let angle = 0, velocity = 0, clock = 0, tilt = 0, pitch = 0;
  let visible = false, paused = false, frame = 0, last = 0;
  let drag, hovered, focused, pinned, wave;
  const pointer = { x: 0, y: 0, inside: false };
  const still = () => paused || reduce.matches;

  // Each column of planets.webp is lit from the left. The last is the sun.
  const colors = ['#ffc683', '#a6cfff', '#ffe5c4', '#ff9162'];
  const agents = [...document.querySelectorAll('.system a')];
  const planets = agents.map((link, i) => {
    const orbit = i < 4 ? inner : outer;
    const tint = [3, 1, 2, 0, 0, 2, 1, 1, 3, 2][i] ?? 0;
    const size = [19, 23, 14, 16, 34, 12, 18, 31, 17, 24][i] ?? 16;
    const button = document.createElement('button');
    const disc = document.createElement('i');
    const name = document.createElement('span');
    button.type = 'button';
    button.className = i === 4 ? 'planet ringed' : 'planet';
    button.style.setProperty('--sprite', `${tint * 25}%`);
    button.style.setProperty('--tint', colors[tint]);
    button.setAttribute('aria-pressed', 'false');
    button.tabIndex = i === 0 ? 0 : -1;
    name.textContent = link.textContent;
    button.append(disc, name);
    sky.append(button);
    return {
      button, disc, orbit, color: colors[tint], size,
      start: orbit.offset + tau * (i < 4 ? i / 4 : (i - 4) / (agents.length - 4)),
    };
  });

  // Perspective brings the near half forward and fattens its arc. The softer
  // lean follows the pointer without pulling a button away from the cursor.
  function point(orbit, a) {
    const u = orbit.radius * Math.cos(a), v = Math.sin(a);
    const k = 1 / (1 - .13 * orbit.radius * v);
    return {
      x: radius * u * k,
      y: h * (orbit.depth * (1 + pitch) * v + (tilt - .135) * u) * k,
      depth: v,
    };
  }

  function track(orbit) {
    const stroke = ctx.createLinearGradient(0, -.36 * h, 0, .36 * h);
    stroke.addColorStop(0, '#ffcf9f31');
    stroke.addColorStop(.52, '#ffb05480');
    stroke.addColorStop(1, '#ffdabba1');
    ctx.strokeStyle = stroke;
    ctx.beginPath();
    for (let n = 0; n <= 160; n++) {
      const p = point(orbit, n * tau / 160);
      ctx.lineTo(p.x, p.y);
    }
    ctx.stroke();
  }

  // A seeded dust cloud per planet. Grains trail along the orbit, separate
  // around a finger, then settle back into the wake after it passes.
  let seed = 82;
  function random() {
    seed = (Math.imul(1664525, seed) + 1013904223) >>> 0;
    return seed / 4294967296;
  }
  for (const p of planets) {
    p.dust = Array.from({ length: 136 }, () => ({
      age: random(), speed: .035 + .06 * random(), size: .4 + random() ** 5 * 1.7,
      spread: (random() - .5) * random(), phase: random() * tau, dx: 0, dy: 0,
    }));
  }
  // A second, more distant layer drifts above the horizon. Leave the
  // middle dark so the light never competes with the headline.
  const stars = Array.from({ length: 360 }, () => ({
    u: random() - .5, v: random(), size: .5 + random() ** 6 * 2,
    phase: random() * tau, dx: 0, dy: 0,
  }));
  function sparkle(grain, x, y, opacity, follow) {
    let dx = 0, dy = 0;
    if (pointer.inside && !still()) {
      const vx = x - pointer.x, vy = y - pointer.y;
      const push = Math.max(0, 1 - Math.hypot(vx, vy) / 88) ** 2;
      dx = (vx - vy * .65) * push * 2;
      dy = (vy + vx * .65) * push * 2;
    }
    if (wave) {
      const vx = x - wave.x, vy = y - wave.y, r = Math.hypot(vx, vy);
      const impulse = Math.max(0, 1 - Math.abs(r - wave.age * radius * 1.8) / 54);
      const force = impulse * 38 * (1 - wave.age) / (r + 1);
      dx += vx * force;
      dy += vy * force;
    }
    grain.dx += (dx - grain.dx) * follow;
    grain.dy += (dy - grain.dy) * follow;
    const size = grain.size * scale;
    ctx.globalAlpha = opacity * (.67 + .28 * Math.sin(grain.phase + 2 * clock));
    ctx.fillRect(x + grain.dx, y + grain.dy, size, size);
  }
  function trail(p, a, dt, follow) {
    ctx.fillStyle = p.color;
    for (const grain of p.dust) {
      grain.age = (grain.age + dt * grain.speed) % 1;
      const t = grain.age;
      const q = point(p.orbit, a - t * t * 1.3);
      const scatter = (8 + t * 72) * scale * grain.spread;
      sparkle(grain, q.x + scatter * Math.cos(grain.phase), q.y + scatter, 1 - t * t, follow);
    }
  }

  function draw(dt) {
    if (!w || !h) return;
    ctx.clearRect(-w / 2, -above, w, above + h / 2);
    track(outer);
    track(inner);
    ctx.globalCompositeOperation = 'lighter';
    if (wave) {
      const r = wave.age * radius * 1.8;
      const flash = ctx.createRadialGradient(wave.x, wave.y, Math.max(0, r - 38), wave.x, wave.y, r + 12);
      flash.addColorStop(0, '#ffcc6600');
      flash.addColorStop(.78, '#ffda9440');
      flash.addColorStop(1, '#ffcc6600');
      ctx.fillStyle = flash;
      ctx.globalAlpha = (1 - wave.age) ** 2;
      ctx.fillRect(-w / 2, -above, w, above + h / 2);
    }
    const follow = still() ? 1 : 1 - Math.exp(-dt * 12);
    ctx.fillStyle = '#ffe6c8';
    for (const star of stars) {
      const x = star.u * w + tilt * 230 * star.size;
      const y = -star.v * above + Math.sin(clock * .32 + star.phase) * 7;
      sparkle(star, x, y, Math.min(1, 4 * star.u ** 2), follow);
    }
    for (const p of planets) {
      const a = p.start + angle * p.orbit.rate;
      const { x, y, depth } = point(p.orbit, a);
      p.x = x; p.y = y; p.depth = depth;
      trail(p, a, dt, follow);
      const size = p.size * scale * (1 + .21 * depth);
      const style = p.button.style;
      style.transform = `translate3d(${x}px, ${y}px, 0) translate(-50%, -50%)`;
      style.setProperty('--size', `${size}px`);
      style.setProperty('--shift', `${clamp(x, 54 - w / 2, w / 2 - 54) - x}px`);
      p.button.classList.toggle('high', h / 2 + y < 51);
      p.disc.style.transform = `rotate(${Math.atan2(y, x)}rad)`;
    }
    ctx.globalAlpha = 1;
    ctx.globalCompositeOperation = 'source-over';
  }

  function tick(now) {
    frame = requestAnimationFrame(tick);
    if (!drag && !wave && now - last < 30) return;
    const dt = Math.min(.05, last ? (now - last) / 1000 : 0);
    last = now;
    clock += dt;
    if (wave) {
      wave.age += dt;
      if (wave.age >= 1) wave = null;
    }
    if (!drag && !pinned && !hovered && !focused) {
      angle += (.057 + velocity) * dt;
      velocity *= Math.exp(-3.3 * dt);
    }
    const follow = 1 - Math.exp(-6 * dt);
    if (!hovered && !pinned && !focused && w && h) {
      const lean = clamp(pointer.x / w, -.5, .5);
      const lift = clamp(pointer.y / above, -1, .3);
      tilt += ((pointer.inside ? .06 * lean : 0) - tilt) * follow;
      pitch += ((pointer.inside ? .05 * lift : 0) - pitch) * follow;
    }
    draw(dt);
  }
  function sync() {
    cancelAnimationFrame(frame);
    last = 0;
    pause.hidden = reduce.matches;
    if (still()) {
      velocity = 0;
      wave = null;
    } else if (visible && !document.hidden) frame = requestAnimationFrame(tick);
    draw(0);
  }
  function light() {
    const active = focused || hovered || pinned;
    for (const p of planets) {
      p.button.classList.toggle('lit', p === active);
      p.button.setAttribute('aria-pressed', p === pinned);
    }
  }
  function select(p) {
    pinned = p === pinned ? null : p;
    velocity = 0;
    light();
  }
  function reset() {
    select(null);
    angle = tilt = pitch = 0;
    if (!still()) wave = { x: 0, y: 0, age: 0 };
    draw(0);
  }
  pause.addEventListener('click', () => {
    paused = !paused;
    pause.setAttribute('aria-label', paused ? 'Play animation' : 'Pause animation');
    pause.classList.toggle('paused', paused);
    sync();
  });

  // One tab stop for all the planets. Arrow keys move the light and focus
  // together; Enter and Space work through the native buttons.
  planets.forEach((p, i) => {
    p.button.addEventListener('focus', () => {
      for (const other of planets) other.button.tabIndex = other === p ? 0 : -1;
      if (p.button.matches(':focus-visible')) { focused = p; light(); }
    });
    p.button.addEventListener('blur', () => { focused = null; light(); });
    p.button.addEventListener('keydown', e => {
      const dir = ['ArrowRight', 'ArrowDown'].includes(e.key) ? 1 : ['ArrowLeft', 'ArrowUp'].includes(e.key) ? -1 : 0;
      if (!dir) return;
      e.preventDefault();
      const next = planets[(i + dir + planets.length) % planets.length];
      next.button.focus({ preventScroll: true });
    });
  });
  sky.addEventListener('keydown', e => {
    if (e.key === 'Escape') select(null);
    if (e.key === 'Home') { e.preventDefault(); reset(); }
  });

  function locate(e) {
    const bounds = sky.getBoundingClientRect();
    pointer.x = e.clientX - bounds.left - w / 2;
    pointer.y = e.clientY - bounds.top - h / 2;
    pointer.inside = true;
  }
  const planetAt = target => planets.find(p => p.button.contains(target));
  sky.addEventListener('pointerdown', e => {
    if (!e.isPrimary || e.button !== 0) return;
    locate(e);
    const p = planetAt(e.target);
    // The far arc travels in the opposite direction under the same drag.
    const sign = (p ? p.depth : pointer.y) < 0 ? 1 : -1;
    drag = { id: e.pointerId, x: e.clientX, time: e.timeStamp, moved: false, rate: sign / (p?.orbit.rate || 1) };
    velocity = 0;
    e.target.setPointerCapture(e.pointerId);
  });
  hero.addEventListener('pointermove', e => {
    if (!e.isPrimary) return;
    locate(e);
    if (!drag) {
      const p = planetAt(e.target);
      if (hovered !== p) { hovered = p; light(); }
      return;
    }
    if (e.pointerId !== drag.id) return;
    const dx = e.clientX - drag.x;
    if (!drag.moved) {
      if (Math.abs(dx) < 4) return;
      drag.moved = true;
      hovered = focused = null;
      select(null);
      sky.classList.add('dragging');
    }
    const delta = drag.rate * dx * tau / w;
    angle += delta;
    velocity = still() ? 0 : clamp(delta * 1000 / Math.max(12, e.timeStamp - drag.time), -5, 5);
    drag.time = e.timeStamp;
    drag.x = e.clientX;
    if (still()) draw(0);
  });
  let dragged = false;
  function release(e) {
    if (e.pointerId !== drag?.id) return;
    dragged = drag.moved;
    if (e.type === 'pointercancel' || e.timeStamp - drag.time > 90) velocity = 0;
    drag = null;
    pointer.inside = false;
    sky.classList.remove('dragging');
  }
  sky.addEventListener('pointerup', release);
  sky.addEventListener('pointercancel', release);
  sky.addEventListener('lostpointercapture', release);
  hero.addEventListener('pointerleave', () => { pointer.inside = false; hovered = null; light(); });
  sky.addEventListener('click', e => {
    if (dragged && e.detail) return;
    if (sun.contains(e.target)) { reset(); return; }
    const p = planetAt(e.target);
    select(p);
    if (!still()) wave = { x: p?.x ?? pointer.x, y: p?.y ?? pointer.y, age: 0 };
  });

  sky.hidden = false;
  const resize = new ResizeObserver(() => {
    w = sky.clientWidth;
    h = sky.clientHeight;
    above = hero.clientHeight - h / 2;
    radius = Math.min(w * .43, w / 2 - 38, 690);
    scale = clamp(w / 1230, .52, 1.1);
    const ratio = Math.min(devicePixelRatio, 2, 2880 / w);
    canvas.width = w * ratio;
    canvas.height = hero.clientHeight * ratio;
    ctx.setTransform(ratio, 0, 0, ratio, canvas.width / 2, above * ratio);
    draw(0);
  });
  resize.observe(hero);
  resize.observe(sky);
  new IntersectionObserver(([entry]) => { visible = entry.isIntersecting; sync(); }).observe(hero);
  document.addEventListener('visibilitychange', sync);
  reduce.addEventListener('change', sync);
})();
