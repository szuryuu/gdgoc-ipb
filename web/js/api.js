// Pemilih implementasi API.
// <meta name="returjaga-api" content="http">    → backend sungguhan (produksi)
// <meta name="returjaga-api" content="fixture"> → data contoh di memori (pengembangan antarmuka)
import { httpApi } from './api-http.js';
import { fixtureApi } from './api-fixture.js';

const meta = document.querySelector('meta[name="returjaga-api"]');
const mode = (meta && meta.content) || 'http';

export const api = mode === 'fixture' ? fixtureApi : httpApi;
export { ApiError } from './errors.js';
