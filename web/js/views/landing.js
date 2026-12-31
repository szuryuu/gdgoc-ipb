import { PRODUCT_NAME } from "../brand.js";
import { setSession } from "../store.js";
import { $$, CLOCK, errorText, esc, toast, rp } from "../ui.js";

const PLAN_DESCRIPTION = {
  gratis: "Satu toko, tiga pilihan dengan rugi dalam rupiah, dan riwayat 30 hari.",
  toko: "Semua di Gratis, ditambah paket bukti PDF untuk banding dan riwayat 12 bulan.",
  tumbuh: "Semua di Toko, dengan kuota untuk retur harian. Dukungan 3 toko segera hadir.",
};

function plansHTML(plans) {
  return plans
    .map((plan) => {
      const featured = plan.id === "toko";
      const price = Number(plan.price);
      return `<article class="l-plan${featured ? " l-plan--featured" : ""}">
        <h3>${esc(plan.name)}</h3>
        <p class="l-plan__price"><strong>${esc(rp(plan.price))}</strong>${price > 0 ? '<span>per bulan</span>' : ""}</p>
        <p class="l-plan__quota">${esc(String(plan.checks_per_month))} retur dicek per bulan</p>
        <p class="l-plan__description">${esc(PLAN_DESCRIPTION[plan.id] || "")}</p>
      </article>`;
    })
    .join("");
}

function bindDemo(ctx, root) {
  const buttons = $$('[data-demo]', root);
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
  let plans = [];
  try {
    const data = await ctx.api.plans();
    plans = data.plans || [];
  } catch (e) {
    ctx.handleError(e);
  }
  if (!ctx.isCurrent()) return;
  ctx.netOk();

  const pricing = plans.length
    ? `<div class="l-plans">${plansHTML(plans)}</div>`
    : '<p class="l-plans__empty">Harga belum bisa dimuat. <a href="#/harga">Buka halaman harga</a>.</p>';

  app.innerHTML = `<div class="l-landing">
    <header class="l-header">
      <div class="l-header__inner">
        <a class="l-brand" href="#/">${CLOCK}<span>${esc(PRODUCT_NAME)}</span></a>
        <nav class="l-nav" aria-label="Bagian halaman">
          <button type="button" data-scroll="cara">Cara kerja</button>
          <button type="button" data-scroll="harga">Harga</button>
          <button type="button" data-scroll="tanya">Tanya jawab</button>
        </nav>
        <div class="l-header__actions">
          <a class="l-login" href="#/masuk">Masuk</a>
          <button type="button" class="l-button l-button--dark" data-demo>Coba demo</button>
        </div>
      </div>
    </header>

    <div class="l-main">
      <section class="l-hero" aria-labelledby="l-hero-title">
        <div class="l-hero__inner">
          <div class="l-hero__copy">
            <h1 id="l-hero-title">Cek dulu,<br>baru jawab<br>retur.</h1>
            <p class="l-hero__lead">Tenggat retur jalan terus. ${esc(PRODUCT_NAME)} mencocokkan video pembeli dengan video packingmu dan menghitung ruginya, supaya kamu bisa memutuskan dengan bukti.</p>
            <div class="l-hero__actions">
              <button type="button" class="l-button l-button--red" data-demo>Coba demo</button>
              <span>Tanpa akun. Memakai toko contoh.</span>
            </div>
          </div>
          <div class="l-hero__art">
            <img src="/assets/landing/hero.webp" alt="Penjual berhijab hijau memegang kaca pembesar di depan jam merah besar. Di dalam jam terlihat bukti retur dan tombol persetujuan." width="794" height="952" fetchpriority="high">
          </div>
        </div>
      </section>

      <section id="cara" class="l-path" aria-labelledby="l-decision-title">
        <div class="l-section-inner l-path__inner">
          <div class="l-path__row">
            <h2 id="l-ai-title">AI mencocokkan bukti.</h2>
            <p>Foto dan video kedua pihak dibandingkan. Setiap temuan menunjuk detik videonya, jadi bisa kamu lihat sendiri.</p>
          </div>
          <div class="l-path__row">
            <h2 id="l-rules-title">Aturan menghitung rugi.</h2>
            <p>Angka rupiah di tiap pilihan dihitung oleh aturan tetap, bukan dikira-kira AI.</p>
          </div>
          <h2 id="l-decision-title" class="l-path__decision">Kamu yang<br>memutuskan.</h2>
          <p class="l-path__note">Tidak ada jawaban yang dikirim ke marketplace sebelum kamu membaca isinya dan menekan setuju.</p>
        </div>
      </section>

      <section class="l-deadlines" aria-labelledby="l-deadlines-title">
        <div class="l-section-inner l-deadlines__inner">
          <div class="l-deadlines__intro">
            <h2 id="l-deadlines-title">Yang paling mepet ada di atas.</h2>
            <p>Semua retur masuk ke satu antrean, diurutkan dari sisa waktunya. Setiap baris sudah membawa saran dan alasannya.</p>
            <p class="l-deadlines__note">Contoh isi antrean, data sintetis.</p>
          </div>
          <ul class="l-deadline-list">
            <li class="l-deadline l-deadline--first">
              <strong>1 jam 35 mnt</strong>
              <span><b>Lampu meja LED, kap retak</b><span>Saran: terima retur, videonya jelas</span></span>
            </li>
            <li class="l-deadline l-deadline--second">
              <strong>5 jam 20 mnt</strong>
              <span><b>Botol minum, tutup tidak ada</b><span>Saran: ajukan banding, tutup terlihat di detik 0:14</span></span>
            </li>
            <li class="l-deadline l-deadline--third">
              <strong>9 jam 5 mnt</strong>
              <span><b>Sarung bantal, warna beda</b><span>Saran: tawarkan refund 30%, buktinya sama-sama lemah</span></span>
            </li>
          </ul>
        </div>
      </section>

      <section id="harga" class="l-pricing" aria-labelledby="l-pricing-title">
        <div class="l-section-inner l-pricing__inner">
          <h2 id="l-pricing-title">Mulai gratis, naik kalau retur bertambah.</h2>
          ${pricing}
          <p class="l-pricing__note">Prototipe ini belum menerima pembayaran.</p>
        </div>
      </section>

      <section id="tanya" class="l-faq" aria-labelledby="l-faq-title">
        <div class="l-section-inner l-faq__inner">
          <h2 id="l-faq-title">Yang biasanya ditanyakan</h2>
          <div class="l-faq__list">
            <details open>
              <summary>Apakah AI yang memutuskan retur?</summary>
              <p>Tidak. AI hanya memeriksa bukti. Kamu yang memilih tindakan dan menyetujui jawabannya.</p>
            </details>
            <details>
              <summary>Kalau aku tidak punya video packing?</summary>
              <p>Kamu tetap bisa menerima retur atau menawarkan refund sebagian. Banding tidak disarankan karena buktinya lemah.</p>
            </details>
            <details>
              <summary>Sudah terhubung ke Shopee asli?</summary>
              <p>Belum. Versi lomba memakai marketplace tiruan dan data sintetis yang mengikuti alur retur Shopee.</p>
            </details>
          </div>
        </div>
      </section>
    </div>

    <footer class="l-footer">
      <div class="l-section-inner l-footer__inner">
        <h2 id="l-footer-title">Buka satu retur.<br>Lihat buktinya.</h2>
        <button type="button" class="l-button l-button--yellow" data-demo>Coba demo</button>
        <p>${esc(PRODUCT_NAME)}, prototipe tim Air Kampus Enjoyer untuk Tech League 2026. Marketplace tiruan dan data sintetis.</p>
      </div>
    </footer>
  </div>`;

  $$('[data-scroll]', app).forEach((button) =>
    button.addEventListener("click", () => {
      const target = document.getElementById(button.dataset.scroll);
      if (target) {
        target.scrollIntoView({
          behavior: matchMedia("(prefers-reduced-motion: reduce)").matches
            ? "auto"
            : "smooth",
          block: "start",
        });
      }
    }),
  );

  bindDemo(ctx, app);
}
