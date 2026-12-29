"use strict";
const $ = (s) => document.querySelector(s);
const paths = {
  servers: "M3 3h18v7H3z M3 14h18v7H3z M7 6.5h1m-1 11h1",
  lock: "M5 10h14v11H5z M8 10V7a4 4 0 0 1 8 0v3 M12 15v2",
  eye: "M2 12Q12 -3 22 12Q12 27 2 12ZM15 12a3 3 0 1 1-6 0 3 3 0 1 1 6 0",
  hide: "M3 3l18 18M3 9l-1 3q5 8 13 6M8 6q8-3 14 6l-2 3",
  right: "M4 12h16m-6-6 6 6-6 6",
  close: "M6 6l12 12M18 6 6 18",
  exit: "M10 4H4v16h6M9 12h12m-5-5 5 5-5 5",
  refresh: "M20 10a8 8 0 1 0-1 7M20 4v6h-6",
  light: "M16 12a4 4 0 1 1-8 0 4 4 0 1 1 8 0M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1 1m12 12 1 1M5 19l1-1M18 6l1-1",
  dark: "M20 15A9 9 0 0 1 9 4a9 9 0 1 0 11 11Z",
  system: "M3 4h18v13H3z M8 21h8m-4-4v4",
  overview: "M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z",
  players: "M15 21v-2a6 5 0 0 0-12 0v2 M13 7a4 4 0 1 1-8 0 4 4 0 1 1 8 0M17 4q6 3 0 7m1 4q4 1 3 6",
  access: "M12 2 3 6v5q0 7 9 11 9-4 9-11V6z M8 12l3 3 5-6",
  traffic: "M4 20V10m8 10V4m8 16v-7",
  logs: "M5 2h10l4 4v16H5z M9 10h6m-6 4h6m-6 4h4",
  settings:
    "M3 6h5m4 0h9M3 18h9m4 0h5M3 12h11m4 0h3 M12 6a2 2 0 1 1-4 0 2 2 0 1 1 4 0M18 12a2 2 0 1 1-4 0 2 2 0 1 1 4 0M16 18a2 2 0 1 1-4 0 2 2 0 1 1 4 0",
  clock: "M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 7v5l3 2",
  up: "M12 16V3m-6 6 6-6 6 6M4 16v5h16v-5",
  down: "M12 3v13m-6-6 6 6 6-6M4 16v5h16v-5",
  chart: "M2 17l6-7 5 4 8-9m-5 0h5v5",
  pie: "M10 3a9 9 0 1 0 11 11H10zM14 2v8h8a10 10 0 0 0-8-8Z",
  plus: "M12 4v16M4 12h16",
  route: "M6 5h10a4 4 0 1 1 0 8H8a3 3 0 1 0 0 6h12m-3-3 3 3-3 3M6 5a2 2 0 1 1-4 0 2 2 0 1 1 4 0",
};
const icon = (k) =>
  `<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="${paths[k]}"/></svg>`;
const esc = (s) =>
  String(s ?? "").replace(
    /[&<>"']/g,
    (x) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[x],
  );
const labels = {
  overview: "运行概览",
  servers: "服务器管理",
  players: "玩家管理",
  traffic: "流量统计",
  access: "访问控制",
  settings: "代理设置",
  logs: "事件日志",
};
const fmt = (n, html = false) => {
  const i = Math.min(5, Math.floor(Math.log(Math.max(1, n)) / Math.log(1024)));
  const u = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"][i];
  return (n / 1024 ** i).toFixed(i ? 1 : 0) + " " + (html ? `<small>${u}</small>` : u);
};
const duration = (n) =>
  n >= 86400
    ? Math.floor(n / 86400) + " 天 " + Math.floor((n % 86400) / 3600) + " 时"
    : n >= 3600
      ? Math.floor(n / 3600) + " 时 " + Math.floor((n % 3600) / 60) + " 分"
      : n >= 60
        ? Math.floor(n / 60) + " 分 " + (n % 60) + " 秒"
        : n + " 秒";
const time = (s) => new Date(s * 1000).toLocaleTimeString("zh-CN", { hour12: false });
let token = "",
  page = "",
  period = 86400,
  query = "",
  timer,
  revision = 0,
  loading = false,
  model = {},
  sort = "total";
try {
  token = sessionStorage.getItem("msp-token") || "";
} catch {}
document.querySelectorAll("[data-i]").forEach((el) => (el.innerHTML = icon(el.dataset.i)));
function showTheme() {
  document.querySelectorAll(".theme").forEach((el) => {
    el.title = "切换主题 · 当前" + { light: "白霜", dark: "深海", system: "跟随系统" }[theme];
    el.innerHTML = icon(theme);
    el.onclick = () => {
      const order = media.matches ? ["system", "light", "dark"] : ["system", "dark", "light"];
      theme = order[(order.indexOf(theme) + 1) % 3];
      try {
        localStorage.setItem("msp-theme", theme);
      } catch {}
      applyTheme();
      showTheme();
      draw();
      notify(el.title.split("当前")[1]);
    };
  });
}
showTheme();
function notify(msg) {
  clearTimeout(timer);
  $("#toast").textContent = msg;
  $("#toast").hidden = false;
  timer = setTimeout(() => ($("#toast").hidden = true), 2800);
}
function saveToken(value) {
  token = value;
  try {
    if (token) sessionStorage.setItem("msp-token", token);
    else sessionStorage.removeItem("msp-token");
  } catch {}
}
function signout(msg = "") {
  revision++;
  loading = false;
  model = {};
  saveToken("");
  $("dialog").close();
  $("#fields").replaceChildren();
  $("#content").replaceChildren();
  $("#shell").hidden = true;
  $("#gate").hidden = false;
  $("#error").textContent = msg;
  $("#password").value = "";
  $("#password").type = "password";
  $("#reveal").innerHTML = icon("eye");
}
async function api(op, data) {
  const key = token;
  const ctrl = new AbortController(),
    timeout = setTimeout(() => ctrl.abort(), 12000);
  try {
    const r = await fetch("/api/" + op, {
      method: data ? "POST" : "GET",
      headers: { Authorize: key, "Content-Type": "application/json" },
      body: data ? JSON.stringify(data) : undefined,
      signal: ctrl.signal,
    });
    if (r.status === 401) {
      if (op !== "login" && key === token) signout("登录已过期，请重新登录");
      throw Error(op === "login" ? "管理密码错误" : "请重新登录");
    }
    if (r.status === 409 && (await r.json()).message === "UDP port unavailable")
      throw Error("UDP 端口已被占用或无法监听，请更换端口");
    if (!r.ok)
      throw Error(
        {
          400: "参数有误，请检查输入",
          404: op.endsWith("_server") ? "服务器已变更，请刷新列表" : "未找到会话，玩家可能已离线",
          409: "子域名已被使用或配置已变更，请刷新列表",
          429: "登录过于频繁，请稍后再试",
          500: "保存失败，请检查数据文件权限",
        }[r.status] || "请求失败 · " + r.status,
      );
    return await r.json();
  } catch (e) {
    if (e.name === "AbortError" || e instanceof TypeError) throw Error("无法连接管理服务，请检查进程和网络");
    throw e;
  } finally {
    clearTimeout(timeout);
  }
}
$("#signin").onsubmit = async (e) => {
  e.preventDefault();
  const b = $("#signin .primary");
  b.disabled = true;
  $("#error").textContent = "";
  try {
    const result = await api("login", { password: $("#password").value });
    saveToken(result.token);
    $("#password").value = "";
    navigate();
  } catch (e) {
    $("#error").textContent = e.message;
  } finally {
    b.disabled = false;
  }
};
$("#reveal").onclick = () => {
  const p = $("#password"),
    visible = p.type === "text";
  p.type = visible ? "password" : "text";
  $("#reveal").innerHTML = icon(visible ? "eye" : "hide");
  $("#reveal").ariaLabel = visible ? "显示密码" : "隐藏密码";
};
$("#logout").onclick = async () => {
  const pending = api("logout");
  signout();
  try {
    await pending;
  } catch {
    notify("本地已退出，未能确认服务端注销");
  }
};
$("nav").innerHTML = Object.entries(labels)
  .map(([k, v]) => `<a href="#${k}">${icon(k)}${v}</a>`)
  .join("");
function navigate() {
  if (!token) return;
  page = Object.hasOwn(labels, location.hash.slice(1)) ? location.hash.slice(1) : "overview";
  query = "";
  model = {};
  revision++;
  loading = false;
  $("#shell").hidden = false;
  $("#gate").hidden = true;
  $("dialog").close();
  $("#title").textContent = labels[page];
  $("#content").textContent = "加载中…";
  $("#last").textContent = "";
  $("#live").textContent = "连接中";
  document.querySelectorAll("nav a").forEach((a) => a.classList.toggle("active", a.hash === "#" + page));
  window.scrollTo(0, 0);
  load();
}
async function load() {
  if (!token || loading) return;
  const rev = revision;
  loading = true;
  $("#reload").disabled = true;
  try {
    const ops = {
      overview: ["online_users", "start_time", "traffic", "history"],
      servers: ["servers"],
      players: ["online_users", "start_time", "user_proxies"],
      traffic: ["traffic"],
      settings: ["online_users", "motd", "user_proxies"],
      access: ["whitelist", "blacklist"],
      logs: ["logs"],
    }[page];
    const data = await Promise.all(
      ops.map((k) =>
        k === "history"
          ? api("get_online_number_list", { granularity: period > 86400 ? "hour" : "minute" })
          : api("get_" + k),
      ),
    );
    if (rev !== revision) return;
    model = Object.assign({}, ...data);
    if (model.version) $("#version").textContent = "v" + model.version;
    $("#warning").hidden = true;
    $("#live").classList.remove("off");
    $("#live").textContent = "运行中";
    $("#last").textContent = "更新于 " + time(Date.now() / 1000);
    render();
  } catch (e) {
    if (rev !== revision) return;
    $("#warning").hidden = false;
    $("#warning").textContent = e.message;
    $("#live").classList.add("off");
    $("#live").textContent = "未同步";
  } finally {
    if (rev === revision) {
      loading = false;
      $("#reload").disabled = false;
    }
  }
}
function reload() {
  revision++;
  loading = false;
  load();
}
$("#reload").onclick = reload;
window.addEventListener("hashchange", navigate);
setInterval(() => {
  if (
    !document.hidden &&
    !$("dialog").open &&
    !["INPUT", "TEXTAREA", "SELECT"].includes(document.activeElement.tagName) &&
    ["overview", "players", "traffic", "logs", "servers"].includes(page)
  )
    load();
}, 5000);
const card = (key, name, body, action = "") =>
  `<section class="card glass"><div class="row"><h2>${icon(key)}${name}</h2>${action}</div>${body}</section>`;
const stat = (key, title, value) =>
  `<section class="stat glass"><div class="avatar">${icon(key)}</div><div><small>${title}</small><strong>${value}</strong></div></section>`;
const empty = (key, msg) => `<div class="empty">${icon(key)}${msg}</div>`;
const button = (action, label, value = "", cls = "compact") =>
  `<button type="button" data-action="${action}" data-value="${esc(value)}" class="${cls}">${label}</button>`;
const table = (headers, rows) =>
  `<div class="scroll"><table><thead><tr>${headers.map((v) => `<th>${v}</th>`).join("")}</tr></thead><tbody>${rows.map((row) => `<tr>${row.map((v) => `<td>${v}</td>`).join("")}</tr>`).join("")}</tbody></table></div>`;
const search = () =>
  `<input class="search" type="search" placeholder="搜索玩家" aria-label="搜索玩家" value="${esc(query)}">`;
const matches = (name) => name.toLowerCase().includes(query.toLowerCase());
function sessions(short) {
  const rows = model.online_users.filter((p) => matches(p.username) || matches(p.ip));
  if (!rows.length) return empty("players", query ? "没有匹配的玩家" : "当前没有在线玩家");
  return table(
    ["玩家", "来源 IP", "转发目标", "在线时长", "本次流量", "操作"],
    rows
      .slice(0, short ? 5 : undefined)
      .map((p) => [
        `<div class="label"><span class="dot"></span>${esc(p.username)}</div>`,
        esc(p.ip),
        esc(p.proxy_target),
        duration(Math.max(0, model.now_time - p.online_time_stamp)),
        fmt(p.current_proxy_flow),
        button("detail", "详情", p.session_id) +
          (short ? "" : button("kick", "断开", p.session_id, "danger")),
      ]),
  );
}
function overview() {
  const t = model.total,
    n = model.online_users.length;
  const range = `<div class="tabs">${[
    [3600, "1 时"],
    [86400, "24 时"],
    [604800, "7 天"],
  ]
    .map(([v, l]) => button("period", l, v, v === period ? "active" : ""))
    .join("")}</div>`;
  return `<div class="stats">${stat("players", "Java 版在线玩家", n + " <small>/ " + (model.max_users < 0 ? "不限" : model.max_users) + "</small>")}${stat("up", "累计上传", fmt(t.upload_bytes, true))}${stat("down", "累计下载", fmt(t.download_bytes, true))}${stat("clock", "运行时长", duration(model.now_time - model.start_time))}</div>
 <div class="split">${card("chart", "在线人数趋势", '<canvas id="chart" role="img" aria-label="在线人数历史曲线"></canvas>', range)}
 ${card("pie", "流量分布", `<div class="usage"><div class="ring"><canvas id="ring"></canvas><div><small>总流量</small><strong>${fmt(t.upload_bytes + t.download_bytes)}</strong></div></div><div class="stack"><div><div class="legend">上传流量</div><b>${fmt(t.upload_bytes)}</b></div><div><div class="legend down">下载流量</div><b>${fmt(t.download_bytes)}</b></div></div></div>`)}</div>
 ${card("players", "在线玩家", sessions(true), '<a class="muted" href="#players">全部玩家 ' + icon("right") + "</a>")}`;
}
function trafficTable() {
  const entries = Object.entries(model.players).filter(([name]) => matches(name));
  const total = (t) => t.upload_bytes + t.download_bytes,
    metric = (t) => (sort === "total" ? total(t) : t[sort]);
  entries.sort((a, b) => metric(b[1]) - metric(a[1]));
  return entries.length
    ? table(
        ["玩家", "上传", "下载", "累计流量", "流量占比"],
        entries.map(([name, t]) => [
          esc(name),
          fmt(t.upload_bytes),
          fmt(t.download_bytes),
          fmt(total(t)),
          ((total(t) * 100) / Math.max(1, total(model.total))).toFixed(1) + "%",
        ]),
      )
    : empty("traffic", query ? "没有匹配的玩家" : "暂无流量记录");
}
function accessList(white) {
  const list = white ? model.white_list : model.black_list,
    tag = white ? "white" : "black";
  return card(
    "access",
    (white ? "白名单" : "黑名单") + " · " + list.length,
    list.length
      ? '<div class="list">' +
          list
            .map(
              (name) =>
                `<div class="row item"><span>${esc(name)}</span>${button("remove_" + tag, "移除", name)}</div>`,
            )
            .join("") +
          "</div>"
      : empty("access", "名单为空"),
    button("add_" + tag, icon("plus") + "添加"),
  );
}
function routes() {
  const list = model.user_proxies;
  return card(
    "route",
    "玩家专属线路",
    list.length
      ? table(
          ["玩家", "目标地址", "端口", "操作"],
          list.map((v) => [
            esc(v.username),
            esc(v.proxy_target_addr),
            v.proxy_target_port,
            button("route", "编辑", v.username) + button("unroute", "移除", v.username),
          ]),
        )
      : empty("route", "所有玩家均使用默认路由"),
    button("route", icon("plus") + "添加线路"),
  );
}
function render() {
  let html;
  switch (page) {
    case "servers":
      html = serverList();
      break;
    case "overview":
      html = overview();
      break;
    case "players":
      html =
        card(
          "players",
          "在线会话 · " + model.online_users.length,
          '<div id="results">' + sessions(false) + "</div>",
          search(),
        ) + routes();
      break;
    case "traffic": {
      const t = model.total;
      html =
        `<div class="stats">${stat("pie", "累计流量", fmt(t.upload_bytes + t.download_bytes, true))}${stat("up", "累计上传", fmt(t.upload_bytes, true))}${stat("down", "累计下载", fmt(t.download_bytes, true))}${stat("players", "Java 版玩家名", Object.keys(model.players).length)}</div>` +
        card(
          "traffic",
          "Java 版玩家流量",
          '<div id="results">' + trafficTable() + "</div>",
          `<div class="flex">${search()}<select id="sort" aria-label="流量排序"><option value="total">按总流量</option><option value="upload_bytes">按上传</option><option value="download_bytes">按下载</option></select></div>`,
        );
      const udp = Object.entries(model.bedrock || {});
      if (udp.length)
        html += card(
          "servers",
          "基岩版 RakNet 转发流量",
          table(
            ["连接地址", "上传", "下载", "合计"],
            udp.map(([host, b]) => [
              esc(host),
              fmt(b.upload_bytes),
              fmt(b.download_bytes),
              fmt(b.upload_bytes + b.download_bytes),
            ]),
          ),
        );
      break;
    }
    case "access":
      html =
        card(
          "access",
          "白名单验证 · " + (model.whitelist_status ? "已开启" : "已关闭"),
          "<p>名单仅适用于 Java 版，黑名单优先。名单仅影响之后的登录，已连接的玩家可以在玩家管理中手动断开。</p>",
          button("switch", model.whitelist_status ? "关闭白名单" : "开启白名单"),
        ) +
        '<div class="pair">' +
        accessList(true) +
        accessList(false) +
        "</div>";
      break;
    case "settings":
      html =
        `<div class="pair">${card("players", "Java 版人数上限", `<h1>${model.max_users < 0 ? "不限" : model.max_users + " 人"}</h1><p>当前有 ${model.online_users.length} 个会话，调整上限不会断开现有连接。</p>`, button("limit", "修改上限"))}
 ${card("settings", "Java 版服务器列表 · MOTD", model.motd ? `<code>${esc(JSON.stringify(model.motd, null, 2))}</code>` : "<p>当前使用原路由的服务器列表配置。</p>", button("motd", "编辑") + (model.motd ? button("reset", "恢复默认") : ""))}</div>` +
        routes();
      break;
    case "logs":
      html = card(
        "logs",
        "管理与连接事件",
        model.logs.length
          ? '<div class="list">' +
              model.logs
                .slice()
                .reverse()
                .map(
                  (v) =>
                    `<div class="item"><small>${new Date(v.timestamp * 1000).toLocaleString("zh-CN", { hour12: false })}</small>　${esc(v.message)}</div>`,
                )
                .join("") +
              "</div>"
          : empty("logs", "暂无事件"),
        "<small>最近 500 条</small>",
      );
  }
  const pos = [...document.querySelectorAll(".scroll,.list")].map((el) => [el.scrollLeft, el.scrollTop]);
  $("#content").innerHTML = html;
  document.querySelectorAll(".scroll,.list").forEach((el, i) => {
    if (pos[i]) el.scrollTo(...pos[i]);
  });
  if ($(".search"))
    $(".search").oninput = (e) => {
      query = e.target.value;
      $("#results").innerHTML = page === "players" ? sessions(false) : trafficTable();
    };
  if ($("#sort")) {
    $("#sort").value = sort;
    $("#sort").onchange = (e) => {
      sort = e.target.value;
      $("#results").innerHTML = trafficTable();
    };
  }
  draw();
}
