import { NavLink, Outlet } from "react-router-dom";
import { useAuth } from "../auth/AuthContext";
import { BrandMark, IconBell, IconChart, IconGrid, IconLogout, IconMusic, IconPulse, IconTag } from "../components/Icons";

const NAV = [
  { to: "/", label: "Обзор", short: "Обзор", icon: IconChart, end: true },
  { to: "/songs", label: "Генерации", short: "Песни", icon: IconMusic },
  { to: "/pricing", label: "Тарифы и лимиты", short: "Тарифы", icon: IconTag },
  { to: "/catalog", label: "Каталог", short: "Каталог", icon: IconGrid },
  { to: "/broadcasts", label: "Рассылки", short: "Рассылки", icon: IconBell },
  { to: "/check", label: "Проверка", short: "Проверка", icon: IconPulse },
];

/**
 * Desktop: a sidebar. Phone (≤860px): a compact header with the account action and a
 * bottom tab bar, so every section stays one thumb-reach away.
 */
export function Shell() {
  const { session, logout } = useAuth();
  return (
    <div className="shell">
      <header className="mobile-header">
        <BrandMark className="brand-mark" />
        <div className="brand-name">Напев</div>
        <button type="button" className="icon-btn" onClick={logout} aria-label="Выйти" title={session?.admin.email}>
          <IconLogout width={20} height={20} />
        </button>
      </header>

      <nav className="sidebar" aria-label="Разделы">
        <div className="brand">
          <BrandMark className="brand-mark" />
          <div>
            <div className="brand-name">Напев</div>
            <div className="brand-sub">Панель управления</div>
          </div>
        </div>
        {NAV.map(({ to, label, short, icon: Icon, end }) => (
          <NavLink key={to} to={to} end={end} className="nav-link">
            <Icon />
            <span className="nav-label">{label}</span>
            <span className="nav-label-short">{short}</span>
          </NavLink>
        ))}
        <div className="sidebar-footer">
          <div className="who" title={session?.admin.email}>
            {session?.admin.email}
          </div>
          <button type="button" className="btn btn-secondary" onClick={logout}>
            <IconLogout width={16} height={16} />
            Выйти
          </button>
        </div>
      </nav>
      <main className="main">
        <Outlet />
      </main>
    </div>
  );
}

export function PageHead({ title, subtitle, children }: { title: string; subtitle?: string; children?: React.ReactNode }) {
  return (
    <header className="page-head">
      <div>
        <h1 className="page-title">{title}</h1>
        {subtitle && <div className="page-sub">{subtitle}</div>}
      </div>
      {children && <div className="page-actions">{children}</div>}
    </header>
  );
}
