import { ArrowUpRight, ArrowDownLeft, ShoppingCart, Coffee, Zap, Home, Car, Utensils } from "lucide-react";

interface RecentTransactionsProps {
  limit?: number;
  showHeader?: boolean;
}

const transactions = [
  { id: 1, name: "Whole Foods Market", category: "Groceries", amount: -87.43, date: "Today, 2:30 PM", iconName: "ShoppingCart", color: "success" },
  { id: 2, name: "Salary Deposit", category: "Income", amount: 4200.00, date: "Today, 9:00 AM", iconName: "ArrowDownLeft", color: "primary" },
  { id: 3, name: "Starbucks", category: "Coffee", amount: -6.75, date: "Yesterday", iconName: "Coffee", color: "warning" },
  { id: 4, name: "Electricity Bill", category: "Utilities", amount: -124.50, date: "Feb 26", iconName: "Zap", color: "info" },
  { id: 5, name: "Rent Payment", category: "Housing", amount: -1800.00, date: "Feb 25", iconName: "Home", color: "destructive" },
  { id: 6, name: "Uber", category: "Transport", amount: -14.20, date: "Feb 24", iconName: "Car", color: "muted" },
  { id: 7, name: "Chipotle", category: "Dining", amount: -12.80, date: "Feb 24", iconName: "Utensils", color: "warning" },
  { id: 8, name: "Freelance Payment", category: "Income", amount: 750.00, date: "Feb 23", iconName: "ArrowDownLeft", color: "primary" },
];

const iconMap: Record<string, React.FC<{ size?: number; className?: string }>> = {
  ShoppingCart,
  ArrowDownLeft,
  Coffee,
  Zap,
  Home,
  Car,
  Utensils,
  ArrowUpRight,
};

const colorBg: Record<string, string> = {
  success: "bg-success/10",
  primary: "bg-primary/10",
  warning: "bg-warning/10",
  info: "bg-info/10",
  destructive: "bg-destructive/10",
  muted: "bg-muted",
};

const colorText: Record<string, string> = {
  success: "text-success",
  primary: "text-primary",
  warning: "text-warning",
  info: "text-info",
  destructive: "text-destructive",
  muted: "text-muted-foreground",
};

const RecentTransactions = ({ limit = 6, showHeader = true }: RecentTransactionsProps) => {
  const displayed = transactions.slice(0, limit);

  return (
    <div data-cmp="RecentTransactions" className="bg-card border border-border rounded-2xl shadow-card overflow-hidden">
      {showHeader && (
        <div className="flex items-center justify-between px-5 py-4 border-b border-border">
          <div>
            <h3 className="text-sm font-semibold text-foreground">最近交易</h3>
            <p className="text-xs text-muted-foreground mt-0.5">迗 7 天 · Recent Transactions</p>
          </div>
          <button className="text-xs text-primary font-medium hover:underline">查看全部</button>
        </div>
      )}
      <div>
        {displayed.map((tx, i) => {
          const Icon = iconMap[tx.iconName] || ShoppingCart;
          const isPositive = tx.amount > 0;
          return (
            <div
              key={tx.id}
              className={`flex items-center gap-3 px-5 py-3 hover:bg-muted/50 transition-colors cursor-pointer ${
                i < displayed.length - 1 ? "border-b border-border/50" : ""
              }`}
            >
              <div className={`w-9 h-9 rounded-xl flex items-center justify-center flex-shrink-0 ${colorBg[tx.color]}`}>
                <Icon size={16} className={colorText[tx.color]} />
              </div>
              <div className="flex-1 min-w-0">
                <p className="text-xs font-semibold text-foreground truncate">{tx.name}</p>
                <p className="text-xs text-muted-foreground">{tx.category} · {tx.date}</p>
              </div>
              <div className="flex-shrink-0 flex items-center gap-1">
                {isPositive ? (
                  <ArrowDownLeft size={12} className="text-success" />
                ) : (
                  <ArrowUpRight size={12} className="text-destructive" />
                )}
                <span className={`text-sm font-semibold ${isPositive ? "text-success" : "text-foreground"}`}>
                  {isPositive ? "+" : ""}${Math.abs(tx.amount).toFixed(2)}
                </span>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
};

export default RecentTransactions;
