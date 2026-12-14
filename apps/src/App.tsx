import { lazy, Suspense } from "react";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { AppErrorBoundary } from "@/components/AppErrorBoundary";
import { ThemeProvider } from "@/components/theme-provider";
import { LoginPage } from "@/features/auth/LoginPage";
import { RequireAuth } from "@/features/auth/RequireAuth";

const Agentation = lazy(() =>
  import("agentation").then((module) => ({ default: module.Agentation })),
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
            <Route path="/login" element={<LoginPage />} />
            <Route element={<RequireAuth />}>
              <Route
                path="/projects"
                element={
                  <Suspense fallback={null}>
                    <ProjectsPage />
                  </Suspense>
                }
              />
              <Route
                path="/library"
                element={
                  <Suspense fallback={null}>
                    <LibraryPage />
                  </Suspense>
                }
              />
              <Route
                path="/projects/:projectId"
                element={
                  <Suspense fallback={null}>
                    <StudioPage />
                  </Suspense>
                }
              />
              <Route
                path="/projects/:projectId/preview"
                element={
                  <Suspense fallback={null}>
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
