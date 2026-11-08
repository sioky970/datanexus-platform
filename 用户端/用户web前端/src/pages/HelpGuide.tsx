/**
 * HelpGuide —— 平台使用说明页面
 *
 * 以左侧目录 + 右侧内容的布局展示平台完整使用说明。
 * 目录支持点击跳转与滚动高亮，内容覆盖数据上传、分析、报告等全部功能。
 */

import { useState, useEffect, useRef, useCallback } from "react"
import {
  BookOpen,
  Rocket,
  LogIn,
  Store,
  Upload,
  LayoutDashboard,
  BarChart3,
  Search,
  Package,
  Wallet,
  FileText,
  Newspaper,
  Settings,
  Crown,
  HelpCircle,
  ChevronRight,
  Info,
  CheckCircle2,
  AlertCircle,
} from "lucide-react"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { Badge } from "@/components/ui/badge"
import { APP_VERSION, BACKEND_VERSION } from "@/config/version"

// ── 目录结构 ──

interface TocItem {
  id: string
  label: string
  icon: React.FC<{ size?: number; className?: string }>
}

const tocItems: TocItem[] = [
  { id: "overview", label: "平台概述", icon: BookOpen },
  { id: "quick-start", label: "快速开始", icon: Rocket },
  { id: "login", label: "账号与登录", icon: LogIn },
  { id: "shop", label: "店铺管理", icon: Store },
  { id: "upload", label: "数据上传", icon: Upload },
  { id: "dashboard", label: "数据总览", icon: LayoutDashboard },
  { id: "store-ops", label: "店铺经营分析", icon: BarChart3 },
  { id: "search", label: "搜索流量分析", icon: Search },
  { id: "product", label: "商品中心", icon: Package },
  { id: "cost", label: "成本管理", icon: Wallet },
  { id: "reports", label: "分析报告", icon: FileText },
  { id: "industry", label: "行业数据", icon: Newspaper },
  { id: "settings", label: "设置", icon: Settings },
  { id: "pricing", label: "套餐与版本", icon: Crown },
  { id: "faq", label: "常见问题", icon: HelpCircle },
]

// ── 数据类型表格 ──

const dataTypes = [
  { type: "交易概况", keyword: "包含「交易概况」", desc: "成交金额、成交单量、成交客户数等日维度数据" },
  { type: "商品概况", keyword: "包含「商品概况」", desc: "商品访客数、成交金额等商品日维度数据" },
  { type: "流量概况-核心指标", keyword: "包含「流量概况」+「核心指标」", desc: "店铺访客数、店铺浏览量等日维度数据" },
  { type: "流量来源-结构分析", keyword: "包含「流量来源」或「流量结构分析」", desc: "各渠道日维度流量数据" },
  { type: "流量来源-渠道汇总", keyword: "包含「来源渠道」+「汇总」", desc: "渠道汇总访客数" },
  { type: "商品 SPU 快照", keyword: "文件名含「SPU」", desc: "商品 SPU 级别快照（类目、品牌、价格、库存、状态）" },
  { type: "商品 SKU 快照", keyword: "文件名含「SKU」", desc: "商品 SKU 级别快照（销售属性、库存、评价、好评率）" },
  { type: "搜索流量-关键词排名", keyword: "包含「搜索流量」「排名定位」", desc: "关键词排名、曝光、点击、成交数据" },
]

// ── 店铺经营页面 ──

const storeOpsPages = [
  { name: "交易趋势", desc: "成交金额、成交单量、成交客户数的日维度趋势", en: "Transaction Trends" },
  { name: "渠道分析", desc: "各流量渠道的访客来源、占比与趋势", en: "Channel Analysis" },
  { name: "转化漏斗", desc: "曝光→点击→访问→加购→成交各阶段转化率", en: "Conversion Funnel" },
  { name: "销售分析", desc: "销售额趋势、客单价、订单量分析", en: "Sales Analysis" },
  { name: "营销分析", desc: "广告投放渠道效果、付费与免费流量占比", en: "Marketing Analysis" },
  { name: "产品文本方案", desc: "SKU 标题/广告语/阵列布局/店铺营销方案生成", en: "Product Copy" },
  { name: "收入分析", desc: "收入总额、来源分布、趋势分析", en: "Revenue Analysis" },
  { name: "订单分析", desc: "订单量趋势、来源分布、明细数据", en: "Order Analysis" },
  { name: "流量质量", desc: "跳出率、平均停留时长、人均浏览页面数", en: "Traffic Quality" },
  { name: "渠道对比", desc: "多渠道访客数、成交金额横向对比", en: "Channel Comparison" },
  { name: "转化分析", desc: "整体转化率趋势、各渠道转化率对比", en: "Conversion Analysis" },
  { name: "用户行为", desc: "新老访客占比、访客行为路径、活跃度", en: "User Behavior" },
]

// ── 搜索流量页面 ──

const searchPages = [
  { name: "搜索流量分析", desc: "曝光、点击、成交的日维度趋势" },
  { name: "搜索质量分析", desc: "点击率分布、转化率分布、高质量关键词识别" },
  { name: "关键词价值", desc: "关键词成交金额排行、投入产出比、高价值识别" },
  { name: "关键词策略", desc: "排名提升潜力、高转化低曝光、标题优化建议" },
]

// ── 报告类型 ──

const reportTypes = [
  { type: "总体分析", desc: "店铺经营全局概览：销售额、流量、转化、商品、口碑等多维度综合诊断" },
  { type: "商品分析", desc: "商品结构、爆款与滞销品、SKU 贡献度、价格带分布等深度分析" },
  { type: "流量分析", desc: "流量渠道结构、来源质量、搜索漏斗、推荐与外部引流等分析" },
  { type: "关键词分析", desc: "搜索关键词排名、曝光、点击、转化效率及投放建议" },
  { type: "未来运营规划", desc: "基于当前数据生成未来运营行动计划，包含商品调整、广告优化" },
  { type: "日报总结", desc: "当日经营数据汇总与诊断，快速识别当日异常与机会" },
  { type: "周报总结", desc: "本周经营数据趋势分析与环比诊断，输出重点问题与建议" },
]

// ── 套餐 ──

const plans = [
  { name: "Pro版", positioning: "成长型商家入门", reports: "每月 100 次", shops: "3 个", planIcon: false },
  { name: "Max版", positioning: "进阶商家全功能", reports: "每月 500 次", shops: "10 个", planIcon: true },
  { name: "Ultra版", positioning: "大型商家定制", reports: "无限次", shops: "无限", planIcon: false },
]

// ── FAQ ──

const faqs = [
  {
    q: "上传文件后分析页面没有数据？",
    a: "请检查：1) 文件名是否包含正确的关键词（如「交易概况」「流量概况」等）；2) 文件第一行是否为表头行；3) 文件是否为 .xlsx、.xls 或 .csv 格式；4) 在「上传数据日志」页面查看上传记录与入库状态。",
  },
  {
    q: "如何切换查看不同店铺的数据？",
    a: "在「店铺数据上传」页面或数据总览页面顶部选择目标店铺，切换后所有分析页面自动加载该店铺数据。",
  },
  {
    q: "数据上传后多久能在分析页面看到？",
    a: "数据入库后各分析页面立即生效。如未自动刷新，可点击页面右上角的「刷新」按钮手动刷新。",
  },
  {
    q: "分析报告生成需要多长时间？",
    a: "报告生成时间取决于数据量与分析维度，通常在 1-3 分钟内完成。生成过程中请保持页面打开。",
  },
  {
    q: "行业数据与市场指数的数据来源是什么？",
    a: "行业数据、市场指数、京东流量页面的数据为基于行业参数生成的参考数据，用于提供行业视角的经营参考，非京东平台实时数据。",
  },
  {
    q: "如何修改绑定的行业？",
    a: "进入「行业数据」页面，点击「更换行业」即可重新选择。更换后，市场指数、京东流量、产品文本方案等页面的数据会自动刷新。",
  },
  {
    q: "忘记密码怎么办？",
    a: "请联系平台客服或专属客户经理重置密码。",
  },
  {
    q: "支持哪些浏览器？",
    a: "推荐使用 Chrome 90+ 或 Edge 90+ 浏览器。不建议使用 IE 浏览器。",
  },
]

// ── 组件 ──

interface HelpGuidePageProps {
  isDark?: boolean
}

export default function HelpGuide({}: HelpGuidePageProps) {
  const [activeSection, setActiveSection] = useState("overview")
  const contentRef = useRef<HTMLDivElement>(null)
  const sectionRefs = useRef<Record<string, HTMLElement>>({})

  // 滚动监听：高亮当前可见章节
  useEffect(() => {
    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            setActiveSection(entry.target.id)
          }
        }
      },
      { rootMargin: "-80px 0px -70% 0px", threshold: 0 }
    )

    tocItems.forEach((item) => {
      const el = document.getElementById(item.id)
      if (el) observer.observe(el)
    })

    return () => observer.disconnect()
  }, [])

  const scrollToSection = useCallback((id: string) => {
    const el = document.getElementById(id)
    if (el) {
      el.scrollIntoView({ behavior: "smooth", block: "start" })
    }
  }, [])

  return (
    <div className="flex h-full overflow-hidden">
      {/* 左侧目录 */}
      <aside className="hidden md:flex w-60 shrink-0 flex-col border-r bg-muted/30">
        <div className="border-b px-4 py-4">
          <div className="flex items-center gap-2">
            <BookOpen className="size-4 text-primary" />
            <span className="text-sm font-semibold">使用说明</span>
          </div>
          <p className="text-muted-foreground mt-1 text-xs">Help Guide</p>
        </div>
        <nav className="flex-1 overflow-y-auto scrollbar-thin px-2 py-3 space-y-0.5">
          {tocItems.map((item, idx) => {
            const Icon = item.icon
            const isActive = activeSection === item.id
            return (
              <button
                key={item.id}
                onClick={() => scrollToSection(item.id)}
                className={`flex w-full items-center gap-2.5 rounded-md px-3 py-2 text-left text-xs transition-colors ${
                  isActive
                    ? "bg-primary/10 text-primary font-medium"
                    : "text-muted-foreground hover:bg-muted hover:text-foreground"
                }`}
              >
                <span className="text-muted-foreground/60 w-4 text-center text-[11.5px] tabular-nums">
                  {idx + 1}
                </span>
                <Icon size={13} className={isActive ? "text-primary" : ""} />
                <span className="flex-1 truncate">{item.label}</span>
                {isActive && <ChevronRight size={12} className="text-primary" />}
              </button>
            )
          })}
        </nav>
      </aside>

      {/* 右侧内容 */}
      <div
        ref={contentRef}
        className="flex-1 overflow-y-auto scrollbar-thin"
      >
        <div className="mx-auto max-w-4xl space-y-10 px-6 py-8">
          {/* 页面标题 */}
          <div className="border-b pb-6">
            <h1 className="text-2xl font-bold">京策云图 · 使用说明</h1>
            <p className="text-muted-foreground mt-2 text-sm">
              面向京东电商商家的数据赋能平台 · 全面功能使用指南
            </p>
            <div className="mt-3 flex items-center gap-2">
              <Badge variant="outline" className="text-xs">{APP_VERSION}</Badge>
              <Badge variant="outline" className="text-xs">2026-08-07</Badge>
            </div>
          </div>

          {/* 1. 平台概述 */}
          <section id="overview" ref={(el) => { if (el) sectionRefs.current.overview = el }} className="scroll-mt-4 space-y-4">
            <SectionHeader icon={BookOpen} title="1. 平台概述" subtitle="Platform Overview" />
            <p className="text-sm leading-relaxed text-muted-foreground">
              京策云图（DataNexus）是面向京东电商商家的数据赋能平台。商家通过上传京东后台导出的经营数据文件（Excel/CSV），平台自动解析入库，并在多个分析页面中以图表、表格、报告等形式呈现店铺经营全貌。
            </p>
            <div className="rounded-lg border bg-muted/30 p-4">
              <p className="mb-2 text-xs font-semibold text-foreground">核心数据流</p>
              <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                <Badge variant="secondary">店铺数据导出 Excel/CSV</Badge>
                <ChevronRight size={14} className="text-muted-foreground/50" />
                <Badge variant="secondary">平台上传解析</Badge>
                <ChevronRight size={14} className="text-muted-foreground/50" />
                <Badge variant="secondary">入库存储</Badge>
                <ChevronRight size={14} className="text-muted-foreground/50" />
                <Badge variant="secondary">分析页面展示</Badge>
                <ChevronRight size={14} className="text-muted-foreground/50" />
                <Badge variant="secondary">报告生成</Badge>
              </div>
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              {[
                { title: "数据上传与解析", desc: "支持店铺数据、搜索数据等 8 类标准文件，前端解析后入库" },
                { title: "多维度经营分析", desc: "交易、流量、渠道、转化、商品、搜索等 20+ 分析页面" },
                { title: "分析报告生成", desc: "基于已入库的真实数据，生成总体、商品、流量等 7 种报告" },
                { title: "产品文本方案", desc: "根据品牌名称与产品特点，生成 SKU 标题、广告语等文案" },
                { title: "行业数据", desc: "绑定经营行业后，查看行业级宏观数据与市场参考指标" },
              ].map((item) => (
                <Card key={item.title}>
                  <CardContent className="p-4">
                    <p className="text-sm font-medium">{item.title}</p>
                    <p className="text-muted-foreground mt-1 text-xs">{item.desc}</p>
                  </CardContent>
                </Card>
              ))}
            </div>
          </section>

          {/* 2. 快速开始 */}
          <section id="quick-start" className="scroll-mt-4 space-y-4">
            <SectionHeader icon={Rocket} title="2. 快速开始" subtitle="Quick Start" />
            <Card>
              <CardHeader>
                <CardTitle className="text-sm">首次使用流程</CardTitle>
              </CardHeader>
              <CardContent>
                <ol className="space-y-3">
                  {[
                    { step: "访问平台", detail: "浏览器打开 https://www.datanexus-agent.com" },
                    { step: "登录账号", detail: "点击右上角「登录」，输入账号与密码" },
                    { step: "绑定店铺", detail: "登录后在业务应用中绑定您的京东店铺" },
                    { step: "上传数据", detail: "导出店铺数据文件，在「店铺数据上传」页面上传" },
                    { step: "查看分析", detail: "上传完成后，各分析页面自动展示数据" },
                    { step: "生成报告", detail: "在「分析报告」页面选择分析维度，生成经营分析报告" },
                  ].map((item, i) => (
                    <li key={i} className="flex gap-3">
                      <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-primary/10 text-xs font-medium text-primary">
                        {i + 1}
                      </span>
                      <div>
                        <p className="text-sm font-medium">{item.step}</p>
                        <p className="text-muted-foreground text-xs">{item.detail}</p>
                      </div>
                    </li>
                  ))}
                </ol>
              </CardContent>
            </Card>
            <div className="flex items-start gap-2 rounded-md border border-blue-500/30 bg-blue-500/10 px-3 py-2.5">
              <Info className="mt-0.5 size-4 shrink-0 text-blue-500" />
              <div className="text-xs text-blue-200">
                <p className="font-medium">前置条件</p>
                <ul className="mt-1 space-y-0.5 text-blue-200/80">
                  <li>• 拥有京东商家账号，可导出店铺数据</li>
                  <li>• 已注册京策云图账号并已开通套餐</li>
                  <li>• 推荐使用 Chrome / Edge 浏览器</li>
                </ul>
              </div>
            </div>
          </section>

          {/* 3. 账号与登录 */}
          <section id="login" className="scroll-mt-4 space-y-4">
            <SectionHeader icon={LogIn} title="3. 账号与登录" subtitle="Account & Login" />
            <Card>
              <CardContent className="space-y-3 p-4">
                <p className="text-sm font-medium">登录方式</p>
                <p className="text-muted-foreground text-xs">
                  平台目前支持<strong className="text-foreground">账号密码登录</strong>：
                </p>
                <ol className="space-y-2 text-xs text-muted-foreground">
                  <li>1. 访问平台首页，点击右上角「登录」</li>
                  <li>2. 在登录页选择「账号登录」标签</li>
                  <li>3. 输入账号（用户名）与密码</li>
                  <li>4. 点击「登录」按钮，成功后自动跳转到业务应用</li>
                </ol>
                <div className="flex items-start gap-2 rounded-md border border-amber-500/30 bg-amber-500/10 px-3 py-2">
                  <AlertCircle className="mt-0.5 size-3.5 shrink-0 text-amber-500" />
                  <p className="text-xs text-amber-200">
                    扫码登录与手机号登录功能正在开发中，暂未开放。
                  </p>
                </div>
                <div className="border-t pt-3">
                  <p className="text-sm font-medium">账号安全</p>
                  <ul className="mt-1 space-y-1 text-xs text-muted-foreground">
                    <li>• 登录后系统签发访问令牌（Token），有效期到期后自动刷新</li>
                    <li>• 令牌过期且刷新失败时，系统自动跳转回登录页</li>
                    <li>• 每个商户账号独立，平台采用「单商户单账号」模型</li>
                  </ul>
                </div>
              </CardContent>
            </Card>
          </section>

          {/* 4. 店铺管理 */}
          <section id="shop" className="scroll-mt-4 space-y-4">
            <SectionHeader icon={Store} title="4. 店铺管理" subtitle="Shop Management" />
            <div className="space-y-3">
              <Card>
                <CardContent className="p-4">
                  <p className="text-sm font-medium">店铺绑定</p>
                  <p className="text-muted-foreground mt-1 text-xs">
                    每个商户账号可绑定一个或多个京东店铺（数量取决于套餐版本）。绑定店铺后，上传的数据与分析结果均归属到对应店铺。
                  </p>
                </CardContent>
              </Card>
              <Card>
                <CardContent className="p-4">
                  <p className="text-sm font-medium">店铺切换</p>
                  <ul className="mt-1 space-y-1 text-xs text-muted-foreground">
                    <li>• 左侧边栏底部显示当前选中的店铺名称</li>
                    <li>• 在「店铺数据上传」页面可选择目标店铺</li>
                    <li>• 切换店铺后，各分析页面自动加载该店铺的数据</li>
                  </ul>
                </CardContent>
              </Card>
            </div>
          </section>

          {/* 5. 数据上传 */}
          <section id="upload" className="scroll-mt-4 space-y-4">
            <SectionHeader icon={Upload} title="5. 数据上传" subtitle="Data Upload · 核心功能" />
            <div className="flex items-start gap-2 rounded-md border border-primary/30 bg-primary/10 px-3 py-2.5">
              <Info className="mt-0.5 size-4 shrink-0 text-primary" />
              <p className="text-xs text-primary-foreground">
                数据上传是平台的核心功能。所有分析页面的数据均来源于此。
              </p>
            </div>

            <div>
              <p className="mb-2 text-sm font-semibold">支持的数据类型</p>
              <div className="overflow-hidden rounded-lg border">
                <table className="w-full text-xs">
                  <thead className="bg-muted/50">
                    <tr>
                      <th className="px-3 py-2 text-left font-medium">数据类型</th>
                      <th className="px-3 py-2 text-left font-medium">文件名关键词</th>
                      <th className="px-3 py-2 text-left font-medium">说明</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y">
                    {dataTypes.map((item) => (
                      <tr key={item.type} className="hover:bg-muted/30">
                        <td className="px-3 py-2 font-medium">{item.type}</td>
                        <td className="px-3 py-2 text-muted-foreground">{item.keyword}</td>
                        <td className="px-3 py-2 text-muted-foreground">{item.desc}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>

            <Card>
              <CardHeader>
                <CardTitle className="text-sm">上传操作步骤</CardTitle>
              </CardHeader>
              <CardContent>
                <ol className="space-y-2 text-xs text-muted-foreground">
                  <li>1. 进入「店铺数据上传」页面（侧边栏 → 店铺数据上传）</li>
                  <li>2. 选择目标店铺（如已绑定多个店铺）</li>
                  <li>3. 点击上传区域或拖拽文件到上传区</li>
                  <li>4. 系统自动解析文件，识别数据类型，显示文件名、行数、识别结果</li>
                  <li>5. 确认无误后，点击「入库」按钮</li>
                  <li>6. 入库成功后，各分析页面自动刷新展示最新数据</li>
                </ol>
              </CardContent>
            </Card>

            <div className="grid gap-3 sm:grid-cols-2">
              <Card>
                <CardContent className="p-4">
                  <p className="text-sm font-medium">文件格式要求</p>
                  <ul className="mt-1 space-y-1 text-xs text-muted-foreground">
                    <li>• 支持格式：<code className="rounded bg-muted px-1 py-0.5">.xlsx</code> <code className="rounded bg-muted px-1 py-0.5">.xls</code> <code className="rounded bg-muted px-1 py-0.5">.csv</code></li>
                    <li>• 第一行必须为表头行</li>
                    <li>• 文件名需包含对应关键词</li>
                    <li>• 单次上传建议不超过 5000 行</li>
                  </ul>
                </CardContent>
              </Card>
              <Card>
                <CardContent className="p-4">
                  <p className="text-sm font-medium">灵活入库</p>
                  <p className="mt-1 text-xs text-muted-foreground">
                    对于不符合 8 类标准格式的文件，平台提供「灵活入库」功能：系统自动识别文件中的结构化数据并提取入库，无需手动匹配数据类型。
                  </p>
                </CardContent>
              </Card>
            </div>
          </section>

          {/* 6. 数据总览 */}
          <section id="dashboard" className="scroll-mt-4 space-y-4">
            <SectionHeader icon={LayoutDashboard} title="6. 数据总览" subtitle="Dashboard" />
            <p className="text-sm text-muted-foreground">
              数据总览是登录后的默认页面，汇总展示当前店铺的核心经营指标。
            </p>
            <div className="grid gap-3 sm:grid-cols-3">
              {[
                { title: "核心指标卡片", desc: "成交金额、成交单量、成交客户数、店铺访客数、店铺浏览量" },
                { title: "趋势图表", desc: "按日期展示成交金额与访客数的变化趋势" },
                { title: "渠道分布", desc: "各流量渠道的访客占比饼图" },
              ].map((item) => (
                <Card key={item.title}>
                  <CardContent className="p-4">
                    <p className="text-sm font-medium">{item.title}</p>
                    <p className="text-muted-foreground mt-1 text-xs">{item.desc}</p>
                  </CardContent>
                </Card>
              ))}
            </div>
            <div className="flex items-start gap-2 rounded-md border border-blue-500/30 bg-blue-500/10 px-3 py-2">
              <Info className="mt-0.5 size-3.5 shrink-0 text-blue-500" />
              <p className="text-xs text-blue-200">
                页面顶部提供日期范围选择器，支持快捷选择（近 7 天 / 近 30 天 / 本月 / 上月）和自定义日期范围。若当前店铺尚未上传任何数据，页面显示引导提示。
              </p>
            </div>
          </section>

          {/* 7. 店铺经营分析 */}
          <section id="store-ops" className="scroll-mt-4 space-y-4">
            <SectionHeader icon={BarChart3} title="7. 店铺经营分析" subtitle="Store Operations · 12 个分析页面" />
            <p className="text-sm text-muted-foreground">
              店铺经营分组包含 12 个分析页面，全部基于用户上传的真实数据。顶部提供统一的日期范围选择器，切换后所有页面联动更新。
            </p>
            <div className="grid gap-2 sm:grid-cols-2">
              {storeOpsPages.map((item) => (
                <div key={item.name} className="rounded-lg border p-3 hover:bg-muted/30 transition-colors">
                  <div className="flex items-center justify-between">
                    <p className="text-sm font-medium">{item.name}</p>
                    <Badge variant="outline" className="text-[11.5px]">{item.en}</Badge>
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">{item.desc}</p>
                </div>
              ))}
            </div>
          </section>

          {/* 8. 搜索流量分析 */}
          <section id="search" className="scroll-mt-4 space-y-4">
            <SectionHeader icon={Search} title="8. 搜索流量分析" subtitle="Search Traffic · 4 个分析页面" />
            <p className="text-sm text-muted-foreground">
              基于用户上传的「搜索流量-关键词排名」数据，所有数据来自导出的店铺数据文件。
            </p>
            <div className="space-y-2">
              {searchPages.map((item, i) => (
                <div key={item.name} className="flex gap-3 rounded-lg border p-3">
                  <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-primary/10 text-xs font-medium text-primary">
                    {i + 1}
                  </span>
                  <div>
                    <p className="text-sm font-medium">{item.name}</p>
                    <p className="text-muted-foreground text-xs">{item.desc}</p>
                  </div>
                </div>
              ))}
            </div>
          </section>

          {/* 9. 商品中心 */}
          <section id="product" className="scroll-mt-4 space-y-4">
            <SectionHeader icon={Package} title="9. 商品中心" subtitle="Product Center · 4 个分析页面" />
            <p className="text-sm text-muted-foreground">
              基于用户上传的 SPU/SKU 快照数据。
            </p>
            <div className="grid gap-3 sm:grid-cols-2">
              {[
                { name: "商品概览", desc: "SPU/SKU 总数、在售商品数、总库存、平均好评率、类目分布、品牌分布、库存 Top 10" },
                { name: "SPU 管理", desc: "SPU 列表（商品名称、编码、类目、品牌、价格、库存、状态），支持筛选搜索" },
                { name: "SKU 管理", desc: "SKU 列表（销售属性、类目、品牌、价格、库存、评价数、好评率、状态）" },
                { name: "库存与评价", desc: "库存分布、评价数与好评率分析、库存预警商品、高评价商品识别" },
              ].map((item) => (
                <Card key={item.name}>
                  <CardContent className="p-4">
                    <p className="text-sm font-medium">{item.name}</p>
                    <p className="text-muted-foreground mt-1 text-xs">{item.desc}</p>
                  </CardContent>
                </Card>
              ))}
            </div>
          </section>

          {/* 10. 成本管理 */}
          <section id="cost" className="scroll-mt-4 space-y-4">
            <SectionHeader icon={Wallet} title="10. 成本管理" subtitle="Cost Management · 2 个页面" />
            <div className="grid gap-3 sm:grid-cols-2">
              <Card>
                <CardContent className="p-4">
                  <p className="text-sm font-medium">成本概览</p>
                  <ul className="mt-1 space-y-1 text-xs text-muted-foreground">
                    <li>• 成本总额</li>
                    <li>• 按成本类型汇总（各类型金额与占比饼图）</li>
                    <li>• 日维度成本趋势图</li>
                    <li>• 支持日期范围选择</li>
                  </ul>
                </CardContent>
              </Card>
              <Card>
                <CardContent className="p-4">
                  <p className="text-sm font-medium">成本明细</p>
                  <ul className="mt-1 space-y-1 text-xs text-muted-foreground">
                    <li>• 逐条成本记录（日期、类型、金额、备注）</li>
                    <li>• 支持按类型筛选</li>
                    <li>• 支持日期范围选择</li>
                  </ul>
                </CardContent>
              </Card>
            </div>
          </section>

          {/* 11. 分析报告 */}
          <section id="reports" className="scroll-mt-4 space-y-4">
            <SectionHeader icon={FileText} title="11. 分析报告" subtitle="Analysis Reports · 7 种报告" />
            <p className="text-sm text-muted-foreground">
              基于已入库的真实经营数据，生成结构化的经营分析报告。报告内容包含数据概览、趋势分析、问题诊断、行动建议等模块。
            </p>
            <div className="overflow-hidden rounded-lg border">
              <table className="w-full text-xs">
                <thead className="bg-muted/50">
                  <tr>
                    <th className="px-3 py-2 text-left font-medium">报告类型</th>
                    <th className="px-3 py-2 text-left font-medium">说明</th>
                  </tr>
                </thead>
                <tbody className="divide-y">
                  {reportTypes.map((item) => (
                    <tr key={item.type} className="hover:bg-muted/30">
                      <td className="px-3 py-2 font-medium whitespace-nowrap">{item.type}</td>
                      <td className="px-3 py-2 text-muted-foreground">{item.desc}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <Card>
              <CardHeader>
                <CardTitle className="text-sm">报告内容结构</CardTitle>
              </CardHeader>
              <CardContent>
                <div className="grid gap-2 sm:grid-cols-2">
                  {[
                    { title: "数据概览", desc: "核心指标卡片与同比/环比数据" },
                    { title: "趋势分析", desc: "关键指标的变化趋势图" },
                    { title: "问题诊断", desc: "自动识别的数据异常与经营问题" },
                    { title: "行动建议", desc: "针对性的优化建议与操作指引" },
                  ].map((item) => (
                    <div key={item.title} className="flex items-start gap-2">
                      <CheckCircle2 className="mt-0.5 size-3.5 shrink-0 text-emerald-500" />
                      <div>
                        <p className="text-xs font-medium">{item.title}</p>
                        <p className="text-muted-foreground text-[12.5px]">{item.desc}</p>
                      </div>
                    </div>
                  ))}
                </div>
              </CardContent>
            </Card>
          </section>

          {/* 12. 行业数据 */}
          <section id="industry" className="scroll-mt-4 space-y-4">
            <SectionHeader icon={Newspaper} title="12. 行业数据" subtitle="Industry Intelligence" />
            <Card>
              <CardContent className="p-4">
                <p className="text-sm font-medium">行业绑定</p>
                <p className="text-muted-foreground mt-1 text-xs">
                  进入「行业数据」页面，从 28 个京东一级类目中选择您的经营行业（如：生鲜水产、京东奢品、手机通讯等），点击「绑定」完成。
                </p>
                <p className="mt-2 text-xs text-muted-foreground">
                  绑定行业后，以下页面的数据将根据您选择的行业动态生成：行业数据、市场指数、京东流量、产品文本方案。
                </p>
              </CardContent>
            </Card>
            <div className="grid gap-3">
              {[
                { name: "行业数据", desc: "展示所选行业的宏观分析报告，包含 11 大章节：行业概述、市场规模、竞争格局、消费者画像、价格带分布、品牌分析、渠道分析、趋势预测、机会洞察、风险提示、行动建议" },
                { name: "市场指数", desc: "年度电商大盘指数曲线、细分类目指数对比、近期指数明细（过去 7 天）" },
                { name: "京东流量", desc: "实时核心指标卡片（PV/UV/GMV/订单/加购/在线/转化率/搜索热度）、24 小时流量分布、流量来源、设备分布、转化漏斗、热搜关键词 TOP 50、地域分布 TOP 10" },
              ].map((item) => (
                <Card key={item.name}>
                  <CardContent className="p-4">
                    <p className="text-sm font-medium">{item.name}</p>
                    <p className="text-muted-foreground mt-1 text-xs">{item.desc}</p>
                  </CardContent>
                </Card>
              ))}
            </div>
            <div className="flex items-start gap-2 rounded-md border border-amber-500/30 bg-amber-500/10 px-3 py-2.5">
              <AlertCircle className="mt-0.5 size-3.5 shrink-0 text-amber-500" />
              <p className="text-xs text-amber-200">
                行业数据、市场指数、京东流量页面的数据为基于行业参数生成的参考数据，非京东平台实时数据，仅供经营参考。
              </p>
            </div>
          </section>

          {/* 14. 设置 */}
          <section id="settings" className="scroll-mt-4 space-y-4">
            <SectionHeader icon={Settings} title="14. 设置" subtitle="Settings" />
            <div className="grid gap-3 sm:grid-cols-3">
              {[
                { name: "账户信息", desc: "查看与编辑账户资料（昵称、联系方式）、查看当前套餐" },
                { name: "安全设置", desc: "修改登录密码、查看账号安全状态" },
                { name: "关于与更新", desc: "查看前后端版本号、版本更新日志、运行环境信息" },
              ].map((item) => (
                <Card key={item.name}>
                  <CardContent className="p-4">
                    <p className="text-sm font-medium">{item.name}</p>
                    <p className="text-muted-foreground mt-1 text-xs">{item.desc}</p>
                  </CardContent>
                </Card>
              ))}
            </div>
          </section>

          {/* 16. 套餐与版本 */}
          <section id="pricing" className="scroll-mt-4 space-y-4">
            <SectionHeader icon={Crown} title="15. 套餐与版本" subtitle="Pricing Plans" />
            <div className="grid gap-3 sm:grid-cols-3">
              {plans.map((plan) => (
                <Card key={plan.name} className={plan.planIcon ? "border-primary/50" : ""}>
                  <CardContent className="p-4">
                    <div className="flex items-center gap-2">
                      <p className="text-sm font-bold">{plan.name}</p>
                      {plan.planIcon && <Badge className="text-[11.5px]">推荐</Badge>}
                    </div>
                    <p className="text-muted-foreground mt-1 text-xs">{plan.positioning}</p>
                    <div className="mt-3 space-y-1.5 border-t pt-3">
                      <div className="flex justify-between text-xs">
                        <span className="text-muted-foreground">AI 分析报告</span>
                        <span className="font-medium">{plan.reports}</span>
                      </div>
                      <div className="flex justify-between text-xs">
                        <span className="text-muted-foreground">店铺绑定</span>
                        <span className="font-medium">{plan.shops}</span>
                      </div>
                    </div>
                  </CardContent>
                </Card>
              ))}
            </div>
            <div className="rounded-lg border bg-muted/30 p-4">
              <p className="mb-1 text-xs font-semibold">版本号格式</p>
              <p className="text-xs text-muted-foreground">
                <code className="rounded bg-muted px-1.5 py-0.5">YYYYMMDD-XNNN</code> — 发布日期 + 类型（F=前端 / B=后端 / A=全栈）+ 当日序号
              </p>
              <p className="mt-2 text-xs text-muted-foreground">
                当前版本：前端 <Badge variant="outline" className="text-[11.5px]">{APP_VERSION}</Badge> · 后端 <Badge variant="outline" className="text-[11.5px]">{BACKEND_VERSION}</Badge>
              </p>
            </div>
          </section>

          {/* 17. 常见问题 */}
          <section id="faq" className="scroll-mt-4 space-y-4">
            <SectionHeader icon={HelpCircle} title="16. 常见问题" subtitle="FAQ" />
            <div className="space-y-2">
              {faqs.map((item, i) => (
                <Card key={i}>
                  <CardContent className="p-4">
                    <p className="text-sm font-medium">Q: {item.q}</p>
                    <p className="text-muted-foreground mt-1.5 text-xs leading-relaxed">
                      A: {item.a}
                    </p>
                  </CardContent>
                </Card>
              ))}
            </div>
          </section>

          {/* 底部 */}
          <div className="border-t py-6 text-center">
            <p className="text-muted-foreground text-xs">
              如有其他问题，请联系平台客服或查阅平台帮助文档。
            </p>
            <p className="text-muted-foreground/60 mt-2 text-[12.5px]">
              京策云图 DataNexus · {APP_VERSION} · 2026-08-07
            </p>
          </div>
        </div>
      </div>
    </div>
  )
}

// ── 子组件：章节标题 ──

function SectionHeader({
  icon: Icon,
  title,
  subtitle,
}: {
  icon: React.FC<{ size?: number; className?: string }>
  title: string
  subtitle: string
}) {
  return (
    <div className="flex items-center gap-3 border-b pb-2">
      <Icon size={18} className="text-primary" />
      <div>
        <h2 className="text-base font-semibold">{title}</h2>
        <p className="text-muted-foreground text-xs">{subtitle}</p>
      </div>
    </div>
  )
}
