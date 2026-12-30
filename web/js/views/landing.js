import { PRODUCT_NAME } from "../brand.js";
import { setSession } from "../store.js";
import { $, $$, CLOCK, errorText, esc, I, mascot, rp, toast } from "../ui.js";

const NAV = [
  ["solusi", "Fitur"],
  ["cara-kerja", "Cara kerja"],
  ["harga", "Harga"],
  ["faq", "FAQ"],
];

const FEATURES = [
  [
    "Pemeriksaan bukti otomatis dengan AI",
    "Foto dan video pembeli dibandingkan otomatis dengan video packingmu, lengkap dengan cuplikan dan detik sumbernya.",
  ],
  [
    "Satu antrean retur",
    "Retur dari tokomu terkumpul di satu halaman dan diurutkan dari tenggat terdekat.",
  ],
  [
    "Tiga pilihan dengan angka",
    "Terima retur, refund sebagian, atau banding — masing-masing dengan rugi rupiah, kekuatan bukti, dan lama proses.",
  ],
  [
    "Tidak ada yang dikirim tanpa persetujuanmu",
    "Setiap jawaban ke marketplace ditahan di panel persetujuan. Kode persetujuan mengikat isi yang kamu lihat, berlaku 30 menit, dan sekali pakai.",
  ],
  [
    "Paket bukti banding",
    "Saat mengajukan banding, temuan yang sudah kamu periksa disusun menjadi laporan PDF berisi ringkasan, cuplikan, dan alasan banding.",
  ],
  [
    "Riwayat yang bisa ditelusuri",
    "Saran, pilihanmu, kode persetujuan, dan hasil pengiriman tercatat di riwayat keputusan.",
  ],
];

const STEPS = [
  [
    "Retur masuk",
    "Retur masuk dan masuk antrean",
    "Pengajuan retur dari marketplace masuk ke antrean dengan tenggat dan status “Sedang dicek”. Kasus paling mendesak tampil lebih dulu.",
    "Status: Sedang dicek",
  ],
  [
    "Bukti dicek AI",
    "AI membandingkan bukti pembeli dengan video packing",
    "Pemeriksaan berjalan otomatis: foto dan video pembeli dicocokkan dengan video packing pesanan, lalu temuan ditandai dengan cuplikan dan detik videonya.",
    "Temuan + detik video",
  ],
  [
    "Pilihan & rugi",
    "Tiga pilihan, satu hitungan yang sama",
    "Terima retur, refund sebagian, atau banding. Setiap pilihan menunjukkan rugi dalam rupiah, kekuatan bukti, dan perkiraan lama proses.",
    "Terima · Refund sebagian · Banding",
  ],
  [
    "Kamu putuskan",
    "Kamu yang memutuskan, bukan sistem",
    "Periksa ringkasan dan bukti, lalu setujui pilihanmu. Panel persetujuan menunjukkan apa yang akan dikirim ke marketplace dan akibatnya.",
    "Kode persetujuan berlaku 30 menit",
  ],
  [
    "Terkirim & tercatat",
    "Terkirim setelah kamu setuju, tercatat di riwayat",
    "Jawaban baru dikirim ke marketplace setelah kamu menekan setuju. Semua keputusan tersimpan di riwayat keputusan beserta kode persetujuannya.",
    "Riwayat keputusan",
  ],
];

const OPTIONS = [
  {
    key: "accept",
    name: "Terima retur",
    loss: rp(64000),
    badge: "",
    note: "Barang dikirim balik ke kamu, dana penuh kembali ke pembeli.",
  },
  {
    key: "partial",
    name: "Tawarkan refund 30%",
    loss: rp(19200),
    badge: "Saran",
    note: "Pembeli tetap memegang barangnya dan mendapat sebagian dana. Biasanya selesai 1–2 hari kerja.",
  },
  {
    key: "dispute",
    name: "Ajukan banding",
    loss: "Rp0 jika menang",
    badge: "",
    note: "Kalau banding ditolak, Rp64.000 kembali ke pembeli. Soal warna susah dibuktikan dan prosesnya 5–7 hari kerja.",
  },
];

const FAQS = [
  [
    `Apakah ${PRODUCT_NAME} bisa mengirim jawaban tanpa persetujuanku?`,
    "Tidak, di paket mana pun. Setiap jawaban ke marketplace melewati panel persetujuanmu, dan kode persetujuan hanya berlaku untuk isi yang kamu lihat.",
  ],
  [
    "Bagaimana bukti retur diperiksa?",
    "Pemeriksaan berjalan otomatis dengan AI. Foto dan video dari pembeli dibandingkan dengan video packing pesananmu. Temuan ditandai dengan cuplikan dan detik videonya, jadi kamu bisa memeriksa sendiri sebelum memutuskan.",
  ],
  [
    "Apakah AI yang memutuskan retur?",
    "Tidak. AI memeriksa bukti dan menyiapkan temuan, aturan tetap menghitung angka dan pilihan, dan keputusan akhir tetap kamu yang setujui.",
  ],
  [
    "Kalau saya belum punya video packing?",
    "Kamu tetap bisa menerima retur atau menawarkan refund sebagian. Tanpa video packing, pilihan banding tidak disarankan karena buktinya lemah; unggah video packing untuk pesanan berikutnya.",
  ],
  [
    "Siapa yang menghitung rugi dalam rupiah?",
    "Angka rugi, kekuatan bukti, dan pilihan yang disarankan dihitung oleh aturan tetap, bukan dikira-kira AI. Kamu tetap bebas memilih tindakan lain.",
  ],
  [
    "Apakah foto yang direkayasa bisa dikenali?",
    "Versi prototipe ini belum bisa memastikan foto hasil suntingan. Kalau bukti belum cukup, kasus diteruskan ke kamu dan kamu bisa menanyakan bukti tambahan ke pembeli.",
  ],
  [
    "Apakah ini sudah terhubung ke Shopee asli?",
    "Versi lomba memakai marketplace tiruan dan data sintetis yang mengikuti alur retur Shopee. Integrasi resmi direncanakan setelah akses developer tersedia.",
  ],
  [
    "Berapa lama riwayat keputusan disimpan?",
    "Riwayat keputusan tersedia sesuai paketmu: 30 hari di paket Gratis dan 12 bulan di paket berbayar.",
  ],
];

const PLAN_FOR = {
  gratis: "Untuk mencoba di toko sendiri",
  toko: "Untuk toko yang rutin dapat retur",
  tumbuh: "Untuk toko dengan retur harian",
};

function optionResult(opt) {
  return `<span class="l-kicker">Yang akan terjadi</span>
    <p><b>${esc(opt.name)}</b> — ${esc(opt.note)}</p>
    <span class="l-case__loss">Rugi: ${esc(opt.loss)}</span>`;
}

function stepPanel([label, title, body, meta], index) {
  return `<span class="l-step-panel__big" aria-hidden="true">${String(index + 1).padStart(2, "0")}</span>
    <div class="l-step-panel__copy">
      <span class="l-kicker">${esc(label)}</span>
      <h3>${esc(title)}</h3>
      <p>${esc(body)}</p>
    </div>
    <span class="l-step-panel__meta">${esc(meta)}</span>`;
}

function plansHTML(plans, caps) {
  return plans
    .map((p) => {
      const pick = p.id === "toko";
      const feats = (p.features || [])
        .map((f) => {
          const soon = f.capability && caps[f.capability] === false;
          return `<li>${I("check")}<span>${esc(f.label)}${soon ? ' <span class="l-chip">Segera</span>' : ""}</span></li>`;
        })
        .join("");
      return `<article class="l-plan${pick ? " l-plan--pick" : ""}">
      ${pick ? '<span class="l-plan__tag">Disarankan</span>' : ""}
      <span class="l-kicker">${esc(PLAN_FOR[p.id] || "")}</span>
      <h3>${esc(p.name)}</h3>
      <div class="l-plan__price"><strong>${esc(rp(p.price))}</strong><span>/bulan</span></div>
      <p class="l-plan__quota">${esc(String(p.checks_per_month))} retur dicek per bulan</p>
      <ul class="l-plan__feats">${feats}</ul>
      <button type="button" class="l-btn ${pick ? "l-btn--ink" : "l-btn--line"}" data-demo>Coba demo</button>
    </article>`;
    })
    .join("");
}

function bindDemo(ctx, root) {
  const buttons = $$("[data-demo]", root);
  buttons.forEach((button) => {
    button.addEventListener("click", async () => {
      if (buttons.some((b) => b.getAttribute("aria-busy") === "true")) return;
      const labels = new Map(buttons.map((b) => [b, b.textContent]));
      buttons.forEach((b) => {
        b.disabled = true;
        b.setAttribute("aria-busy", "true");
      });
      button.textContent = "Membuka demo…";
      try {
        setSession(await ctx.api.demoLogin());
        ctx.go("/antrean");
      } catch (e) {
        if (ctx.handleError(e)) return;
        const t = errorText(e);
        toast(t.text || t.title, "err");
        buttons.forEach((b) => {
          b.disabled = false;
          b.removeAttribute("aria-busy");
          b.textContent = labels.get(b);
        });
      }
    });
  });
}

export async function render(ctx, app) {
  let plans = [],
    caps = ctx.store.caps || {};
  try {
    const data = await ctx.api.plans();
    plans = data.plans || [];
    caps = data.capabilities || caps;
  } catch (e) {
    ctx.handleError(e);
  }
  if (!ctx.isCurrent()) return;
  ctx.netOk();

  const year = new Date().getFullYear();
  const marquee =
    `<span>DICEK AI, OTOMATIS · CEK DULU, BARU JAWAB RETUR</span>`.repeat(10);
  const features = FEATURES.map(
    ([title, text], i) =>
      `<article class="l-feat${i === 3 ? " l-feat--ink" : ""}" data-reveal>
      <span class="l-feat__num">${String(i + 1).padStart(2, "0")}</span>
      <h3>${esc(title)}</h3>
      <p>${esc(text)}</p>
    </article>`,
  ).join("");
  const stepTabs = STEPS.map(
    (s, i) =>
      `<button type="button" role="tab" id="l-tab-${i}" class="l-step-tab" aria-selected="${i === 0}" aria-controls="l-step-panel" data-step="${i}">
      <span class="l-step-tab__n">${i + 1}</span><span>${esc(s[0])}</span>
    </button>`,
  ).join("");
  const optionButtons = OPTIONS.map(
    (opt, i) =>
      `<button type="button" class="l-opt" data-opt="${i}" aria-pressed="${opt.key === "partial"}">
      <span>${esc(opt.name)}${opt.badge ? ` <span class="l-opt__badge">${esc(opt.badge)}</span>` : ""}</span>
      <span class="l-opt__loss">${esc(opt.loss)}</span>
    </button>`,
  ).join("");
  const faqItems = FAQS.map(
    ([q, a]) =>
      `<details class="l-faq-item" name="l-faq"><summary>${esc(q)}</summary><p>${esc(a)}</p></details>`,
  ).join("");
  const pricing = plans.length
    ? `<div class="l-plans">${plansHTML(plans, caps)}</div>`
    : `<p class="l-plans__empty">Harga belum bisa dimuat. <a href="#/harga">Buka halaman harga</a>.</p>`;

  app.innerHTML = `<div class="l-landing">
    <header class="l-nav">
      <a class="l-brand" href="#/">${CLOCK}<span>${esc(PRODUCT_NAME)}</span></a>
      <nav class="l-navlinks" aria-label="Navigasi halaman">${NAV.map(([id, label]) => `<button type="button" data-scroll="${id}">${esc(label)}</button>`).join("")}</nav>
      <div class="l-navcta">
        <a class="l-btn l-btn--line" href="#/masuk">Masuk</a>
        <button type="button" class="l-btn l-btn--solid" data-demo>Coba demo</button>
      </div>
    </header>
    <div class="l-marquee" aria-hidden="true"><div class="l-marquee__track">${marquee}</div></div>

    <main class="l-main">
      <section class="l-wrap l-hero" aria-labelledby="l-hero-title">
        <div class="l-hero__copy">
          <span class="l-kicker">Aplikasi otomatis berbasis AI · untuk penjual Indonesia</span>
          <h1 id="l-hero-title">Bukti retur<br>dicek AI, otomatis.</h1>
          <p class="l-hero__lead">${esc(PRODUCT_NAME)} memakai AI untuk membandingkan foto dan video pembeli dengan video packingmu secara otomatis, menghitung tiga pilihan beserta pertimbangan harga.</p>
          <div class="l-hero__cta">
            <button type="button" class="l-btn l-btn--solid l-btn--xl" data-demo>Coba demo</button>
            <a class="l-btn l-btn--line l-btn--xl" href="#/masuk">Masuk</a>
          </div>
          <ul class="l-hero__checks" role="list">
            <li>${I("check")}Bukti dicek AI otomatis</li>
            <li>${I("check")}Rugi dalam rupiah</li>
            <li>${I("check")}Persetujuanmu dulu</li>
          </ul>
        </div>
        <div class="l-hero__visual" data-reveal>
          <div class="l-case">
            <div class="l-case__bar"><span>R-04 · Contoh kasus</span><span class="l-case__due">${I("timer")}<span>9 jam lagi</span></span></div>
            <div class="l-case__head">
              <span class="l-kicker">Data sintetis</span>
              <h2>Sarung bantal katun, sage</h2>
              <p class="l-case__meta">Warna tidak sesuai · Rp64.000</p>
            </div>
            <div class="l-case__compare">
              <div><span class="l-kicker">Foto pembeli</span><strong>“Warnanya cokelat”</strong><small>Difoto di bawah lampu kuning</small></div>
              <span class="l-vs">VS</span>
              <div><span class="l-kicker">Katalog kamu</span><strong>Warna sage</strong><small>Kain dan motif sama</small></div>
            </div>
            <div class="l-case__opts" role="group" aria-label="Pilih contoh tindakan">${optionButtons}</div>
            <div class="l-case__result" id="lOptResult" aria-live="polite">${optionResult(OPTIONS[1])}</div>
          </div>
        </div>
      </section>

      <section id="solusi" class="l-sec l-wrap" aria-labelledby="l-solution-title">
        <div class="l-sec__head" data-reveal>
          <h2 id="l-solution-title">Satu tempat untuk memeriksa semua bukti.</h2>
          <p>AI membaca bukti pembeli dan video packingmu secara otomatis, lalu ${esc(PRODUCT_NAME)} menyiapkan temuan, angka, dan pilihan. Keputusan akhir tetap di tanganmu.</p>
        </div>
        <div class="l-feature-grid">${features}</div>
      </section>

      <section id="cara-kerja" class="l-sec l-wrap" aria-labelledby="l-how-title">
        <div class="l-sec__head" data-reveal>
          <h2 id="l-how-title">Dari retur masuk sampai tercatat.</h2>
          <p>Klik tiap langkah untuk melihat apa yang terjadi.</p>
        </div>
        <div class="l-how" data-reveal>
          <div class="l-steps" role="tablist" aria-label="Cara kerja">${stepTabs}</div>
          <div class="l-step-panel" id="l-step-panel" role="tabpanel" aria-labelledby="l-tab-0" tabindex="0">${stepPanel(STEPS[0], 0)}</div>
        </div>
      </section>

      <section id="harga" class="l-sec l-wrap" aria-labelledby="l-price-title">
        <div class="l-sec__head" data-reveal>
          <h2 id="l-price-title">Mulai gratis. Naik kalau retur bertambah.</h2>
          <p>Bayar hanya paket bulanan. Tidak ada potongan dari penjualan.</p>
        </div>
        <div data-reveal>${pricing}</div>
        <p class="l-note">Versi prototipe belum menerima pembayaran. Semua toko di dalamnya adalah toko contoh dengan data sintetis.</p>
      </section>

      <section id="faq" class="l-sec l-wrap" aria-labelledby="l-faq-title">
        <div class="l-sec__head" data-reveal>
          <h2 id="l-faq-title">Pertanyaan yang sering muncul.</h2>
        </div>
        <div class="l-faq-list" data-reveal>${faqItems}</div>
      </section>

      <section class="l-cta" aria-labelledby="l-cta-title">
        <div class="l-wrap l-cta__in">
          <div data-reveal>
            <span class="l-kicker">Siap mencoba?</span>
            <h2 id="l-cta-title">Cek dulu,<br>baru jawab retur.</h2>
            <p>Buka demo untuk melihat pemeriksaan bukti otomatis dengan AI, antrean, dan tiga pilihan dengan toko contoh. Tidak perlu akun.</p>
            <div class="l-hero__cta">
              <button type="button" class="l-btn l-btn--ink l-btn--xl" data-demo>Coba demo</button>
              <a class="l-btn l-btn--line l-btn--xl" href="#/masuk">Masuk</a>
            </div>
          </div>
          <div class="l-cta__mascot" data-reveal>${mascot("left", 320, true)}</div>
        </div>
      </section>
    </main>

    <footer class="l-footer">
      <div class="l-wrap l-footer__in">
        <a class="l-brand" href="#/">${CLOCK}<span>${esc(PRODUCT_NAME)}</span></a>
        <nav aria-label="Footer">
          <button type="button" data-scroll="harga">Harga</button>
          <button type="button" data-scroll="faq">FAQ</button>
          <a href="#/masuk">Masuk</a>
        </nav>
        <p class="l-footer__note">Prototipe: marketplace tiruan dan data sintetis. Versi ini belum menerima pembayaran.</p>
        <p class="l-footer__copy">© ${year} ${esc(PRODUCT_NAME)}. Cek dulu, baru jawab retur.</p>
      </div>
    </footer>
  </div>`;

  // Navigasi bagian landai (bukan tautan hash karena hash dipakai router).
  $$("[data-scroll]", app).forEach((button) =>
    button.addEventListener("click", () => {
      const target = document.getElementById(button.dataset.scroll);
      if (target)
        target.scrollIntoView({
          behavior: matchMedia("(prefers-reduced-motion: reduce)").matches
            ? "auto"
            : "smooth",
          block: "start",
        });
    }),
  );

  // Contoh kasus interaktif di hero.
  const result = $("#lOptResult", app);
  $$("[data-opt]", app).forEach((button) =>
    button.addEventListener("click", () => {
      const opt = OPTIONS[Number(button.dataset.opt)];
      $$("[data-opt]", app).forEach((b) =>
        b.setAttribute("aria-pressed", String(b === button)),
      );
      result.innerHTML = optionResult(opt);
    }),
  );

  // Langkah cara kerja interaktif.
  const tabs = $$(".l-step-tab", app);
  const panel = $("#l-step-panel", app);
  const selectStep = (i) => {
    tabs.forEach((tab, j) =>
      tab.setAttribute("aria-selected", String(i === j)),
    );
    panel.setAttribute("aria-labelledby", `l-tab-${i}`);
    panel.innerHTML = stepPanel(STEPS[i], i);
  };
  tabs.forEach((tab, i) => {
    tab.addEventListener("click", () => selectStep(i));
    tab.addEventListener("keydown", (e) => {
      if (e.key !== "ArrowRight" && e.key !== "ArrowLeft") return;
      e.preventDefault();
      const next =
        (i + (e.key === "ArrowRight" ? 1 : -1) + tabs.length) % tabs.length;
      tabs[next].focus();
      selectStep(next);
    });
  });

  // FAQ: hanya satu terbuka.
  const faqs = $$(".l-faq-item", app);
  faqs.forEach((item) =>
    item.addEventListener("toggle", () => {
      if (!item.open) return;
      faqs.forEach((other) => {
        if (other !== item) other.open = false;
      });
    }),
  );

  // Sorotan saat digulir.
  const revealEls = $$("[data-reveal]", app);
  if (
    "IntersectionObserver" in window &&
    !matchMedia("(prefers-reduced-motion: reduce)").matches
  ) {
    const io = new IntersectionObserver(
      (entries) => {
        entries.forEach((entry) => {
          if (!entry.isIntersecting) return;
          entry.target.classList.add("is-in");
          io.unobserve(entry.target);
        });
      },
      { threshold: 0.12 },
    );
    revealEls.forEach((el) => io.observe(el));
    ctx.onCleanup(() => io.disconnect());
  } else {
    revealEls.forEach((el) => el.classList.add("is-in"));
  }

  bindDemo(ctx, app);
}
