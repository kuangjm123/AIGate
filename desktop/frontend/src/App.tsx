import { BrowserRouter, Navigate, Route, Routes } from "react-router";
import { AuthProvider } from "./auth/AuthContext";
import { AppShell } from "./shell/AppShell";
import { AgentsPage } from "./modules/AgentsPage";
import { ProvidersPage } from "./modules/ProvidersPage";
import { RoutesPage } from "./modules/RoutesPage";
import { SessionsPage } from "./modules/SessionsPage";
import { UsagePage } from "./modules/UsagePage";

export default function App() {
  return (
    <AuthProvider>
      <BrowserRouter>
        <Routes>
          <Route element={<AppShell />}>
            <Route index element={<Navigate to="/agents" replace />} />
            <Route path="agents" element={<AgentsPage />} />
            <Route path="providers" element={<ProvidersPage />} />
            <Route path="sessions" element={<SessionsPage />} />
            <Route path="routes" element={<RoutesPage />} />
            <Route path="usage" element={<UsagePage />} />
            <Route path="*" element={<Navigate to="/agents" replace />} />
          </Route>
        </Routes>
      </BrowserRouter>
    </AuthProvider>
  );
}
