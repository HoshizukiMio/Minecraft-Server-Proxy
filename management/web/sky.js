// A small, deterministic pixel landscape. Drawn only when the viewport changes.
function landscape() {
  const canvas = document.getElementById("sky"),
    c = canvas.getContext("2d");
  const H = 320,
    W = (canvas.width = Math.ceil((H * innerWidth) / innerHeight));
  canvas.height = H;
  let seed = 380;
  function r() {
    seed = (seed * 16807) % 2147483647;
    return seed / 2147483647;
  }
  function rect(x, y, w, h, color) {
    c.fillStyle = color;
    c.fillRect(Math.floor(x), Math.floor(y), Math.ceil(w), Math.ceil(h));
  }
  function grad(y, h, colors) {
    const g = c.createLinearGradient(0, y, 0, y + h);
    colors.forEach((v, i) => g.addColorStop(i / (colors.length - 1), v));
    rect(0, y, W, h, g);
  }
  function glow(x, y, size, color) {
    const g = c.createRadialGradient(x, y, 0, x, y, size);
    g.addColorStop(0, color);
    g.addColorStop(1, "transparent");
    rect(x - size, y - size, size * 2, size * 2, g);
  }
  grad(0, 224, ["#0a1949", "#274f98", "#686ac2", "#ca83c7", "#ffab9b", "#ffcf9f"]);
  const moon = W * (W < 320 ? 0.78 : 0.786),
    my = W < 320 ? 40 : 76;
  glow(moon, my, 102, "#ffbcd279");
  for (let i = 0; i < W * 0.95; i++) {
    let x = r() * W,
      y = r() * 145;
    rect(x, y, 1, 1, "rgba(230,249,255," + (0.25 + r() * 0.7) + ")");
    if (i % 29 === 1) {
      rect(x - 1, y, 3, 1, "#daedffb0");
      rect(x, y - 2, 1, 5, "#daedffb0");
      glow(x, y, 5, "#a3dcff66");
    }
  }
  for (let j = -16; j <= 16; j++) {
    let d = Math.round(Math.sqrt(265 - j * j));
    rect(moon - d, my + j, 2 * d, 1, "#fff5da");
  }
  for (let i = 0; i < W * 0.085; i++) {
    const x = r() * W,
      y = 80 + r() * 110,
      w = r() * 60 + 12;
    for (let k = 0; k < 9; k++) {
      let a = x + r() * w - w / 2,
        b = y + Math.floor(r() * 5) * 2,
        len = 4 + r() * w * 0.76;
      rect(a, b, len, 2, "#ffa2c13d");
      rect(a, b + 2, len, 1, "#ffd59d59");
    }
  }
  const pine = (x, y, h, color, shade) => {
    rect(x - 1, y - h, 2, h, color);
    for (let j = 0; j < 6; j++) {
      const d = Math.max(1, Math.floor(h * (0.05 + j * 0.029))),
        top = y - h + h * (0.09 + j * 0.126);
      rect(x - d, top, 2 * d + 1, h * 0.105, color);
      rect(x - d - 1, top + h * 0.06, 2 * d + 3, h * 0.052, color);
      rect(x - d, top, d, 1, shade);
    }
  };
  function ridge(layer, base, amp, fill, top) {
    let drift = 0;
    for (let x = 0; x < W + 3; x += 3) {
      drift = Math.max(-6, Math.min(6, drift + (r() - 0.5) * 4));
      const n =
        Math.sin(x * 0.031 + layer * 3) + 0.38 * Math.sin(x * 0.073 + layer) + 0.22 * Math.sin(x * 0.16);
      const y = 2 * Math.floor((base + amp * n + drift + 20 * Math.sin((x / W) * Math.PI)) / 2);
      rect(x, y, 3, 260 - y, fill);
      rect(x, y, 3, 2, top);
      if (layer > 1 && r() < 0.5) pine(x, y + 3, 6 + r() * 12, fill, top);
    }
  }
  ridge(0, 160, 20, "#a5679c", "#f2a2ae");
  ridge(1, 174, 18, "#765793", "#b57aa7");
  ridge(2, 192, 9, "#444682", "#6f5a97");
  ridge(3, 204, 7, "#2d3265", "#49447d");
  grad(224, 96, ["#ae72aa", "#6456a3", "#284786", "#192d61", "#121e46"]);
  for (let i = 0; i < W * 1.6; i++) {
    let x = r() * W,
      y = 224 + r() * 96;
    rect(x, y, 2 + r() * 13, 1, Math.abs(x - moon) < r() * 38 ? "#ffb59d99" : "#abc3ff26");
  }
  function tower(x, y, w, h) {
    rect(x, y - h, w, h, "#191f4b");
    rect(x, y - h, w * 0.32, h, "#3a3465");
    for (let a = 0; a < h - 5; a += 8) {
      for (let b = 2; b <= w - 2; b += 4) if (r() > 0.38) rect(x + b, y - h + a + 3, 1, 3, "#ffc181");
    }
    for (let i = 0; i <= w / 2 + 1; i++) {
      rect(x - 2 + i, y - h - i * 2 - 2, w + 4 - i * 2, 2, "#20214a");
      rect(x - 2 + i, y - h - i * 2 - 2, 2, 1, "#945589");
    }
    rect(x + w / 2, y - h - w - 10, 1, 10, "#282354");
    rect(x + w / 2 + 1, y - h - w - 10, 5, 3, "#f491ae");
  }
  for (const side of [0, 1]) {
    c.save();
    if (side) {
      c.translate(W, 0);
      c.scale(-1, 1);
    }
    const length = W * (side ? 0.25 : 0.29);
    for (let x = 0; x < length; x += 4) {
      const y = 199 + Math.floor((x / length) * 11) * 4;
      rect(x, y, 4, 48 - (x / length) * 44, "#181f47");
      if (r() > 0.45) pine(x, y + 3, 9 + r() * 25, "#191e43", "#383467");
    }
    if (!side && W > 310) {
      const x = W * 0.145;
      tower(x, 227, 21, 38);
      tower(x - 12, 223, 12, 33);
      tower(x + 17, 230, 12, 30);
      tower(x + 3, 202, 10, 37);
      glow(x + 8, 202, 24, "#ffac8038");
    }
    for (let x = 0; x < W * 0.49; x += 5) {
      const y = 230 + Math.floor((x / W) * 49 + 2 * Math.sin(x * 0.09)) * 5;
      rect(x, y, 5, 135, "#09142f");
      rect(x, y, 5, 3, "#213764");
      if (x < W * 0.24 && r() < 0.55)
        pine(x, y + 7, (1 - x / (W * 0.29)) * (50 + r() * 90), "#0d1837", "#203562");
    }
    c.restore();
  }
  for (let i = 0; i < W * 0.11; i++) {
    let x = r() * W,
      y = 235 + r() * 85;
    if (Math.abs(x / W - 0.5) > 0.22) {
      rect(x, y, 1, 1, "#ffe897");
      glow(x, y, 5, "#ffb33b70");
    }
  }
}
landscape();
window.addEventListener("resize", landscape);
