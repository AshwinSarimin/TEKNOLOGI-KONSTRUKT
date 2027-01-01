/**
 * The Azure name a Key Vault or Storage Account request gets. It mirrors
 * `azureCandidate` in promises/keyvault and promises/storage-account
 * (workflows/resource/configure/azure_name.go): the name is the same for the same
 * kind, application name and environment, so the form can show it before
 * the request is sent. A request that already holds its name keeps it.
 */

const TWO_32 = 4294967296;

function firstPrimes(count: number): number[] {
  const found: number[] = [];
  for (let n = 2; found.length < count; n++) {
    if (found.every(p => n % p !== 0)) found.push(n);
  }
  return found;
}

const fraction = (x: number): number => Math.floor((x - Math.floor(x)) * TWO_32) >>> 0;
const PRIMES = firstPrimes(64);
// SHA-256 constants: fractional parts of the cube roots (round constants) and
// square roots (start values) of the first primes.
const K = PRIMES.map(p => fraction(Math.cbrt(p)));
const H0 = PRIMES.slice(0, 8).map(p => fraction(Math.sqrt(p)));

const rotr = (x: number, n: number): number => (x >>> n) | (x << (32 - n));

/** SHA-256 of the UTF-8 bytes of `message`, as 64 hex characters. */
export function sha256Hex(message: string): string {
  const bytes = new TextEncoder().encode(message);
  const padded = new Uint8Array(((bytes.length + 9 + 63) >> 6) << 6);
  padded.set(bytes);
  padded[bytes.length] = 0x80;
  const view = new DataView(padded.buffer);
  const bitLength = bytes.length * 8;
  view.setUint32(padded.length - 8, Math.floor(bitLength / TWO_32));
  view.setUint32(padded.length - 4, bitLength >>> 0);

  const h = H0.slice();
  const w = new Array<number>(64);
  for (let offset = 0; offset < padded.length; offset += 64) {
    for (let i = 0; i < 16; i++) w[i] = view.getUint32(offset + i * 4);
    for (let i = 16; i < 64; i++) {
      const s0 = rotr(w[i - 15], 7) ^ rotr(w[i - 15], 18) ^ (w[i - 15] >>> 3);
      const s1 = rotr(w[i - 2], 17) ^ rotr(w[i - 2], 19) ^ (w[i - 2] >>> 10);
      w[i] = (w[i - 16] + s0 + w[i - 7] + s1) >>> 0;
    }
    let [a, b, c, d, e, f, g, hh] = h;
    for (let i = 0; i < 64; i++) {
      const t1 = (hh + (rotr(e, 6) ^ rotr(e, 11) ^ rotr(e, 25)) + ((e & f) ^ (~e & g)) + K[i] + w[i]) >>> 0;
      const t2 = ((rotr(a, 2) ^ rotr(a, 13) ^ rotr(a, 22)) + ((a & b) ^ (a & c) ^ (b & c))) >>> 0;
      hh = g;
      g = f;
      f = e;
      e = (d + t1) >>> 0;
      d = c;
      c = b;
      b = a;
      a = (t1 + t2) >>> 0;
    }
    [a, b, c, d, e, f, g, hh].forEach((v, i) => {
      h[i] = (h[i] + v) >>> 0;
    });
  }
  return h.map(v => v.toString(16).padStart(8, '0')).join('');
}

export type AzureNameKind = 'keyvault' | 'storage';

const clean = (s: string): string => s.toLowerCase().replace(/[^a-z0-9]/g, '');

/** `kv<app, 9>` + environment + 10 hex, or `tek<app, 6>` + environment + 10 hex + `sa`. */
export function azureName(kind: AzureNameKind, appName: string, environment: string): string {
  const stem = clean(appName).slice(0, kind === 'storage' ? 6 : 9);
  const digest = sha256Hex(`v2\u0000${kind}\u0000${appName}\u0000${environment}`).slice(0, 10);
  return kind === 'storage'
    ? `tek${stem}${clean(environment)}${digest}sa`
    : `kv${stem}${clean(environment)}${digest}`;
}
