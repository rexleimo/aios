import type { Locale } from './site-types';

export interface ProHighlightItem {
  tag: string;
  title: string;
  desc: string;
}

export interface ProCompareRow {
  feature: string;
  core: string;
  pro: string;
}

export interface ProLocaleCopy {
  metaTitle: string;
  metaDescription: string;
  eyebrow: string;
  h1: string;
  lede: string;
  ctaPrimary: string;
  ctaSecondary: string;
  domainHint: string;
  spotlightTitle: string;
  spotlightPoints: string[];
  highlightsEyebrow: string;
  highlightsTitle: string;
  highlights: ProHighlightItem[];
  compareEyebrow: string;
  compareTitle: string;
  compareHeaders: [string, string, string];
  compareRows: ProCompareRow[];
  bottomEyebrow: string;
  bottomTitle: string;
  bottomDesc: string;
  bottomCta: string;
}

export const PRO_COPY: Record<Locale, ProLocaleCopy> = {
  en: {
    metaTitle: 'AIOS Pro — Team Orchestration & Managed Gateway Control Plane',
    metaDescription:
      'Extend local-first AIOS Core with managed hybrid workspace sync, shared ContextDB knowledge, team model gateway governance, and multi-agent fleet coordination at aios-pro.rexai.top.',
    eyebrow: 'AIOS Pro · Team & Cloud Control Plane',
    h1: 'Scale AIOS from one machine to your entire engineering team.',
    lede: 'Built on the same local-first Rex workflow and ContextDB foundation. AIOS Pro adds hybrid workspace sync, team gateway governance, shared audit trails, and centralized model routing at aios-pro.rexai.top.',
    ctaPrimary: 'Launch AIOS Pro',
    ctaSecondary: 'Explore OSS Docs',
    domainHint: 'aios-pro.rexai.top',
    spotlightTitle: 'Built for teams running multi-client agents',
    spotlightPoints: [
      'Hybrid local + cloud ContextDB workspace sync without breaking offline workflows',
      'Centralized team model gateway policy, role presets, and upstream credential governance',
      'Cross-session audit trails and verification receipts across ten coding CLIs',
    ],
    highlightsEyebrow: 'Pro Capabilities',
    highlightsTitle: 'Everything in Core, ready for team-scale delivery',
    highlights: [
      {
        tag: '01 · SYNC',
        title: 'Hybrid Workspace Sync',
        desc: 'Keep local-first execution fast while syncing ContextDB decisions, project memos, and workflow states across workstations.',
      },
      {
        tag: '02 · GATEWAY',
        title: 'Team Model Gateway Governance',
        desc: 'Standardize provider endpoints, routing groups, failover policies, and client profiles across team members.',
      },
      {
        tag: '03 · MEMORY',
        title: 'Shared ContextDB Knowledge',
        desc: 'Publish verified architectural decisions and repo constraints so new sessions and teammates start with real project context.',
      },
      {
        tag: '04 · FLEET',
        title: 'Multi-Agent Fleet Coordination',
        desc: 'Coordinate parallel task graphs, subagent ownership boundaries, and long-running harness checkpoints at team scale.',
      },
      {
        tag: '05 · SECURITY',
        title: 'Role & Credential Boundaries',
        desc: 'Keep upstream secrets isolated from agent prompts with policy gates, redaction rules, and verifiable audit logs.',
      },
      {
        tag: '06 · SUPPORT',
        title: 'Priority Engineering Support',
        desc: 'Direct guidance for custom client projections, self-hosted gateway topology, and production CI verification gates.',
      },
    ],
    compareEyebrow: 'Edition Comparison',
    compareTitle: 'AIOS Core (MIT) vs. AIOS Pro',
    compareHeaders: ['Capability', 'AIOS Core (MIT)', 'AIOS Pro'],
    compareRows: [
      {
        feature: 'Local ContextDB & Memo Store',
        core: 'Included (single workstation)',
        pro: 'Included + hybrid team sync',
      },
      {
        feature: 'Adaptive Direct / Guarded / Planned Routing',
        core: 'Included',
        pro: 'Included + shared org policies',
      },
      {
        feature: '10 Coding Client Projections',
        core: 'Included',
        pro: 'Included + managed team profiles',
      },
      {
        feature: 'Local Model Gateway (127.0.0.1:8686)',
        core: 'Included',
        pro: 'Included + centralized routing templates',
      },
      {
        feature: 'Verification Receipts & Audit Trail',
        core: 'Local repository artifacts',
        pro: 'Cross-team searchable audit archive',
      },
      {
        feature: 'Deployment & Support',
        core: 'Self-managed MIT open source',
        pro: 'Hosted portal & priority support',
      },
    ],
    bottomEyebrow: 'Ready for Team Scale',
    bottomTitle: 'Continue on aios-pro.rexai.top',
    bottomDesc:
      'Keep your MIT local CLI workflow intact and connect when your team needs shared memory, policy governance, and cloud console access.',
    bottomCta: 'Go to aios-pro.rexai.top',
  },
  zh: {
    metaTitle: 'AIOS Pro — 团队级编排与托管网关控制平面',
    metaDescription:
      '在本地优先的 AIOS Core 之上，AIOS Pro 提供混合工作区同步、团队 ContextDB 共享记忆、模型网关策略治理与多智能体舰队协同（aios-pro.rexai.top）。',
    eyebrow: 'AIOS Pro · 团队与云端控制平面',
    h1: '把单机可控的 AIOS 工作流，扩展到整个工程团队。',
    lede: '基于相同的本地优先 Rex 编排与 ContextDB 内核，AIOS Pro 通过 aios-pro.rexai.top 提供混合工作区同步、团队模型网关治理、跨端审计轨迹与统一策略模板。',
    ctaPrimary: '前往 AIOS Pro',
    ctaSecondary: '查看开源文档',
    domainHint: 'aios-pro.rexai.top',
    spotlightTitle: '专为多客户端研发团队打造',
    spotlightPoints: [
      '保留本地优先零延迟体验，同时按需同步 ContextDB 架构决策与工作区状态',
      '统一团队模型网关策略、路由分组、故障切换与客户端默认配置',
      '十款编码客户端跨会话审计轨迹与交付前实证凭据归档',
    ],
    highlightsEyebrow: 'Pro 核心能力',
    highlightsTitle: '延续开源内核能力，补齐团队协同与治理拼图',
    highlights: [
      {
        tag: '01 · 同步',
        title: '混合工作区同步',
        desc: '本地执行不卡顿，跨设备与团队成员安全同步 ContextDB 架构裁定、Memo 与任务检查点。',
      },
      {
        tag: '02 · 网关',
        title: '团队模型网关治理',
        desc: '集中配置上游供应商、协议适配、路由分组与容灾策略，让全组客户端开箱对齐。',
      },
      {
        tag: '03 · 记忆',
        title: '共享 ContextDB 知识库',
        desc: '把已验证的修复结论与仓库边界沉淀为团队常驻事实，新会话与新成员即刻继承。',
      },
      {
        tag: '04 · 协同',
        title: '多智能体舰队编排',
        desc: '支撑大规模并行任务图派发、子代理写入边界隔离与长时运行断点续传。',
      },
      {
        tag: '05 · 安全',
        title: '角色与凭据隔离边界',
        desc: '上游密钥与脱敏映射不出安全域，配合结构化门禁与可核查审计日志保障合规。',
      },
      {
        tag: '06 · 支持',
        title: '优先工程技术支持',
        desc: '提供定制客户端投影适配、私有网关拓扑部署与企业 CI 验收门禁落地指导。',
      },
    ],
    compareEyebrow: '版本对比',
    compareTitle: 'AIOS Core（MIT 开源）与 AIOS Pro',
    compareHeaders: ['能力维度', 'AIOS Core（MIT）', 'AIOS Pro'],
    compareRows: [
      {
        feature: 'ContextDB 会话记忆与 Memo 仓库',
        core: '完整内置（本机工作区）',
        pro: '完整内置 + 团队混合同步',
      },
      {
        feature: 'Direct / Guarded / Planned 自适应路由',
        core: '完整内置',
        pro: '完整内置 + 团队统一策略模板',
      },
      {
        feature: '十款编码客户端配置投影',
        core: '完整内置',
        pro: '完整内置 + 组织级预设下发',
      },
      {
        feature: '本地模型网关 (127.0.0.1:8686)',
        core: '完整内置',
        pro: '完整内置 + 集中路由治理',
      },
      {
        feature: '交付验收凭据与审计记录',
        core: '本地仓库留存',
        pro: '跨成员可检索审计归档',
      },
      {
        feature: '部署与服务支持',
        core: 'MIT 开源自主维护',
        pro: '托管控制台 + 优先工程支持',
      },
    ],
    bottomEyebrow: '面向团队落地',
    bottomTitle: '立即访问 aios-pro.rexai.top',
    bottomDesc:
      '无需推翻你现有的本机 CLI 与 Console 习惯——当团队需要共享记忆、统一网关策略与云端工作台时，无缝接入 AIOS Pro。',
    bottomCta: '打开 aios-pro.rexai.top',
  },
  ja: {
    metaTitle: 'AIOS Pro — チームオーケストレーション＆ゲートウェイ管理プレーン',
    metaDescription:
      'ローカル優先の AIOS Core を基盤に、ハイブリッドワークスペース同期、共有 ContextDB ナレッジ、チーム向けゲートウェイ統制を aios-pro.rexai.top で提供します。',
    eyebrow: 'AIOS Pro · チーム・クラウド制御プレーン',
    h1: '単一マシンの AIOS を、エンジニアリングチーム全体へ。',
    lede: 'AIOS Core と同じ Rex ワークフローと ContextDB を基盤に、aios-pro.rexai.top でハイブリッド同期、モデルゲートウェイ統制、共有監査証跡を提供します。',
    ctaPrimary: 'AIOS Pro を開く',
    ctaSecondary: 'OSS ドキュメントを見る',
    domainHint: 'aios-pro.rexai.top',
    spotlightTitle: 'マルチクライアント開発チームのための制御基盤',
    spotlightPoints: [
      'オフライン作業を妨げないローカル＋クラウドのハイブリッド ContextDB 同期',
      'チーム共通のモデルゲートウェイ方針・ルーティンググループ・認証境界の一元管理',
      '10種類のコーディング CLI を横断する検証証跡と監査ログ',
    ],
    highlightsEyebrow: 'Pro の機能',
    highlightsTitle: 'Core の信頼性をそのままに、チーム運用の要件を網羅',
    highlights: [
      {
        tag: '01 · SYNC',
        title: 'ハイブリッドワークスペース同期',
        desc: 'ローカルの高速実行を維持しながら、ContextDB の設計判断やメモを端末・メンバー間で安全に同期します。',
      },
      {
        tag: '02 · GATEWAY',
        title: 'チームモデルゲートウェイ統制',
        desc: 'プロバイダー設定、フェイルオーバー規則、ロール別モデル割当を組織単位で標準化します。',
      },
      {
        tag: '03 · MEMORY',
        title: '共有 ContextDB ナレッジ',
        desc: '検証済みの修正方針やリポジトリ制約をチーム全体で継承し、新規セッションでも前提を失いません。',
      },
      {
        tag: '04 · FLEET',
        title: 'マルチエージェント協調制御',
        desc: '並列タスクグラフのディスパッチ、書き込み境界の分離、長時間実行チェックポイントを統合管理します。',
      },
      {
        tag: '05 · SECURITY',
        title: '権限・シークレット境界管理',
        desc: '上流 API キーをエージェントのプロンプトから隔離し、マスキングと監査ログで安全性を担保します。',
      },
      {
        tag: '06 · SUPPORT',
        title: '優先エンジニアリングサポート',
        desc: 'カスタムクライアント連携、ゲートウェイ構成設計、CI 検証ゲートの導入を支援します。',
      },
    ],
    compareEyebrow: 'エディション比較',
    compareTitle: 'AIOS Core (MIT) と AIOS Pro',
    compareHeaders: ['機能', 'AIOS Core (MIT)', 'AIOS Pro'],
    compareRows: [
      {
        feature: 'ContextDB セッション記憶',
        core: '標準搭載（ローカル単体）',
        pro: '標準搭載＋チームハイブリッド同期',
      },
      {
        feature: 'Direct / Guarded / Planned ルーティング',
        core: '標準搭載',
        pro: '標準搭載＋共有ポリシーテンプレート',
      },
      {
        feature: '10種のクライアント構成投影',
        core: '標準搭載',
        pro: '標準搭載＋組織プロファイル管理',
      },
      {
        feature: 'ローカルゲートウェイ (127.0.0.1:8686)',
        core: '標準搭載',
        pro: '標準搭載＋集中ルーティング統制',
      },
      {
        feature: '検証証跡・監査アーカイブ',
        core: 'ローカルリポジトリ保存',
        pro: 'チーム横断検索対応アーカイブ',
      },
      {
        feature: '運用・サポート',
        core: 'MIT オープンソース自己管理',
        pro: 'ホストポータル＋優先サポート',
      },
    ],
    bottomEyebrow: 'チーム導入へ',
    bottomTitle: 'aios-pro.rexai.top で詳細を見る',
    bottomDesc:
      '既存のローカル CLI と Console のワークフローを保ったまま、共有メモリとゲートウェイ統制が必要なタイミングで AIOS Pro を連携できます。',
    bottomCta: 'aios-pro.rexai.top へ移動',
  },
  ko: {
    metaTitle: 'AIOS Pro — 팀 오케스트레이션 및 게이트웨이 제어 플레인',
    metaDescription:
      '로컬 우선 AIOS Core를 기반으로 하이브리드 워크스페이스 동기화, 팀 ContextDB 지식 공유, 모델 게이트웨이 거버넌스를 aios-pro.rexai.top에서 제공합니다.',
    eyebrow: 'AIOS Pro · 팀 & 클라우드 제어 플레인',
    h1: '로컬 AIOS 워크플로를 엔지니어링 팀 전체로 확장하세요.',
    lede: 'AIOS Core와 동일한 Rex 오케스트레이션 및 ContextDB 코어를 바탕으로, aios-pro.rexai.top에서 하이브리드 워크스페이스 동기화와 팀 모델 게이트웨이 거버넌스를 제공합니다.',
    ctaPrimary: 'AIOS Pro 바로가기',
    ctaSecondary: '오픈소스 문서 보기',
    domainHint: 'aios-pro.rexai.top',
    spotlightTitle: '멀티 클라이언트 개발 팀을 위한 설계',
    spotlightPoints: [
      '오프라인 작업을 유지하면서 ContextDB 결정 사항과 워크스페이스 상태를 안전하게 동기화',
      '팀 표준 모델 게이트웨이 정책, 라우팅 그룹 및 자격 증명 경계 중앙 관리',
      '10개 코딩 CLI 전반의 사전 검증 증적 및 감사 기록 통합',
    ],
    highlightsEyebrow: 'Pro 핵심 기능',
    highlightsTitle: 'Core의 안정성 위에 팀 협업과 거버넌스를 더했습니다',
    highlights: [
      {
        tag: '01 · SYNC',
        title: '하이브리드 워크스페이스 동기화',
        desc: '로컬 실행 속도를 그대로 유지하면서 ContextDB 메모와 작업 체크포인트를 워크스테이션 간에 동기화합니다.',
      },
      {
        tag: '02 · GATEWAY',
        title: '팀 모델 게이트웨이 거버넌스',
        desc: '프로바이더 엔드포인트, 라우팅 그룹, 장애 조치 규칙을 팀 단위로 일관되게 배포합니다.',
      },
      {
        tag: '03 · MEMORY',
        title: '공유 ContextDB 지식 베이스',
        desc: '검증된 아키텍처 결정과 저장소 제약 조건을 팀원과 공유하여 새 세션에서도 맥락을 이어갑니다.',
      },
      {
        tag: '04 · FLEET',
        title: '멀티 에이전트 플릿 조율',
        desc: '병렬 작업 그래프, 서브에이전트 쓰기 경계, 장기 실행 하네스 체크포인트를 팀 규모로 운영합니다.',
      },
      {
        tag: '05 · SECURITY',
        title: '역할 및 자격 증명 격리',
        desc: '상위 API 키를 에이전트 프롬프트로부터 분리하고 마스킹 규칙 및 감사 로그를 제공합니다.',
      },
      {
        tag: '06 · SUPPORT',
        title: '우선 엔지니어링 지원',
        desc: '맞춤형 클라이언트 프로젝션, 사설 게이트웨이 토폴로지, CI 검증 게이트 구축을 지원합니다.',
      },
    ],
    compareEyebrow: '에디션 비교',
    compareTitle: 'AIOS Core (MIT) vs. AIOS Pro',
    compareHeaders: ['기능', 'AIOS Core (MIT)', 'AIOS Pro'],
    compareRows: [
      {
        feature: 'ContextDB 세션 메모리 & 메모 저장소',
        core: '기본 포함 (단일 워크스테이션)',
        pro: '기본 포함 + 팀 하이브리드 동기화',
      },
      {
        feature: 'Direct / Guarded / Planned 라우팅',
        core: '기본 포함',
        pro: '기본 포함 + 조직 공통 정책',
      },
      {
        feature: '10개 코딩 클라이언트 프로젝션',
        core: '기본 포함',
        pro: '기본 포함 + 팀 프로필 배포',
      },
      {
        feature: '로컬 모델 게이트웨이 (127.0.0.1:8686)',
        core: '기본 포함',
        pro: '기본 포함 + 중앙 라우팅 거버넌스',
      },
      {
        feature: '검증 증적 및 감사 아카이브',
        core: '로컬 저장소 보관',
        pro: '팀 전체 검색 가능 감사 로그',
      },
      {
        feature: '배포 및 기술 지원',
        core: 'MIT 오픈소스 자체 운영',
        pro: '호스트 포털 & 우선 지원',
      },
    ],
    bottomEyebrow: '팀 확장을 위한 선택',
    bottomTitle: 'aios-pro.rexai.top에서 시작하세요',
    bottomDesc:
      '기존 로컬 CLI와 Console 워크플로를 바꾸지 않고, 팀 메모리 공유와 게이트웨이 거버넌스가 필요할 때 AIOS Pro를 연결하세요.',
    bottomCta: 'aios-pro.rexai.top 열기',
  },
};
