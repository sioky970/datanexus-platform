import { useState, useRef, useCallback } from "react";
import { invoke } from "@tauri-apps/api/core";
import {
  Type,
  Circle,
  Minus,
  ArrowRight,
  Shapes,
  Trash2,
  Download,
  Grid3X3,
  Square,
  Triangle,
  Star,
  Heart,
  Hexagon,
  Octagon,
  Pentagon,
  Diamond,
  Plus,
  Minus as MinusIcon,
  Undo,
  Pencil,
  Target,
  Zap,
  Sparkles,
  Crown,
  Gem,
  Moon,
  Sun,
  Cloud,
  Umbrella,
  Coffee,
  Music,
  Camera,
  Video,
  Mic,
  Phone,
  Mail,
  MapPin,
  Navigation,
  Compass,
  Anchor,
  Flag,
  Bookmark,
  Tag,
  Bell,
  Search,
  Home,
  User,
  Users,
  Settings,
  Menu,
  MoreHorizontal,
  MoreVertical,
  Check,
  X,
  HelpCircle,
  Info,
  AlertCircle,
  AlertTriangle,
  AlertOctagon,
  Shield,
  Lock,
  Unlock,
  Eye,
  EyeOff,
  Loader2,
  Globe,
  Monitor,
  MousePointer2,
  Move,
} from "lucide-react";

interface DrawingTestProps {
  isDark?: boolean;
}

// 工具类型（增加 select 选择工具）
type ToolType = "select" | "text" | "point" | "line" | "arrow" | "icon" | "rect" | "circle" | "triangle" | "star" | "heart" | "polygon";
// 元素类型定义
type ElementType = "text" | "point" | "line" | "arrow" | "icon" | "rect" | "circle" | "triangle" | "star" | "heart" | "polygon";

interface DrawingElement {
  id: string;
  type: ElementType;
  x: number;
  y: number;
  endX?: number;
  endY?: number;
  text?: string;
  color: string;
  size: number;
  iconName?: string;
}

const DrawingTest = ({ isDark = false }: DrawingTestProps) => {
  const canvasRef = useRef<HTMLDivElement>(null);
  const [elements, setElements] = useState<DrawingElement[]>([]);
  const [selectedTool, setSelectedTool] = useState<ToolType>("select");
  const [selectedColor, setSelectedColor] = useState("#3b82f6");
  const [selectedSize, setSelectedSize] = useState(20);
  const [inputText, setInputText] = useState("测试文字");
  const [selectedIcon, setSelectedIcon] = useState("Star");
  const [isDrawing, setIsDrawing] = useState(false);
  const [tempElement, setTempElement] = useState<DrawingElement | null>(null);
  const [showGrid, setShowGrid] = useState(true);
  const [zoom, setZoom] = useState(100);

  // 选中与拖动状态
  const [selectedElementId, setSelectedElementId] = useState<string | null>(null);
  const [hoveredElementId, setHoveredElementId] = useState<string | null>(null);
  const draggingRef = useRef<{ id: string; startX: number; startY: number; origX: number; origY: number; origEndX?: number; origEndY?: number } | null>(null);

  // Chrome 标签页绘图模式
  const [chromeMode, setChromeMode] = useState(false);
  const [chromeOverlayReady, setChromeOverlayReady] = useState(false);
  const [chromeDrawing, setChromeDrawing] = useState(false);

  // Chrome 标签页选择器
  interface TabInfo { index: number; title: string; url: string; }
  const [chromeTabs, setChromeTabs] = useState<TabInfo[]>([]);
  const [selectedTabIndex, setSelectedTabIndex] = useState<number | null>(null);
  const [tabsLoading, setTabsLoading] = useState(false);

  // 颜色选项
  const colors = [
    "#ef4444", "#f97316", "#f59e0b", "#84cc16", "#22c55e",
    "#10b981", "#14b8a6", "#06b6d4", "#0ea5e9", "#3b82f6",
    "#6366f1", "#8b5cf6", "#a855f7", "#d946ef", "#ec4899",
    "#f43f5e", "#1f2937", "#4b5563", "#9ca3af", "#ffffff"
  ];

  // 图标选项
  const iconOptions = [
    { name: "Star", component: Star },
    { name: "Heart", component: Heart },
    { name: "Zap", component: Zap },
    { name: "Sparkles", component: Sparkles },
    { name: "Crown", component: Crown },
    { name: "Gem", component: Gem },
    { name: "Moon", component: Moon },
    { name: "Sun", component: Sun },
    { name: "Cloud", component: Cloud },
    { name: "Umbrella", component: Umbrella },
    { name: "Coffee", component: Coffee },
    { name: "Music", component: Music },
    { name: "Camera", component: Camera },
    { name: "Video", component: Video },
    { name: "Mic", component: Mic },
    { name: "Phone", component: Phone },
    { name: "Mail", component: Mail },
    { name: "MapPin", component: MapPin },
    { name: "Navigation", component: Navigation },
    { name: "Compass", component: Compass },
    { name: "Anchor", component: Anchor },
    { name: "Flag", component: Flag },
    { name: "Bookmark", component: Bookmark },
    { name: "Tag", component: Tag },
    { name: "Bell", component: Bell },
    { name: "Search", component: Search },
    { name: "Home", component: Home },
    { name: "User", component: User },
    { name: "Users", component: Users },
    { name: "Settings", component: Settings },
    { name: "Menu", component: Menu },
    { name: "MoreHorizontal", component: MoreHorizontal },
    { name: "MoreVertical", component: MoreVertical },
    { name: "Check", component: Check },
    { name: "X", component: X },
    { name: "HelpCircle", component: HelpCircle },
    { name: "Info", component: Info },
    { name: "AlertCircle", component: AlertCircle },
    { name: "AlertTriangle", component: AlertTriangle },
    { name: "AlertOctagon", component: AlertOctagon },
    { name: "Shield", component: Shield },
    { name: "Lock", component: Lock },
    { name: "Unlock", component: Unlock },
    { name: "Eye", component: Eye },
    { name: "EyeOff", component: EyeOff },
    { name: "Target", component: Target },
  ];

  // 生成唯一ID
  const generateId = () => Math.random().toString(36).substr(2, 9);

  // ============ 元素选中 / 拖动 / 删除 ============

  // 删除单个元素
  const deleteElement = useCallback((id: string) => {
    setElements((prev) => {
      const next = prev.filter((el) => el.id !== id);
      if (chromeMode && chromeOverlayReady) {
        // 异步同步（不阻塞删除）
        setTimeout(() => drawToChrome(next), 0);
      }
      return next;
    });
    if (selectedElementId === id) setSelectedElementId(null);
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [chromeMode, chromeOverlayReady, selectedElementId]);

  // 元素上鼠标按下 —— 开始拖动
  const handleElementMouseDown = useCallback((e: React.MouseEvent, el: DrawingElement) => {
    e.stopPropagation();
    if (selectedTool !== "select") return;
    setSelectedElementId(el.id);
    draggingRef.current = {
      id: el.id,
      startX: e.clientX,
      startY: e.clientY,
      origX: el.x,
      origY: el.y,
      origEndX: el.endX,
      origEndY: el.endY,
    };
  }, [selectedTool]);

  // 画布上鼠标移动 —— 拖动元素 or 绘制临时线
  const handleCanvasMouseMove = useCallback((e: React.MouseEvent<HTMLDivElement>) => {
    // 拖动元素
    if (draggingRef.current) {
      const { id, startX, startY, origX, origY, origEndX, origEndY } = draggingRef.current;
      const dx = (e.clientX - startX) * (100 / zoom);
      const dy = (e.clientY - startY) * (100 / zoom);
      setElements((prev) =>
        prev.map((el) =>
          el.id === id
            ? {
                ...el,
                x: origX + dx,
                y: origY + dy,
                endX: origEndX !== undefined ? origEndX + dx : el.endX,
                endY: origEndY !== undefined ? origEndY + dy : el.endY,
              }
            : el
        )
      );
      return;
    }
    // 绘制临时线/箭头
    if (!isDrawing || !tempElement) return;
    const rect = canvasRef.current?.getBoundingClientRect();
    if (!rect) return;
    const endX = (e.clientX - rect.left) * (100 / zoom);
    const endY = (e.clientY - rect.top) * (100 / zoom);
    setTempElement({ ...tempElement, endX, endY });
  }, [isDrawing, tempElement, zoom]);

  // 画布鼠标松开 —— 结束拖动 or 完成线条
  const handleCanvasMouseUp = useCallback(() => {
    if (draggingRef.current) {
      // 拖动结束后同步到 Chrome
      if (chromeMode && chromeOverlayReady) {
        setElements((prev) => { drawToChrome(prev); return prev; });
      }
      draggingRef.current = null;
      return;
    }
    if (!isDrawing || !tempElement) return;
    setIsDrawing(false);
    setElements((prev) => {
      const next = [...prev, tempElement];
      if (chromeMode && chromeOverlayReady) drawToChrome(next);
      return next;
    });
    setTempElement(null);
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isDrawing, tempElement, chromeMode, chromeOverlayReady]);

  // ============ Chrome 标签页绘图功能 ============

  // 加载 Chrome 标签页列表
  const loadChromeTabs = async () => {
    try {
      setTabsLoading(true);
      const result = await invoke<string>("guard_list_tabs");
      const tabs: TabInfo[] = JSON.parse(result);
      setChromeTabs(tabs);
      // 默认选第一个标签页
      if (tabs.length > 0 && selectedTabIndex === null) {
        setSelectedTabIndex(tabs[0].index);
      }
    } catch (e) {
      console.error("加载标签页列表失败:", e);
      alert("获取标签页列表失败，请确认守护引擎已启动（已登录）\n" + e);
    } finally {
      setTabsLoading(false);
    }
  };

  // 初始化 Chrome 覆盖层
  const initChromeOverlay = async () => {
    if (selectedTabIndex === null) {
      alert("请先选择目标标签页");
      return;
    }
    try {
      setChromeDrawing(true);
      const result = await invoke("guard_draw_overlay", { action: "init", tabIndex: selectedTabIndex });
      if (result === "overlay_init_ok") {
        setChromeOverlayReady(true);
        setChromeMode(true);
      }
    } catch (e) {
      console.error("初始化 Chrome 覆盖层失败:", e);
      alert("初始化失败，请确认守护引擎已启动（Chrome 浏览器正在运行）\n" + e);
    } finally {
      setChromeDrawing(false);
    }
  };

  // 向 Chrome 标签页发送绘图元素
  const drawToChrome = async (elems: DrawingElement[]) => {
    if (!chromeOverlayReady || elems.length === 0) return;
    try {
      setChromeDrawing(true);
      const chromeElements = elems.map((el) => {
        const base: Record<string, unknown> = { type: el.type, x: el.x, y: el.y, color: el.color, size: el.size };
        if (el.text) base.text = el.text;
        if (el.endX !== undefined) base.endX = el.endX;
        if (el.endY !== undefined) base.endY = el.endY;
        return base;
      });
      await invoke("guard_draw_overlay", {
        action: "draw",
        elements: JSON.stringify(chromeElements),
        tabIndex: selectedTabIndex,
      });
    } catch (e) {
      console.error("绘制到 Chrome 失败:", e);
    } finally {
      setChromeDrawing(false);
    }
  };

  // 清除 Chrome 覆盖层上的绘图
  const clearChromeOverlay = async () => {
    if (!chromeOverlayReady) return;
    try {
      await invoke("guard_draw_overlay", { action: "clear", tabIndex: selectedTabIndex });
    } catch (e) {
      console.error("清除 Chrome 覆盖层失败:", e);
    }
  };

  // 移除 Chrome 覆盖层
  const removeChromeOverlay = async () => {
    if (!chromeOverlayReady) return;
    try {
      await invoke("guard_draw_overlay", { action: "remove", tabIndex: selectedTabIndex });
      setChromeOverlayReady(false);
      setChromeMode(false);
    } catch (e) {
      console.error("移除 Chrome 覆盖层失败:", e);
    }
  };

  // 在 Chrome 模式下，元素添加后自动同步到 Chrome 标签页
  const syncToChrome = async (elems: DrawingElement[]) => {
    if (chromeMode && chromeOverlayReady) {
      await drawToChrome(elems);
    }
  };

  // 处理画布点击（放置新元素）
  const handleCanvasClick = (e: React.MouseEvent<HTMLDivElement>) => {
    if (!canvasRef.current) return;
    // 选择工具时，点击空白处取消选中
    if (selectedTool === "select") {
      setSelectedElementId(null);
      return;
    }
    // 线条/箭头由 mousedown+up 处理，跳过
    if (selectedTool === "line" || selectedTool === "arrow") return;
    
    const rect = canvasRef.current.getBoundingClientRect();
    const x = (e.clientX - rect.left) * (100 / zoom);
    const y = (e.clientY - rect.top) * (100 / zoom);

    const makeEl = (type: ElementType, extra?: Partial<DrawingElement>): DrawingElement => ({
      id: generateId(), type, x, y,
      color: selectedColor, size: selectedSize, ...extra,
    });

    let newEl: DrawingElement | null = null;
    if (selectedTool === "text")     newEl = makeEl("text",     { text: inputText });
    else if (selectedTool === "point")   newEl = makeEl("point",    { size: selectedSize / 2 });
    else if (selectedTool === "icon")    newEl = makeEl("icon",     { iconName: selectedIcon });
    else if (selectedTool === "rect")    newEl = makeEl("rect");
    else if (selectedTool === "circle")  newEl = makeEl("circle");
    else if (selectedTool === "triangle")newEl = makeEl("triangle");
    else if (selectedTool === "star")    newEl = makeEl("star");
    else if (selectedTool === "heart")   newEl = makeEl("heart");
    else if (selectedTool === "polygon") newEl = makeEl("polygon");

    if (newEl) {
      setElements((prev) => {
        const next = [...prev, newEl!];
        if (chromeMode && chromeOverlayReady) syncToChrome(next);
        return next;
      });
    }
  };

  // 开始绘制线条/箭头
  const handleMouseDown = (e: React.MouseEvent<HTMLDivElement>) => {
    if (selectedTool !== "line" && selectedTool !== "arrow") return;
    const rect = canvasRef.current?.getBoundingClientRect();
    if (!rect) return;
    const x = (e.clientX - rect.left) * (100 / zoom);
    const y = (e.clientY - rect.top) * (100 / zoom);
    setIsDrawing(true);
    setTempElement({ id: generateId(), type: selectedTool, x, y, endX: x, endY: y, color: selectedColor, size: selectedSize / 5 });
  };

  // 清空画布
  const clearCanvas = async () => {
    setElements([]);
    setTempElement(null);
    if (chromeMode && chromeOverlayReady) {
      await clearChromeOverlay();
    }
  };

  // 删除最后一个元素
  const undoLast = () => {
    setElements(elements.slice(0, -1));
  };

  // 导出为图片
  const exportImage = () => {
    const canvas = document.createElement("canvas");
    const ctx = canvas.getContext("2d");
    if (!ctx || !canvasRef.current) return;

    canvas.width = canvasRef.current.offsetWidth;
    canvas.height = canvasRef.current.offsetHeight;

    // 绘制背景
    ctx.fillStyle = isDark ? "#1f2937" : "#ffffff";
    ctx.fillRect(0, 0, canvas.width, canvas.height);

    // 绘制网格
    if (showGrid) {
      ctx.strokeStyle = isDark ? "#374151" : "#e5e7eb";
      ctx.lineWidth = 1;
      for (let i = 0; i < canvas.width; i += 20) {
        ctx.beginPath();
        ctx.moveTo(i, 0);
        ctx.lineTo(i, canvas.height);
        ctx.stroke();
      }
      for (let i = 0; i < canvas.height; i += 20) {
        ctx.beginPath();
        ctx.moveTo(0, i);
        ctx.lineTo(canvas.width, i);
        ctx.stroke();
      }
    }

    // 绘制元素
    elements.forEach((el) => {
      ctx.fillStyle = el.color;
      ctx.strokeStyle = el.color;
      ctx.lineWidth = el.size / 5;

      switch (el.type) {
        case "text":
          ctx.font = `${el.size}px sans-serif`;
          ctx.fillText(el.text || "", el.x, el.y);
          break;
        case "point":
          ctx.beginPath();
          ctx.arc(el.x, el.y, el.size, 0, Math.PI * 2);
          ctx.fill();
          break;
        case "line":
        case "arrow":
          if (el.endX !== undefined && el.endY !== undefined) {
            ctx.beginPath();
            ctx.moveTo(el.x, el.y);
            ctx.lineTo(el.endX, el.endY);
            ctx.stroke();
            
            // 绘制箭头
            if (el.type === "arrow") {
              const angle = Math.atan2(el.endY - el.y, el.endX - el.x);
              const arrowLength = 15;
              const arrowAngle = Math.PI / 6;
              
              ctx.beginPath();
              ctx.moveTo(el.endX, el.endY);
              ctx.lineTo(
                el.endX - arrowLength * Math.cos(angle - arrowAngle),
                el.endY - arrowLength * Math.sin(angle - arrowAngle)
              );
              ctx.moveTo(el.endX, el.endY);
              ctx.lineTo(
                el.endX - arrowLength * Math.cos(angle + arrowAngle),
                el.endY - arrowLength * Math.sin(angle + arrowAngle)
              );
              ctx.stroke();
            }
          }
          break;
        case "rect":
          ctx.strokeRect(el.x - el.size, el.y - el.size, el.size * 2, el.size * 2);
          break;
        case "circle":
          ctx.beginPath();
          ctx.arc(el.x, el.y, el.size, 0, Math.PI * 2);
          ctx.stroke();
          break;
        case "triangle":
          ctx.beginPath();
          ctx.moveTo(el.x, el.y - el.size);
          ctx.lineTo(el.x - el.size, el.y + el.size);
          ctx.lineTo(el.x + el.size, el.y + el.size);
          ctx.closePath();
          ctx.stroke();
          break;
      }
    });

    // 下载图片
    const link = document.createElement("a");
    link.download = `drawing-${Date.now()}.png`;
    link.href = canvas.toDataURL();
    link.click();
  };

  // 元素包裹器：处理选中高亮、hover删除、拖动
  const wrapElement = (el: DrawingElement, inner: React.ReactNode) => {
    const isSelected = selectedElementId === el.id;
    const isHovered = hoveredElementId === el.id;
    const isSelectMode = selectedTool === "select";
    return (
      <div
        key={el.id}
        style={{
          position: "absolute",
          left: el.x,
          top: el.y,
          transform: "translate(-50%, -50%)",
          cursor: isSelectMode ? (isSelected ? "grabbing" : "grab") : "default",
          outline: isSelected ? `2px dashed ${el.color}` : isHovered && isSelectMode ? `1.5px dashed ${el.color}88` : "none",
          outlineOffset: "4px",
          borderRadius: "4px",
          userSelect: "none",
        }}
        onMouseDown={(e) => handleElementMouseDown(e, el)}
        onMouseEnter={() => setHoveredElementId(el.id)}
        onMouseLeave={() => setHoveredElementId(null)}
        onClick={(e) => { if (isSelectMode) { e.stopPropagation(); setSelectedElementId(el.id); } }}
      >
        {inner}
        {/* 删除按钮：hover 或选中时显示 */}
        {isSelectMode && (isHovered || isSelected) && (
          <button
            style={{
              position: "absolute",
              top: -10,
              right: -10,
              width: 20,
              height: 20,
              borderRadius: "50%",
              background: "#ef4444",
              color: "#fff",
              border: "none",
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              fontSize: 14,
              lineHeight: 1,
              zIndex: 10,
              boxShadow: "0 1px 4px rgba(0,0,0,0.3)",
            }}
            onMouseDown={(e) => e.stopPropagation()}
            onClick={(e) => { e.stopPropagation(); deleteElement(el.id); }}
            title="删除"
          >
            ×
          </button>
        )}
      </div>
    );
  };

  // 渲染元素
  const renderElement = (el: DrawingElement) => {
    switch (el.type) {
      case "text":
        return wrapElement(el,
          <span style={{ fontSize: el.size, fontWeight: "bold", color: el.color, whiteSpace: "nowrap",
            textShadow: isDark ? "0 1px 2px rgba(0,0,0,0.5)" : "none" }}>
            {el.text}
          </span>
        );
      case "point":
        return wrapElement(el,
          <div style={{ width: el.size * 2, height: el.size * 2, borderRadius: "50%",
            backgroundColor: el.color, boxShadow: `0 0 ${el.size}px ${el.color}40` }} />
        );
      case "line":
      case "arrow": {
        if (el.endX === undefined || el.endY === undefined) return null;
        const length = Math.sqrt(Math.pow(el.endX - el.x, 2) + Math.pow(el.endY - el.y, 2));
        const angle = Math.atan2(el.endY - el.y, el.endX - el.x) * (180 / Math.PI);
        const isSelected = selectedElementId === el.id;
        const isHovered = hoveredElementId === el.id;
        const isSelectMode = selectedTool === "select";
        return (
          <div
            key={el.id}
            style={{ position: "absolute", left: 0, top: 0, pointerEvents: "none" }}
          >
            {/* 可点击透明点击区 - 覆盖在线上方便于选中 */}
            <div
              style={{
                position: "absolute",
                left: el.x,
                top: el.y,
                width: length,
                height: Math.max(el.size, 12),
                transformOrigin: "0 50%",
                transform: `rotate(${angle}deg) translateY(-50%)`,
                cursor: isSelectMode ? "grab" : "default",
                pointerEvents: "auto",
                background: "transparent",
              }}
              onMouseDown={(e) => handleElementMouseDown(e, el)}
              onMouseEnter={() => setHoveredElementId(el.id)}
              onMouseLeave={() => setHoveredElementId(null)}
              onClick={(e) => { if (isSelectMode) { e.stopPropagation(); setSelectedElementId(el.id); } }}
            >
              {/* 删除按钮 */}
              {isSelectMode && (isHovered || isSelected) && (
                <button
                  style={{
                    position: "absolute", top: -10, right: -10,
                    width: 20, height: 20, borderRadius: "50%", background: "#ef4444",
                    color: "#fff", border: "none", cursor: "pointer",
                    display: "flex", alignItems: "center", justifyContent: "center",
                    fontSize: 14, zIndex: 10, boxShadow: "0 1px 4px rgba(0,0,0,0.3)",
                  }}
                  onMouseDown={(e) => e.stopPropagation()}
                  onClick={(e) => { e.stopPropagation(); deleteElement(el.id); }}
                  title="删除"
                >×</button>
              )}
            </div>
            {/* 实际线条 */}
            <div style={{
              position: "absolute", left: el.x, top: el.y,
              width: length, height: el.size, backgroundColor: el.color,
              transformOrigin: "0 50%", transform: `rotate(${angle}deg)`,
              borderRadius: el.size / 2, pointerEvents: "none",
              outline: isSelected ? `2px dashed ${el.color}88` : "none",
            }} />
            {el.type === "arrow" && (
              <div style={{
                position: "absolute", left: el.endX, top: el.endY,
                width: 0, height: 0,
                borderLeft: `${el.size * 3}px solid ${el.color}`,
                borderTop: `${el.size * 2}px solid transparent`,
                borderBottom: `${el.size * 2}px solid transparent`,
                transformOrigin: "0 50%",
                transform: `translate(-50%, -50%) rotate(${angle}deg)`,
                pointerEvents: "none",
              }} />
            )}
          </div>
        );
      }
      case "icon": {
        const IconComponent = iconOptions.find((opt) => opt.name === el.iconName)?.component || Star;
        return wrapElement(el, <IconComponent size={el.size} color={el.color} />);
      }
      case "rect":
        return wrapElement(el,
          <div style={{ width: el.size * 2, height: el.size * 2,
            border: `${el.size / 5}px solid ${el.color}`, backgroundColor: `${el.color}20` }} />
        );
      case "circle":
        return wrapElement(el,
          <div style={{ width: el.size * 2, height: el.size * 2,
            border: `${el.size / 5}px solid ${el.color}`, borderRadius: "50%",
            backgroundColor: `${el.color}20` }} />
        );
      case "triangle":
        return wrapElement(el,
          <div style={{ width: 0, height: 0,
            borderLeft: `${el.size}px solid transparent`,
            borderRight: `${el.size}px solid transparent`,
            borderBottom: `${el.size * 1.732}px solid ${el.color}` }} />
        );
      case "star":
        return wrapElement(el, <Star size={el.size * 2} fill={el.color} color={el.color} />);
      case "heart":
        return wrapElement(el, <Heart size={el.size * 2} fill={el.color} color={el.color} />);
      case "polygon":
        return wrapElement(el, <Hexagon size={el.size * 2} strokeWidth={el.size / 5} color={el.color} />);
      default:
        return null;
    }
  };

  // 渲染临时元素（绘制中）
  const renderTempElement = () => {
    if (!tempElement) return null;
    return renderElement(tempElement);
  };

  return (
    <div className={`h-full flex flex-col ${isDark ? "dark" : ""}`}>
      {/* 工具栏 */}
      <div className="bg-card border-b border-border p-4">
        {/* Chrome 标签页绘图模式控制栈 */}
        <div className="flex flex-wrap items-center gap-2 mb-3 p-2 rounded-lg bg-muted/50 border border-border">
          <Monitor size={16} className="text-muted-foreground flex-shrink-0" />
          <span className="text-xs text-muted-foreground font-medium flex-shrink-0">Chrome 标签页绘图:</span>
        
          {/* 标签页选择器 */}
          {!chromeMode && (
            <div className="flex items-center gap-1.5">
              <button
                onClick={loadChromeTabs}
                disabled={tabsLoading}
                className="flex items-center gap-1 px-2 py-1 rounded-md bg-muted hover:bg-muted/80 text-xs text-muted-foreground border border-border transition-all disabled:opacity-50"
                title="刷新标签页列表"
              >
                {tabsLoading ? <Loader2 size={12} className="animate-spin" /> : <Globe size={12} />}
                {chromeTabs.length === 0 ? "获取标签页" : "刷新"}
              </button>
              {chromeTabs.length > 0 && (
                <select
                  value={selectedTabIndex ?? ""}
                  onChange={(e) => setSelectedTabIndex(Number(e.target.value))}
                  className="px-2 py-1 text-xs bg-muted rounded-md border border-border max-w-[200px] truncate"
                  title="选择目标标签页"
                >
                  {chromeTabs.map((tab) => (
                    <option key={tab.index} value={tab.index}>
                      [{tab.index}] {tab.title || tab.url}
                    </option>
                  ))}
                </select>
              )}
              {chromeTabs.length > 0 && (
                <button
                  onClick={initChromeOverlay}
                  disabled={chromeDrawing || selectedTabIndex === null}
                  className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-primary text-primary-foreground text-xs font-medium hover:bg-primary/90 transition-all disabled:opacity-50"
                >
                  {chromeDrawing ? <Loader2 size={14} className="animate-spin" /> : <Globe size={14} />}
                  {chromeDrawing ? "连接中..." : "连接到此标签页"}
                </button>
              )}
            </div>
          )}
        
          {/* 已连接状态 */}
          {chromeMode && (
            <>
              <span className="text-xs text-green-500 font-medium flex items-center gap-1 flex-shrink-0">
                <span className="w-2 h-2 rounded-full bg-green-500 inline-block" />
                已连接: [{selectedTabIndex}] {chromeTabs.find(t => t.index === selectedTabIndex)?.title || ""}
              </span>
              <button
                onClick={() => drawToChrome(elements)}
                disabled={chromeDrawing || elements.length === 0}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-blue-500 text-white text-xs font-medium hover:bg-blue-600 transition-all disabled:opacity-50"
              >
                {chromeDrawing ? <Loader2 size={14} className="animate-spin" /> : <Globe size={14} />}
                同步到 Chrome
              </button>
              <button
                onClick={clearChromeOverlay}
                className="flex items-center gap-1.5 px-2 py-1.5 rounded-lg bg-muted text-muted-foreground text-xs font-medium hover:bg-muted/80 transition-all"
              >
                清除覆盖层
              </button>
              <button
                onClick={removeChromeOverlay}
                className="flex items-center gap-1.5 px-2 py-1.5 rounded-lg bg-destructive/10 text-destructive text-xs font-medium hover:bg-destructive/20 transition-all"
              >
                断开连接
              </button>
            </>
          )}
        
          <span className="text-[11.5px] text-muted-foreground ml-auto flex-shrink-0">
            通过 CDP 注入 SVG 覆盖层到指定 Chrome 标签页
          </span>
        </div>
        <div className="flex flex-wrap items-center gap-4">
          {/* 工具选择 */}
          <div className="flex items-center gap-2">
            <span className="text-xs text-muted-foreground">工具:</span>
            <div className="flex gap-1">
              {[
                { type: "select", icon: MousePointer2, label: "选择/拖动" },
                { type: "text", icon: Type, label: "文字" },
                { type: "point", icon: Circle, label: "点" },
                { type: "line", icon: Minus, label: "直线" },
                { type: "arrow", icon: ArrowRight, label: "箭头" },
                { type: "icon", icon: Shapes, label: "图标" },
                { type: "rect", icon: Square, label: "矩形" },
                { type: "circle", icon: Circle, label: "圆形" },
                { type: "triangle", icon: ({ size }: { size: number }) => (
                  <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                    <polygon points="12 2 2 22 22 22" />
                  </svg>
                ), label: "三角形" },
                { type: "star", icon: Star, label: "星形" },
                { type: "heart", icon: Heart, label: "心形" },
                { type: "polygon", icon: Hexagon, label: "多边形" },
              ].map((tool) => (
                <button
                  key={tool.type}
                  onClick={() => setSelectedTool(tool.type as ElementType)}
                  className={`p-2 rounded-lg transition-all ${
                    selectedTool === tool.type
                      ? "bg-primary text-primary-foreground"
                      : "bg-muted hover:bg-muted/80 text-muted-foreground"
                  }`}
                  title={tool.label}
                >
                  <tool.icon size={18} />
                </button>
              ))}
            </div>
          </div>

          {/* 分隔线 */}
          <div className="w-px h-8 bg-border" />

          {/* 颜色选择 */}
          <div className="flex items-center gap-2">
            <span className="text-xs text-muted-foreground">颜色:</span>
            <div className="flex gap-1 flex-wrap max-w-[200px]">
              {colors.map((color) => (
                <button
                  key={color}
                  onClick={() => setSelectedColor(color)}
                  className={`w-6 h-6 rounded-full border-2 transition-all ${
                    selectedColor === color ? "border-foreground scale-110" : "border-transparent"
                  }`}
                  style={{ backgroundColor: color }}
                />
              ))}
            </div>
          </div>

          {/* 分隔线 */}
          <div className="w-px h-8 bg-border" />

          {/* 大小选择 */}
          <div className="flex items-center gap-2">
            <span className="text-xs text-muted-foreground">大小:</span>
            <input
              type="range"
              min="10"
              max="100"
              value={selectedSize}
              onChange={(e) => setSelectedSize(Number(e.target.value))}
              className="w-24"
            />
            <span className="text-xs text-muted-foreground w-8">{selectedSize}</span>
          </div>

          {/* 分隔线 */}
          <div className="w-px h-8 bg-border" />

          {/* 文字输入 */}
          {selectedTool === "text" && (
            <div className="flex items-center gap-2">
              <span className="text-xs text-muted-foreground">文字:</span>
              <input
                type="text"
                value={inputText}
                onChange={(e) => setInputText(e.target.value)}
                className="px-2 py-1 text-sm bg-muted rounded border border-border"
                placeholder="输入文字"
              />
            </div>
          )}

          {/* 图标选择 */}
          {selectedTool === "icon" && (
            <div className="flex items-center gap-2">
              <span className="text-xs text-muted-foreground">图标:</span>
              <select
                value={selectedIcon}
                onChange={(e) => setSelectedIcon(e.target.value)}
                className="px-2 py-1 text-sm bg-muted rounded border border-border max-w-[120px]"
              >
                {iconOptions.map((opt) => (
                  <option key={opt.name} value={opt.name}>
                    {opt.name}
                  </option>
                ))}
              </select>
            </div>
          )}

          {/* 右侧操作按钮 */}
          <div className="flex-1" />
          <div className="flex items-center gap-2">
            <button
              onClick={() => setShowGrid(!showGrid)}
              className={`p-2 rounded-lg transition-all ${
                showGrid ? "bg-primary/20 text-primary" : "bg-muted hover:bg-muted/80"
              }`}
              title="显示网格"
            >
              <Grid3X3 size={18} />
            </button>
            <button
              onClick={undoLast}
              className="p-2 rounded-lg bg-muted hover:bg-muted/80 transition-all"
              title="撤销"
            >
              <Undo size={18} />
            </button>
            <button
              onClick={clearCanvas}
              className="p-2 rounded-lg bg-muted hover:bg-destructive/20 hover:text-destructive transition-all"
              title="清空"
            >
              <Trash2 size={18} />
            </button>
            <button
              onClick={exportImage}
              className="p-2 rounded-lg bg-primary text-primary-foreground hover:bg-primary/90 transition-all"
              title="导出图片"
            >
              <Download size={18} />
            </button>
          </div>
        </div>
      </div>

      {/* 画布区域 */}
      <div className="flex-1 overflow-hidden bg-background relative">
        <div
          ref={canvasRef}
          className="w-full h-full relative cursor-crosshair"
          style={{
            backgroundImage: showGrid
              ? isDark
                ? "linear-gradient(#374151 1px, transparent 1px), linear-gradient(90deg, #374151 1px, transparent 1px)"
                : "linear-gradient(#e5e7eb 1px, transparent 1px), linear-gradient(90deg, #e5e7eb 1px, transparent 1px)"
              : "none",
            backgroundSize: "20px 20px",
            transform: `scale(${zoom / 100})`,
            transformOrigin: "0 0",
          }}
          onClick={handleCanvasClick}
          onMouseDown={handleMouseDown}
          onMouseMove={handleCanvasMouseMove}
          onMouseUp={handleCanvasMouseUp}
          onMouseLeave={handleCanvasMouseUp}
        >
          {/* 已绘制的元素 */}
          {elements.map(renderElement)}
          
          {/* 临时元素（绘制中） */}
          {renderTempElement()}
        </div>

        {/* 缩放控制 */}
        <div className="absolute bottom-4 right-4 flex items-center gap-2 bg-card border border-border rounded-lg p-2">
          <button
            onClick={() => setZoom(Math.max(50, zoom - 10))}
            className="p-1 hover:bg-muted rounded"
          >
            <MinusIcon size={16} />
          </button>
          <span className="text-xs w-12 text-center">{zoom}%</span>
          <button
            onClick={() => setZoom(Math.min(200, zoom + 10))}
            className="p-1 hover:bg-muted rounded"
          >
            <Plus size={16} />
          </button>
        </div>

        {/* 提示信息 */}
        <div className="absolute top-4 left-4 bg-card/90 backdrop-blur border border-border rounded-lg p-3 text-xs text-muted-foreground">
          <p className="font-medium text-foreground mb-1">操作说明:</p>
          <ul className="space-y-0.5">
            <li>• 选择工具: 点击/拖动元素，hover显示删除</li>
            <li>• 绘图工具: 点击画布放置元素</li>
            <li>• 直线/箭头: 拖拽绘制</li>
            <li>• 已绘制: {elements.length} 个元素</li>
            {chromeMode && (
              <>
                <li className="text-green-500">• Chrome 模式已启用</li>
                <li>• 绘制元素将自动同步到 Chrome</li>
              </>
            )}
          </ul>
        </div>
      </div>
    </div>
  );
};

export default DrawingTest;
