// Pemilih implementasi API.
// <meta name="saksiretur-api" content="http">    → backend sungguhan (produksi)
// <meta name="saksiretur-api" content="fixture"> → data contoh di memori (pengembangan antarmuka)
import { httpApi } from './api-http.js';

const meta = document.querySelector('meta[name="saksiretur-api"]');
const mode = (meta && meta.content) || 'http';

// Data contoh (~70 KB) hanya dimuat di mode fixture; produksi tidak mengunduhnya.
export const api = mode === 'fixture' ? (await import('./api-fixture.js')).fixtureApi : httpApi;
export { ApiError } from './errors.js';
