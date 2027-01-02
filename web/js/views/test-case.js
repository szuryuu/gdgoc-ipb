import { $, esc, I, errorText } from '../ui.js';
import { bindDropBoxes, dropBox, videoType } from '../drop-files.js';

const MAX = 100 * 1024 * 1024;
const reasons = [['ITEM_DAMAGED','Barang rusak'],['MISSING_ITEM','Barang tidak lengkap'],['WRONG_ITEM','Barang beda dari pesanan'],['NONRECEIPT','Barang tidak diterima'],['DIFFERENT_COLOR','Warna tidak sesuai'],['WRONG_SIZE','Salah ukuran'],['OTHER','Lainnya (tulis sendiri)']];

export async function render(ctx, app) {
  if ((ctx.store.caps || {}).test_cases !== true) { location.hash = '#/antrean'; return; }
  app.innerHTML = `<div class="up"><h1>Buat kasus uji</h1><p>Kasus ini hanya ada di toko contohmu. Video langsung diperiksa setelah dikirim.</p><form id="tc" novalidate>
    <label class="fld"><span>Nama barang</span><input id="item" type="text" required></label>
    <label class="fld"><span>Nomor pesanan</span><input id="order" type="text" required></label>
    <label class="fld"><span>Alasan retur</span><select id="reason">${reasons.map(r=>`<option value="${r[0]}">${r[1]}</option>`).join('')}</select></label>
    <label class="fld" id="otherBox" hidden><span>Tulis alasannya</span><input id="other" class="plain" type="text" maxlength="40" placeholder="Contoh: Kemasan penyok"></label>
    <label class="fld"><span>Teks komplain pembeli</span><textarea id="complaint" required></textarea></label>
    <label class="fld"><span>Nilai pesanan (Rp)</span><input id="price" type="number" min="1" max="999999999" required></label>
    <div class="fld"><span id="buyerLbl">Video unboxing pembeli</span>${dropBox({ id:'buyer', accept:'video/mp4,video/quicktime', icon:I('video'), empty:'Pilih atau seret video ke sini', meta:'MP4 atau MOV, maksimal 100 MB', required:true })}</div>
    <div class="fld"><span id="packingLbl">Video packing kamu (opsional)</span>${dropBox({ id:'packing', accept:'video/mp4,video/quicktime', icon:I('video'), empty:'Pilih atau seret video ke sini', meta:'MP4 atau MOV, maksimal 100 MB' })}</div>
    <div class="fld"><span id="photosLbl">Foto pembeli (opsional, maksimal 3)</span>${dropBox({ id:'photos', accept:'image/jpeg,image/png,image/webp', icon:I('image'), empty:'Pilih atau seret foto ke sini', meta:'JPG, PNG, atau WebP', multiple:true })}</div>
    <div class="prog" id="prog" hidden><div class="bar"><i id="bar"></i></div><span id="pct"></span></div><button class="btn pri" id="send" type="submit">Buat dan periksa kasus</button></form><div id="result" aria-live="polite"></div></div>`;
  const badFile = f => !f || f.size > MAX || !['video/mp4','video/quicktime'].includes(videoType(f));
  bindDropBoxes($('#tc'));
  const isOther = () => $('#reason').value === 'OTHER';
  $('#reason').addEventListener('change', () => { $('#otherBox').hidden = !isOther(); if (isOther()) $('#other').focus(); });
  $('#tc').addEventListener('submit', async e => {
    e.preventDefault(); const buyer=$('#buyer').files[0], packing=$('#packing').files[0], photos=[...$('#photos').files];
    if (!$('#item').value.trim() || !$('#order').value.trim() || !$('#complaint').value.trim() || !(Number($('#price').value) >= 1 && Number($('#price').value) <= 999999999) || (isOther() && !$('#other').value.trim()) || badFile(buyer) || (packing && badFile(packing)) || photos.length > 3) { $('#result').innerHTML=`<div class="res err">${I('circleAlert')}<div>Lengkapi data; nilai maksimal Rp999.999.999, video harus MP4/MOV maksimal 100 MB, dan foto maksimal tiga.</div></div>`; return; }
    const form=new FormData(); ['item_name','order_sn','reason','complaint','price'].forEach((k)=>form.append(k, $('#'+({item_name:'item',order_sn:'order',reason:'reason',complaint:'complaint',price:'price'}[k])).value)); if(isOther()) form.append('reason_other',$('#other').value.trim()); form.append('buyer_video',buyer); if(packing) form.append('packing_video',packing); photos.forEach(p=>form.append('buyer_photos',p));
    const send=$('#send'); let limited=false; send.disabled=true; $('#prog').hidden=false;
    try { const out=await ctx.api.createTestCase(form,p=>{ $('#bar').style.width=Math.round(p*100)+'%'; $('#pct').textContent=Math.round(p*100)+'% terunggah'; }); ctx.netOk(); location.hash='#/kasus/'+encodeURIComponent(out.case_id); }
    catch(err) {
      if (err.code === 'demo_upload_limit') {
        limited=true;
        // Pesan server menyebut batas yang kena dan kapan dibuka lagi.
        $('#result').innerHTML=`<div class="res err" role="alert">${I('circleAlert')}<div>${esc(err.message)}</div></div>`;
        send.disabled=true;
      } else if(!ctx.handleError(err)) $('#result').innerHTML=`<div class="res err">${I('circleAlert')}<div>${esc(errorText(err).text)}</div></div>`;
    }
    finally { if (!limited) send.disabled=false; }
  });
}
