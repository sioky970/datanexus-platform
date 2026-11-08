/**
 * 导出 handler
 *
 * - export_products_excel({ path? })：导出商品列表为 xlsx
 * - export_daily_data_excel({ path? })：导出每日经营数据为 xlsx
 *
 * Web 端策略：path 仅作为文件名提示（dialog-shim.save 返回的伪路径），
 * 真正的下载通过响应中的 base64 字段交给浏览器 Blob + a[download] 完成。
 *
 * 返回（JSON 字符串，与 Tauri 端返回类型一致）：
 *   { count, path, filename, base64 }
 */
import * as XLSX from "xlsx";
import type { HandlerMap } from "../routes/cmd.js";
import { getAllProducts, getDailyData } from "../lib/db.js";

function suggestFilename(rawPath: string | undefined, fallback: string): string {
  if (rawPath && typeof rawPath === "string") {
    // 取 basename，去掉路径分隔符
    const base = rawPath.split(/[\\/]/).pop() || fallback;
    return base.endsWith(".xlsx") ? base : `${base.replace(/\.[^.]+$/, "")}.xlsx`;
  }
  return fallback;
}

/**
 * 商品列表 → xlsx Buffer（与 db.rs::export_products_to_excel 列定义一致）
 */
function buildProductsWorkbook(products: any[]): Buffer {
  const headers = [
    "SPU编码", "商品名称", "品牌", "类目", "SKU数",
    "价格", "库存", "信息分", "状态", "自营",
    "上架时间", "创建时间", "修改时间", "标签",
    "好评率", "评价总数", "主动评价数", "更新时间",
  ];
  const aoa: any[][] = [headers];
  for (const p of products) {
    aoa.push([
      String(p.product_code ?? ""),
      String(p.product_name ?? ""),
      String(p.brand ?? ""),
      String(p.category ?? ""),
      Number(p.sku_count ?? 0),
      String(p.price_range ?? ""),
      String(p.total_stock ?? ""),
      Number(p.info_score ?? 0),
      String(p.status ?? ""),
      Number(p.is_self_operated ?? 0),
      String(p.on_sale_time ?? ""),
      String(p.created_time ?? ""),
      String(p.modified_time ?? ""),
      String(p.tags ?? ""),
      String(p.good_rate ?? ""),
      String(p.review_count ?? ""),
      String(p.active_reviews ?? ""),
      String(p.updated_at ?? ""),
    ]);
  }
  const ws = XLSX.utils.aoa_to_sheet(aoa);
  ws["!cols"] = [
    { wch: 14 }, { wch: 40 }, { wch: 15 }, { wch: 15 }, { wch: 8 },
    { wch: 14 }, { wch: 10 }, { wch: 8 }, { wch: 8 }, { wch: 6 },
    { wch: 20 }, { wch: 20 }, { wch: 20 }, { wch: 16 }, { wch: 10 },
    { wch: 10 }, { wch: 10 }, { wch: 20 },
  ];
  const wb = XLSX.utils.book_new();
  XLSX.utils.book_append_sheet(wb, ws, "商品列表");
  return XLSX.write(wb, { type: "buffer", bookType: "xlsx" });
}

/**
 * 每日经营数据 → xlsx Buffer（与 db.rs::export_daily_data_to_excel 列定义一致）
 */
function buildDailyWorkbook(daily: any[]): Buffer {
  const headers = [
    "日期", "成交金额", "订单数", "客户数", "访客数", "浏览量",
    "商品件数", "广告花费", "展现数", "点击数", "点击率",
    "待发货", "待处理售后",
  ];
  const aoa: any[][] = [headers];
  for (const d of daily) {
    aoa.push([
      String(d.date ?? ""),
      String(d.sales_amount ?? ""),
      String(d.order_count ?? ""),
      String(d.customer_count ?? ""),
      String(d.visitor_count ?? ""),
      String(d.page_view_count ?? ""),
      String(d.item_sold_count ?? ""),
      String(d.ad_cost ?? ""),
      String(d.ad_impression ?? ""),
      String(d.ad_click ?? ""),
      String(d.ad_ctr ?? ""),
      Number(d.ship_pending ?? 0),
      Number(d.aftersale_pending ?? 0),
    ]);
  }
  const ws = XLSX.utils.aoa_to_sheet(aoa);
  ws["!cols"] = [
    { wch: 14 }, { wch: 14 }, { wch: 10 }, { wch: 10 }, { wch: 10 },
    { wch: 10 }, { wch: 10 }, { wch: 12 }, { wch: 12 }, { wch: 10 },
    { wch: 10 }, { wch: 8 }, { wch: 10 },
  ];
  const wb = XLSX.utils.book_new();
  XLSX.utils.book_append_sheet(wb, ws, "每日经营数据");
  return XLSX.write(wb, { type: "buffer", bookType: "xlsx" });
}

export const handlers: HandlerMap = {
  export_products_excel: async (args: any) => {
    const products = getAllProducts();
    const buf = buildProductsWorkbook(products);
    const filename = suggestFilename(args?.path, "商品列表.xlsx");
    return JSON.stringify({
      count: products.length,
      path: args?.path || filename,
      filename,
      base64: buf.toString("base64"),
    });
  },

  export_daily_data_excel: async (args: any) => {
    const daily = getDailyData(365);
    const buf = buildDailyWorkbook(daily);
    const filename = suggestFilename(args?.path, "每日经营数据.xlsx");
    return JSON.stringify({
      count: daily.length,
      path: args?.path || filename,
      filename,
      base64: buf.toString("base64"),
    });
  },
};

// 仅供导入脚本/测试使用
export { buildProductsWorkbook, buildDailyWorkbook };
