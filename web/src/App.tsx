import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nProvider } from '@/contexts/I18nContext';
import { HomePage } from '@/pages/Home';
import { CreatePage } from '@/pages/Create';
import { EditorPage } from '@/pages/Editor';
import { LoginPage } from '@/pages/Login';
import { LandingPage, DownloadPage, PrivacyPage, TermsPage } from '@/pages/Landing';

const queryClient = new QueryClient({
  defaultOptions: {
    queries: { retry: false, refetchOnWindowFocus: false },
  },
});

export function AppRoutes() {
  return (
    <Routes>
      <Route path="/" element={<LandingPage />} />
      <Route path="/download" element={<DownloadPage />} />
      <Route path="/privacy" element={<PrivacyPage />} />
      <Route path="/terms" element={<TermsPage />} />
      <Route path="/app" element={<HomePage />} />
      <Route path="/projects" element={<HomePage />} />
      <Route path="/create" element={<CreatePage />} />
      <Route path="/projects/new" element={<Navigate to="/create" replace />} />
      <Route path="/editor" element={<EditorPage />} />
      <Route path="/editor/:projectId" element={<EditorPage />} />
      <Route path="/login" element={<LoginPage />} />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <I18nProvider>
        <BrowserRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }}>
          <AppRoutes />
        </BrowserRouter>
      </I18nProvider>
    </QueryClientProvider>
  );
}
