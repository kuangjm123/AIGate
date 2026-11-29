import { NavLink, Outlet } from "react-router";
import { AuthControls } from "../auth/AuthControls";
import { moduleNav } from "../modules/nav";
import { EdgeStatus } from "./EdgeStatus";

export function AppShell() {
  return (
    <div className="shell">
      <header className="topbar">
        <span className="brand">AIGate</span>
        <EdgeStatus />
        <AuthControls />
      </header>

      <nav className="rail" aria-label="主导航">
        {moduleNav.map((item) => (
          <NavLink
            key={item.path}
            to={item.path}
            className={({ isActive }) => (isActive ? "rail-link active" : "rail-link")}
          >
            {item.label}
          </NavLink>
        ))}
      </nav>

      <main className="content">
        <Outlet />
      </main>
    </div>
  );
}
