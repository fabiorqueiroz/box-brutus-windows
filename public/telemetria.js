// Traçado de uma volta: formato gravado no banco e leitura de arquivos .ibt (iRacing) e CSV (Garage 61 e parecidos).
// Sem acesso à página, para poder ser testado sozinho. O programa do Windows grava no mesmo formato (programa/tracado.go).
(function (g) {
  const AB = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_', VAL = Object.fromEntries([...AB].map((c, i) => [c, i]));
  const PASSO = 10, MAX = 12, TAU = 2 * Math.PI; // metros entre pontos; voltas guardadas por pista, carro e condição
  const pontos = comp => Math.max(50, Math.min(2600, Math.round(comp / PASSO)));
  const num = (v, n) => { let s = ''; v = Math.max(0, Math.min(64 ** n - 1, Math.round(v))); for (; n--; v = Math.floor(v / 64)) s = AB[v % 64] + s; return s; };
  const le = (s, i, n) => { let v = 0; for (; n--; i++) v = v * 64 + (VAL[s[i]] ?? 0); return v; };

  /* Cada ponto usa 10 letras: tempo desde a linha (3, em 5 ms), velocidade (2, em 0,1 km/h), freio (1) e acelerador (1) de 0 a 63,
     marcha mais um (1) e volante em graus mais 2048 (2). O rumo do carro, para desenhar a pista, vai uma vez só, com 2 letras por ponto. */
  function codifica(c) {
    let d = ''; for (let i = 0; i < c.t.length; i++) d += num(c.t[i] * 200, 3) + num(c.v[i] * 10, 2) + num(c.f[i] * 63, 1) + num(c.a[i] * 63, 1) + num(c.m[i] + 1, 1) + num(c.d[i] + 2048, 2); return d;
  }
  function decodifica(d) {
    const n = Math.floor(d.length / 10), c = { t: [], v: [], f: [], a: [], m: [], d: [] };
    for (let i = 0; i < n; i++) { const p = i * 10; c.t.push(le(d, p, 3) / 200); c.v.push(le(d, p + 3, 2) / 10); c.f.push(le(d, p + 5, 1) / 63); c.a.push(le(d, p + 6, 1) / 63); c.m.push(le(d, p + 7, 1) - 1); c.d.push(le(d, p + 8, 2) - 2048); }
    return c;
  }
  const codRumo = r => r.map(x => num(((x % TAU + TAU) % TAU) / TAU * 4096 % 4096, 2)).join('');
  const leRumo = s => Array.from({ length: Math.floor((s || '').length / 2) }, (_, i) => le(s, i * 2, 2) / 4096 * TAU);

  // Leituras seguidas (p de 0 a 1, com a última antes da linha e a primeira depois dela) viram n pontos por distância
  function reamostra(s, n) {
    const o = { t: [], v: [], f: [], a: [], m: [], d: [], r: [] }; let k = 0;
    const em = p => { while (k < s.p.length - 2 && s.p[k + 1] <= p) k++; const w = s.p[k + 1] - s.p[k]; return w > 0 ? Math.max(0, Math.min(1, (p - s.p[k]) / w)) : 0; };
    const x = (c, w) => s[c][k] + (s[c][k + 1] - s[c][k]) * w, w0 = em(0), t0 = x('t', w0);
    for (let i = 0; i < n; i++) {
      const w = em(i / n); for (const c of ['t', 'v', 'f', 'a', 'd']) o[c].push(x(c, w)); o.t[i] -= t0; o.m.push(s.m[w < .5 ? k : k + 1]);
      if (s.r) o.r.push(s.r[w < .5 ? k : k + 1]);
    }
    const w = em(1); return { c: o, t: x('t', w) - t0 };
  }

  // Junta voltas novas às guardadas: fica a melhor e as mais recentes. A mesma volta pode vir do .ibt e do programa do Windows, com relógios quase iguais
  function junta(velhas, novas) {
    const vi = [], l = [...novas, ...velhas].filter(v => !vi.some(q => Math.abs(q - v.q) < 5000) && vi.push(v.q)).sort((a, b) => b.q - a.q); if (l.length <= MAX) return l;
    const m = l.reduce((a, b) => b.t < a.t ? b : a), r = l.slice(0, MAX); return r.includes(m) ? r : [...r.slice(0, MAX - 1), m];
  }

  /* ---------- .ibt: a telemetria que o próprio iRacing grava em Documentos\iRacing\telemetry ---------- */
  const TAM = { 0: 1, 1: 1, 2: 4, 3: 4, 4: 4, 5: 8 };
  const texto = b => { try { return new TextDecoder('utf-8', { fatal: true }).decode(b); } catch { return new TextDecoder('windows-1252').decode(b); } };
  function sessao(y) {
    const um = k => (y.match(new RegExp('^[ \\t]*' + k + ':[ \\t]*(.*?)[ \\t\\r]*$', 'm')) || [])[1]?.replace(/^"(.*)"$/, '$1') || '';
    const eu = um('DriverCarIdx'), ds = y.slice(Math.max(0, y.indexOf('\n Drivers:'))).split(/^[ \t]*- (?=CarIdx:)/m).find(b => new RegExp(`^CarIdx:[ \\t]*${eu}[ \\t\\r]*$`, 'm').test(b)) || '', dele = k => (ds.match(new RegExp('^[ \\t]*' + k + ':[ \\t]*(.*?)[ \\t\\r]*$', 'm')) || [])[1]?.replace(/^"(.*)"$/, '$1') || '';
    const cfg = um('TrackConfigName');
    return { pistaId: +um('TrackID') || 0, pista: (um('TrackDisplayName') + (cfg ? ` (${cfg})` : '')).slice(0, 80), comp: parseFloat(um('TrackLength')) * 1000 || 0, carroId: +dele('CarID') || 0, carro: dele('CarScreenName').slice(0, 80), cliente: um('DriverUserID') };
  }
  // f: File ou Blob. Lê aos pedaços e devolve só as voltas limpas; o arquivo nunca sai do computador
  async function leIbt(f, anda = () => {}) {
    const parte = async (a, b) => new DataView(await f.slice(a, b).arrayBuffer()), erro = () => { throw Error('Este arquivo não parece uma telemetria do iRacing (.ibt).'); };
    if (f.size < 144) erro(); const h = await parte(0, 144), i32 = p => h.getInt32(p, true), taxa = i32(8), nv = i32(24), larg = i32(36), ini = i32(52);
    if (i32(0) < 1 || i32(0) > 9 || nv < 1 || nv > 5000 || larg < 1 || larg > 1e5 || ini < 144 || ini >= f.size) erro();
    const vh = await parte(i32(28), i32(28) + nv * 144), vs = {}; if (vh.byteLength < nv * 144) erro();
    for (let i = 0; i < nv; i++) { const p = i * 144; vs[texto(new Uint8Array(vh.buffer, p + 16, 32)).split('\0')[0]] = [vh.getInt32(p, true), vh.getInt32(p + 4, true)]; }
    for (const k of ['Speed', 'Throttle', 'Brake', 'LapDistPct', 'SessionTime']) if (!vs[k] || vs[k][1] + TAM[vs[k][0]] > larg) erro();
    const s = sessao(texto(new Uint8Array((await parte(i32(20), i32(20) + i32(16))).buffer)).split('\0')[0]);
    if (!s.pistaId || !s.carroId || !(s.comp > 100)) throw Error('O arquivo não informa a pista ou o carro.');
    const n = pontos(s.comp), total = Math.floor((f.size - ini) / larg), por = Math.max(1, Math.floor(8e6 / larg)), base = Number(h.getBigInt64(112, true)) * 1000, voltas = []; let ant = null, c = null, seq = 0;
    const abre = () => ({ p: [], t: [], v: [], f: [], a: [], m: [], d: [], r: [], ok: true });
    const poe = (c, x, p) => { c.p.push(p); c.t.push(x.t); c.v.push(x.v); c.f.push(x.f); c.a.push(x.a); c.m.push(x.m); c.d.push(x.d); c.r.push(x.r); };
    for (let i = 0; i < total; i += por) {
      const d = await parte(ini + i * larg, ini + Math.min(total, i + por) * larg); anda(i / total);
      for (let o = 0; o + larg <= d.byteLength; o += larg) {
        const q = k => { const e = vs[k]; if (!e) return undefined; const p = o + e[1]; return e[0] === 4 ? d.getFloat32(p, true) : e[0] === 5 ? d.getFloat64(p, true) : e[0] < 2 ? d.getUint8(p) : d.getInt32(p, true); };
        const x = { t: q('SessionTime'), p: q('LapDistPct'), v: q('Speed') * 3.6, f: q('Brake'), a: q('Throttle'), m: q('Gear') || 0, d: (q('SteeringWheelAngle') || 0) * 360 / TAU, l: q('FuelLevel') || 0, inc: q('PlayerCarMyIncidentCount') ?? 0, tp: q('TrackTempCrew') ?? q('TrackTemp'), ta: q('AirTemp'), sol: q('SolarAltitude'), ch: q('WeatherDeclaredWet') || (q('TrackWetness') || 0) >= 3, fora: q('IsOnTrack') === 0 || q('OnPitRoad') === 1 };
        x.r = (vs.YawNorth ? TAU / 4 - q('YawNorth') : q('Yaw') || 0) + Math.atan2(q('VelocityY') || 0, q('VelocityX') || 0);
        const a = ant; ant = x; if (!a || !(x.p >= 0)) { c = null; continue; }
        const dt = x.t - a.t, dp = x.p - a.p;
        if (dt < 0 || dt > 1) { c = null; continue; }
        if (dp < -.5 && a.p > .9 && x.p < .1) { // cruzou a linha
          if (c) { poe(c, x, 1 + x.p); if (c.ok && !x.fora && x.inc === c.inc) { const R = reamostra(c, n); if (R.t > 10 && R.t < 1200) voltas.push({ v: { q: Math.round(base + (x.t - h.getFloat64(120, true)) * 1000), t: +R.t.toFixed(3), l: +c.l.toFixed(1), tp: +(x.tp || 0).toFixed(1), ta: +(x.ta || 0).toFixed(1), d: codifica(R.c) }, cond: x.ch ? 'chuva' : x.sol < 0 ? 'noite' : 'dia', rumo: codRumo(R.c.r) }); } seq++; }
          c = abre(); c.inc = x.inc; c.l = x.l; c.ok = !x.fora && !a.fora; poe(c, a, a.p - 1); poe(c, x, x.p); continue;
        }
        if (!c) continue;
        if (Math.abs(dp) > .1 || x.fora || x.l > a.l + .05) c.ok = false;
        if (c.ok && x.p > c.p[c.p.length - 1]) poe(c, x, x.p);
      }
    }
    return { ...s, n, voltas, vistas: seq, taxa };
  }

  /* ---------- .blap: a melhor volta que o iRacing guarda em Documentos\iRacing\lapfiles, também entregue em pacotes de setup ----------
     O iRacing não documenta o formato. Isto vale para a versão 3 e confere tudo o que dá: se algo não bater, recusa em vez de adivinhar.
     Cabeçalho até 1472 (conta em 12, carro em 140, tempo da volta em 1460, setores em 1468), 32 bytes por setor e 28 por ponto, um a cada 2 m.
     A marcha vem somada de um: 0 é ré e 1 é neutro (conferido com o .ibt da mesma volta). */
  function leBlap(buf) {
    const d = new DataView(buf), f = p => d.getFloat32(p, true), u = p => d.getUint32(p, true), erro = () => { throw Error('Não reconheci este .blap. O iRacing pode ter mudado o formato; envie um .ibt ou CSV.'); };
    if (buf.byteLength < 2000 || d.getUint32(0) !== 0x424C4150 || u(4) !== 3) erro();
    const ns = u(1468), total = f(1460); if (ns < 1 || ns > 30 || !(total > 10 && total < 1200)) erro();
    const s = { p: [], t: [], v: [], f: [], a: [], m: [], d: [], r: [] }, m = []; let o = 1472 + ns * 32, t0 = 0, fim = 0;
    for (let k = 0; k < ns; k++) {
      const q = 1472 + k * 32, a = f(q), b = f(q + 4), n = u(q + 8), dur = f(q + 24); if (Math.abs(a - fim) > 1 || !(b > a) || b > 30000 || n < 10 || n > 20000 || o + n * 28 > buf.byteLength || !(dur > 0)) erro();
      for (let i = 0; i < n; i++, o += 28) { const t = f(o), x = a + (b - a) * i / (n - 1); if (!(t >= 0 && t <= dur + .01)) erro(); if (i === 0 && k) continue; if (m.length && t0 + t <= s.t[s.t.length - 1]) erro(); m.push(x); s.t.push(t0 + t); s.r.push(f(o + 8)); s.a.push(d.getUint8(o + 24) / 255); s.f.push(d.getUint8(o + 25) / 255); const g = d.getUint8(o + 27); s.m.push(g > 9 ? 0 : g - 1); s.d.push(0); }
      t0 += dur; fim = b;
    }
    if (Math.abs(t0 - total) > .05 || o !== buf.byteLength) erro();
    const z = m.length - 1; s.p = m.map(x => x / fim); for (let i = 0; i <= z; i++) { const a = Math.max(0, i - 2), b = Math.min(z, i + 2); s.v.push((m[b] - m[a]) / (s.t[b] - s.t[a]) * 3.6); }
    const n = pontos(fim), R = reamostra(s, n); return { cliente: String(u(12)), carroId: u(140), comp: fim, t: +total.toFixed(3), c: R.c };
  }

  /* ---------- CSV de uma volta ---------- */
  const NOMES = { p: ['lapdistpct', 'lapdistancepct', 'distpct', 'lap distance %', 'lapdistancepercentage'], dist: ['lapdist', 'distance', 'lap distance', 'dist', 'distance (m)'], t: ['time', 'laptime', 'sessiontime', 'elapsedtime', 'time (s)'], v: ['speed', 'ground speed', 'speed (km/h)', 'speed (m/s)', 'speedkmh'], f: ['brake', 'brake pos', 'brakepedal', 'brake (%)'], a: ['throttle', 'throttle pos', 'throttle (%)'], m: ['gear'], d: ['steeringwheelangle', 'steering', 'steered angle', 'steer'] };
  // ref: { comp, n } da pista escolhida pelo piloto, porque o CSV não informa a pista de forma confiável
  function leCsv(txt, ref, nome = '') {
    const ls = txt.replace(/^\uFEFF/, '').split(/\r?\n/).filter(l => l.trim()), sep = [';', '\t', ','].find(x => (ls.find(l => /speed/i.test(l)) || '').includes(x)) || ',';
    const corta = l => l.split(sep).map(x => x.trim().replace(/^"|"$/g, '')), ic = ls.findIndex(l => { const c = corta(l).map(x => x.toLowerCase()); return NOMES.v.some(k => c.includes(k)) && NOMES.f.some(k => c.includes(k)); });
    if (ic < 0) throw Error('Não achei as colunas de velocidade e freio neste CSV.');
    const cab = corta(ls[ic]).map(x => x.toLowerCase()), col = k => NOMES[k].map(x => cab.indexOf(x)).find(i => i >= 0) ?? -1, ix = Object.fromEntries(Object.keys(NOMES).map(k => [k, col(k)]));
    if (ix.a < 0 || ix.p < 0 && ix.dist < 0) throw Error('O CSV precisa ter acelerador e a posição na volta (LapDistPct ou distância).');
    const nn = x => sep === ',' ? +x : +String(x).replace(',', '.'), rs = ls.slice(ic + 1).map(corta).filter(r => isFinite(parseFloat(r[ix.v])) && r[ix.v] !== ''), pega = k => ix[k] < 0 ? null : rs.map(r => nn(r[ix[k]]) || 0);
    if (rs.length < 100) throw Error('O CSV tem poucos pontos para uma volta.');
    const mx = a => a.reduce((m, x) => Math.max(m, x), -Infinity); let v = pega('v'), f = pega('f'), a = pega('a'), d = pega('d') || v.map(() => 0), p = pega('p'), t = pega('t');
    if (mx(v) < 115) v = v.map(x => x * 3.6); if (mx(f) > 1.5) f = f.map(x => x / 100); if (mx(a) > 1.5) a = a.map(x => x / 100); if (mx(d.map(Math.abs)) < 13) d = d.map(x => x * 360 / TAU);
    if (p) { if (mx(p) > 1.5) p = p.map(x => x / 100); } else { const q = pega('dist'), M = mx(q), k = M < 100 ? 1000 : 1; if (Math.abs(M * k / ref.comp - 1) > .05) throw Error('O comprimento da volta no CSV não bate com esta pista.'); p = q.map(x => x / M); }
    const s = { p: [], t: [], v: [], f: [], a: [], m: [], d: [] }, m = pega('m') || v.map(() => 0); let u = -1, i0 = 0; while (i0 < p.length && p[i0] > .5) i0++; // pontos de antes da linha
    for (let i = i0; i < p.length; i++) { if (p[i] < u - .5) break; if (p[i] <= u) continue; u = p[i]; s.p.push(p[i]); s.v.push(v[i]); s.f.push(Math.max(0, f[i])); s.a.push(Math.max(0, a[i])); s.m.push(m[i]); s.d.push(d[i]); s.t.push(t ? t[i] : i / 60); }
    if (s.p.length < 100 || s.p[0] > .02 || u < .98) throw Error('O CSV não tem uma volta completa.');
    // Confere o relógio pela velocidade: tempo = distância / velocidade. Sem coluna de tempo, supõe 60 leituras por segundo
    const it = [0]; for (let i = 1; i < s.p.length; i++) it.push(it[i - 1] + (s.p[i] - s.p[i - 1]) * ref.comp / (Math.max(5, (s.v[i] + s.v[i - 1]) / 2) / 3.6));
    const dur = s.t[s.t.length - 1] - s.t[0], fim = it[it.length - 1]; if (!(Math.abs(dur / fim - 1) < .03)) { if (t && ix.p < 0) throw Error('Os tempos do CSV não batem com a velocidade.'); s.t = it; }
    const z = s.p.length - 1, extra = (x, y) => (y * ref.comp) / (Math.max(5, x) / 3.6);
    if (s.p[0] > 0) { s.p.unshift(0); s.t.unshift(s.t[0] - extra(s.v[0], s.p[1])); for (const k of ['v', 'f', 'a', 'm', 'd']) s[k].unshift(s[k][0]); }
    if (u < 1) { const e = s.p.length - 1; s.t.push(s.t[e] + extra(s.v[e], 1 - u)); s.p.push(1); for (const k of ['v', 'f', 'a', 'm', 'd']) s[k].push(s[k][e]); }
    const R = reamostra(s, ref.n); if (!(R.t > 10 && R.t < 1200) || !z) throw Error('O tempo desta volta não faz sentido.');
    // O Garage 61 põe o tempo oficial no nome do arquivo. Aceita só se confirmar o calculado
    const of = [...nome.matchAll(/(?<!\d)(\d{1,2})[.:_-](\d{2})[.:_-](\d{3})(?!\d)/g)].map(x => +x[1] * 60 + +x[2] + +x[3] / 1000).find(x => Math.abs(x / R.t - 1) < .02);
    if (of) { const k = of / R.t; R.c.t = R.c.t.map(x => x * k); R.t = of; }
    return { t: +R.t.toFixed(3), d: codifica(R.c) };
  }
  // Mesma pista? Compara o desenho da velocidade ao longo da volta. 1 é igual
  function parecida(a, b) {
    const n = 200, x = c => Array.from({ length: n }, (_, i) => c.v[Math.floor(i * c.v.length / n)]), p = x(a), q = x(b), m = l => l.reduce((s, y) => s + y, 0) / n, mp = m(p), mq = m(q); let s = 0, sp = 0, sq = 0;
    for (let i = 0; i < n; i++) { s += (p[i] - mp) * (q[i] - mq); sp += (p[i] - mp) ** 2; sq += (q[i] - mq) ** 2; } return sp && sq ? s / Math.sqrt(sp * sq) : 0;
  }
  const T = { PASSO, MAX, pontos, codifica, decodifica, codRumo, leRumo, reamostra, junta, leIbt, leCsv, leBlap, parecida, sessao };
  if (typeof module !== 'undefined') module.exports = T; else g.Telemetria = T;
})(globalThis);
