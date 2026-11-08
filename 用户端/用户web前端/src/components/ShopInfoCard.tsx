import { useEffect, useState } from "react";
import { invoke } from "@tauri-apps/api/core";
import { IS_TAURI } from "@/lib/env";
import { formatDateTime } from "@/lib/date-format";
import {
  Store,
  MapPin,
  Building2,
  User,
  Mail,
  Phone,
  Package,
  TrendingUp,
  Eye,
  ShoppingCart,
  Truck,
  AlertTriangle,
  ChevronDown,
  ChevronUp,
  RefreshCw,
} from "lucide-react";

interface ShopProfile {
  shop_info: {
    shop_name: string;
    shop_level: string;
    shop_type: string;
    shop_id: string;
    merchant_id: string;
    industry: string;
    category: string;
    company_name: string;
    shop_region: string;
    operator_name: string;
    operator_email: string;
    customer_phone: string;
    updated_at: string;
  } | null;
  daily_data: {
    date: string;
    sales_amount: string;
    order_count: string;
    customer_count: string;
    visitor_count: string;
    page_view_count: string;
    item_sold_count: string;
    ad_cost: string;
    ad_impression: string;
    ad_click: string;
    ad_ctr: string;
    ship_pending: number;
    aftersale_pending: number;
    created_at: string;
  } | null;
  product_count: number;
}

interface ShopInfoCardProps {
  isDark?: boolean;
}

const ShopInfoCard = ({ isDark = false }: ShopInfoCardProps) => {
  const [profile, setProfile] = useState<ShopProfile | null>(null);
  const [loading, setLoading] = useState(true);
  const [expanded, setExpanded] = useState(false);

  const load = async () => {
    setLoading(true);
    if (!IS_TAURI) {
      setLoading(false);
      return;
    }
    try {
      const result = await invoke<string>("get_shop_profile");
      const data: ShopProfile = JSON.parse(result);
      setProfile(data);
    } catch (e) {
      console.warn("[ShopInfoCard] 加载失败:", e);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
    const handler = () => load();
    window.addEventListener("shop-data-refreshed", handler);
    return () => window.removeEventListener("shop-data-refreshed", handler);
  }, []);

  if (loading) {
    return (
      <div className="rounded-xl border border-border bg-card p-5 animate-pulse">
        <div className="h-5 w-32 bg-muted rounded mb-4" />
        <div className="h-4 w-48 bg-muted rounded mb-2" />
        <div className="h-4 w-36 bg-muted rounded" />
      </div>
    );
  }

  if (!profile?.shop_info) {
    return (
      <div className="rounded-xl border border-border bg-card p-5">
        <div className="flex items-center gap-2 mb-3">
          <Store size={18} className="text-muted-foreground" />
          <span className="font-medium text-sm">店铺信息</span>
        </div>
        <p className="text-xs text-muted-foreground">
          尚未维护店铺资料，请先上传或手工完善店铺数据
        </p>
      </div>
    );
  }

  const si = profile.shop_info;
  const daily = profile.daily_data;

  // 基本信息（始终显示）
  const basicItems = [
    { icon: Store, label: "店铺名称", value: si.shop_name },
    { icon: Building2, label: "公司", value: si.company_name },
    { icon: MapPin, label: "地区", value: si.shop_region },
  ].filter((item) => item.value);

  // 详细信息（展开后显示）
  const detailItems = [
    { icon: Store, label: "店铺层级", value: si.shop_level },
    { icon: Store, label: "商家类型", value: si.shop_type },
    { icon: Package, label: "店铺ID", value: si.shop_id },
    { icon: Package, label: "商家ID", value: si.merchant_id },
    { icon: Store, label: "主营类目", value: si.category || si.industry },
    { icon: User, label: "运营人员", value: si.operator_name },
    { icon: Mail, label: "邮箱", value: si.operator_email },
    { icon: Phone, label: "客服热线", value: si.customer_phone },
  ].filter((item) => item.value);

  // 今日经营概要
  const dailyItems = daily
    ? [
        { icon: TrendingUp, label: "成交金额", value: daily.sales_amount, suffix: "元" },
        { icon: ShoppingCart, label: "成交单量", value: daily.order_count, suffix: "单" },
        { icon: Eye, label: "访客数", value: daily.visitor_count, suffix: "人" },
        { icon: Eye, label: "浏览量", value: daily.page_view_count, suffix: "次" },
        { icon: Truck, label: "待发货", value: String(daily.ship_pending), suffix: "单" },
      ].filter((item) => item.value && item.value !== "0")
    : [];

  return (
    <div className="rounded-xl border border-border bg-card overflow-hidden">
      {/* 标题栏 */}
      <div className="flex items-center justify-between px-5 pt-4 pb-3">
        <div className="flex items-center gap-2">
          <div className="w-8 h-8 rounded-lg bg-gradient-to-br from-indigo-500 to-purple-500 flex items-center justify-center">
            <Store size={16} className="text-white" />
          </div>
          <div>
            <h3 className="font-semibold text-sm">店铺档案</h3>
            {si.updated_at && (
              <p className="text-[11.5px] text-muted-foreground">
                更新于 {formatDateTime(si.updated_at)}
              </p>
            )}
          </div>
        </div>
        <button
          onClick={load}
          disabled={loading}
          className="p-1.5 rounded-lg hover:bg-muted/60 transition-colors text-muted-foreground"
        >
          <RefreshCw size={13} className={loading ? "animate-spin" : ""} />
        </button>
      </div>

      {/* 基本信息 */}
      <div className="px-5 pb-3 space-y-2">
        {basicItems.map((item, i) => (
          <div key={i} className="flex items-center gap-2">
            <item.icon size={14} className="text-muted-foreground shrink-0" />
            <span className="text-xs text-muted-foreground w-16 shrink-0">
              {item.label}
            </span>
            <span className="text-sm font-medium truncate">{item.value}</span>
          </div>
        ))}
      </div>

      {/* 今日经营概要 */}
      {dailyItems.length > 0 && (
        <div className="mx-5 mb-3 p-3 rounded-lg bg-muted/40 border border-border/50">
          <div className="text-[11.5px] text-muted-foreground mb-2 flex items-center gap-1">
            <TrendingUp size={10} />
            今日经营数据 ({daily?.date})
          </div>
          <div className="grid grid-cols-3 gap-2">
            {dailyItems.map((item, i) => (
              <div key={i} className="flex flex-col">
                <span className="text-[11.5px] text-muted-foreground">
                  {item.label}
                </span>
                <span className="text-sm font-semibold">
                  {item.value}
                  <span className="text-[11.5px] text-muted-foreground ml-0.5">
                    {item.suffix}
                  </span>
                </span>
              </div>
            ))}
          </div>
          {daily?.aftersale_pending > 0 && (
            <div className="mt-2 flex items-center gap-1 text-amber-500 text-[11.5px]">
              <AlertTriangle size={10} />
              待处理售后: {daily.aftersale_pending} 单
            </div>
          )}
        </div>
      )}

      {/* 商品总数 */}
      {profile.product_count > 0 && (
        <div className="mx-5 mb-3 flex items-center gap-2 text-xs text-muted-foreground">
          <Package size={12} />
          在售商品: <span className="font-semibold text-foreground">{profile.product_count}</span> 个
        </div>
      )}

      {/* 展开详细信息 */}
      {detailItems.length > 0 && (
        <>
          <button
            onClick={() => setExpanded(!expanded)}
            className="w-full px-5 py-2 flex items-center justify-center gap-1 text-[12.5px] text-muted-foreground hover:text-foreground hover:bg-muted/30 transition-colors border-t border-border/50"
          >
            {expanded ? <ChevronUp size={12} /> : <ChevronDown size={12} />}
            {expanded ? "收起详情" : "展开详情"}
          </button>
          {expanded && (
            <div className="px-5 pb-4 space-y-2 border-t border-border/50 pt-3">
              {detailItems.map((item, i) => (
                <div key={i} className="flex items-center gap-2">
                  <item.icon size={13} className="text-muted-foreground shrink-0" />
                  <span className="text-xs text-muted-foreground w-16 shrink-0">
                    {item.label}
                  </span>
                  <span className="text-xs truncate">{item.value}</span>
                </div>
              ))}
            </div>
          )}
        </>
      )}
    </div>
  );
};

export default ShopInfoCard;
