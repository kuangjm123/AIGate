import { BrowserRouter, Navigate, Route, Routes } from "react-router";
import { AuthProvider } from "./auth/AuthContext";
import { AppShell } from "./shell/AppShell";
import { RoutesPage } from "./modules/RoutesPage";
import { SessionsPage } from "./modules/SessionsPage";
import { UsagePage } from "./modules/UsagePage";

export default function App() {
  return (
    <AuthProvider>
      <BrowserRouter>
        <Routes>
          <Route element={<AppShell />}>
            <Route index element={<Navigate to="/sessions" replace />} />
            <Route path="sessions" element={<SessionsPage />} />
            <Route path="routes" element={<RoutesPage />} />
            <Route path="usage" element={<UsagePage />} />
            <Route path="*" element={<Navigate to="/sessions" replace />} />
          </Route>
        </Routes>
      </BrowserRouter>
    </AuthProvider>
  );
}
