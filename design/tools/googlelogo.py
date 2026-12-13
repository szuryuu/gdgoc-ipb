"""googlelogo — logo "G" Google resmi untuk tombol Masuk dengan Google (satu-satunya logo pihak ketiga di aplikasi, lihat DESIGN.md #12).
Bentuk (path) diambil dari berkas resmi Google (signin-assets.zip, https://developers.google.com/identity/branding-guidelines): tombol Light, tanpa teks.
Isi warnanya gradien sudut resmi (berhenti-warna disalin dari berkas itu); di FigCraft arah gradien dibalik dan diputar supaya cocok dengan berkas SVG
(merah di atas, biru di batang kanan, hijau di bawah, kuning di kiri). Ukuran dan warna tidak boleh diubah (pedoman Google)."""
from dsl import F

PATH = "M29.3987 18.1814H19.9849V22.0445H25.3598C25.1286 23.294 24.4294 24.3596 23.3676 25.0712C22.4746 25.6716 21.3266 26.0211 19.9849 26.0211C17.3864 26.0211 15.1823 24.2666 14.3947 21.9004C14.1952 21.2989 14.0853 20.6599 14.0853 19.9983C14.0853 19.3367 14.1952 18.6966 14.3947 18.0962C15.1823 15.7311 17.3864 13.9755 19.9849 13.9755C21.4524 13.9755 22.767 14.4816 23.8039 15.4713L26.6653 12.6057C24.936 10.9908 22.6786 10 19.9849 10C16.0832 10 12.705 12.2414 11.0618 15.5076C10.383 16.8592 10 18.3834 10 19.9994C10 21.6155 10.383 23.1396 11.0618 24.4913C12.705 27.7597 16.0832 30 19.9849 30C22.6797 30 24.9485 29.1137 26.6018 27.5861C28.4887 25.8452 29.5732 23.2702 29.5732 20.2275C29.5732 19.5182 29.5131 18.835 29.3987 18.1825V18.1814Z"
# (warna, posisi) dari berkas resmi
STOPS = [("#FF4641", 0.0115), ("#3186FF", 0.109), ("#3186FF", 0.2), ("#00A5B7", 0.269), ("#0EBC5F", 0.336), ("#0EBC5F", 0.43), ("#6CC400", 0.4976),
         ("#FFCC00", 0.5655), ("#FFD314", 0.63), ("#FFCC00", 0.699), ("#FF6A2B", 0.7587), ("#FD4641", 0.8036), ("#FF4641", 0.9989)]
OFFSET = 0.375


def _stops():
    out = sorted((((1 - p) + OFFSET) % 1.0, c) for c, p in STOPS)
    return [{"color": out[-1][1], "position": 0.0}] + [{"color": c, "position": round(p, 4)} for p, c in out] + [{"color": out[0][1], "position": 1.0}]


def g_logo(name="LogoG"):
    """Kotak 20 px berisi vektor G (koordinat berkas resmi 10..30, digeser -10)."""
    vec = {"type": "vector", "name": "Logo Google G resmi", "x": -10, "y": -10, "path": PATH,
           "props": {"fills": [{"type": "angularGradient", "stops": _stops()}], "stroke": "none"}}
    return F(name, [vec], w=20, h=20, sh="fixed", sv="fixed", clip=False)
