import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { AuthProvider, useAuth } from "./auth/AuthContext";
import { ToastProvider } from "./components/Controls";
import { Shell } from "./layout/Shell";
import { Broadcasts } from "./pages/Broadcasts";
import { Catalog } from "./pages/Catalog";
import { Check } from "./pages/check/Check";
import { Dashboard } from "./pages/Dashboard";
import { Login } from "./pages/Login";
import { Pricing } from "./pages/Pricing";
import { Songs } from "./pages/Songs";
import "./styles/app.css";
import "./styles/responsive.css";

function Protected() {
  const { session } = useAuth();
  return session ? <Shell /> : <Navigate to="/login" replace />;
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    {/* The panel is served under /admin/ in production; routes are relative to that. */}
    <BrowserRouter basename={import.meta.env.BASE_URL.replace(/\/$/, "")}>
      <AuthProvider>
        <ToastProvider>
          <Routes>
            <Route path="/login" element={<Login />} />
            <Route element={<Protected />}>
              <Route index element={<Dashboard />} />
              <Route path="songs" element={<Songs />} />
              <Route path="pricing" element={<Pricing />} />
              <Route path="catalog" element={<Catalog />} />
              <Route path="broadcasts" element={<Broadcasts />} />
              <Route path="check" element={<Check />} />
            </Route>
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </ToastProvider>
      </AuthProvider>
    </BrowserRouter>
  </StrictMode>,
);
