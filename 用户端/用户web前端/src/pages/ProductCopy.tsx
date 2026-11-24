import { useState, useMemo } from "react"
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query"
import {
  BarChart,
  Bar,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  ResponsiveContainer,
  Cell,
} from "recharts"
import {
  RefreshCw,
  Loader2,
  Sparkles,
  Package,
  Megaphone,
  LayoutGrid,
  Store,
  KeyRound,
  AlertTriangle,
  Lightbulb,
  Clock,
  History,
  ChevronDown,
  ChevronRight,
  Info,
  FileText,
  ShieldCheck,
  CalendarClock,
  TrendingUp,
  Plus,
  X,
  Save,
  Tag,
  Map as MapIcon,
  MapPin,
  Copy,
  Check,
} from "lucide-react"
import { toast } from "sonner"

import {
  fetchProductCopy,
  fetchProductCopyHistory,
  fetchProductCopyById,
  fetchProductCopyConfig,
  fetchMerchantBrands,
  saveProductCopyConfig,
  generateProductCopy,
  fetchRegionKeywords,
  type ProductCopy,
  type ProductCopyHistoryItem,
  type ProductCopyConfig,
  type ProvinceKeyword,
  type MarketingDirectionOption,
} from "@/lib/product-copy"
import { fetchUserBinding } from "@/lib/industry-api"
import { formatDateTime } from "@/lib/date-format"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { cn } from "@/lib/utils"
import { DataHint } from "@/components/DataHint"

// ── 颜色常量 ──

const HEAT_COLORS = ["#ef4444", "#f97316", "#f59e0b", "#eab308", "#84cc16", "#22c55e", "#10b981", "#06b6d4", "#3b82f6", "#6366f1"]

const TIER_COLORS: Record<string, string> = {
  引流款: "bg-blue-500/15 text-blue-400 border-blue-500/30",
  利润款: "bg-emerald-500/15 text-emerald-400 border-emerald-500/30",
  关键词覆盖款: "bg-cyan-500/15 text-cyan-400 border-cyan-500/30",
  形象款: "bg-violet-500/15 text-violet-400 border-violet-500/30",
  搭配款: "bg-amber-500/15 text-amber-400 border-amber-500/30",
}

const RELEVANCE_COLORS: Record<string, string> = {
  高: "text-emerald-400",
  中: "text-amber-400",
  低: "text-red-400",
}

// ── 用户行业绑定提示文案 hook ──
// 基于绑定行业/细分行业动态生成示例/提示文案，杜绝遗留生鲜/大闸蟹等特化内容；
// 未绑定时使用中性通用表达。供 ConfigForm / ProductCopyContent / ChinaMapRegion 复用。
function useIndustryCopyHints() {
  const { data: binding } = useQuery({
    queryKey: ["user-industry-binding"],
    queryFn: fetchUserBinding,
    staleTime: 10 * 60 * 1000,
  })
  const industryHint = binding?.subIndustry?.trim() || binding?.industryName?.trim() || ""
  return {
    brandPlaceholder: industryHint
      ? `例：${industryHint}类目下的品牌名`
      : "例：填写您的品牌名称",
    featurePlaceholder: industryHint
      ? `输入特点后按回车添加，例：${industryHint}相关卖点、材质/工艺、规格、服务保障`
      : "输入特点后按回车添加，例：核心卖点、规格、服务保障",
    competitiveTip: industryHint
      ? `差异化方向：若竞品均主打"低价"则走"品质保障"路线，若竞品均主打"基础款"则突出"${industryHint}专属规格/服务/场景"等差异。`
      : `差异化方向：若竞品均主打"低价"则走"品质保障"路线，若竞品均主打"基础款"则突出"规格/服务/场景"等差异。`,
    complianceTip: industryHint
      ? `禁用"最/第一/国家级/顶级/极品/最佳/首个/独家"等极限词；不得宣称医疗/保健功效；产地、认证与服务承诺（如${industryHint}相关）需真实可查，否则构成虚假宣传。`
      : `禁用"最/第一/国家级/顶级/极品/最佳/首个/独家"等极限词；不得宣称医疗/保健功效；产地、认证与服务承诺需真实可查，否则构成虚假宣传。`,
    mapTip: industryHint
      ? `地图按各省地理方位近似排列，颜色深浅代表${industryHint}产品在该省份的市场接受度。点击任意省份查看该地区热门关键词与消费偏好，可据此为 SKU 标题与广告语融入地域化关键词。`
      : `地图按各省地理方位近似排列，颜色深浅代表产品在该省份的市场接受度。点击任意省份查看该地区热门关键词与消费偏好，可据此为 SKU 标题与广告语融入地域化关键词。`,
  }
}

/** 复制文本到剪贴板（Clipboard API + execCommand 兜底，兼容 Tauri webview） */
async function copyToClipboard(text: string): Promise<boolean> {
  if (navigator.clipboard && window.isSecureContext) {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      // 继续走兜底
    }
  }
  try {
    const textarea = document.createElement("textarea")
    textarea.value = text
    textarea.style.position = "fixed"
    textarea.style.left = "-9999px"
    textarea.style.top = "0"
    document.body.appendChild(textarea)
    textarea.focus()
    textarea.select()
    const ok = document.execCommand("copy")
    document.body.removeChild(textarea)
    return ok
  } catch {
    return false
  }
}

// ── 可展开区块 ──

function ExpandableSection({
  title,
  icon: Icon,
  iconColor,
  children,
  defaultOpen = true,
}: {
  title: string
  icon: typeof Package
  iconColor: string
  children: React.ReactNode
  defaultOpen?: boolean
}) {
  const [open, setOpen] = useState(defaultOpen)
  return (
    <Card>
      <button
        className="flex w-full items-center justify-between px-6 py-4 text-left"
        onClick={() => setOpen(!open)}
      >
        <div className="flex items-center gap-2">
          <Icon className={cn("size-4", iconColor)} />
          <span className="text-sm font-semibold">{title}</span>
        </div>
        {open ? (
          <ChevronDown className="text-muted-foreground size-4" />
        ) : (
          <ChevronRight className="text-muted-foreground size-4" />
        )}
      </button>
      {open && <div className="border-t px-6 py-4">{children}</div>}
    </Card>
  )
}

// ── 主组件 ──

export function ProductCopy() {
  const queryClient = useQueryClient()
  const [isGenerating, setIsGenerating] = useState(false)
  const [showHistory, setShowHistory] = useState(false)
  const [viewingHistoryId, setViewingHistoryId] = useState<string | null>(null)

  // ── 配置状态 ──
  const [brandName, setBrandName] = useState("")
  const [features, setFeatures] = useState<string[]>([])
  const [featureInput, setFeatureInput] = useState("")
  const [skuCount, setSkuCount] = useState(5)
  const [marketingDirection, setMarketingDirection] = useState("sales_volume")
  const [marketingDirections, setMarketingDirections] = useState<MarketingDirectionOption[]>([])

  const { data: todayData, isLoading, isError, refetch } = useQuery({
    queryKey: ["product-copy"],
    queryFn: fetchProductCopy,
    staleTime: 5 * 60 * 1000,
  })

  const { data: historyData } = useQuery({
    queryKey: ["product-copy-history"],
    queryFn: fetchProductCopyHistory,
    enabled: showHistory,
    staleTime: 30 * 1000,
  })

  const { data: historyPlanData, isLoading: isLoadingHistoryPlan } = useQuery({
    queryKey: ["product-copy-by-id", viewingHistoryId],
    queryFn: () => fetchProductCopyById(viewingHistoryId!),
    enabled: !!viewingHistoryId,
    staleTime: 5 * 60 * 1000,
  })

  // 加载用户配置
  const { data: configData } = useQuery({
    queryKey: ["product-copy-config"],
    queryFn: fetchProductCopyConfig,
    staleTime: 10 * 60 * 1000,
  })

  // 管理员在管理后台为本商户设置的品牌列表（非空时品牌名称改为下拉选择）
  const { data: merchantBrands } = useQuery({
    queryKey: ["merchant-brands"],
    queryFn: fetchMerchantBrands,
    staleTime: 5 * 60 * 1000,
  })
  const brandOptions = merchantBrands?.brands ?? []

  // 配置加载后填充表单
  if (configData?.hasConfig && brandName === "" && configData.brandName) {
    setBrandName(configData.brandName)
    setFeatures(configData.features ?? [])
    setSkuCount(configData.skuCount ?? 5)
    setMarketingDirection(configData.marketingDirection ?? "sales_volume")
  }
  // 营销方向选项列表（无论是否有配置都返回）
  if (configData?.marketingDirections && marketingDirections.length === 0) {
    setMarketingDirections(configData.marketingDirections)
  }

  const handleAddFeature = () => {
    const trimmed = featureInput.trim()
    if (trimmed && !features.includes(trimmed)) {
      setFeatures([...features, trimmed])
      setFeatureInput("")
    }
  }

  const handleRemoveFeature = (idx: number) => {
    setFeatures(features.filter((_, i) => i !== idx))
  }

  const buildConfig = (): ProductCopyConfig => ({
    brandName: brandName.trim(),
    features,
    skuCount,
    marketingDirection,
  })

  const handleSaveConfig = async () => {
    if (!brandName.trim()) {
      toast.error("请填写品牌名称")
      return
    }
    try {
      await saveProductCopyConfig(buildConfig())
      toast.success("配置已保存")
      queryClient.invalidateQueries({ queryKey: ["product-copy-config"] })
    } catch (err) {
      toast.error("保存失败：" + (err as Error).message)
    }
  }

  const generateMutation = useMutation({
    mutationFn: async () => {
      const config = buildConfig()
      if (!config.brandName) {
        throw new Error("请先填写品牌名称")
      }
      // 先保存配置，再生成
      await saveProductCopyConfig(config)
      queryClient.invalidateQueries({ queryKey: ["product-copy-config"] })
      return generateProductCopy(config)
    },
    onMutate: () => setIsGenerating(true),
    onSuccess: (resp) => {
      queryClient.setQueryData(["product-copy"], resp)
      queryClient.invalidateQueries({ queryKey: ["product-copy-history"] })
      toast.success("产品文本方案已生成")
    },
    onError: (err: Error) => toast.error("生成失败：" + err.message),
    onSettled: () => setIsGenerating(false),
  })

  const currentData = viewingHistoryId ? historyPlanData : todayData
  const plan: ProductCopy | undefined = currentData?.plan
  const hasPlan = currentData?.hasPlan ?? false

  return (
    <div className="flex h-full flex-col overflow-y-auto scrollbar-thin">
      {/* 顶栏 */}
      <header className="border-b">
        <div className="flex h-16 items-center justify-between px-6">
          <div>
            <h1 className="text-base font-semibold">产品文本方案</h1>
            <p className="text-muted-foreground text-xs">
              Product Copy · SKU 标题/广告语/阵列布局/店铺营销/标题关键词 · 京东命名规则 + 广告法合规
            </p>
          </div>
          <div className="flex items-center gap-3">
            {currentData && (
              <Badge variant="outline" className="text-xs">
                {currentData.date}
                {currentData.createdAt ? ` · ${formatDateTime(currentData.createdAt)}` : ""}
              </Badge>
            )}
            <Button
              variant={showHistory ? "default" : "outline"}
              size="sm"
              onClick={() => {
                setShowHistory(!showHistory)
                if (!showHistory) setViewingHistoryId(null)
              }}
            >
              <History className="size-4" />
              历史记录
            </Button>
            {viewingHistoryId && (
              <Button variant="outline" size="sm" onClick={() => setViewingHistoryId(null)}>
                返回今日
              </Button>
            )}
            {!viewingHistoryId && (
              <Button size="sm" onClick={() => generateMutation.mutate()} disabled={isGenerating}>
                {isGenerating ? (
                  <>
                    <Loader2 className="size-4 animate-spin" />
                    AI 生成中…
                  </>
                ) : (
                  <>
                    <Sparkles className="size-4" />
                    {hasPlan ? "重新生成今日方案" : "生成今日方案"}
                  </>
                )}
              </Button>
            )}
          </div>
        </div>
      </header>

      <div className="space-y-6 p-6">
        {/* 统计口径说明 */}
        <div className="flex items-start gap-2 rounded-lg border border-cyan-500/30 bg-cyan-500/10 px-4 py-3">
          <Info className="mt-0.5 size-4 shrink-0 text-cyan-500" />
          <div className="text-xs leading-relaxed text-cyan-100">
            <span className="font-semibold">功能说明：</span>
            本页面由数据引擎 AI 生成产品 SKU 标题、广告语设计、SKU 阵列布局、店铺整体营销方案与标题关键词分析。
            所有标题满足京东商品 SKU 命名规则（品牌+品类+规格+卖点，尽量接近 60 字符），文案符合《广告法》禁用极限词与虚假宣传。
            方案结合当前日期、节假日、热门事件、季节概念等时间变量，关键词推荐不脱离产品本身属性。请先填写品牌名称与产品特点，AI 将据此定制方案。
          </div>
        </div>

        {/* 配置表单 */}
        {!viewingHistoryId && (
          <ConfigForm
            brandName={brandName}
            setBrandName={setBrandName}
            brandOptions={brandOptions}
            features={features}
            featureInput={featureInput}
            setFeatureInput={setFeatureInput}
            onAddFeature={handleAddFeature}
            onRemoveFeature={handleRemoveFeature}
            skuCount={skuCount}
            setSkuCount={setSkuCount}
            marketingDirection={marketingDirection}
            setMarketingDirection={setMarketingDirection}
            marketingDirections={marketingDirections}
            onSave={handleSaveConfig}
            onGenerate={() => generateMutation.mutate()}
            isGenerating={isGenerating}
          />
        )}

        {/* 中国地图组件 · 省域关键词偏好 */}
        <ChinaMapRegion />

        {/* 历史记录面板 */}
        {showHistory && (
          <HistoryPanel
            history={historyData?.history ?? []}
            isLoading={!historyData}
            total={historyData?.total ?? 0}
            viewingId={viewingHistoryId}
            onView={(id) => setViewingHistoryId(id)}
          />
        )}

        {/* 主内容 */}
        {isLoading || (viewingHistoryId && isLoadingHistoryPlan) ? (
          <Card>
            <CardContent className="flex items-center justify-center py-20">
              <Loader2 className="text-muted-foreground size-8 animate-spin" />
              <span className="text-muted-foreground ml-3">加载中…</span>
            </CardContent>
          </Card>
        ) : isError ? (
          <Card>
            <CardContent className="flex flex-col items-center justify-center py-20">
              <p className="text-muted-foreground">数据加载失败</p>
              <Button variant="outline" size="sm" className="mt-3" onClick={() => refetch()}>
                重试
              </Button>
            </CardContent>
          </Card>
        ) : isGenerating ? (
          <Card>
            <CardContent className="flex flex-col items-center justify-center py-20">
              <div className="relative">
                <Loader2 className="text-primary size-12 animate-spin" />
                <Sparkles className="text-primary absolute inset-0 m-auto size-5" />
              </div>
              <p className="mt-4 text-sm font-medium">AI 正在生成产品文本方案…</p>
              <p className="text-muted-foreground mt-1 text-xs">
                数据引擎 AI 正在为 {skuCount} 个 SKU 生成差异化标题与广告文案，预计 {skuCount > 10 ? "2-5 分钟" : "30-90 秒"}
              </p>
            </CardContent>
          </Card>
        ) : !hasPlan || !plan ? (
          <Card>
            <CardContent className="flex flex-col items-center justify-center py-20">
              <FileText className="text-muted-foreground size-12" />
              <p className="text-muted-foreground mt-4 text-sm">
                {viewingHistoryId ? "该历史记录不存在或已删除" : "今日尚未生成产品文本方案"}
              </p>
              <p className="text-muted-foreground mt-1 text-xs">
                {viewingHistoryId
                  ? "请返回今日或选择其他历史记录"
                  : "请在上方「产品配置」中填写品牌名称与特点，然后点击「保存并生成方案」"}
              </p>
            </CardContent>
          </Card>
        ) : (
          <ProductCopyContent plan={plan} />
        )}
      </div>
    </div>
  )
}

// ── 营销方向选择器 ──

/** 营销方向分组（按业务逻辑归类，便于用户在 25 个选项中快速定位） */
const MARKETING_DIRECTION_GROUPS: { label: string; keys: string[] }[] = [
  { label: "销售增长", keys: ["sales_volume", "hit_product", "new_product_launch", "inventory_clearance"] },
  { label: "流量获取", keys: ["new_customer", "long_tail_coverage", "category_occupation", "visual_impact"] },
  { label: "客单价与转化", keys: ["aov_increase", "repurchase", "scarcity_urgency", "value_for_money"] },
  { label: "品牌定位", keys: ["brand_awareness", "premium_positioning", "differentiation", "trust_building"] },
  { label: "营销场景", keys: ["festival_marketing", "gift_market", "b2b_bulk", "crossover_cobranded"] },
  { label: "运营策略", keys: ["profit_max", "content_seeding", "private_traffic", "member_exclusive", "word_of_mouth"] },
]

function MarketingDirectionSelector({
  value,
  onChange,
  options,
}: {
  value: string
  onChange: (v: string) => void
  options: MarketingDirectionOption[]
}) {
  const selected = options.find((d) => d.key === value)

  return (
    <div className="mt-4 space-y-2.5">
      <div className="flex items-center gap-2">
        <label className="text-sm font-medium">营销方向</label>
        <Badge variant="outline" className="text-[11.5px] text-amber-400">
          <TrendingUp className="mr-1 size-3" />
          核心策略
        </Badge>
      </div>
      <div className="grid gap-3 md:grid-cols-2">
        {/* 左：下拉选择器 */}
        <div className="space-y-1.5">
          <Select value={value} onValueChange={onChange} disabled={options.length === 0}>
            <SelectTrigger className="w-full">
              <SelectValue placeholder={options.length === 0 ? "加载中…" : "选择营销方向"} />
            </SelectTrigger>
            <SelectContent className="max-h-80">
              {options.length === 0 ? (
                <SelectItem value={value} disabled>
                  加载中…
                </SelectItem>
              ) : (
                MARKETING_DIRECTION_GROUPS.map((group) => {
                  const groupOptions = group.keys
                    .map((k) => options.find((o) => o.key === k))
                    .filter((o): o is MarketingDirectionOption => o !== undefined)
                  if (groupOptions.length === 0) return null
                  return (
                    <SelectGroup key={group.label}>
                      <SelectLabel className="text-xs font-semibold text-muted-foreground">
                        {group.label}
                      </SelectLabel>
                      {groupOptions.map((dir) => (
                        <SelectItem key={dir.key} value={dir.key} className="text-xs">
                          {dir.name}
                        </SelectItem>
                      ))}
                      <SelectSeparator />
                    </SelectGroup>
                  )
                })
              )}
            </SelectContent>
          </Select>
          <p className="text-[11.5px] text-muted-foreground">
            共 {options.length} 种营销方向可选，AI 将围绕所选方向生成全案内容
          </p>
        </div>

        {/* 右：选中方向的策略说明卡片 */}
        <div className="rounded-lg border border-amber-500/30 bg-amber-500/5 px-3 py-2.5">
          {selected ? (
            <div className="space-y-1.5">
              <div className="flex items-center gap-1.5">
                <Megaphone className="size-3.5 text-amber-500" />
                <span className="text-sm font-semibold text-amber-200">{selected.name}</span>
              </div>
              <p className="text-[12.5px] leading-relaxed text-amber-100/80">
                <span className="font-medium">方向说明：</span>
                {selected.description}
              </p>
              <p className="text-[12.5px] leading-relaxed text-amber-100/60">
                <span className="font-medium">AI 策略指引：</span>
                {selected.strategyHint}
              </p>
            </div>
          ) : (
            <div className="flex h-full items-center justify-center py-2 text-xs text-muted-foreground">
              请选择营销方向以查看策略说明
            </div>
          )}
        </div>
      </div>
    </div>
  )
}

// ── 配置表单 ──

function ConfigForm({
  brandName,
  setBrandName,
  brandOptions,
  features,
  featureInput,
  setFeatureInput,
  onAddFeature,
  onRemoveFeature,
  skuCount,
  setSkuCount,
  marketingDirection,
  setMarketingDirection,
  marketingDirections,
  onSave,
  onGenerate,
  isGenerating,
}: {
  brandName: string
  setBrandName: (v: string) => void
  brandOptions: string[]
  features: string[]
  featureInput: string
  setFeatureInput: (v: string) => void
  onAddFeature: () => void
  onRemoveFeature: (idx: number) => void
  skuCount: number
  setSkuCount: (v: number) => void
  marketingDirection: string
  setMarketingDirection: (v: string) => void
  marketingDirections: MarketingDirectionOption[]
  onSave: () => void
  onGenerate: () => void
  isGenerating: boolean
}) {
  const { brandPlaceholder, featurePlaceholder } = useIndustryCopyHints()
  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Tag className="size-4 text-indigo-500" />
          <CardTitle className="text-base">产品配置</CardTitle>
          <Badge variant="outline" className="text-[11.5px] text-indigo-400">保存后自动填充</Badge>
        </div>
        <CardDescription>
          填写品牌名称与产品特点，AI 将据此定制 SKU 标题、广告语与矩阵布局方案。配置自动保存在您的账户中。
        </CardDescription>
      </CardHeader>
      <CardContent>
        <div className="grid gap-4 md:grid-cols-2">
          {/* 品牌名称：管理员已设置品牌列表时下拉选择，否则手输 */}
          <div className="space-y-1.5">
            <label className="text-sm font-medium">
              品牌名称 <span className="text-red-400">*</span>
            </label>
            {brandOptions.length > 0 ? (
              <Select value={brandName || undefined} onValueChange={(v) => setBrandName(v)}>
                <SelectTrigger className="max-w-xs">
                  <SelectValue placeholder={brandPlaceholder} />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    {brandOptions.map((b) => (
                      <SelectItem key={b} value={b}>
                        {b}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            ) : (
              <Input
                value={brandName}
                onChange={(e) => setBrandName(e.target.value)}
                placeholder={brandPlaceholder}
                className="max-w-xs"
              />
            )}
            <p className="text-[11.5px] text-muted-foreground">
              {brandOptions.length > 0
                ? "品牌列表由管理员设置，请从下拉菜单中选择"
                : "所有 SKU 标题将以品牌名称开头"}
            </p>
          </div>

          {/* SKU 数量 */}
          <div className="space-y-1.5">
            <label className="text-sm font-medium">SKU 商品数量</label>
            <div className="flex items-center gap-3">
              <Input
                type="number"
                min={1}
                max={20}
                value={skuCount}
                onChange={(e) => setSkuCount(Math.min(20, Math.max(1, parseInt(e.target.value) || 5)))}
                className="w-24"
              />
              <span className="text-xs text-muted-foreground">
                用于分配矩阵布局（走量款/利润款/关键词覆盖款/形象款/搭配款）
              </span>
            </div>
          </div>
        </div>

        {/* 产品特点 */}
        <div className="mt-4 space-y-1.5">
          <label className="text-sm font-medium">产品特点 / 卖点</label>
          <div className="flex items-center gap-2">
            <Input
              value={featureInput}
              onChange={(e) => setFeatureInput(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault()
                  onAddFeature()
                }
              }}
              placeholder={featurePlaceholder}
              className="flex-1"
            />
            <Button variant="outline" size="sm" onClick={onAddFeature} disabled={!featureInput.trim()}>
              <Plus className="size-4" />
              添加
            </Button>
          </div>
          {features.length > 0 && (
            <div className="mt-2 flex flex-wrap gap-1.5">
              {features.map((f, i) => (
                <div
                  key={i}
                  className="flex items-center gap-1 rounded-full border border-indigo-500/30 bg-indigo-500/10 px-3 py-1 text-xs text-indigo-300"
                >
                  {f}
                  <button
                    onClick={() => onRemoveFeature(i)}
                    className="ml-1 text-indigo-400 hover:text-red-400"
                  >
                    <X className="size-3" />
                  </button>
                </div>
              ))}
            </div>
          )}
          <p className="text-[11.5px] text-muted-foreground">
            支持添加多个特点，AI 将在标题与广告语中融入这些卖点
          </p>
        </div>

        {/* 营销方向选择 */}
        <MarketingDirectionSelector
          value={marketingDirection}
          onChange={setMarketingDirection}
          options={marketingDirections}
        />

        {/* 操作按钮 */}
        <div className="mt-4 flex items-center gap-3 border-t pt-4">
          <Button variant="outline" size="sm" onClick={onSave}>
            <Save className="size-4" />
            保存配置
          </Button>
          <Button size="sm" onClick={onGenerate} disabled={isGenerating || !brandName.trim()}>
            {isGenerating ? (
              <>
                <Loader2 className="size-4 animate-spin" />
                AI 生成中…
              </>
            ) : (
              <>
                <Sparkles className="size-4" />
                {brandName.trim() ? "保存并生成方案" : "请先填写品牌名称"}
              </>
            )}
          </Button>
          <span className="text-xs text-muted-foreground">
            生成前会自动保存配置，下次打开自动填充
          </span>
        </div>
      </CardContent>
    </Card>
  )
}

// ── 历史记录面板 ──

function HistoryPanel({
  history,
  isLoading,
  total,
  viewingId,
  onView,
}: {
  history: ProductCopyHistoryItem[]
  isLoading: boolean
  total: number
  viewingId: string | null
  onView: (id: string) => void
}) {
  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-2">
          <History className="size-4 text-indigo-500" />
          <CardTitle className="text-base">历史生成记录</CardTitle>
          <Badge variant="outline" className="text-xs">共 {total} 条</Badge>
        </div>
        <CardDescription>点击记录查看详情 · 按生成时间倒序排列</CardDescription>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <div className="flex items-center justify-center py-8">
            <Loader2 className="text-muted-foreground size-6 animate-spin" />
          </div>
        ) : history.length === 0 ? (
          <div className="py-8 text-center text-sm text-muted-foreground">暂无历史记录</div>
        ) : (
          <div className="relative max-h-[400px] space-y-3 overflow-y-auto pr-2">
            <div className="absolute left-[7px] top-2 bottom-2 w-px bg-border" />
            {history.map((item) => {
              const isViewing = viewingId === item.id
              return (
                <div
                  key={item.id}
                  className={cn(
                    "relative flex items-start gap-3 rounded-lg border px-3 py-2.5 pl-8 transition-colors",
                    isViewing ? "border-primary/40 bg-primary/5" : "hover:bg-muted/50"
                  )}
                >
                  <div
                    className={cn(
                      "absolute left-[3px] top-3 size-3 rounded-full border-2",
                      isViewing ? "border-primary bg-primary" : "border-muted-foreground bg-background"
                    )}
                  />
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="text-xs font-medium tabular-nums">{formatDateTime(item.createdAt)}</span>
                      <Badge variant="outline" className="text-[11.5px]">{item.planDate}</Badge>
                      <Badge variant="outline" className="text-[11.5px]">{item.skuCount} SKU</Badge>
                    </div>
                    <p className="mt-1 line-clamp-1 text-xs text-muted-foreground">
                      {item.summaryPreview || "（无摘要）"}
                    </p>
                  </div>
                  <Button size="sm" variant="outline" className="h-7 shrink-0 px-2 text-xs" onClick={() => onView(item.id)}>
                    查看
                  </Button>
                </div>
              )
            })}
          </div>
        )}
      </CardContent>
    </Card>
  )
}

// ── 方案内容展示 ──

function ProductCopyContent({ plan }: { plan: ProductCopy }) {
  const { competitiveTip, complianceTip } = useIndustryCopyHints()
  const isOldFormat = !plan.analysis
  const analysis = plan.analysis ?? {
    productAttribute: "（此方案为旧版格式，暂无产品属性分析，建议重新生成）",
    timingContext: "（暂无时间/节日/事件分析）",
    competitiveAnalysis: "（暂无竞品文案分析）",
    complianceCheck: "（暂无广告法合规审查）",
  }
  const skuTitles = plan.skuTitles ?? []
  const adCopies = plan.adCopies ?? []
  const skuLayout = plan.skuLayout ?? { strategy: "（暂无阵列布局策略）", tiers: [] }
  const storeMarketing = plan.storeMarketing ?? { overallStrategy: "（暂无营销策略）", campaigns: [], contentMarketing: "" }
  const titleKeywords = plan.titleKeywords ?? []
  const riskWarnings = plan.riskWarnings ?? []
  const optimizationTips = plan.optimizationTips ?? []

  // 关键词热度柱状图数据
  const heatChartData = titleKeywords.slice(0, 15).map((kw) => ({
    name: kw.keyword,
    heat: kw.searchHeat ?? 0,
    relevance: kw.relevance,
  }))

  return (
    <>
      {/* 旧版提示 */}
      {isOldFormat && (
        <div className="flex items-start gap-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-4 py-3">
          <AlertTriangle className="mt-0.5 size-4 shrink-0 text-amber-500" />
          <div className="text-xs leading-relaxed text-amber-100">
            <span className="font-semibold">此方案为旧版格式：</span>
            建议点击「重新生成今日方案」获取完整的产品文本方案（含 SKU 标题、广告语、阵列布局、营销方案、关键词分析）。
          </div>
        </div>
      )}

      {/* AI 分析总结 */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Sparkles className="size-4 text-violet-500" />
            <CardTitle className="text-base">AI 产品文本方案分析总结</CardTitle>
          </div>
          <CardDescription>
            基于产品属性、当前日期/节日/热门事件、市场指数、京东流量数据综合生成（不少于 2000 字）
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="mb-3 flex items-start gap-2 rounded-md bg-violet-500/5 px-3 py-2 text-xs text-muted-foreground">
            <Info className="mt-0.5 size-3.5 shrink-0 text-violet-500" />
            <span>
              以下分析由数据引擎 AI 结合产品属性（品类/规格/卖点/差异化）、时间变量（当前日期/近期节日/热门事件/季节概念）、
              市场指数（综合指数/四类目指数/成交额/转化率）、京东流量数据（热搜关键词/流量来源/设备分布）综合生成，
              涵盖产品定位、文案策略、SKU 阵列逻辑、营销方案与合规审查。
            </span>
          </div>
          <div className="whitespace-pre-wrap text-sm leading-relaxed text-foreground/90">{plan.summary}</div>
        </CardContent>
      </Card>

      {/* 详细分析模块 */}
      <div className="space-y-3">
        <h3 className="text-sm font-semibold">详细分析模块</h3>

        <ExpandableSection title="产品属性分析" icon={Package} iconColor="text-indigo-500">
          <div className="space-y-3">
            <div className="flex items-start gap-2 rounded-md bg-indigo-500/5 px-3 py-2 text-xs text-muted-foreground">
              <Info className="mt-0.5 size-3.5 shrink-0 text-indigo-500" />
              <span>分析产品品类定位、核心卖点、差异化优势与目标人群，为 SKU 标题与广告语设计提供属性基础。</span>
            </div>
            <div className="mb-2 flex flex-wrap gap-1.5">
              <Badge variant="outline" className="text-[11.5px] text-indigo-400">品类定位</Badge>
              <Badge variant="outline" className="text-[11.5px] text-indigo-400">核心卖点</Badge>
              <Badge variant="outline" className="text-[11.5px] text-indigo-400">差异化</Badge>
              <Badge variant="outline" className="text-[11.5px] text-indigo-400">目标人群</Badge>
            </div>
            <p className="whitespace-pre-wrap text-sm leading-relaxed text-foreground/90">{analysis.productAttribute}</p>
            <div className="border-t pt-2 text-xs text-muted-foreground">
              <span className="font-semibold">分析要点：</span>
              产品属性分析帮助明确文案核心诉求——礼券类突出"认证/兑换/时效"，鲜活类突出"产地/新鲜/物流"，
              礼包类突出"搭配/性价比/场景"。差异化卖点是标题与广告语的关键记忆点。
            </div>
          </div>
        </ExpandableSection>

        <ExpandableSection title="时间/节日/事件分析" icon={CalendarClock} iconColor="text-amber-500">
          <div className="space-y-3">
            <div className="flex items-start gap-2 rounded-md bg-amber-500/5 px-3 py-2 text-xs text-muted-foreground">
              <Info className="mt-0.5 size-3.5 shrink-0 text-amber-500" />
              <span>结合当前日期、近期节日（中秋/国庆/春节/双十一等）、热门事件、季节概念，分析时间变量对文案策略的影响。</span>
            </div>
            <div className="mb-2 flex flex-wrap gap-1.5">
              <Badge variant="outline" className="text-[11.5px] text-amber-400">当前日期</Badge>
              <Badge variant="outline" className="text-[11.5px] text-amber-400">近期节日</Badge>
              <Badge variant="outline" className="text-[11.5px] text-amber-400">热门事件</Badge>
              <Badge variant="outline" className="text-[11.5px] text-amber-400">季节概念</Badge>
            </div>
            <p className="whitespace-pre-wrap text-sm leading-relaxed text-foreground/90">{analysis.timingContext}</p>
            <div className="border-t pt-2 text-xs text-muted-foreground">
              <span className="font-semibold">时效性原则：</span>
              节前 15 天开始预热文案，节前 7 天强化送礼场景，节中主打"现货/顺丰"，节后转"兑换/复购"。
              热门事件（开湖节/直播/大促）需在 24 小时内融入文案，过期即撤。
            </div>
          </div>
        </ExpandableSection>

        <ExpandableSection title="竞品文案分析" icon={TrendingUp} iconColor="text-cyan-500">
          <div className="space-y-3">
            <div className="flex items-start gap-2 rounded-md bg-cyan-500/5 px-3 py-2 text-xs text-muted-foreground">
              <Info className="mt-0.5 size-3.5 shrink-0 text-cyan-500" />
              <span>分析同类产品的标题策略、卖点提炼、定价心理与文案风格，找出差异化机会点。</span>
            </div>
            <div className="mb-2 flex flex-wrap gap-1.5">
              <Badge variant="outline" className="text-[11.5px] text-cyan-400">标题策略</Badge>
              <Badge variant="outline" className="text-[11.5px] text-cyan-400">卖点提炼</Badge>
              <Badge variant="outline" className="text-[11.5px] text-cyan-400">定价心理</Badge>
              <Badge variant="outline" className="text-[11.5px] text-cyan-400">文案风格</Badge>
            </div>
            <p className="whitespace-pre-wrap text-sm leading-relaxed text-foreground/90">{analysis.competitiveAnalysis}</p>
            <div className="border-t pt-2 text-xs text-muted-foreground">
              <span className="font-semibold">竞品分析要点：</span>
              重点关注 TOP10 竞品的标题关键词布局（前 15 字符覆盖哪些词）、价格带分布、主图卖点文案。
              {competitiveTip}
            </div>
          </div>
        </ExpandableSection>

        <ExpandableSection title="广告法合规审查" icon={ShieldCheck} iconColor="text-rose-500">
          <div className="space-y-3">
            <div className="flex items-start gap-2 rounded-md bg-rose-500/5 px-3 py-2 text-xs text-muted-foreground">
              <Info className="mt-0.5 size-3.5 shrink-0 text-rose-500" />
              <span>排查文案中的广告法风险词（极限词/虚假宣传/功效宣称），给出合规建议与注意事项。</span>
            </div>
            <div className="mb-2 flex flex-wrap gap-1.5">
              <Badge variant="outline" className="text-[11.5px] text-rose-400">极限词排查</Badge>
              <Badge variant="outline" className="text-[11.5px] text-rose-400">虚假宣传</Badge>
              <Badge variant="outline" className="text-[11.5px] text-rose-400">功效宣称</Badge>
              <Badge variant="outline" className="text-[11.5px] text-rose-400">合规建议</Badge>
            </div>
            <p className="whitespace-pre-wrap text-sm leading-relaxed text-foreground/90">{analysis.complianceCheck}</p>
            <div className="border-t pt-2 text-xs text-muted-foreground">
              <span className="font-semibold">合规红线：</span>
              {complianceTip}
            </div>
          </div>
        </ExpandableSection>
      </div>

      {/* SKU 标题方案 · 统一列表 */}
      <Card>
        <CardHeader>
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <Package className="size-4 text-indigo-500" />
              <CardTitle className="text-base">SKU 标题方案</CardTitle>
              <Badge variant="outline" className="text-[11.5px] text-indigo-400">
                {skuTitles.length} 个 SKU
              </Badge>
            </div>
            {skuTitles.length > 0 && (
              <Button
                size="sm"
                variant="outline"
                className="h-7 text-xs"
                onClick={async () => {
                  const all = skuTitles.map((sku, i) => {
                    const lines = [
                      `【SKU #${i + 1}】${sku.skuName}`,
                      sku.creativeAngle ? `创意角度：${sku.creativeAngle}` : "",
                      `标题：${sku.title}`,
                      sku.subtitle ? `副标题：${sku.subtitle}` : "",
                      sku.sellingPoints?.length ? `卖点：${sku.sellingPoints.join("；")}` : "",
                    ].filter(Boolean)
                    return lines.join("\n")
                  }).join("\n\n")
                  const ok = await copyToClipboard(all)
                  if (ok) toast.success("已复制全部 SKU 标题方案")
                  else toast.error("复制失败")
                }}
              >
                <Copy className="size-3" />
                复制全部
              </Button>
            )}
          </div>
          <CardDescription>
            差异化创意设计 · 每个标注创意角度 · 点击任意内容块可复制 · 符合京东命名规则（≤60 字符）
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="mb-3 flex items-start gap-2 rounded-md bg-indigo-500/5 px-3 py-2 text-xs text-muted-foreground">
            <Info className="mt-0.5 size-3.5 shrink-0 text-indigo-500" />
            <span>
              每个 SKU 标题采用不同创意角度（产地溯源/工艺匠心/时令限定/场景化/情感化/规格数据/服务保障/文化故事），
              每次生成均差异化设计。点击标题、副标题、卖点等任意内容块即可复制到剪贴板，也可点击「复制全部」获取完整方案。
            </span>
          </div>
          <div className="space-y-3">
            {skuTitles.map((sku, i) => (
              <SkuListItem key={i} sku={sku} index={i} />
            ))}
          </div>
        </CardContent>
      </Card>

      {/* 广告语方案 */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Megaphone className="size-4 text-amber-500" />
            <CardTitle className="text-base">广告语设计</CardTitle>
          </div>
          <CardDescription>
            覆盖主图/详情页/活动/直播等场景 · {adCopies.length} 条广告语
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="mb-3 flex items-start gap-2 rounded-md bg-amber-500/5 px-3 py-2 text-xs text-muted-foreground">
            <Info className="mt-0.5 size-3.5 shrink-0 text-amber-500" />
            <span>
              广告语结合节日场景与情感诉求设计，每条标注使用场景、情感定位与广告法合规说明。
              建议准备 2-3 套广告语进行 A/B 测试，每周根据点击率数据择优使用。
            </span>
          </div>
          <div className="grid gap-3 md:grid-cols-2">
            {adCopies.map((ad, i) => (
              <div key={i} className="rounded-lg border bg-muted/30 p-4">
                <div className="mb-2 flex items-center justify-between">
                  <Badge className="bg-amber-500/15 text-amber-400 border-amber-500/30">{ad.type}</Badge>
                  <button
                    className="group flex items-center gap-0.5 text-[11.5px] text-muted-foreground hover:text-foreground"
                    onClick={async () => {
                      const ok = await copyToClipboard(ad.copy)
                      if (ok) toast.success("已复制广告语")
                      else toast.error("复制失败")
                    }}
                  >
                    <Copy className="size-2.5" />
                    复制
                  </button>
                </div>
                <div
                  className="group mb-2 cursor-pointer rounded-md p-1 transition-colors hover:bg-amber-500/5"
                  onClick={async () => {
                    const ok = await copyToClipboard(ad.copy)
                    if (ok) toast.success("已复制广告语")
                    else toast.error("复制失败")
                  }}
                >
                  <p className="text-base font-semibold leading-relaxed text-foreground">"{ad.copy}"</p>
                </div>
                <div className="space-y-1 text-xs text-muted-foreground">
                  <p><span className="font-medium text-foreground/70">使用场景：</span>{ad.scenario || "—"}</p>
                  <p><span className="font-medium text-foreground/70">情感诉求：</span>{ad.emotion || "—"}</p>
                  <p><span className="font-medium text-foreground/70">设计理由：</span>{ad.reason || "—"}</p>
                  <p className="flex items-start gap-1">
                    <ShieldCheck className="mt-0.5 size-3 shrink-0 text-emerald-500" />
                    <span><span className="font-medium text-emerald-400">合规说明：</span>{ad.compliance || "—"}</span>
                  </p>
                </div>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      {/* SKU 阵列布局 */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <LayoutGrid className="size-4 text-violet-500" />
            <CardTitle className="text-base">SKU 阵列布局</CardTitle>
          </div>
          <CardDescription>
            引流款→利润款→形象款→搭配款完整阵列 · {skuLayout.tiers?.length ?? 0} 个层级
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="mb-3 flex items-start gap-2 rounded-md bg-violet-500/5 px-3 py-2 text-xs text-muted-foreground">
            <Info className="mt-0.5 size-3.5 shrink-0 text-violet-500" />
            <span>
              SKU 阵列遵循"引流款吸引流量→利润款贡献利润→形象款提升品牌→搭配款提升客单价"的完整逻辑。
              引流款低价吸引新客，利润款主力出货，形象款锚定高端，搭配款自然加购提升客单价。
            </span>
          </div>
          <div className="mb-4 rounded-md border bg-muted/30 p-3">
            <p className="mb-1 text-xs font-semibold text-violet-400">总体布局策略</p>
            <p className="text-xs leading-relaxed text-muted-foreground">{skuLayout.strategy}</p>
          </div>
          <div className="grid gap-3 md:grid-cols-2">
            {(skuLayout.tiers ?? []).map((tier, i) => (
              <div key={i} className="rounded-lg border p-4">
                <div className="mb-2 flex items-center gap-2">
                  <Badge className={cn("text-[11.5px]", TIER_COLORS[tier.tier] ?? "bg-muted text-muted-foreground")}>
                    {tier.tier}
                  </Badge>
                  <span className="text-sm font-medium">{tier.skuName}</span>
                </div>
                <div className="space-y-1 text-xs text-muted-foreground">
                  <p><span className="font-medium text-foreground/70">页面位置：</span>{tier.position || "—"}</p>
                  <p><span className="font-medium text-foreground/70">定价策略：</span>{tier.pricing || "—"}</p>
                  <p><span className="font-medium text-foreground/70">阵列角色：</span>{tier.role || "—"}</p>
                  <p><span className="font-medium text-foreground/70">布局理由：</span>{tier.reason || "—"}</p>
                </div>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      {/* 店铺整体营销 */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Store className="size-4 text-emerald-500" />
            <CardTitle className="text-base">店铺整体营销方案</CardTitle>
          </div>
          <CardDescription>
            流量获取→转化提升→客单价提升→复购引导完整链路 · {storeMarketing.campaigns?.length ?? 0} 个营销活动
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="mb-3 flex items-start gap-2 rounded-md bg-emerald-500/5 px-3 py-2 text-xs text-muted-foreground">
            <Info className="mt-0.5 size-3.5 shrink-0 text-emerald-500" />
            <span>
              店铺整体营销覆盖从流量获取到复购引导的完整链路，包含预售/满赠/直播等多元化活动。
              每个活动方案标注时间安排、目标用户、详细方案与预期效果，可直接落地执行。
            </span>
          </div>
          <div className="mb-4 rounded-md border bg-muted/30 p-3">
            <p className="mb-1 text-xs font-semibold text-emerald-400">总体营销策略</p>
            <p className="whitespace-pre-wrap text-xs leading-relaxed text-muted-foreground">{storeMarketing.overallStrategy}</p>
          </div>
          <div className="space-y-3">
            {(storeMarketing.campaigns ?? []).map((camp, i) => (
              <div key={i} className="rounded-lg border bg-muted/30 p-4">
                <div className="mb-2 flex flex-wrap items-center gap-2">
                  <span className="text-sm font-semibold">{camp.name}</span>
                  <Badge variant="outline" className="text-[11.5px] text-emerald-400">{camp.type}</Badge>
                  <Badge variant="outline" className="text-[11.5px]">
                    <Clock className="mr-1 size-2.5" />{camp.timing}
                  </Badge>
                </div>
                <div className="space-y-1 text-xs text-muted-foreground">
                  <p><span className="font-medium text-foreground/70">目标用户：</span>{camp.target || "—"}</p>
                  <p><span className="font-medium text-foreground/70">详细方案：</span>{camp.detail || "—"}</p>
                  <p><span className="font-medium text-emerald-400">预期效果：</span>{camp.expectedEffect || "—"}</p>
                </div>
              </div>
            ))}
          </div>
          {storeMarketing.contentMarketing && (
            <div className="mt-3 rounded-md border border-emerald-500/20 bg-emerald-500/5 p-3">
              <p className="mb-1 text-xs font-semibold text-emerald-400">内容营销建议</p>
              <p className="whitespace-pre-wrap text-xs leading-relaxed text-muted-foreground">{storeMarketing.contentMarketing}</p>
            </div>
          )}
        </CardContent>
      </Card>

      {/* 标题关键词热度柱状图 */}
      {heatChartData.length > 0 && (
        <DataHint>
        <Card>
          <CardHeader>
            <div className="flex items-center gap-2">
              <KeyRound className="size-4 text-cyan-500" />
              <CardTitle className="text-base">标题关键词热度分布</CardTitle>
            </div>
            <CardDescription>
              TOP {heatChartData.length} 关键词搜索热度指数（0-100）· 颜色按热度梯度
            </CardDescription>
          </CardHeader>
          <CardContent>
            <ResponsiveContainer width="100%" height={300}>
              <BarChart data={heatChartData} layout="vertical" margin={{ left: 100 }}>
                <CartesianGrid strokeDasharray="3 3" stroke="#333" opacity={0.2} />
                <XAxis type="number" domain={[0, 100]} tick={{ fontSize: 12.5, fill: "#999" }} />
                <YAxis type="category" dataKey="name" tick={{ fontSize: 11.5, fill: "#999" }} width={100} />
                <Tooltip
                  content={({ active, payload, label }) => {
                    if (!active || !payload || payload.length === 0) return null
                    const item = payload[0].payload
                    return (
                      <div className="border bg-popover text-popover-foreground rounded-lg px-3 py-2 shadow-md">
                        <p className="text-sm font-medium">{label}</p>
                        <p className="text-xs text-cyan-400">热度指数: {item.heat}</p>
                        <p className="text-xs">关联度: {item.relevance}</p>
                      </div>
                    )
                  }}
                />
                <Bar dataKey="heat" name="搜索热度" radius={[0, 4, 4, 0]}>
                  {heatChartData.map((_, i) => (
                    <Cell key={i} fill={HEAT_COLORS[i % HEAT_COLORS.length]} />
                  ))}
                </Bar>
              </BarChart>
            </ResponsiveContainer>
          </CardContent>
        </Card>
        </DataHint>
      )}

      {/* 标题关键词详情表 */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <KeyRound className="size-4 text-cyan-500" />
            <CardTitle className="text-base">标题关键词分析</CardTitle>
          </div>
          <CardDescription>
            核心词/属性词/场景词/长尾词 · {titleKeywords.length} 个关键词 · 必须与产品属性强相关
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="mb-3 flex items-start gap-2 rounded-md bg-cyan-500/5 px-3 py-2 text-xs text-muted-foreground">
            <Info className="mt-0.5 size-3.5 shrink-0 text-cyan-500" />
            <span>
              关键词分为核心词（品牌+品类）、属性词（规格/产地/品质）、场景词（节日/送礼/用途）、长尾词（具体组合）。
              推荐位置标注关键词应出现在标题/副标题/详情/广告的哪个位置。所有关键词必须与产品属性强相关，不推荐无关词。
            </span>
          </div>
          <div className="overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="w-[180px]">关键词</TableHead>
                  <TableHead className="w-[80px]">类型</TableHead>
                  <TableHead className="w-[80px] text-right">热度</TableHead>
                  <TableHead className="w-[60px] text-center">关联度</TableHead>
                  <TableHead className="w-[120px]">推荐位置</TableHead>
                  <TableHead>推荐理由</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {titleKeywords.map((kw, i) => (
                  <TableRow key={i}>
                    <TableCell className="font-medium text-xs">{kw.keyword}</TableCell>
                    <TableCell>
                      <Badge variant="outline" className="text-[11.5px]">{kw.type}</Badge>
                    </TableCell>
                    <TableCell className="text-right">
                      <span className="text-xs font-bold tabular-nums" style={{ color: HEAT_COLORS[Math.min(Math.floor(kw.searchHeat / 10), 9)] }}>
                        {kw.searchHeat ?? "—"}
                      </span>
                    </TableCell>
                    <TableCell className={cn("text-center text-xs font-medium", RELEVANCE_COLORS[kw.relevance] ?? "")}>
                      {kw.relevance}
                    </TableCell>
                    <TableCell className="text-xs text-muted-foreground">{kw.recommendation || "—"}</TableCell>
                    <TableCell className="text-xs text-muted-foreground">{kw.reason || "—"}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        </CardContent>
      </Card>

      {/* 风险提示 + 优化建议 */}
      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <div className="flex items-center gap-2">
              <AlertTriangle className="size-4 text-rose-500" />
              <CardTitle className="text-base">风险提示</CardTitle>
            </div>
            <CardDescription>广告法合规与文案风险因素</CardDescription>
          </CardHeader>
          <CardContent>
            <div className="space-y-2">
              {riskWarnings.map((risk, i) => (
                <div key={i} className="flex items-start gap-2 rounded-md border border-amber-500/20 bg-amber-500/5 px-3 py-2">
                  <AlertTriangle className="mt-0.5 size-4 shrink-0 text-amber-500" />
                  <span className="text-sm text-amber-200">{risk}</span>
                </div>
              ))}
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <div className="flex items-center gap-2">
              <Lightbulb className="size-4 text-emerald-500" />
              <CardTitle className="text-base">优化建议</CardTitle>
            </div>
            <CardDescription>持续优化文案效果的建议</CardDescription>
          </CardHeader>
          <CardContent>
            <div className="space-y-2">
              {optimizationTips.map((tip, i) => (
                <div key={i} className="flex items-start gap-2 rounded-md border border-emerald-500/20 bg-emerald-500/5 px-3 py-2">
                  <Lightbulb className="mt-0.5 size-4 shrink-0 text-emerald-500" />
                  <span className="text-sm text-emerald-200">{tip}</span>
                </div>
              ))}
            </div>
          </CardContent>
        </Card>
      </div>
    </>
  )
}

// ── 可复制文本块 ──

function CopyableField({
  label,
  value,
  variant = "default",
  toastLabel,
}: {
  label?: string
  value: string
  variant?: "default" | "prominent" | "points"
  toastLabel?: string
}) {
  const [copied, setCopied] = useState(false)

  const handleCopy = async () => {
    if (!value) return
    const ok = await copyToClipboard(value)
    if (ok) {
      setCopied(true)
      toast.success(`已复制${toastLabel ?? label ?? ""}`)
      setTimeout(() => setCopied(false), 2000)
    } else {
      toast.error("复制失败，请手动选择复制")
    }
  }

  const copyIcon = copied ? (
    <Check className="size-3 text-emerald-500" />
  ) : (
    <Copy className="size-3 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100" />
  )

  // 醒目标题样式
  if (variant === "prominent") {
    return (
      <div
        className="group cursor-pointer rounded-lg border-2 border-indigo-500/40 bg-gradient-to-r from-indigo-500/10 to-violet-500/10 p-4 transition-all hover:border-indigo-500/60 hover:from-indigo-500/15 hover:to-violet-500/15"
        onClick={handleCopy}
      >
        <div className="mb-2 flex items-center justify-between">
          <p className="text-[11.5px] font-semibold uppercase tracking-wider text-indigo-400">
            {label ?? "完整商品标题"}
          </p>
          <div className="flex items-center gap-1.5">
            {copied && <span className="text-[11.5px] text-emerald-500">已复制</span>}
            {copyIcon}
          </div>
        </div>
        <p className="text-base font-bold leading-relaxed text-foreground">{value || "—"}</p>
      </div>
    )
  }

  // 卖点列表样式
  if (variant === "points") {
    const points = value.split("\n").filter(Boolean)
    return (
      <div
        className="group cursor-pointer rounded-md p-2 transition-colors hover:bg-muted/40"
        onClick={handleCopy}
      >
        <div className="mb-1 flex items-center gap-1.5">
          {label && <span className="text-[11.5px] font-semibold text-muted-foreground">{label}</span>}
          <div className="ml-auto">{copyIcon}</div>
        </div>
        <div className="space-y-1">
          {points.map((p, i) => (
            <div key={i} className="flex items-start gap-2 text-xs">
              <span className="mt-0.5 size-1.5 shrink-0 rounded-full bg-emerald-500" />
              <span className="leading-relaxed text-foreground/90">{p}</span>
            </div>
          ))}
        </div>
      </div>
    )
  }

  // 默认样式
  return (
    <div
      className="group flex items-start gap-2 rounded-md p-2 cursor-pointer transition-colors hover:bg-muted/40"
      onClick={handleCopy}
    >
      {label && (
        <span className="w-14 shrink-0 pt-0.5 text-[11.5px] font-semibold text-muted-foreground">{label}</span>
      )}
      <p className="flex-1 text-xs leading-relaxed text-foreground/90">{value || "—"}</p>
      <div className="shrink-0 pt-0.5">{copyIcon}</div>
    </div>
  )
}

// ── SKU 统一列表项 ──

function SkuListItem({
  sku,
  index,
}: {
  sku: ProductCopy["skuTitles"][number]
  index: number
}) {
  const handleCopyAll = async () => {
    const lines = [
      `【SKU #${index + 1}】${sku.skuName}`,
      sku.creativeAngle ? `创意角度：${sku.creativeAngle}` : "",
      `完整标题：${sku.title}`,
      sku.subtitle ? `副标题：${sku.subtitle}` : "",
      sku.sellingPoints?.length
        ? `核心卖点：\n${sku.sellingPoints.map((s, i) => `  ${i + 1}. ${s}`).join("\n")}`
        : "",
      sku.titleKeywords?.length ? `标题关键词：${sku.titleKeywords.join("、")}` : "",
      `设计理由：${sku.reason || "—"}`,
      `合规说明：${sku.compliance || "—"}`,
      `命名规则：${sku.namingRule || "—"}`,
    ].filter(Boolean)
    const ok = await copyToClipboard(lines.join("\n"))
    if (ok) {
      toast.success(`已复制 SKU #${index + 1} 完整方案`)
    } else {
      toast.error("复制失败")
    }
  }

  const titleLen = [...(sku.title ?? "")].length

  return (
    <div className="rounded-lg border bg-muted/30 p-4">
      {/* 头部：序号 + 名称 + 创意角度 + 字符数 + 复制全部 */}
      <div className="mb-3 flex items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <div className="flex size-7 items-center justify-center rounded-lg bg-indigo-500/15 text-xs font-bold text-indigo-400">
            {index + 1}
          </div>
          <span className="text-sm font-semibold">{sku.skuName}</span>
          {sku.creativeAngle && (
            <Badge variant="outline" className="text-[11.5px] text-violet-400 border-violet-500/30">
              <Sparkles className="mr-0.5 size-2.5" />
              {sku.creativeAngle}
            </Badge>
          )}
          <Badge
            variant="outline"
            className={cn(
              "text-[11.5px]",
              titleLen <= 60
                ? "border-emerald-500/30 text-emerald-400"
                : "border-red-500/30 text-red-400"
            )}
          >
            {titleLen} / 60 字符
          </Badge>
        </div>
        <Button
          size="sm"
          variant="outline"
          className="h-7 shrink-0 px-2 text-xs"
          onClick={handleCopyAll}
        >
          <Copy className="size-3" />
          复制全部
        </Button>
      </div>

      {/* 完整标题 — 醒目展示 + 点击复制 */}
      <div className="mb-3">
        <CopyableField label="完整商品标题" value={sku.title} variant="prominent" toastLabel="标题" />
      </div>

      {/* 副标题 + 卖点 + 理由 + 合规 — 双列网格，每项可点击复制 */}
      <div className="grid gap-1 sm:grid-cols-2">
        {sku.subtitle && (
          <CopyableField label="副标题" value={sku.subtitle} toastLabel="副标题" />
        )}
        {sku.sellingPoints && sku.sellingPoints.length > 0 && (
          <CopyableField
            label="核心卖点"
            value={sku.sellingPoints.join("\n")}
            variant="points"
            toastLabel="卖点"
          />
        )}
        <CopyableField label="设计理由" value={sku.reason} toastLabel="设计理由" />
        <CopyableField label="合规说明" value={sku.compliance} toastLabel="合规说明" />
        <CopyableField label="命名规则" value={sku.namingRule} toastLabel="命名规则" />
      </div>

      {/* 标题关键词 — 标签展示 */}
      <div className="mt-2 rounded-md bg-muted/50 p-2">
        <div className="mb-1 flex items-center justify-between">
          <p className="text-[11.5px] font-semibold text-muted-foreground">标题关键词</p>
          <button
            className="group flex items-center gap-0.5 text-[11.5px] text-muted-foreground hover:text-foreground"
            onClick={async () => {
              const kws = (sku.titleKeywords ?? []).join("、")
              const ok = await copyToClipboard(kws)
              if (ok) toast.success("已复制关键词")
              else toast.error("复制失败")
            }}
          >
            <Copy className="size-2.5" />
            复制
          </button>
        </div>
        <div className="flex flex-wrap gap-1">
          {(sku.titleKeywords ?? []).map((kw, j) => (
            <Badge
              key={j}
              variant="outline"
              className="text-[11.5px] text-indigo-400 border-indigo-500/30"
            >
              {kw}
            </Badge>
          ))}
        </div>
      </div>
    </div>
  )
}

// ── 中国地图组件 · 省域关键词偏好 ──

// 各省份在 CSS Grid 中的地理位置（8 列 × 6 行，按中国实际地理方位近似排列）
const PROVINCE_GRID: Record<string, { row: number; col: number; colSpan?: number }> = {
  // 第1行（最北）
  "新疆": { row: 1, col: 1, colSpan: 2 },
  "内蒙古": { row: 1, col: 4, colSpan: 3 },
  "黑龙江": { row: 1, col: 8 },
  // 第2行
  "青海": { row: 2, col: 2 },
  "甘肃": { row: 2, col: 3 },
  "宁夏": { row: 2, col: 4 },
  "山西": { row: 2, col: 5 },
  "河北": { row: 2, col: 6 },
  "北京": { row: 2, col: 7 },
  "吉林": { row: 2, col: 8 },
  // 第3行
  "西藏": { row: 3, col: 1 },
  "四川": { row: 3, col: 3 },
  "陕西": { row: 3, col: 4 },
  "河南": { row: 3, col: 5 },
  "山东": { row: 3, col: 6 },
  "天津": { row: 3, col: 7 },
  "辽宁": { row: 3, col: 8 },
  // 第4行
  "云南": { row: 4, col: 2 },
  "贵州": { row: 4, col: 3 },
  "重庆": { row: 4, col: 4 },
  "湖北": { row: 4, col: 5 },
  "安徽": { row: 4, col: 6 },
  "江苏": { row: 4, col: 7 },
  "上海": { row: 4, col: 8 },
  // 第5行
  "广西": { row: 5, col: 3 },
  "湖南": { row: 5, col: 4 },
  "江西": { row: 5, col: 5 },
  "浙江": { row: 5, col: 6 },
  "福建": { row: 5, col: 7 },
  "台湾": { row: 5, col: 8 },
  // 第6行（最南）
  "海南": { row: 6, col: 3 },
  "广东": { row: 6, col: 4 },
  "澳门": { row: 6, col: 5 },
  "香港": { row: 6, col: 6 },
}

// 区域配色（用于侧边栏分组标识）
const REGION_COLORS: Record<string, string> = {
  华东: "text-red-400 border-red-500/30 bg-red-500/10",
  华北: "text-orange-400 border-orange-500/30 bg-orange-500/10",
  东北: "text-amber-400 border-amber-500/30 bg-amber-500/10",
  华中: "text-emerald-400 border-emerald-500/30 bg-emerald-500/10",
  华南: "text-cyan-400 border-cyan-500/30 bg-cyan-500/10",
  西南: "text-violet-400 border-violet-500/30 bg-violet-500/10",
  西北: "text-blue-400 border-blue-500/30 bg-blue-500/10",
  港澳台: "text-pink-400 border-pink-500/30 bg-pink-500/10",
}

/** 根据接受度指数返回配色（热力梯度） */
function getAcceptanceStyle(index: number): { tile: string; bar: string; label: string } {
  if (index >= 85) {
    return {
      tile: "bg-red-500/20 hover:bg-red-500/30 border-red-500/40",
      bar: "bg-red-500",
      label: "text-red-300",
    }
  }
  if (index >= 75) {
    return {
      tile: "bg-orange-500/20 hover:bg-orange-500/30 border-orange-500/40",
      bar: "bg-orange-500",
      label: "text-orange-300",
    }
  }
  if (index >= 65) {
    return {
      tile: "bg-amber-500/20 hover:bg-amber-500/30 border-amber-500/40",
      bar: "bg-amber-500",
      label: "text-amber-300",
    }
  }
  if (index >= 50) {
    return {
      tile: "bg-yellow-500/15 hover:bg-yellow-500/25 border-yellow-500/30",
      bar: "bg-yellow-500",
      label: "text-yellow-200",
    }
  }
  return {
    tile: "bg-cyan-500/15 hover:bg-cyan-500/25 border-cyan-500/30",
    bar: "bg-cyan-500",
    label: "text-cyan-300",
  }
}

function ChinaMapRegion() {
  const { mapTip } = useIndustryCopyHints()
  const [selected, setSelected] = useState<string | null>(null)

  const { data, isLoading } = useQuery({
    queryKey: ["region-keywords"],
    queryFn: fetchRegionKeywords,
    staleTime: 10 * 60 * 1000,
  })

  const provinces = data?.provinces ?? []
  const summary = data?.summary
  const provinceMap = new Map<string, ProvinceKeyword>(provinces.map((p) => [p.province, p]))
  const selectedProvince = selected ? provinceMap.get(selected) : null

  // 按区域分组（用于侧边栏快速浏览）
  const regionGroups = useMemo(() => {
    const groups: Record<string, ProvinceKeyword[]> = {}
    for (const p of provinces) {
      if (!groups[p.region]) groups[p.region] = []
      groups[p.region].push(p)
    }
    return groups
  }, [provinces])

  const regionOrder = ["华东", "华北", "东北", "华中", "华南", "西南", "西北", "港澳台"]

  if (isLoading) {
    return (
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <MapIcon className="size-4 text-emerald-500" />
            <CardTitle className="text-base">全国省域关键词偏好分布</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="flex items-center justify-center py-16">
          <Loader2 className="text-muted-foreground size-6 animate-spin" />
          <span className="text-muted-foreground ml-3 text-sm">加载省域数据中…</span>
        </CardContent>
      </Card>
    )
  }

  if (!data || provinces.length === 0) {
    return (
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <MapIcon className="size-4 text-emerald-500" />
            <CardTitle className="text-base">全国省域关键词偏好分布</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="py-10 text-center text-sm text-muted-foreground">
          暂无省域关键词数据
        </CardContent>
      </Card>
    )
  }

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <MapIcon className="size-4 text-emerald-500" />
            <CardTitle className="text-base">全国省域关键词偏好分布</CardTitle>
            <Badge variant="outline" className="text-[11.5px] text-emerald-400">
              <MapPin className="mr-1 size-2.5" />
              区域化营销参考
            </Badge>
          </div>
          {summary && (
            <div className="flex items-center gap-3 text-[11.5px] text-muted-foreground">
              <span>共 <span className="font-semibold text-foreground">{summary.total}</span> 省份</span>
              <span>平均接受度 <span className="font-semibold text-amber-400">{summary.avgIndex}</span></span>
              <span>季节因子 <span className="font-semibold text-cyan-400">{summary.seasonFactor.toFixed(2)}</span></span>
            </div>
          )}
        </div>
        <CardDescription>
          点击省份查看该区域热门易接受的关键词，有针对性地迎合全国区域用户喜好，为 SKU 标题与广告语提供地域化参考
        </CardDescription>
      </CardHeader>
      <CardContent>
        {/* 统计概览 */}
        {summary && (
          <div className="mb-4 grid grid-cols-3 gap-3 sm:grid-cols-4">
            <div className="rounded-lg border border-red-500/20 bg-red-500/5 px-3 py-2">
              <p className="text-[11.5px] text-muted-foreground">高接受度（≥75）</p>
              <p className="text-lg font-bold tabular-nums text-red-400">{summary.highCount}</p>
            </div>
            <div className="rounded-lg border border-amber-500/20 bg-amber-500/5 px-3 py-2">
              <p className="text-[11.5px] text-muted-foreground">中接受度（50-74）</p>
              <p className="text-lg font-bold tabular-nums text-amber-400">{summary.midCount}</p>
            </div>
            <div className="rounded-lg border border-cyan-500/20 bg-cyan-500/5 px-3 py-2">
              <p className="text-[11.5px] text-muted-foreground">低接受度（&lt;50）</p>
              <p className="text-lg font-bold tabular-nums text-cyan-400">{summary.lowCount}</p>
            </div>
            <div className="col-span-3 rounded-lg border border-emerald-500/20 bg-emerald-500/5 px-3 py-2 sm:col-span-1">
              <p className="text-[11.5px] text-muted-foreground">平均接受度指数</p>
              <p className="text-lg font-bold tabular-nums text-emerald-400">{summary.avgIndex}</p>
            </div>
          </div>
        )}

        <div className="grid gap-4 lg:grid-cols-[1fr_280px]">
          {/* 地图主体 */}
          <div>
            {/* 图例 */}
            <div className="mb-3 flex flex-wrap items-center gap-3 text-[11.5px] text-muted-foreground">
              <span className="font-semibold">接受度梯度：</span>
              <div className="flex items-center gap-1.5">
                <span className="size-3 rounded bg-red-500/40" /> ≥85 极高
              </div>
              <div className="flex items-center gap-1.5">
                <span className="size-3 rounded bg-orange-500/40" /> 75-84 高
              </div>
              <div className="flex items-center gap-1.5">
                <span className="size-3 rounded bg-amber-500/40" /> 65-74 中高
              </div>
              <div className="flex items-center gap-1.5">
                <span className="size-3 rounded bg-yellow-500/30" /> 50-64 中
              </div>
              <div className="flex items-center gap-1.5">
                <span className="size-3 rounded bg-cyan-500/30" /> &lt;50 低
              </div>
            </div>

            {/* CSS Grid 中国地图 */}
            <div
              className="grid gap-1.5"
              style={{
                gridTemplateColumns: "repeat(8, minmax(0, 1fr))",
                gridTemplateRows: "repeat(6, minmax(56px, 1fr))",
              }}
            >
              {provinces.map((p) => {
                const pos = PROVINCE_GRID[p.province]
                if (!pos) return null
                const style = getAcceptanceStyle(p.acceptanceIndex)
                const isSelected = selected === p.province
                return (
                  <button
                    key={p.province}
                    style={{
                      gridColumn: pos.colSpan ? `${pos.col} / span ${pos.colSpan}` : `${pos.col}`,
                      gridRow: `${pos.row}`,
                    }}
                    className={cn(
                      "flex flex-col items-center justify-center rounded-md border px-1 py-1.5 text-center transition-all",
                      style.tile,
                      isSelected && "ring-2 ring-emerald-500 ring-offset-1 ring-offset-background"
                    )}
                    onClick={() => setSelected(isSelected ? null : p.province)}
                    title={`${p.province} · 接受度 ${p.acceptanceIndex}`}
                  >
                    <span className="text-xs font-semibold leading-tight text-foreground">
                      {p.province}
                    </span>
                    <span className={cn("text-[11.5px] font-bold tabular-nums leading-tight", style.label)}>
                      {p.acceptanceIndex}
                    </span>
                  </button>
                )
              })}
            </div>

            {/* 提示 */}
            <div className="mt-3 flex items-start gap-2 rounded-md bg-emerald-500/5 px-3 py-2 text-[11.5px] text-muted-foreground">
              <Info className="mt-0.5 size-3 shrink-0 text-emerald-500" />
              <span>
                {mapTip}
              </span>
            </div>
          </div>

          {/* 侧边详情 / 区域列表 */}
          <div className="space-y-3">
            {selectedProvince ? (
              <ProvinceDetail province={selectedProvince} onClose={() => setSelected(null)} />
            ) : (
              <div className="rounded-lg border bg-muted/30 p-3">
                <div className="mb-2 flex items-center gap-1.5">
                  <MapPin className="size-3.5 text-emerald-500" />
                  <span className="text-xs font-semibold">区域概览</span>
                </div>
                <p className="mb-3 text-[11.5px] leading-relaxed text-muted-foreground">
                  点击地图上的省份查看详情，或通过下方区域列表快速定位。
                </p>
                <div className="space-y-2.5">
                  {regionOrder.map((region) => {
                    const items = regionGroups[region]
                    if (!items || items.length === 0) return null
                    return (
                      <div key={region}>
                        <div className="mb-1 flex items-center justify-between">
                          <Badge variant="outline" className={cn("text-[11.5px]", REGION_COLORS[region] ?? "")}>
                            {region}
                          </Badge>
                          <span className="text-[11.5px] text-muted-foreground">{items.length} 省</span>
                        </div>
                        <div className="flex flex-wrap gap-1">
                          {items
                            .sort((a, b) => b.acceptanceIndex - a.acceptanceIndex)
                            .map((p) => {
                              const style = getAcceptanceStyle(p.acceptanceIndex)
                              return (
                                <button
                                  key={p.province}
                                  onClick={() => setSelected(p.province)}
                                  className={cn(
                                    "rounded border px-1.5 py-0.5 text-[11.5px] font-medium transition-colors",
                                    style.tile
                                  )}
                                  title={`接受度 ${p.acceptanceIndex}`}
                                >
                                  {p.province}
                                  <span className={cn("ml-1 tabular-nums", style.label)}>{p.acceptanceIndex}</span>
                                </button>
                              )
                            })}
                        </div>
                      </div>
                    )
                  })}
                </div>
              </div>
            )}
          </div>
        </div>
      </CardContent>
    </Card>
  )
}

// 省份详情卡片
function ProvinceDetail({
  province,
  onClose,
}: {
  province: ProvinceKeyword
  onClose: () => void
}) {
  const style = getAcceptanceStyle(province.acceptanceIndex)
  return (
    <div className="rounded-lg border border-emerald-500/30 bg-emerald-500/5 p-4">
      <div className="mb-3 flex items-start justify-between">
        <div>
          <div className="flex items-center gap-2">
            <MapPin className="size-4 text-emerald-500" />
            <span className="text-base font-bold">{province.province}</span>
            <Badge variant="outline" className={cn("text-[11.5px]", REGION_COLORS[province.region] ?? "")}>
              {province.region}
            </Badge>
          </div>
        </div>
        <button onClick={onClose} className="text-muted-foreground hover:text-foreground">
          <X className="size-4" />
        </button>
      </div>

      {/* 接受度指数条 */}
      <div className="mb-3">
        <div className="mb-1 flex items-center justify-between text-[11.5px]">
          <span className="text-muted-foreground">市场接受度指数</span>
          <span className={cn("font-bold tabular-nums", style.label)}>{province.acceptanceIndex} / 100</span>
        </div>
        <div className="h-2 overflow-hidden rounded-full bg-muted">
          <div
            className={cn("h-full rounded-full transition-all", style.bar)}
            style={{ width: `${province.acceptanceIndex}%` }}
          />
        </div>
      </div>

      {/* 热门关键词 */}
      <div className="mb-3">
        <p className="mb-1.5 text-[11.5px] font-semibold text-foreground">热门易接受关键词</p>
        <div className="flex flex-wrap gap-1">
          {province.keywords.map((kw, i) => (
            <Badge
              key={i}
              variant="outline"
              className={cn(
                "text-[11.5px]",
                i === 0
                  ? "border-emerald-500/40 bg-emerald-500/15 text-emerald-300"
                  : "border-muted-foreground/20 bg-muted/40 text-foreground/80"
              )}
            >
              {i === 0 && <span className="mr-0.5">★</span>}
              {kw}
            </Badge>
          ))}
        </div>
      </div>

      {/* 偏好特征 */}
      <div className="mb-2 rounded-md bg-muted/40 p-2">
        <p className="mb-0.5 text-[11.5px] font-semibold text-foreground">偏好特征</p>
        <p className="text-[11.5px] leading-relaxed text-muted-foreground">{province.preference}</p>
      </div>

      {/* 消费特征 */}
      <div className="rounded-md bg-muted/40 p-2">
        <p className="mb-0.5 text-[11.5px] font-semibold text-foreground">消费特征</p>
        <p className="text-[11.5px] leading-relaxed text-muted-foreground">{province.consumption}</p>
      </div>

      <div className="mt-3 flex items-start gap-1.5 rounded-md bg-emerald-500/10 px-2 py-1.5 text-[11.5px] text-emerald-200">
        <Lightbulb className="mt-0.5 size-3 shrink-0" />
        <span>
          建议：在面向该省份的标题/广告语中融入"
          <span className="font-semibold">{province.keywords[0]}</span>
          "等关键词，迎合当地用户喜好。
        </span>
      </div>
    </div>
  )
}
