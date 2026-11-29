import { Navigate, Outlet, Route, Routes, useLocation, useParams } from "react-router";
import { useAuth } from "./auth/AuthContext";
import { AppShell } from "./shell/AppShell";
import { DeniedPage } from "./pages/DeniedPage";
import { InvitePage } from "./pages/InvitePage";
import { LoginPage } from "./pages/LoginPage";
import { MembersPage } from "./pages/MembersPage";
import { OverviewPage } from "./pages/OverviewPage";
import { SelectWorkspacePage } from "./pages/SelectWorkspacePage";
import { SettingsPage } from "./pages/SettingsPage";

function Splash() {
  return (
    <div className="splash" role="status">
      正在加载…
    </div>
  );
}

function RequireSession() {
  const { user, ready } = useAuth();
  const location = useLocation();

  if (!ready) {
    return <Splash />;
  }
  if (!user) {
    const next = encodeURIComponent(location.pathname + location.search);
    return <Navigate to={`/login?next=${next}`} replace />;
  }
  return <Outlet />;
}

function TenantLayout() {
  const { memberships, ready } = useAuth();
  const { slug } = useParams();

  if (!ready) {
    return <Splash />;
  }
  const membership = memberships.find((item) => item.slug === slug);
  if (!membership) {
    return <Navigate to="/select" replace />;
  }
  if (membership.role === "member") {
    return <Navigate to="/denied" replace />;
  }
  return <AppShell membership={membership} />;
}

export default function App() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route path="/invite/:token" element={<InvitePage />} />

      <Route element={<RequireSession />}>
        <Route path="/select" element={<SelectWorkspacePage />} />
        <Route path="/denied" element={<DeniedPage />} />
        <Route path="/t/:slug" element={<TenantLayout />}>
          <Route index element={<Navigate to="overview" replace />} />
          <Route path="overview" element={<OverviewPage />} />
          <Route path="members" element={<MembersPage />} />
          <Route path="settings" element={<SettingsPage />} />
        </Route>
      </Route>

      <Route path="*" element={<Navigate to="/select" replace />} />
    </Routes>
  );
}
