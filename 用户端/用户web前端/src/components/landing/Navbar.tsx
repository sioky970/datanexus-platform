import { useState, useEffect } from "react";
import { useNavigate } from "react-router-dom";
import { MenuIcon, XIcon, Download } from "lucide-react";
import { APP_VERSION } from "@/config/version";

export default function Navbar() {
  const [scrolled, setScrolled] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);
  const navigate = useNavigate();

  useEffect(() => {
    const handleScroll = () => setScrolled(window.scrollY > 20);
    window.addEventListener("scroll", handleScroll);
    return () => window.removeEventListener("scroll", handleScroll);
  }, []);

  const scrollTo = (id: string) => {
    setMenuOpen(false);
    const el = document.getElementById(id);
    if (el) el.scrollIntoView({ behavior: "smooth" });
  };

  const goToLogin = () => {
    setMenuOpen(false);
    navigate("/login");
  };

  const goToDownload = () => {
    setMenuOpen(false);
    navigate("/download");
  };

  const goToHome = () => {
    setMenuOpen(false);
    // 主页内点击 Logo 回到顶部；其他页面（如 /download）点击回到主页
    if (window.location.pathname === "/") {
      window.scrollTo({ top: 0, behavior: "smooth" });
    } else {
      navigate("/");
    }
  };

  return (
    <nav
      data-cmp="Navbar"
      className={`fixed top-0 left-0 right-0 z-50 transition-all duration-300 ${
        scrolled
          ? "bg-white/90 backdrop-blur-md border-b border-border"
          : "bg-transparent"
      }`}
    >
      <div className="max-w-6xl mx-auto px-6 py-4 flex items-center justify-between">
        {/* Logo */}
        <div className="flex items-center cursor-pointer" onClick={goToHome}>
          <img src={`/logo-datanexus.png?v=${APP_VERSION}`} alt="京策云图" className="h-8 w-auto rounded-lg" />
        </div>

        {/* CTA */}
        <div className="hidden md:flex items-center gap-3">
          <button
            onClick={goToDownload}
            className="flex items-center gap-1.5 text-sm font-medium text-muted-foreground hover:text-foreground transition-colors"
          >
            <Download className="w-4 h-4" />
            下载客户端
          </button>
          <button
            onClick={goToLogin}
            className="px-5 py-2.5 rounded-xl bg-brand-gradient text-white text-sm font-semibold shadow-glow hover:opacity-90 active:scale-95 transition-all"
          >
            立即登录
          </button>
        </div>

        {/* Mobile Hamburger */}
        <button
          className="md:hidden p-2 rounded-lg hover:bg-muted transition-colors"
          onClick={() => setMenuOpen(!menuOpen)}
          aria-label="Toggle menu"
        >
          <div className={menuOpen ? "hidden" : "block"}>
            <MenuIcon className="w-5 h-5 text-foreground" />
          </div>
          <div className={menuOpen ? "block" : "hidden"}>
            <XIcon className="w-5 h-5 text-foreground" />
          </div>
        </button>
      </div>

      {/* Mobile Menu */}
      <div className={`md:hidden transition-all duration-300 overflow-hidden ${menuOpen ? "max-h-72 opacity-100" : "max-h-0 opacity-0"}`}>
        <div className="bg-white/95 backdrop-blur-md border-t border-border px-6 py-4 flex flex-col gap-4">
          {[
            { label: "核心功能", id: "features" },
            { label: "应用场景", id: "use-cases" },
            { label: "套餐价格", id: "pricing" },
            { label: "用户评价", id: "testimonials" },
          ].map((item) => (
            <button
              key={item.id}
              onClick={() => scrollTo(item.id)}
              className="text-sm font-medium text-foreground hover:text-brand transition-colors text-left"
            >
              {item.label}
            </button>
          ))}
          <button
            onClick={goToDownload}
            className="flex items-center gap-1.5 text-sm font-medium text-foreground hover:text-brand transition-colors text-left"
          >
            <Download className="w-4 h-4" />
            下载客户端
          </button>
          <button
            onClick={goToLogin}
            className="w-full px-5 py-2.5 rounded-xl bg-brand-gradient text-white text-sm font-semibold mt-2"
          >
            立即登录
          </button>
        </div>
      </div>
    </nav>
  );
}
