// A local example of reviewing a diff. Nothing leaves this page.
(() => {
  const box = document.querySelector('.demo');
  box.closest('.review').hidden = false;
  const diff = box.querySelector('.demo-diff');
  const count = box.querySelector('.demo-count');
  const send = box.querySelector('.demo-send');
  const foot = box.querySelector('.demo-foot');
  const comments = new Map(); // line button -> text
  let draft = null;

  const esc = (s) => s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
  function refresh() {
    const n = comments.size;
    count.textContent = n ? `${n} comment${n > 1 ? 's' : ''}` : 'Pick a line to comment';
    send.disabled = !n;
    send.textContent = n ? `Send ${n} to Claude` : 'Send to Claude';
  }
  function closeDraft() {
    if (!draft) return;
    const comment = comments.get(draft.line);
    if (comment) comment.el.hidden = false;
    draft.remove();
    draft = null;
  }
  function open(line) {
    closeDraft();
    const form = document.createElement('div');
    form.className = 'cmt';
    form.innerHTML = `<textarea aria-label="Comment on line ${line.dataset.n}" rows="2" placeholder="Leave a comment for the agent">${esc(comments.get(line)?.text || '')}</textarea><div class="row"><button type="button" class="btn-grey" data-act="cancel">Cancel</button><button type="button" class="btn-blue" data-act="add">Comment</button></div>`;
    (comments.get(line)?.el || line).after(form);
    if (comments.get(line)) comments.get(line).el.hidden = true;
    form.line = line;
    draft = form;
    const ta = form.querySelector('textarea');
    ta.focus({ preventScroll: true });
    ta.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); form.querySelector('[data-act="add"]').click(); }
      if (e.key === 'Escape') { form.querySelector('[data-act="cancel"]').click(); line.focus(); }
    });
  }
  diff.addEventListener('click', (e) => {
    const line = e.target.closest('.dl');
    if (line) { open(line); return; }
    const act = e.target.closest('[data-act]')?.dataset.act;
    if (!act || !draft) return;
    const line2 = draft.line;
    const old = comments.get(line2);
    if (act === 'add') {
      const v = draft.querySelector('textarea').value.trim();
      old?.el.remove();
      comments.delete(line2);
      if (v) {
        const el = document.createElement('div');
        el.className = 'cmt';
        el.innerHTML = `<div class="who">You · line ${line2.dataset.n}</div>${esc(v)}`;
        line2.after(el);
        comments.set(line2, { text: v, el });
      }
    }
    closeDraft();
    refresh();
    line2.focus({ preventScroll: true });
  });
  send.addEventListener('click', () => {
    const n = comments.size;
    if (!n) return;
    for (const c of comments.values()) c.el.remove();
    comments.clear();
    closeDraft();
    refresh();
    const sent = document.createElement('div');
    sent.className = 'demo-sent';
    sent.setAttribute('role', 'status');
    sent.innerHTML = `<p class="you">${n} review comment${n > 1 ? 's' : ''} on feed/handler.go</p><p class="agent"><span class="ag">Cl</span>On it. ${n > 1 ? `Going through all ${n}.` : 'Fixing that line.'}</p><button type="button" class="btn-grey">Again</button>`;
    foot.hidden = true;
    diff.inert = true;
    box.append(sent);
    const again = sent.querySelector('button');
    again.focus({ preventScroll: true });
    again.addEventListener('click', () => {
      sent.remove();
      foot.hidden = false;
      diff.inert = false;
      diff.querySelector('.dl').focus();
    });
  });
  refresh();
})();
