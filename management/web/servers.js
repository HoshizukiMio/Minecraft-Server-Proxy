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
      const bedrock = s.edition === "bedrock";
      const host = sub + "." + domain;
      const failed = model.unavailable.includes(host);
      const edition = bedrock ? "基岩版" : "Java 版 · TCP";
      const active = bedrock && s.enabled ? " · " + (model.bedrock_sessions[host] ?? 0) + " 个 UDP 会话" : "";
      return `<article class="server-entry">
      <div><div class="flex"><h3>${esc(s.name)}</h3>
        <span class="tag ${!failed && s.enabled ? "" : "off"}">${failed ? "端口监听失败" : s.enabled ? "已启用" : "已停用"}</span></div>
        <p>${esc(host)}${bedrock ? " · 端口 " + s.listen_port : ""}</p><small>${edition}${active}</small></div>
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
    `<p class="server-info">基岩版请分别填写地址和端口。新版客户端还需要在对应域名和端口配置 NetherNet HTTPS 入口。</p>` +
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
  const isBE = s?.edition === "bedrock";
  const impact = isBE ? "该端口的 UDP 会话将断开。" : "现有连接不受影响。";
  if (action === "delete-server")
    return confirmAction("删除服务器", "确认删除 " + host + "？" + impact, "remove_server", {
      original: sub,
      domain,
      previous: s,
    });
  if (action === "toggle-server") {
    const label = s.enabled ? "停用" : "启用";
    return editor(
      label + "服务器",
      "<p>确认" + label + " " + esc(host) + "？" + (s.enabled ? impact : "") + "</p>",
      label,
      () =>
        api("update_server", { domain, previous: s, original: sub, server: { ...s, enabled: !s.enabled } }),
      s.enabled,
    );
  }
  const used = new Set(servers.filter((row) => row !== s).map((row) => row.listen_port));
  let suggested = 19132;
  while (used.has(suggested) && suggested < 65535) suggested++;
  const op = s ? "update_server" : "add_server";
  editor(
    s ? "编辑服务器" : "添加服务器",
    `<label>游戏版本<select name="edition"><option value="java">Java 版 · TCP</option><option value="bedrock" ${isBE ? "selected" : ""}>基岩版 · NetherNet / RakNet</option></select></label>` +
      field("显示名称", "name", s?.name, 'maxlength="48" placeholder="Hypixel"') +
      field("子域名前缀", "subdomain", sub, 'maxlength="63" placeholder="hypixel" autocapitalize="none"') +
      '<div id="server-preview"></div>' +
      '<div id="udp-port">' +
      field(
        "玩家连接端口",
        "listen_port",
        s?.listen_port ?? suggested,
        'type="number" min="1024" max="65535"',
      ) +
      "<small>新版需要 HTTPS 信令，旧版使用独立 UDP 端口。玩家黑白名单、人数上限和专属线路仅适用于 Java 版。</small></div>" +
      (isBE && s.enabled ? "<small>修改子域名、版本、端口或上游会断开当前 UDP 会话。</small>" : "") +
      field(
        "目标域名或 IP",
        "address",
        s?.address,
        'maxlength="253" placeholder="mc.hypixel.net" autocapitalize="none"',
      ) +
      field("目标端口", "port", s?.port ?? 25565, 'type="number" min="1" max="65535"') +
      `<label id="srv-option" class="server-switch"><input type="checkbox" name="srv" ${s?.srv ? "checked" : ""}>优先使用 Minecraft SRV 记录</label>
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
      const bedrock = d.edition === "bedrock";
      if (bedrock && used.has(Number(d.listen_port))) throw Error("该 UDP 端口已分配，请换一个端口");
      return api(op, {
        domain,
        previous: s,
        original: sub,
        server: {
          name: d.name.trim(),
          edition: d.edition,
          listen_port: bedrock ? Number(d.listen_port) : 0,
          subdomain,
          address,
          port: Number(d.port),
          srv: !bedrock && !!d.srv,
          enabled: !!d.enabled,
        },
      });
    },
  );
  const input = $("#fields [name=subdomain]");
  const edition = $("#fields [name=edition]"),
    listen = $("#fields [name=listen_port]"),
    port = $("#fields [name=port]");
  function preview() {
    const bedrock = edition.value === "bedrock";
    $("#fields [name=address]").placeholder = bedrock ? "play.example.net" : "mc.hypixel.net";
    $("#fields [name=subdomain]").placeholder = bedrock ? "pe" : "hypixel";
    $("#fields [name=name]").placeholder = bedrock ? "Bedrock" : "Hypixel";
    $("#udp-port").hidden = listen.disabled = !bedrock;
    $("#srv-option").hidden = bedrock;
    $("#server-preview").textContent =
      "连接地址 · " +
      (input.value.trim().toLowerCase() || "…") +
      "." +
      domain +
      (bedrock ? " · 端口 " + listen.value : "");
  }
  edition.onchange = () => {
    const bedrock = edition.value === "bedrock";
    if (!port.value || port.value === (bedrock ? "25565" : "19132")) port.value = bedrock ? "19132" : "25565";
    preview();
  };
  listen.oninput = input.oninput = preview;
  preview();
}
