import { Suspense } from "react";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { AppErrorBoundary } from "@/components/AppErrorBoundary";
import {
  EditorCanvasSkeleton,
  LoginPageSkeleton,
  PageShellSkeleton,
  StudioShellSkeleton,
} from "@/components/PageSkeletons";
import { ThemeProvider } from "@/components/theme-provider";
import { LoginPage, RequireAuth } from "@/features/auth";
import { ProjectsPage } from "@/features/projects";
import { StudioPage, StandalonePreviewPage } from "@/features/studio";
import { ProjectIdePage } from "@/features/ide";

export function App() {
  return (
    <ThemeProvider>
      <AppErrorBoundary>
        <BrowserRouter>
          <Routes>
            <Route
              path="/login"
              element={
                <Suspense fallback={<LoginPageSkeleton />}>
                  <LoginPage />
                </Suspense>
              }
            />
            <Route element={<RequireAuth />}>
              <Route
                path="/projects"
                element={
                  <Suspense fallback={<PageShellSkeleton />}>
                    <ProjectsPage />
                  </Suspense>
                }
              />
              <Route
                path="/projects/:projectId"
                element={
                  <Suspense fallback={<StudioShellSkeleton />}>
                    <StudioPage />
                  </Suspense>
                }
              />
              <Route
                path="/projects/:projectId/code"
                element={
                  <Suspense fallback={<StudioShellSkeleton label="Loading Project IDE..." />}>
                    <ProjectIdePage />
                  </Suspense>
                }
              />
              <Route
                path="/projects/:projectId/preview"
                element={
                  <Suspense fallback={<EditorCanvasSkeleton label="Loading preview..." />}>
                    <StandalonePreviewPage />
                  </Suspense>
                }
              />
            </Route>
            <Route path="*" element={<Navigate to="/projects" replace />} />
          </Routes>
        </BrowserRouter>
      </AppErrorBoundary>
    </ThemeProvider>
  );
}
