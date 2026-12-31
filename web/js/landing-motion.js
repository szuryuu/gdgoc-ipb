// Efek gulir per panel di landing page. Gayanya ada di css/landing-motion.css.
// Panel memakai position: sticky; panel berikutnya bergeser menutupi panel sebelumnya.

const clamp = n => Math.max(0, Math.min(1, n));

// Panel yang lebih tinggi dari layar baru berhenti setelah bagian bawahnya terlihat.
export const panelTop = (viewport, height) => Math.min(0, viewport - height);
export const enterProgress = (viewport, top, height) => clamp((viewport - top) / Math.min(viewport * 0.85, height));
export const coverProgress = (viewport, nextTop) => clamp((viewport - nextTop) / viewport);

export function mountPanels(root) {
  const page = root.querySelector('.l-landing');
  if (!page || matchMedia('(prefers-reduced-motion: reduce)').matches) return () => {};

  const panels = [...page.querySelectorAll('.l-main > section, .l-footer')];
  // Penanda diam di awal tiap panel. Panel sticky tidak bisa jadi tujuan gulir karena browser menganggapnya sudah terlihat.
  const stops = panels.map((panel, i) => {
    panel.classList.add('l-panel');
    if (!i) return null;
    const stop = document.createElement('span');
    stop.className = 'l-stop';
    stop.dataset.stop = panel.id;
    panel.before(stop);
    return stop;
  });
  page.classList.add('l-stacked');

  let queued = 0;
  const draw = () => {
    queued = 0;
    const vh = document.documentElement.clientHeight;
    const boxes = panels.map(panel => panel.getBoundingClientRect());
    panels.forEach((panel, i) => {
      const next = boxes[i + 1];
      panel.style.setProperty('--panel-top', `${panelTop(vh, boxes[i].height)}px`);
      panel.style.setProperty('--enter', i ? enterProgress(vh, boxes[i].top, boxes[i].height).toFixed(4) : '1');
      panel.style.setProperty('--cover', next ? coverProgress(vh, next.top).toFixed(4) : '0');
    });
    // Header ikut berhenti dan meredup bersama panel pertama.
    page.style.setProperty('--hero-top', panels[0].style.getPropertyValue('--panel-top'));
    page.style.setProperty('--hero-cover', panels[0].style.getPropertyValue('--cover'));
  };
  const queue = () => { if (!queued) queued = requestAnimationFrame(draw); };

  // Fokus keyboard bisa jatuh ke elemen yang sedang tertutup panel lain; gulir ke panelnya.
  const onFocus = e => {
    if (!e.target.matches(':focus-visible')) return;
    const i = panels.findIndex(panel => panel.contains(e.target));
    if (i < 0) return;
    const box = e.target.getBoundingClientRect();
    const next = panels[i + 1];
    if (!next || next.getBoundingClientRect().top >= box.bottom) return;
    (stops[i] || page).scrollIntoView({ block: 'start' });
  };

  const sizes = new ResizeObserver(queue);
  panels.forEach(panel => sizes.observe(panel));
  addEventListener('scroll', queue, { passive: true });
  addEventListener('resize', queue);
  page.addEventListener('focusin', onFocus);
  draw();

  return () => {
    cancelAnimationFrame(queued);
    sizes.disconnect();
    removeEventListener('scroll', queue);
    removeEventListener('resize', queue);
    page.removeEventListener('focusin', onFocus);
  };
}
