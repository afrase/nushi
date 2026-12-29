// One set of figures serves both the tabbed tour and the plain HTML page.
// Leave every image and caption in the grid so switching never moves the tabs.
(() => {
  if (!CSS.supports('grid-template-rows: subgrid') || !('inert' in HTMLElement.prototype)) return;
  const list = document.querySelector('.views');
  const tabs = [...list.querySelectorAll('[role=tab]')];
  const panels = tabs.map(tab => document.getElementById(tab.getAttribute('aria-controls')));

  function select(index) {
    tabs.forEach((tab, i) => {
      tab.setAttribute('aria-selected', index === i);
      tab.tabIndex = index === i ? 0 : -1;
      panels[i].inert = index !== i;
    });
  }
  tabs.forEach((tab, i) => {
    panels[i].setAttribute('role', 'tabpanel');
    panels[i].setAttribute('aria-labelledby', tab.id);
    tab.addEventListener('click', () => select(i));
    tab.addEventListener('keydown', event => {
      let next;
      switch (event.key) {
        case 'ArrowRight': next = (i + 1) % tabs.length; break;
        case 'ArrowLeft': next = (i - 1 + tabs.length) % tabs.length; break;
        case 'Home': next = 0; break;
        case 'End': next = tabs.length - 1; break;
        default: return;
      }
      event.preventDefault();
      select(next);
      tabs[next].focus();
    });
  });
  select(0);
  list.closest('#tour').classList.add('tabbed');
  list.hidden = false;
})();
