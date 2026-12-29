(() => {
  const $$ = s => [...document.querySelectorAll(s)];
  // Tour: the step crossing 45% of the screen picks the screenshot (or the one clicked or focused).
  const steps = $$('.step');
  const shots = $$('.frame-imgs img');
  let on = 0;
  const show = (i) => {
    if (i === on) return;
    steps.forEach((s, j) => s.classList.toggle('is-on', j === i));
    shots.forEach((s, j) => {
      s.classList.toggle('was', j === on);
      s.classList.toggle('is-on', j === i);
    });
    on = i;
  };
  steps.forEach((s, i) => {
    const b = s.querySelector('.step-b');
    b.addEventListener('click', () => show(i));
    b.addEventListener('focus', () => show(i));
  });
  let picking = false;
  const pick = () => {
    picking = false;
    const line = innerHeight * 0.45;
    let i = 0;
    steps.forEach((s, j) => { if (s.getBoundingClientRect().top < line) i = j; });
    show(i);
  };
  addEventListener('scroll', () => { if (!picking) { picking = true; requestAnimationFrame(pick); } }, { passive: true });
  if (steps.length) pick();

})();
