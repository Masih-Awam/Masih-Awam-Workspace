import { lazy, Suspense } from "react";
import { BrowserRouter, Navigate, Route, Routes, useLocation } from "react-router-dom";
import { AppErrorBoundary } from "@/components/AppErrorBoundary";
import {
  EditorCanvasSkeleton,
  LoginPageSkeleton,
  PageShellSkeleton,
  StudioShellSkeleton,
} from "@/components/PageSkeletons";
import { ThemeProvider } from "@/components/theme-provider";
import { RequireAuth } from "@/features/auth/RequireAuth";

const Agentation = lazy(() =>
  import("agentation").then((module) => ({ default: module.Agentation })),
);

const LoginPage = lazy(() =>
  import("@/features/auth/LoginPage").then((module) => ({ default: module.LoginPage })),
);

const ProjectsPage = lazy(() =>
  import("@/features/projects/ProjectsPage").then((module) => ({ default: module.ProjectsPage })),
);

const StudioPage = lazy(() =>
  import("@/features/studio/StudioPage").then((module) => ({ default: module.StudioPage })),
);

const ProjectIdePage = lazy(() =>
  import("@/features/ide/ProjectIdePage").then((module) => ({ default: module.ProjectIdePage })),
);

const StandalonePreviewPage = lazy(() =>
  import("@/features/studio/editors/ui/StandalonePreviewPage").then((module) => ({ default: module.StandalonePreviewPage })),
);

function ConditionalAgentation() {
  const { pathname } = useLocation();
  if (/^\/projects\/[^/]+\/preview/.test(pathname)) return null;
  return (
    <Suspense fallback={null}>
      <Agentation />
    </Suspense>
  );
}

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
          <ConditionalAgentation />
        </BrowserRouter>
      </AppErrorBoundary>
    </ThemeProvider>
  );
}
