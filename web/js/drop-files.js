// Lepas berkas di kotak mana pun; input aslinya tetap dipakai supaya klik dan keyboard bekerja seperti biasa.
const VIDEO_EXT = { mp4: 'video/mp4', mov: 'video/quicktime' };

// Sebagian desktop Linux mengirim berkas tanpa tipe MIME, jadi akhiran nama dipakai sebagai cadangan.
export function videoType(file) {
  return file.type || VIDEO_EXT[file.name.split('.').pop().toLowerCase()] || '';
}

export function dropBox({ id, accept, icon, empty, meta, multiple = false, required = false }) {
  return `<label class="drop drop--sm" for="${id}" data-drop="${id}"><span class="drop-icon">${icon}</span><b data-name data-empty="${empty}" aria-live="polite">${empty}</b><span class="drop-meta">${meta}</span>
      <input id="${id}" type="file" accept="${accept}"${multiple ? ' multiple' : ''}${required ? ' required' : ''} aria-labelledby="${id}Lbl"></label>`;
}

const hasFiles = e => [...(e.dataTransfer?.types || [])].includes('Files');

export function bindDropBoxes(root) {
  root.querySelectorAll('[data-drop]').forEach(box => {
    const input = box.querySelector('input'), name = box.querySelector('[data-name]');
    const show = () => {
      const files = [...input.files];
      name.textContent = files.length ? files.map(f => f.name).join(', ') : name.dataset.empty;
      box.classList.toggle('has', files.length > 0);
    };
    input.addEventListener('change', show);
    ['dragenter', 'dragover'].forEach(ev => box.addEventListener(ev, e => { if (hasFiles(e)) { e.preventDefault(); box.classList.add('over'); } }));
    box.addEventListener('dragleave', e => { if (!box.contains(e.relatedTarget)) box.classList.remove('over'); });
    box.addEventListener('drop', e => {
      if (!hasFiles(e)) return;
      e.preventDefault(); box.classList.remove('over');
      const files = [...e.dataTransfer.files];
      if (!files.length) return;
      const picked = new DataTransfer();
      (input.multiple ? files : files.slice(0, 1)).forEach(f => picked.items.add(f));
      input.files = picked.files;
      input.dispatchEvent(new Event('change', { bubbles: true }));
    });
  });
  // Meleset sedikit dari kotak tidak boleh membuat browser membuka videonya dan membuang isi formulir.
  ['dragover', 'drop'].forEach(ev => root.addEventListener(ev, e => { if (hasFiles(e)) e.preventDefault(); }));
}
