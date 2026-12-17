import { lazy, Suspense } from "react";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { AppErrorBoundary } from "@/components/AppErrorBoundary";
import {
  EditorCanvasSkeleton,
  LibrarySkeleton,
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

const LibraryPage = lazy(() =>
  import("@/features/documents/LibraryPage").then((module) => ({ default: module.LibraryPage })),
);

const StandalonePreviewPage = lazy(() =>
  import("@/features/studio/editors/ui/StandalonePreviewPage").then((module) => ({ default: module.StandalonePreviewPage })),
);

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
                path="/library"
                element={
                  <Suspense fallback={<LibrarySkeleton />}>
                    <LibraryPage />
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
      <Suspense fallback={null}>
        <Agentation />
      </Suspense>
    </ThemeProvider>
  );
}
