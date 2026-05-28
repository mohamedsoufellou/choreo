import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import LauncherPage from "@/pages/LauncherPage";
import StudioPage from "@/pages/StudioPage";
import UxPreviewPage from "@/pages/UxPreviewPage";

export function AppRoutes() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<StudioPage />} />
        <Route path="/launcher" element={<LauncherPage />} />
        <Route path="/ux-preview" element={<UxPreviewPage />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </BrowserRouter>
  );
}
