// Provas de endurance em equipe de 2027, de https://www.iracing.com/special-events/ (lido em 26/12/2026).
// de/ate: datas do evento. dur: horas (durEst quando o site não informa em horas).
// geo: posição e fuso do circuito, para o sol e o clima.
// volta (s), km e cons são estimativas de partida, não vêm do site.
{
  const L = 'https://s100.iracing.com/wp-content/uploads/', IMSA = 'GTP e Hypercar, LMP2, GT3', P = 'Porsche 911 GT3 R (992)';
  window.EVENTOS = [
    { id: 'daytona24', geo: { lat: 29.185, lon: -81.07, tz: 'America/New_York' }, nome: 'Daytona 24', de: '2027-01-22', ate: '2027-01-24', pista: 'Daytona', classes: IMSA, dur: 24, volta: 104, km: 5.73, carro: P, sim: '13:40', logo: '2025/12/iRSE-2026-Daytona-24-VCO-960x576.png' },
    { id: 'bathurst12', geo: { lat: -33.447, lon: 149.558, tz: 'Australia/Sydney' }, nome: 'Bathurst 12', de: '2027-02-26', ate: '2027-02-28', pista: 'Mount Panorama', classes: 'GT3', dur: 12, volta: 122, km: 6.21, carro: P, logo: '2026/12/iRSE-2027-Bathurst-12.png' },
    { id: 'sebring12', geo: { lat: 27.455, lon: -81.348, tz: 'America/New_York' }, nome: 'Sebring 12', de: '2027-03-26', ate: '2027-03-28', pista: 'Sebring', classes: IMSA, dur: 12, volta: 120, km: 6.02, carro: P, logo: '2025/12/iRSE-2026-Sebring-12-VCO.png' },
    { id: 'ohio', geo: { lat: 40.689, lon: -82.636, tz: 'America/New_York' }, nome: '1989 Grand Prix of Ohio', de: '2027-04-09', ate: '2027-04-10', pista: 'Mid-Ohio', classes: 'Nissan GTP, Audi 90', dur: 4, durEst: true, volta: 78, km: 3.63, carro: '', logo: '2026/12/iRSE-2027-GP-of-Ohio.png' },
    { id: 'texas8', geo: { lat: 30.133, lon: -97.641, tz: 'America/Chicago' }, nome: 'Texas 8 Hour', de: '2027-04-30', ate: '2027-05-02', pista: 'Circuit of the Americas', classes: 'GT3', dur: 8, volta: 127, km: 5.51, carro: P, logo: '2026/12/iRSE-2027-Texas-8-Hour.png' },
    { id: 'nurb24', geo: { lat: 50.336, lon: 6.947, tz: 'Europe/Berlin' }, nome: 'Nürburgring 24h', de: '2027-05-07', ate: '2027-05-09', pista: 'Nürburgring, traçado 24h', classes: 'GT3, Porsche Cup, GT4, TCR, MX-5', dur: 24, volta: 495, km: 25.38, carro: P, logo: '2025/12/iRSE-2026-Nurburgring-24H.png' },
    { id: 'thruxton', geo: { lat: 51.208, lon: -1.61, tz: 'Europe/London' }, nome: '4 Horas de Thruxton', de: '2027-06-04', ate: '2027-06-06', pista: 'Thruxton', classes: 'Carros de turismo', dur: 4, volta: 78, km: 3.79, carro: '', logo: '2025/12/iRSE-2026-4-Hours-at-Thruxton.png' },
    { id: 'glen6', geo: { lat: 42.337, lon: -76.927, tz: 'America/New_York' }, nome: 'Watkins Glen 6 Hour', de: '2027-06-18', ate: '2027-06-20', pista: 'Watkins Glen', classes: IMSA, dur: 6, volta: 105, km: 5.47, carro: P, logo: '2025/12/iRSE-2026-Watkis-Glen-6H-VCO.png' },
    { id: 'spa24', geo: { lat: 50.437, lon: 5.971, tz: 'Europe/Brussels' }, nome: 'Spa 24', de: '2027-07-09', ate: '2027-07-11', pista: 'Spa-Francorchamps', classes: 'GT3', dur: 24, volta: 138, km: 7, cons: 4.25, tanque: 103, carro: P, logo: '2025/12/iRSE-2026-SPA-24HR.png' },
    { id: 'road6', geo: { lat: 43.798, lon: -87.99, tz: 'America/Chicago' }, nome: '6 Horas de Road America', de: '2027-07-30', ate: '2027-08-01', pista: 'Road America', classes: IMSA, dur: 6, volta: 125, km: 6.51, carro: P, logo: '2025/12/iRSE-2026-6HRS-Road-America.png' },
    { id: 'hungaro', geo: { lat: 47.579, lon: 19.249, tz: 'Europe/Budapest' }, nome: 'Hungaroring 1000 km', de: '2027-08-13', ate: '2027-08-14', pista: 'Hungaroring', classes: 'HPD, GT1, GT2', dur: 6, durEst: true, volta: 96, km: 4.38, carro: '', logo: '2026/12/iRSE-2027-Hungaroring-1000km.png' },
    { id: 'suzuka', geo: { lat: 34.843, lon: 136.541, tz: 'Asia/Tokyo' }, nome: 'Suzuka 1000 km', de: '2027-08-27', ate: '2027-08-29', pista: 'Suzuka', classes: 'GT3', dur: 6, durEst: true, volta: 121, km: 5.81, carro: P, logo: '2026/12/iRSE-2027-Suzuka-1000km.png' },
    { id: 'silver24', geo: { lat: 52.071, lon: -1.016, tz: 'Europe/London' }, nome: 'Silverstone 24', de: '2027-09-17', ate: '2027-09-19', pista: 'Silverstone', classes: 'GT3, GT4', dur: 24, volta: 118, km: 5.89, carro: P, logo: '2026/12/iRSE-2027-Motorsport-UK-Silverstone-24hrs.png' },
    { id: 'petit', geo: { lat: 34.147, lon: -83.817, tz: 'America/New_York' }, nome: 'Petit Le Mans', de: '2027-10-01', ate: '2027-10-03', pista: 'Road Atlanta', classes: IMSA, dur: 10, volta: 80, km: 4.09, carro: P, logo: '2025/12/iRSE-2026-Petit-Le-Mans-VCO.png' },
    { id: 'bathurst1000', geo: { lat: -33.447, lon: 149.558, tz: 'Australia/Sydney' }, nome: 'Bathurst 1000', de: '2027-10-15', ate: '2027-10-17', pista: 'Mount Panorama', classes: 'Supercars', dur: 6.5, durEst: true, volta: 127, km: 6.21, carro: 'Supercar', logo: '2026/12/iRSE-2027-Bathurst-1000.png' },
    { id: 'cup992', nome: '992 Endurance Cup', de: '2027-11-26', ate: '2027-11-28', pista: 'Pista a confirmar', classes: 'Porsche Cup 992.2', dur: 12, volta: 115, km: 5.5, carro: 'Porsche 911 Cup (992.2)', logo: '2026/04/iRSE-2026-Creventic-992-Endurance-Cup.png' },
    { id: 'pcc', geo: { lat: 36.567, lon: -79.205, tz: 'America/New_York' }, nome: 'Production Car Challenge', de: '2027-12-10', ate: '2027-12-11', pista: 'Virginia International Raceway', classes: 'Production Car Challenge', dur: 4, volta: 160, km: 6.76, carro: '', logo: '2025/12/iRSE-2026-Production-Car-Challenge.png' }
  ].map(e => ({ ...e, logo: L + e.logo }));
}

// Endurances de temporada, do PDF oficial "Current iRacing Race Schedule" (2027 Season 1), enviado pelo Fábio em 27/12/2026.
// Regra do Fábio: só provas em equipe de 4 horas ou mais, e qualquer endurance em Nordschleife.
// Nesta temporada, só a Global Endurance Tour atende. GT Endurance (3h), IMSA Endurance (2h40) e Production Endurance (2h) ficam de fora,
// e o PDF não tem endurance em Nordschleife. Uma série nova entra em SERIES, e cada prova dela em uma linha.
// Uma prova por linha: o programa do Windows lê id, nome e pista daqui.
// sessoes: [dias depois de 'dia', hora GMT] em que a sessão abre. padrao: qual delas o cadastro sugere.
// dia: data da semana no PDF. simd: data e hora no simulador, também do PDF. volta (s), km, cons e tanque são estimativas.
window.TEMPORADA = { nome: 'Temporada 1 de 2027' };
window.SERIES = {
  get: { nome: 'Global Endurance', classes: 'GTP e Hypercar, LMP2, GT3', dur: 6, sessoes: [[0, 7], [0, 18], [1, 14]], padrao: 1, carro: 'Porsche 911 GT3 R (992)', inc: [35, 10, 255], obs: 'O iRacing exige pelo menos dois pilotos.' }
};
{
  // Posição e fuso de cada circuito, para o sol e o clima. A chave é o começo do campo pista
  const E = 'Europe/', A = 'America/', GEO = {
    'Paul Ricard': [43.251, 5.792, E + 'Paris'], 'Canadian Tire Motorsports Park': [44.054, -78.675, A + 'Toronto'], 'MotorLand Aragón': [41.078, -.206, E + 'Madrid'], 'Enzo e Dino Ferrari': [44.341, 11.713, E + 'Rome'], 'José Carlos Pace': [-23.701, -46.697, A + 'Sao_Paulo'], 'Spa-Francorchamps': [50.437, 5.971, E + 'Brussels'],
    'Nürburgring': [50.336, 6.947, E + 'Berlin']
  };
  const brasilia = t => new Date(t - 108e5).toISOString().slice(0, 10);
  window.EVENTOS.push(...[
    { id: 't27s1-get-1', dia: '2026-12-26', nome: 'Global Endurance: Paul Ricard', pista: 'Paul Ricard', simd: '2027-04-01T09:15', volta: 115, km: 5.79 },
    { id: 't27s1-get-2', dia: '2027-01-09', nome: 'Global Endurance: Canadian Tire', pista: 'Canadian Tire Motorsports Park', simd: '2027-04-01T13:45', volta: 77, km: 3.96 },
    { id: 't27s1-get-3', dia: '2027-01-23', nome: 'Global Endurance: Aragón', pista: 'MotorLand Aragón, traçado Outer', simd: '2027-04-01T09:35', volta: 105, km: 4.9 },
    { id: 't27s1-get-4', dia: '2027-02-06', nome: 'Global Endurance: Imola', pista: 'Enzo e Dino Ferrari, Imola', simd: '2027-02-06T12:55', volta: 102, km: 4.91 },
    { id: 't27s1-get-5', dia: '2027-02-20', nome: 'Global Endurance: Interlagos', pista: 'José Carlos Pace, Interlagos', simd: '2027-03-01T14:15', volta: 94, km: 4.31 },
    { id: 't27s1-get-6', dia: '2027-03-06', nome: 'Global Endurance: Spa', pista: 'Spa-Francorchamps', simd: '2027-03-06T09:45', volta: 138, km: 7 }
  ].map(e => {
    const serie = e.id.split('-')[1], s = window.SERIES[serie], g = GEO[e.pista.split(',')[0]], sessoes = s.sessoes.map(([d, h]) => Date.parse(e.dia + 'T00:00Z') + (d * 24 + h) * 36e5);
    return { ...e, tipo: 'temporada', serie, serieNome: s.nome, classes: s.classes, dur: s.dur, carro: s.carro, inc: s.inc, obs: s.obs, tanque: s.tanque, ...(s.cons ? { cons: +(e.km * s.cons).toFixed(2) } : {}), padrao: s.padrao, sessoes, de: brasilia(sessoes[0]), ate: brasilia(sessoes.at(-1)), geo: g && { lat: g[0], lon: g[1], tz: g[2] } };
  }).sort((a, b) => a.sessoes[0] - b.sessoes[0]));
}
