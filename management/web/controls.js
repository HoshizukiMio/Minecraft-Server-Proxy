"use strict";
function contextFor(el) {
  const w = el.clientWidth,
    h = el.clientHeight,
    d = Math.min(2, devicePixelRatio);
  el.width = w * d;
  el.height = h * d;
  const c = el.getContext("2d");
  c.scale(d, d);
  return [c, w, h];
}
function draw() {
  if (!$("#chart") || !model.total) return;
  const [c, w, h] = contextFor($("#chart")),
    [ring, size] = contextFor($("#ring"));
  const css = getComputedStyle(document.documentElement),
    blue = css.getPropertyValue("--blue"),
    violet = css.getPropertyValue("--violet");
  const { upload_bytes: up, download_bytes: down } = model.total;
  const arc = (start, end, color) => {
    ring.beginPath();
    ring.arc(size / 2, size / 2, size / 2 - 8, start - Math.PI / 2, end - Math.PI / 2);
    ring.lineWidth = 13;
    ring.strokeStyle = color;
    ring.stroke();
  };
  const full = 2 * Math.PI;
  arc(0, full, "#effaff24");
  if (up + down) {
    const ratio = (full * up) / (up + down);
    if (up) arc(0, ratio, blue);
    if (down) arc(ratio, full, violet);
  }
  const now = model.now_time,
    start = now - period;
  const series = model.user_numbers.filter((r) => r.timestamp >= start && r.timestamp < now);
  series.push({ timestamp: now, online_users: model.online_users.length });
  const ceiling = Math.max(4, Math.ceil(Math.max(...series.map((s) => s.online_users)) / 4) * 4);
  const x = (t) => 28 + ((w - 50) * (t - start)) / period,
    y = (n) => h - 30 - ((h - 46) * n) / ceiling;
  c.font = '12px "Segoe UI",sans-serif';
  c.textBaseline = "middle";
  c.fillStyle = "#e1eeff";
  c.lineWidth = 1;
  for (let i = 0; i <= 4; i++) {
    const v = (i * ceiling) / 4;
    c.textAlign = "right";
    c.fillText(v, 19, y(v));
    c.strokeStyle = "#e1eeff30";
    c.setLineDash([4, 4]);
    c.beginPath();
    c.moveTo(28, y(v));
    c.lineTo(w - 22, y(v));
    c.stroke();
  }
  const ticks = w < 430 ? 3 : 6;
  for (let i = 0; i <= ticks; i++) {
    const t = start + (period * i) / ticks,
      d = new Date(t * 1000);
    c.textAlign = "center";
    c.fillText(
      i === ticks ? "现在" : period > 86400 ? d.getMonth() + 1 + "/" + d.getDate() : time(t).slice(0, 5),
      x(t),
      h - 9,
    );
  }
  c.setLineDash([]);
  c.lineWidth = 2.6;
  c.strokeStyle = blue;
  c.lineJoin = "round";
  const fill = c.createLinearGradient(0, 0, 0, h);
  fill.addColorStop(0, "#56eaff8c");
  fill.addColorStop(1, "#65deff08");
  let first;
  for (let i = 0; i < series.length; i++) {
    const s = series[i],
      nx = x(s.timestamp),
      ny = y(s.online_users);
    if (first == null) {
      first = nx;
      c.beginPath();
      c.moveTo(nx, ny);
    } else c.lineTo(nx, ny);
    if (!series[i + 1] || series[i + 1].timestamp - s.timestamp > (period > 86400 ? 7200 : 130)) {
      c.stroke();
      c.lineTo(nx, y(0));
      c.lineTo(first, y(0));
      c.closePath();
      c.fillStyle = fill;
      c.fill();
      first = null;
      c.beginPath();
      c.arc(nx, ny, 4, 0, full);
      c.fillStyle = blue;
      c.fill();
    }
  }
  if (series.length < 3) {
    c.fillStyle = "#deeaff";
    c.fillText("正在收集在线人数，每分钟采样一次", w / 2, h / 2 - 8);
  }
  $("#chart").onpointermove = (e) => {
    const t = start + ((e.offsetX - 28) * period) / (w - 50);
    const s = series.reduce((a, b) => (Math.abs(a.timestamp - t) < Math.abs(b.timestamp - t) ? a : b));
    $("#chart").title = new Date(s.timestamp * 1000).toLocaleString("zh-CN") + " · " + s.online_users + " 人";
  };
}
window.addEventListener("resize", draw);
const modal = $("dialog");
$("#back").onclick = $("#cancel").onclick = () => modal.close();
modal.onclick = (e) => {
  if (e.target === modal && e.target.getBoundingClientRect) {
    const b = modal.getBoundingClientRect();
    if (e.clientX < b.left || e.clientX > b.right || e.clientY < b.top || e.clientY > b.bottom) modal.close();
  }
};
function field(label, name, value = "", attrs = "") {
  return `<label>${label}<input required name="${name}" value="${esc(value)}" ${attrs}></label>`;
}
function editor(title, body, submit, run, danger = false) {
  $("#editor h2").textContent = title;
  $("#fields").innerHTML = body;
  $("#invalid").textContent = "";
  const b = $("#submit");
  b.className = danger ? "danger" : "primary";
  b.textContent = submit;
  b.disabled = false;
  $("#back").hidden = !run;
  $("#editor").onsubmit = async (e) => {
    e.preventDefault();
    if (!run) {
      modal.close();
      return;
    }
    b.disabled = true;
    try {
      await run(Object.fromEntries(new FormData(e.currentTarget)));
      modal.close();
      notify("操作成功");
      reload();
    } catch (e) {
      $("#invalid").textContent = e.message;
    } finally {
      b.disabled = false;
    }
  };
  modal.showModal();
}
function confirmAction(title, desc, op, payload) {
  editor(title, "<p>" + esc(desc) + "</p>", "确认", () => api(op, payload), true);
}
$("#content").onclick = (e) => {
  const b = e.target.closest("button[data-action]");
  if (!b) return;
  const { action: k, value: v } = b.dataset;
  if (page === "servers") return serverAction(k, v);
  const user = () => field("玩家名", "username", v, 'maxlength="16"');
  if (k === "period") {
    period = Number(v);
    reload();
    return;
  }
  if (k === "kick" || k === "detail") {
    const p = model.online_users.find((p) => String(p.session_id) === v);
    if (!p) return;
    if (k === "kick")
      confirmAction("断开会话", "确认断开 " + p.username + " 的当前连接？玩家可以重新登录。", "kick_player", {
        session_id: p.session_id,
      });
    else
      editor(
        "会话详情",
        [
          ["玩家名", p.username],
          ["来源 IP", p.ip],
          ["客户端 UUID", p.uuid || "未提供"],
          ["入口", p.service],
          ["出站", p.outbound],
          ["目标", p.proxy_target],
          ["上线时间", new Date(p.online_time_stamp * 1000).toLocaleString("zh-CN")],
          ["上传", fmt(p.upload_bytes)],
          ["下载", fmt(p.download_bytes)],
          ["累计流量", fmt(p.total_proxy_flow)],
        ]
          .map(([name, value]) => `<div class="item row"><small>${name}</small>${esc(value)}</div>`)
          .join(""),
        "关闭",
      );
  }
  if (k === "route") {
    const t = model.user_proxies.find((p) => p.username === v);
    editor(
      t ? "编辑专属线路" : "添加专属线路",
      user() +
        field("目标域名或 IP", "proxy_address", t?.proxy_target_addr, 'maxlength="253"') +
        field("端口", "proxy_port", t?.proxy_target_port || 25565, 'type="number" min="1" max="65535"') +
        "<p>该线路会覆盖玩家下次登录的目标和握手地址。</p>",
      "保存",
      (d) => api("set_user_proxy", { ...d, proxy_port: Number(d.proxy_port) }),
    );
    if (t) $("#fields input").readOnly = true;
  }
  if (k === "unroute")
    confirmAction("移除专属线路", v + " 下次登录时将使用默认路由。", "remove_user_proxy", { username: v });
  if (k === "switch") {
    const on = model.whitelist_status;
    confirmAction(
      on ? "关闭白名单" : "开启白名单",
      on ? "关闭后，名单外的玩家也能尝试登录。" : "开启后，只有白名单中的玩家可以登录。",
      on ? "disable_whitelist" : "enable_whitelist",
    );
  }
  if (/^(add|remove)_(white|black)$/.test(k)) {
    const name = k.endsWith("white") ? "白名单" : "黑名单",
      op = k + "list_user";
    if (k.startsWith("add"))
      editor("添加到" + name, user(), "添加", (d) => api(op, { username: d.username.trim() }));
    else confirmAction("移出" + name, "确认将 " + v + " 从" + name + "移除？", op, { username: v });
  }
  if (k === "limit")
    editor(
      "全局人数上限",
      field("最大连接数", "max_users", model.max_users, 'type="number" min="-1" max="2147483647"') +
        "<p>-1 表示不限，0 表示暂停接受新连接。</p>",
      "保存",
      (d) => api("set_max_users", { max_users: Number(d.max_users) }),
    );
  if (k === "reset")
    confirmAction("恢复默认 MOTD", "清除管理端覆盖，使用路由原有配置。", "set_motd", { motd: null });
  if (k === "motd") {
    const initial = JSON.stringify(model.motd || { description: { text: "" } }, null, 2);
    editor(
      "编辑全局 MOTD",
      `<label>服务器列表信息（JSON）<textarea name="motd" rows="10" required spellcheck="false">${esc(initial)}</textarea></label><p>修改 description.text 设置描述。这里只覆盖填写的顶层字段。</p>`,
      "保存",
      (d) => {
        let motd;
        try {
          motd = JSON.parse(d.motd);
        } catch {
          throw Error("JSON 格式错误，请检查引号和括号");
        }
        if (!motd || Array.isArray(motd) || typeof motd !== "object" || !Object.keys(motd).length)
          throw Error("请填写非空 JSON 对象");
        return api("set_motd", { motd });
      },
    );
  }
};
navigate();
