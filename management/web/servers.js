"use strict";

function serverList() {
  const { domain, servers } = model;
  if (!domain)
    return card(
      "servers",
      "子域名转发",
      "<p>当前使用静态路由。请先在 Minecraft 出站配置中设置 ManagedDomain，并将游戏流量路由到该出站。</p>",
    );
  const rows = servers
    .map((s) => {
      const target = s.address.includes(":") ? "[" + s.address + "]" : s.address;
      const sub = s.subdomain;
      return `<article class="server-entry">
      <div><div class="flex"><h3>${esc(s.name)}</h3>
        <span class="tag ${s.enabled ? "" : "off"}">${s.enabled ? "已启用" : "已停用"}</span></div>
        <p>${esc(sub + "." + domain)}</p></div>
      <div><small>目标服务器${s.srv ? " · SRV 优先" : ""}</small>
        <p>${esc(target)}:${s.port}</p></div>
      <div class="actions">
        ${button("copy-server", "复制地址", sub)}
        ${button("edit-server", "编辑", sub)}
        ${button("toggle-server", s.enabled ? "停用" : "启用", sub)}
        ${button("delete-server", "删除", sub, "compact danger")}
      </div></article>`;
    })
    .join("");
  return card(
    "servers",
    "游戏服务器 · " + servers.filter((s) => s.enabled).length + " / " + servers.length + " 已启用",
    `<p class="server-info">*.${esc(domain)} 下的地址按子域名转发。保存后对新连接生效，在线玩家不受影响。</p>` +
      (rows || empty("servers", "暂无服务器，添加后即可分配连接地址")),
    button("new-server", icon("plus") + "添加服务器", "", "primary compact"),
  );
}

async function serverAction(action, sub) {
  const { domain, servers } = model;
  const s = servers.find((s) => s.subdomain === sub);
  const host = sub + "." + domain;
  if (!s && action !== "new-server") return;
  if (action === "copy-server") {
    try {
      await navigator.clipboard.writeText(host);
      notify("已复制连接地址");
    } catch {
      editor("连接地址", field("请手动复制", "host", host, "readonly"), "关闭");
    }
    return;
  }
  if (action === "delete-server")
    return confirmAction("删除服务器", "确认删除 " + host + "？此地址将不再接受新连接。", "remove_server", {
      original: sub,
      domain,
      previous: s,
    });
  if (action === "toggle-server") {
    const label = s.enabled ? "停用" : "启用";
    return editor(
      label + "服务器",
      "<p>确认" + label + " " + esc(host) + "？现有连接不受影响。</p>",
      label,
      () =>
        api("update_server", { domain, previous: s, original: sub, server: { ...s, enabled: !s.enabled } }),
      s.enabled,
    );
  }
  const op = s ? "update_server" : "add_server";
  editor(
    s ? "编辑服务器" : "添加服务器",
    field("显示名称", "name", s?.name, 'maxlength="48" placeholder="Hypixel"') +
      field("子域名前缀", "subdomain", sub, 'maxlength="63" placeholder="hypixel" autocapitalize="none"') +
      '<div id="server-preview"></div>' +
      field(
        "目标域名或 IP",
        "address",
        s?.address,
        'maxlength="253" placeholder="mc.hypixel.net" autocapitalize="none"',
      ) +
      field("目标端口", "port", s?.port ?? 25565, 'type="number" min="1" max="65535"') +
      `<label class="server-switch"><input type="checkbox" name="srv" ${s?.srv ? "checked" : ""}>优先使用 Minecraft SRV 记录</label>
      <label class="server-switch"><input type="checkbox" name="enabled" ${s?.enabled !== false ? "checked" : ""}>启用此服务器</label>`,
    "保存",
    (d) => {
      const subdomain = d.subdomain.trim().toLowerCase(),
        address = d.address.trim().toLowerCase().replace(/\.$/, "");
      if (!d.name.trim()) throw Error("请填写服务器名称");
      if (!/^[a-z0-9]([a-z0-9-]*[a-z0-9])?$/.test(subdomain) || subdomain === "admin")
        throw Error("请使用字母、数字或中间的连字符，admin 为保留名称");
      if (!address || address === domain || address.endsWith("." + domain) || /[\/\s]/.test(address))
        throw Error("请填写源服务器域名或 IP，避免转发回本代理");
      return api(op, {
        domain,
        previous: s,
        original: sub,
        server: {
          name: d.name.trim(),
          subdomain,
          address,
          port: Number(d.port),
          srv: !!d.srv,
          enabled: !!d.enabled,
        },
      });
    },
  );
  const input = $("#fields [name=subdomain]");
  input.oninput = () =>
    ($("#server-preview").textContent =
      "连接地址 · " + (input.value.trim().toLowerCase() || "…") + "." + domain);
  input.oninput();
}
