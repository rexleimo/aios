import { t } from '../i18n/t.mjs';

// Use the listener's route check for Auto. Explicit model and group targets do not require a default.
export function acceptsAuto(status, id) {
  return status?.defaultRouteReady !== false || status.clientRoutes?.[id] === true;
}

export function deriveSetupGuide(status, { pending = false, modelCount, error = '', dirty = false } = {}) {
  const running = status?.running === true && !status.stale;
  const ready = running && status.ready === true;
  const clients = Array.isArray(status?.clients) ? status.clients.filter(item => item.connected) : [];
  const connected = clients.length;
  const configured = (status?.configuredModelCount ?? modelCount ?? 0) > 0;
  const missingDefault = status?.defaultRouteReady === false && (!connected ||
    clients.some(item => (!item.target || item.target === 'auto') && !acceptsAuto(status, item.client)));
  const unreadable = error || status?.code === 'gateway-readiness-unavailable' ||
    (status && Object.hasOwn(status, 'configuredRevision') && !/^[a-f0-9]{64}$/u.test(status.configuredRevision ?? ''));
  const unloaded = status?.needsReload || (configured && status?.configuredModels === 0);

  let kind;
  if (unreadable) kind = 'retry';
  else if (pending || !status) kind = 'loading';
  else if (dirty) kind = 'draft';
  else if (!configured && status.configuredProviderCount !== undefined) kind = status.configuredProviderCount ? 'models' : 'providers';
  else if (!running) kind = 'start';
  else if (unloaded) kind = status.managed ? 'reload' : 'external';
  else if (!configured || !ready) kind = 'providers';
  else if (missingDefault) kind = 'assignment';
  else if (!connected) kind = 'connect';
  else kind = 'ready';

  const actions = {
    loading: [null, t("读取状态中"), t("正在读取网关状态…")],
    retry: [null, t("重试"), t("无法确认当前配置或网关状态")],
    draft: [null, t("查看修改"), t("请先保存或放弃草稿")],
    providers: ['models', t("配置模型来源"), configured ? t("检查供应商地址和凭据") : t("先添加一个模型供应商")],
    models: ['models', t("管理模型来源"), t("已添加供应商，请获取或手动添加模型")],
    start: ['start', t("立即启动网关"), t("启动网关以加载已保存的配置")],
    reload: ['start', t("重启并加载配置"), t("运行中的网关尚未加载最新配置")],
    external: ['start', '', t("请在启动网关的终端重启以加载最新配置")],
    assignment: ['models', t("设置默认模型"), t("普通请求缺少默认模型，也可以直接指定模型接入")],
    connect: ['connect', t("接入第一个客户端"), t("选择客户端和它要使用的模型")],
    ready: [null, '', t("已接入 {count} 个客户端", { count: connected })],
  };
  const [nextStep, label, title] = actions[kind];
  const steps = /** @type {[string, string, boolean, string][]} */ ([
    ['models', kind === 'assignment' ? t("选择默认模型") : kind === 'models' ? t("添加模型") : t("配置模型来源"), configured, configured
      ? (running && !ready ? t("已保存来源，但网关尚未加载出可路由模型") : t("已保存 {count} 个模型", { count: status.configuredModelCount ?? modelCount }))
      : t("添加供应商并绑定模型，网关才知道把请求交给谁")],
    ['start', unloaded && running ? t("加载已保存的配置") : t("启动网关"), running && !unloaded, running
      ? (unloaded ? t("配置已变更，等待重新加载") : status.managed ? t("网关正在本机运行") : t("网关由外部进程运行，界面无法停止"))
      : t("在本机启动一个只监听 127.0.0.1 的网关")],
    ['connect', t("接入客户端"), connected > 0, connected
      ? t("{connected} 个客户端已指向网关", { connected }) : t("选择客户端和目标，确认后才会修改配置")],
  ]).map(([key, title, done, detail]) => ({
    key, title, detail: unreadable || pending ? t("尚未读取") : detail,
    state: unreadable || pending ? 'todo' : key === nextStep ? 'next' : done ? 'done' : 'todo',
  }));
  return { steps, nextStep, nextAction: { label, step: nextStep }, kind, connected, running, ready, title };
}
