// Rhine M11 图标方案 v2：R 改用真正的衬线斜体字形，保留「R.」+ 橙点的品牌概念，整体转浅色。
document.querySelector('header').innerHTML = `
  <h1>Rhine M11 图标方案 v2</h1>
  <p>这一版不再手画 R，改用衬线斜体字形，保留原图标「R + 橙点」（像「R.」）的概念，整体转向浅色、暖色。<br>
  每一行从左到右依次是：大图、浅色壁纸桌面、深色壁纸桌面、浅色任务栏、深色任务栏、安装器暖光首屏、32 / 24 / 16px。第一行是现在的图标，作为参照。</p>
  <div id="fonts" style="margin:12px 0 4px;display:flex;gap:6px;flex-wrap:wrap;font-size:12.5px;align-items:center">
    <span style="color:#888;margin-right:4px">R 的字体：</span></div>`;

const FONTS = [
  ['Georgia', 'Georgia'],
  ['Cambria', 'Cambria'],
  ['Palatino Linotype', 'Palatino'],
  ['Constantia', 'Constantia'],
  ['Times New Roman', 'Times'],
];
let font = FONTS[0][0];

const DEFS = `<defs>
<linearGradient id="paper" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#FFFCF8"/><stop offset="1" stop-color="#F3EADF"/></linearGradient>
<linearGradient id="glow" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#FFE1CF"/><stop offset=".55" stop-color="#FFF3EA"/><stop offset="1" stop-color="#FFFBF7"/></linearGradient>
<linearGradient id="orange" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#FF9A6C"/><stop offset="1" stop-color="#FF5531"/></linearGradient>
<radialGradient id="sheen" cx=".3" cy=".25" r=".9"><stop offset="0" stop-color="#fff" stop-opacity=".35"/><stop offset=".6" stop-color="#fff" stop-opacity="0"/></radialGradient>
</defs>`;

const R = (o) => `<text x="${o.x ?? 46}" y="${o.y ?? 75}" text-anchor="middle" font-family="${font}" font-style="italic" font-weight="${o.weight ?? 700}"
  font-size="${o.size ?? 72}" fill="${o.fill}" ${o.stroke ? `stroke="${o.stroke}" stroke-width="${o.sw}" stroke-linejoin="round"` : ''}>R</text>`;
const frame = (bg, inner, border) => `<rect width="100" height="100" rx="22" fill="${bg}"/>${inner}
  ${border ? '<rect x=".75" y=".75" width="98.5" height="98.5" rx="21.5" fill="none" stroke="#5A3A2A" stroke-opacity=".10" stroke-width="1.5"/>' : ''}`;

const V = [
  { id: 'now', name: '现状', desc: '黑底、细线描边 R、橙点。桌面上显得又暗又重，小尺寸下线条看不清。',
    draw: (s) => frame('#1B1B1D', R({ fill: 'none', stroke: '#EDEBE7', sw: s < 40 ? 2.4 : 1, weight: 400 }) + '<circle cx="80" cy="73" r="5.5" fill="#FF6A3D"/>') },

  { id: 'paper', name: '1 · 纸白', desc: '米白纸色底，近黑的实心衬线 R，右下角一颗橙点。最接近「把原图标反成浅色」，安静、耐看。',
    draw: () => frame('url(#paper)', R({ fill: '#1E1B1A' }) + '<circle cx="80" cy="73" r="6.5" fill="url(#orange)"/>', true) },

  { id: 'glow', name: '2 · 暖光', desc: '底色直接用安装器的暖光渐变（顶部淡橙到米白），R 用深棕而不是纯黑，整体更柔和，和安装器连成一套。',
    draw: () => frame('url(#glow)', R({ fill: '#3A2A24' }) + '<circle cx="80" cy="73" r="6.5" fill="url(#orange)"/>', true) },

  { id: 'outline', name: '3 · 描边保留', desc: '保留原图标的描边 R，但换到米白底、线条加粗、改成深色。48px 以下自动改成实心，避免小尺寸看不清。',
    draw: (s) => frame('url(#paper)', (s < 40 ? R({ fill: '#1E1B1A' }) : R({ fill: 'none', stroke: '#1E1B1A', sw: 2.6 })) + '<circle cx="80" cy="73" r="6.5" fill="url(#orange)"/>', true) },

  { id: 'sun', name: '4 · 橙日', desc: '米白底上一轮橙色圆（可以理解成落日或唱片），白色 R 压在圆上。色块大，小尺寸最好认，像网易云那样一眼能找到。',
    draw: () => frame('url(#paper)', '<circle cx="50" cy="50" r="33" fill="url(#orange)"/><circle cx="50" cy="50" r="33" fill="url(#sheen)"/>' +
      R({ fill: '#FFFFFF', x: 48, y: 69, size: 50 }) + '<circle cx="66.5" cy="66" r="4" fill="#FFE7D9"/>', true) },

  { id: 'peach', name: '5 · 蜜桃', desc: '整块浅橙渐变底，白色 R，深色小点。比满版亮橙柔和很多，又比米白底在桌面上更显眼。',
    draw: () => frame('url(#orange)', '<rect width="100" height="100" rx="22" fill="url(#sheen)"/>' + R({ fill: '#FFFFFF' }) + '<circle cx="80" cy="73" r="6.5" fill="#2A1E1A"/>') },
];

const icon = (v, size) => `<svg width="${size}" height="${size}" viewBox="0 0 100 100">${DEFS}${v.draw(size)}</svg>`;
const fake = (c, txt = '') => `<svg width="48" height="48" viewBox="0 0 100 100"><rect width="100" height="100" rx="22" fill="${c}"/>${txt}</svg>`;

function row(v) {
  const desk = (c) => `<div class="desk ${c}">
      <div class="di">${fake('#F3E3D3')}Cloudy</div>
      <div class="di">${icon(v, 48)}Rhine M11</div>
      <div class="di">${fake('#1a1a1a')}G HUB</div></div>`;
  const task = (c) => `<div class="task ${c}"><div class="bar"><span class="o"></span><span class="q"></span>${icon(v, 24)}</div></div>`;
  return `<div class="row" data-id="${v.id}">
    <div class="name"><h2>${v.name}</h2><p>${v.desc}</p>${v.id === 'now' ? '' : '<button>选这个</button>'}</div>
    <div class="scenes">
      <div class="cap"><div class="big">${icon(v, 128)}</div><div class="lbl">128px</div></div>
      <div class="cap">${desk('l')}<div class="lbl">浅色壁纸</div></div>
      <div class="cap">${desk('d')}<div class="lbl">深色壁纸</div></div>
      <div class="cap">${task('l')}<div class="lbl">浅色任务栏</div></div>
      <div class="cap">${task('d')}<div class="lbl">深色任务栏</div></div>
      <div class="cap"><div class="inst">${icon(v, 56)}<b>Rhine M11</b><i></i></div><div class="lbl">安装器首屏</div></div>
      <div class="cap"><div class="sizes">
        <div>${icon(v, 32)}${icon(v, 24)}${icon(v, 16)}</div>
        <div class="dk">${icon(v, 32)}${icon(v, 24)}${icon(v, 16)}</div></div><div class="lbl">32 / 24 / 16px</div></div>
    </div></div>`;
}

let picked = null;
function render() {
  document.getElementById('list').innerHTML = V.map(row).join('');
  if (picked) document.querySelector(`.row[data-id="${picked}"]`)?.classList.add('pick');
  document.getElementById('fonts').querySelectorAll('button').forEach((b) => {
    const on = b.dataset.f === font;
    b.style.background = on ? '#2B2A2E' : '#fff';
    b.style.color = on ? '#fff' : '#333';
  });
}

const fontBar = document.getElementById('fonts');
FONTS.forEach(([f, label]) => {
  const b = document.createElement('button');
  b.dataset.f = f;
  b.textContent = label;
  b.style.cssText = `border:1px solid #DDD;border-radius:14px;padding:4px 12px;cursor:pointer;font:italic 700 13px "${f}",serif`;
  fontBar.appendChild(b);
});

document.addEventListener('click', (e) => {
  const fb = e.target.closest('#fonts button');
  if (fb) { font = fb.dataset.f; render(); return; }
  const b = e.target.closest('.name button');
  if (!b) return;
  const id = b.closest('.row').dataset.id;
  picked = picked === id ? null : id;
  render();
});

render();
