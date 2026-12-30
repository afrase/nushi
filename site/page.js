// Navigation and clipboard controls are enhancements. Until the script runs,
// the links and the Homebrew command are ordinary, selectable text.
(() => {
  const bar = document.querySelector('.bar');
  const menu = bar.querySelector('.menu');
  const update = () => bar.classList.toggle('scrolled', scrollY > 8);
  update();
  addEventListener('scroll', update, { passive: true });

  menu.hidden = false;
  const expanded = () => menu.getAttribute('aria-expanded') === 'true';
  const collapse = () => menu.setAttribute('aria-expanded', 'false');
  menu.addEventListener('click', () => menu.setAttribute('aria-expanded', !expanded()));
  document.addEventListener('click', e => {
    if (!menu.contains(e.target)) collapse();
  });
  document.addEventListener('focusin', e => {
    if (!bar.contains(e.target)) collapse();
  });
  bar.addEventListener('keydown', e => {
    if (e.key === 'Escape' && expanded()) {
      collapse();
      menu.focus();
    }
  });

  for (const box of document.querySelectorAll('.brew')) {
    if (!navigator.clipboard?.writeText) break;
    const button = box.querySelector('button');
    const icon = button.querySelector('use');
    const status = box.querySelector('[role=status]');
    let timer;
    button.hidden = false;
    button.addEventListener('click', async () => {
      try {
        await navigator.clipboard.writeText(box.querySelector('code').textContent);
        status.textContent = 'Copied';
        icon.setAttribute('href', '#check');
      } catch {
        status.textContent = 'Select the command to copy it';
      }
      clearTimeout(timer);
      timer = setTimeout(() => {
        status.textContent = '';
        icon.setAttribute('href', '#copy');
      }, 1800);
    });
  }
})();
